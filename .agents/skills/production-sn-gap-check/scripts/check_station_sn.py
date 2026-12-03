#!/usr/bin/env python3
"""Compare station SN sets through the production fault database read API."""

from __future__ import annotations

import argparse
import calendar
import json
import os
import re
import sys
from collections import Counter, defaultdict
from datetime import date
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.parse import urlencode
from urllib.request import Request, urlopen


API_LIMIT = 100_000
DEFAULT_API_BASE = "http://10.17.150.235:18080"
VIEW_PATH = "/api/views/Z_V_ZMES_T_001/all"


def parse_range(month: str | None, date_from: str | None, date_to: str | None) -> tuple[date, date]:
    if month:
        if date_from or date_to:
            raise ValueError("--month 不能与 --date-from/--date-to 同时使用")
        if not re.fullmatch(r"\d{4}-\d{2}", month):
            raise ValueError("月份格式应为 YYYY-MM")
        try:
            year_text, month_text = month.split("-", 1)
            year, month_number = int(year_text), int(month_text)
            start = date(year, month_number, 1)
        except (ValueError, TypeError) as exc:
            raise ValueError("月份格式应为 YYYY-MM") from exc
        end = date(year, month_number, calendar.monthrange(year, month_number)[1])
        return start, end

    if not date_from or not date_to:
        raise ValueError("请提供 --month YYYY-MM 或同时提供 --date-from 和 --date-to")
    try:
        start = date.fromisoformat(date_from)
        end = date.fromisoformat(date_to)
    except ValueError as exc:
        raise ValueError("日期格式应为 YYYY-MM-DD") from exc
    if end < start:
        raise ValueError("结束日期不能早于开始日期")
    return start, end


def station_code(row: dict) -> str:
    for key in ("stationCode", "LINE_CODE", "SPEC", "OPERATION"):
        value = str(row.get(key) or "").strip()
        if value:
            return value
    return ""


def resolve_station(requested: str, available: set[str], prefix_hint: str = "") -> str:
    requested = requested.strip()
    if requested in available:
        return requested
    matches = sorted(value for value in available if value.endswith("-" + requested))
    if len(matches) == 1:
        return matches[0]
    if not matches:
        if prefix_hint and re.fullmatch(r"OP\d+[A-Z]?", requested):
            return f"{prefix_hint}-{requested}"
        raise ValueError(f"找不到工位 {requested!r}；数据中的工位示例：{', '.join(sorted(available)[:30]) or '无'}")
    raise ValueError(f"工位简称 {requested!r} 匹配不唯一：{', '.join(matches)}")


def validate_bulk_response(data: dict) -> list[dict]:
    rows = data.get("items")
    total = data.get("total")
    if not isinstance(rows, list) or not isinstance(total, int) or total < 0:
        raise ValueError("工位 API 响应缺少有效的 items 或 total")
    if len(rows) != total or total > API_LIMIT:
        raise ValueError(
            f"工位数据可能被 API 上限截断（返回 {len(rows)} 条，total={total}，上限 {API_LIMIT}）；"
            "请缩小日期范围后分段排查"
        )
    if any(not isinstance(row, dict) for row in rows):
        raise ValueError("工位 API items 中包含非对象记录")
    return rows


def fetch_rows(api_base: str, model: str, start: date, end: date, timeout: float) -> list[dict]:
    params = urlencode(
        {
            "productModel": model,
            "dateFrom": start.isoformat(),
            "dateTo": end.isoformat(),
        }
    )
    url = api_base.rstrip("/") + VIEW_PATH + "?" + params
    request = Request(url, headers={"Accept": "application/json"})
    try:
        with urlopen(request, timeout=timeout) as response:
            data = json.load(response)
    except HTTPError as exc:
        detail = exc.read().decode("utf-8", errors="replace")[:500]
        raise ValueError(f"工位 API 返回 HTTP {exc.code}: {detail}") from exc
    except (URLError, TimeoutError, OSError, json.JSONDecodeError) as exc:
        raise ValueError(f"无法读取工位 API：{exc}") from exc
    if not isinstance(data, dict):
        raise ValueError("工位 API 返回格式不是 JSON 对象")
    return validate_bulk_response(data)


def compare_rows(rows: list[dict], reference: str, targets: list[str]) -> dict:
    available = {value for row in rows if (value := station_code(row))}
    resolved_reference = resolve_station(reference, available)
    prefix_hint = resolved_reference.rsplit("-", 1)[0] if "-" in resolved_reference else ""
    resolved_targets = [resolve_station(target, available, prefix_hint) for target in targets]
    if len(set(resolved_targets)) != len(resolved_targets):
        raise ValueError("多个目标工位解析到了相同的工位代码")

    sn_sets: dict[str, set[str]] = defaultdict(set)
    record_counts: Counter[str] = Counter()
    missing_sn_counts: Counter[str] = Counter()
    evidence: dict[str, dict[str, dict[str, set[str]]]] = defaultdict(
        lambda: defaultdict(lambda: {"productionOrders": set(), "plannedDates": set(), "actualStartTimes": set()})
    )

    for row in rows:
        station = station_code(row)
        matching_stations = {station}.intersection({resolved_reference, *resolved_targets})
        for station in matching_stations:
            record_counts[station] += 1
            sn = str(row.get("PCODE") or "").strip()
            if not sn:
                missing_sn_counts[station] += 1
                continue
            sn_sets[station].add(sn)
            item = evidence[station][sn]
            for output_key, source_key in (
                ("productionOrders", "AUFNR"),
                ("plannedDates", "GSTRS"),
                ("actualStartTimes", "ACTUAL_START_TIME"),
            ):
                value = str(row.get(source_key) or "").strip()
                if value:
                    item[output_key].add(value)

    reference_sns = sn_sets[resolved_reference]
    missing: dict[str, list[dict]] = {}
    for target in resolved_targets:
        target_sns = sn_sets[target]
        missing[target] = [
            {
                "sn": sn,
                **{
                    key: sorted(values)
                    for key, values in evidence[resolved_reference][sn].items()
                },
            }
            for sn in sorted(reference_sns - target_sns)
        ]

    counts = {}
    for station in [resolved_reference, *resolved_targets]:
        counts[station] = {
            "records": record_counts[station],
            "uniqueSNs": len(sn_sets[station]),
            "recordsWithoutSN": missing_sn_counts[station],
        }
    return {
        "referenceStation": resolved_reference,
        "targetStations": resolved_targets,
        "counts": counts,
        "missing": missing,
    }


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description="按机型和日期范围比较工位 SN，并报告目标工位缺失 SN")
    parser.add_argument("--model", required=True, help="机型，例如 5115 X3L")
    parser.add_argument("--month", help="自然月，格式 YYYY-MM")
    parser.add_argument("--date-from", help="开始日期（包含），格式 YYYY-MM-DD")
    parser.add_argument("--date-to", help="结束日期（包含），格式 YYYY-MM-DD")
    parser.add_argument("--reference", required=True, help="基准工位，例如 OP221")
    parser.add_argument("--targets", required=True, help="待核对工位，逗号分隔，例如 OP215,OP220")
    parser.add_argument("--api-base", default=os.getenv("PRODUCTION_FAULT_API", DEFAULT_API_BASE), help="API 基址（默认 %(default)s）")
    parser.add_argument("--timeout", type=float, default=60, help="单次 HTTP 请求超时秒数（默认 60）")
    parser.add_argument("--json-out", type=Path, help="可选：将完整结果保存到 JSON 文件")
    return parser


def print_report(model: str, start: date, end: date, report: dict) -> None:
    print(f"机型：{model}")
    print(f"计划开始日期 GSTRS：{start.isoformat()} 至 {end.isoformat()}（含首尾）")
    print(f"参考工位：{report['referenceStation']}")
    for station, count in report["counts"].items():
        print(
            f"{station}：记录 {count['records']} 条，唯一 SN {count['uniqueSNs']} 条，"
            f"无 PCODE 记录 {count['recordsWithoutSN']} 条"
        )
    for target, missing in report["missing"].items():
        print(f"\n{target} 相对 {report['referenceStation']} 缺少 {len(missing)} 条 SN：")
        if not missing:
            print("  无")
        for item in missing:
            details = []
            if item["productionOrders"]:
                details.append("生产订单 " + ", ".join(item["productionOrders"]))
            if item["plannedDates"]:
                details.append("计划日期 " + ", ".join(item["plannedDates"]))
            if item["actualStartTimes"]:
                details.append("实际开始 " + ", ".join(item["actualStartTimes"]))
            suffix = "；".join(details)
            print(f"  {item['sn']}" + (f"（{suffix}）" if suffix else ""))


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    try:
        model = args.model.strip()
        targets = [value.strip() for value in args.targets.split(",") if value.strip()]
        if not model:
            raise ValueError("机型不能为空")
        if not targets:
            raise ValueError("至少需要一个目标工位")
        if args.timeout <= 0:
            raise ValueError("--timeout 必须大于 0")
        start, end = parse_range(args.month, args.date_from, args.date_to)
        rows = fetch_rows(args.api_base, model, start, end, args.timeout)
        if not rows:
            raise ValueError(f"机型 {model!r} 在所选日期范围没有工位记录，无法比较")
        report = compare_rows(rows, args.reference, targets)
    except (ValueError, OSError) as exc:
        print(f"错误：{exc}", file=sys.stderr)
        return 2

    result = {
        "model": model,
        "dateFrom": start.isoformat(),
        "dateTo": end.isoformat(),
        "dateField": "GSTRS",
        "sourceRecordCount": len(rows),
        **report,
    }
    print_report(model, start, end, report)
    if args.json_out:
        args.json_out.parent.mkdir(parents=True, exist_ok=True)
        args.json_out.write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        print(f"\nJSON 结果已保存：{args.json_out}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

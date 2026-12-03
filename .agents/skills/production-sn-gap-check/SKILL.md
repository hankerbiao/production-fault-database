---
name: production-sn-gap-check
description: Use when comparing production-line station serial numbers (SN/PCODE) by product model and date range, finding units present at a reference station but missing from one or more target stations, or repeating a station pass-through gap investigation for another model or month.
---

# Production station SN gap check

Use the bundled Python script to compare distinct `PCODE` sets from the production fault database's read-only station view. The date filter is SAP planned start date `GSTRS`, inclusive at both ends. The comparison direction is reference station SNs minus each target station's SNs.

## Run

From the project root, invoke the script with Python:

```bash
python3 .agents/skills/production-sn-gap-check/scripts/check_station_sn.py \
  --model '5115 X3L' \
  --month 2026-10 \
  --reference OP221 \
  --targets OP215,OP220
```

When running outside the project root, use the absolute path to `scripts/check_station_sn.py` inside this Skill directory. Use either `--month YYYY-MM` or both `--date-from YYYY-MM-DD --date-to YYYY-MM-DD`. Month boundaries use the full calendar month. Add `--json-out /path/to/result.json` to save counts, missing SNs, and evidence. The default API is `http://10.17.150.235:18080`; override with `--api-base` or `PRODUCTION_FAULT_API` when needed.

## Workflow

1. Identify the requested model, inclusive time range, reference station, and target station(s). Ask only for a missing value that cannot be inferred from the request or supplied evidence.
2. Run `scripts/check_station_sn.py` with the requested inputs. A short station such as `OP215` resolves to a unique prefixed code such as `DTM-OP215` when available.
3. Report counts and every missing SN with its reference-station production order, planned date, and actual start time when present. State the date field and comparison direction.
4. If the script exits with an error, report that condition and its details. Do not treat an API failure, missing model data, ambiguous station, or row-limit result as an empty difference.

The endpoint caps bulk results at 100,000 rows. The script checks `len(items) == total` and stops if a response may be truncated; narrow the date range and run each segment separately before combining results.

## Example result

```text
机型：5115 X3L
计划开始日期 GSTRS：2026-10-01 至 2026-10-31（含首尾）
参考工位：DTM-OP221
DTM-OP221：记录 555 条，唯一 SN 544 条，无 PCODE 记录 0 条
DTM-OP215：记录 567 条，唯一 SN 542 条，无 PCODE 记录 0 条

DTM-OP215 相对 DTM-OP221 缺少 2 条 SN：
  6102284804730298（生产订单 30238516；计划日期 20261030；实际开始 2026-10-30 08:58:18）
```

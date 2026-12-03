// 前端轮询间隔配置（毫秒）。
// 三处轮询默认值保持在原硬编码数值，支持通过 localStorage 在运行时修改：
//   localStorage.setItem('pfdb.polling.<key>', '<毫秒数>')
// 读取失败或超出范围时回退默认值，避免配置错误拖垮或冻结轮询。

const STORAGE_PREFIX = 'pfdb.polling.';
const MIN_INTERVAL = 500;
const MAX_INTERVAL = 60000;

export const POLLING_KEYS = {
  SYNC_STATUS: 'syncStatus',
  SYNC_RUNS: 'syncRuns',
  DATA_CHECK_RUNS: 'dataCheckRuns',
};

const DEFAULTS = {
  [POLLING_KEYS.SYNC_STATUS]: 2000,
  [POLLING_KEYS.SYNC_RUNS]: 2000,
  [POLLING_KEYS.DATA_CHECK_RUNS]: 3000,
};

function clampInterval(value, fallback) {
  const parsed = Number(value);
  if (!Number.isFinite(parsed)) return fallback;
  return Math.min(MAX_INTERVAL, Math.max(MIN_INTERVAL, Math.round(parsed)));
}

export function getPollingInterval(key) {
  const fallback = DEFAULTS[key];
  if (fallback === undefined) return MIN_INTERVAL;
  try {
    const stored = window.localStorage.getItem(STORAGE_PREFIX + key);
    if (stored === null || stored === '') return fallback;
    return clampInterval(stored, fallback);
  } catch {
    return fallback;
  }
}

export function setPollingInterval(key, value) {
  if (DEFAULTS[key] === undefined) throw new Error(`未知的轮询配置项：${key}`);
  const interval = clampInterval(value, DEFAULTS[key]);
  try {
    window.localStorage.setItem(STORAGE_PREFIX + key, String(interval));
  } catch {
    // 隐私模式等场景写入失败，仅忽略。
  }
  return interval;
}

export function resetPollingInterval(key) {
  if (DEFAULTS[key] === undefined) throw new Error(`未知的轮询配置项：${key}`);
  try {
    window.localStorage.removeItem(STORAGE_PREFIX + key);
  } catch {
    // 忽略。
  }
}

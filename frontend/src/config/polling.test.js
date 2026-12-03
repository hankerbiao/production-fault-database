import { describe, expect, it, beforeEach, afterEach } from 'vitest';
import { getPollingInterval, setPollingInterval, resetPollingInterval, POLLING_KEYS } from './polling';

describe('polling config', () => {
  beforeEach(() => {
    window.localStorage.clear();
  });
  afterEach(() => {
    window.localStorage.clear();
  });

  it('returns the built-in defaults when nothing is stored', () => {
    expect(getPollingInterval(POLLING_KEYS.SYNC_STATUS)).toBe(2000);
    expect(getPollingInterval(POLLING_KEYS.SYNC_RUNS)).toBe(2000);
    expect(getPollingInterval(POLLING_KEYS.DATA_CHECK_RUNS)).toBe(3000);
  });

  it('persists a custom interval and reads it back', () => {
    expect(setPollingInterval(POLLING_KEYS.SYNC_STATUS, 5000)).toBe(5000);
    expect(getPollingInterval(POLLING_KEYS.SYNC_STATUS)).toBe(5000);
    // 其他配置项不受影响。
    expect(getPollingInterval(POLLING_KEYS.SYNC_RUNS)).toBe(2000);
  });

  it('clamps out-of-range and invalid values instead of breaking polling', () => {
    expect(setPollingInterval(POLLING_KEYS.SYNC_STATUS, 10)).toBe(500);
    expect(getPollingInterval(POLLING_KEYS.SYNC_STATUS)).toBe(500);
    window.localStorage.setItem('pfdb.polling.syncStatus', '999999');
    expect(getPollingInterval(POLLING_KEYS.SYNC_STATUS)).toBe(60000);
    window.localStorage.setItem('pfdb.polling.syncStatus', 'not-a-number');
    expect(getPollingInterval(POLLING_KEYS.SYNC_STATUS)).toBe(2000);
    window.localStorage.setItem('pfdb.polling.syncStatus', '');
    expect(getPollingInterval(POLLING_KEYS.SYNC_STATUS)).toBe(2000);
  });

  it('reset restores the default interval', () => {
    setPollingInterval(POLLING_KEYS.DATA_CHECK_RUNS, 15000);
    expect(getPollingInterval(POLLING_KEYS.DATA_CHECK_RUNS)).toBe(15000);
    resetPollingInterval(POLLING_KEYS.DATA_CHECK_RUNS);
    expect(getPollingInterval(POLLING_KEYS.DATA_CHECK_RUNS)).toBe(3000);
  });

  it('rejects unknown keys', () => {
    expect(() => setPollingInterval('nope', 1000)).toThrow();
    expect(() => resetPollingInterval('nope')).toThrow();
    expect(getPollingInterval('nope')).toBe(500);
  });
});

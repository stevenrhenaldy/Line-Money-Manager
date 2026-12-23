/// <reference types="node" />
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import {
  capitalize,
  formatDayHeader,
  formatMonthShort,
  formatMonthYear,
  formatNumber,
  todayISO,
  formatDayMonth,
} from '../format';

describe('formatNumber', () => {
  it('formats integers with thousands separators', () => {
    assert.equal(formatNumber(1234567), '1,234,567');
    assert.equal(formatNumber(0), '0');
  });

  it('formats with fixed decimal places', () => {
    assert.equal(formatNumber(1234.5, 2), '1,234.50');
    assert.equal(formatNumber(-99.9, 2), '-99.90');
  });

  it('handles non-finite values and invalid decimals safely', () => {
    assert.equal(formatNumber(Number.NaN, 2), '0.00');
    assert.equal(formatNumber(Number.POSITIVE_INFINITY, 0), '0');
    assert.equal(formatNumber(42.5, -1), '43');
    assert.equal(formatNumber(42.5, 25), '43');
  });
});

describe('formatDayHeader', () => {
  it('formats valid ISO dates in supported locales', () => {
    const en = formatDayHeader('2026-03-15', 'en');
    assert.match(en, /2026/);
    assert.match(en, /15/);

    const zh = formatDayHeader('2026-03-15', 'zh-TW');
    assert.match(zh, /2026/);
    assert.match(zh, /15/);

    const id = formatDayHeader('2026-03-15', 'id');
    assert.match(id, /2026/);
    assert.match(id, /15/);
  });

  it('returns original string for malformed dates', () => {
    assert.equal(formatDayHeader('invalid-date', 'en'), 'invalid-date');
    assert.equal(formatDayHeader('2026-03', 'en'), '2026-03');
  });
});

describe('formatMonthYear', () => {
  it('formats month and year for each locale', () => {
    assert.equal(formatMonthYear(2026, 1, 'en'), 'January 2026');
    assert.match(formatMonthYear(2026, 1, 'zh-TW'), /2026/);
    assert.match(formatMonthYear(2026, 1, 'id'), /2026/);
  });
});

describe('formatMonthShort', () => {
  it('gives a short month name for the picker in each locale', () => {
    assert.equal(formatMonthShort(1, 'en'), 'Jan');
    assert.equal(formatMonthShort(12, 'en'), 'Dec');
    assert.match(formatMonthShort(3, 'zh-TW'), /3/);
    assert.ok(formatMonthShort(8, 'id').length > 0);
  });
});

describe('capitalize', () => {
  it('capitalizes each word and trims whitespace', () => {
    assert.equal(capitalize('  bubble   tea  '), 'Bubble Tea');
    assert.equal(capitalize('food'), 'Food');
    assert.equal(capitalize('   '), '');
  });
});

describe('todayISO', () => {
  it('returns YYYY-MM-DD format with and without timezone', () => {
    assert.match(todayISO(), /^\d{4}-\d{2}-\d{2}$/);
    assert.match(todayISO('Asia/Taipei'), /^\d{4}-\d{2}-\d{2}$/);
  });

  it('falls back to local date for invalid timezone', () => {
    assert.match(todayISO('Invalid/Timezone_Name'), /^\d{4}-\d{2}-\d{2}$/);
  });
});

describe('formatDayMonth', () => {
  it('leaves the year out', () => {
    assert.equal(formatDayMonth('2026-12-31', 'en'), 'December 31');
    assert.equal(formatDayMonth('2026-12-31', 'en', 'short'), 'Dec 31');
    assert.equal(formatDayMonth('2026-12-31', 'zh-TW'), '12月31日');
  });

  it('returns text that is not a date unchanged', () => {
    assert.equal(formatDayMonth('soon', 'en'), 'soon');
  });
});

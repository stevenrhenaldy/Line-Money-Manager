/// <reference types="node" />
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, it } from 'node:test';
import {
  buildAnalyticsFlexPayload,
  SHARE_CARD_CATEGORY_COLORS,
  SHARE_CARD_THEME_TOKENS,
} from '../analyticsCard';
import type { AnalyticsResponse } from '../types';
import { uuid } from './uuids';

function makeAnalytics(overrides: Partial<AnalyticsResponse> = {}): AnalyticsResponse {
  return {
    year: 2026,
    month: 3,
    days_in_month: 31,
    elapsed_days: 15,
    is_current_month: true,
    currency_symbol: 'NT$',
    currency_decimals: 0,
    summary: {
      income: 50000,
      expense: 20000,
      balance: 30000,
      savings_rate: 60,
      prev_income: 45000,
      prev_expense: 22000,
      prev_balance: 23000,
      prev_savings_rate: 51.1,
      income_mom_pct: 11.1,
      expense_mom_pct: -9.1,
      daily_avg_expense: 1333,
      projected_expense: 41333,
      transaction_count: 18,
    },
    daily_series: [],
    weekday_stats: [],
    weekday_avg_expense: 1200,
    weekend_avg_expense: 1600,
    expense_categories: [
      { category_id: uuid(1), category_name: 'food', amount: 10000, percentage: 50, count: 10 },
      { category_id: uuid(2), category_name: 'transport', amount: 5000, percentage: 25, count: 5 },
      { category_id: uuid(3), category_name: 'shopping', amount: 3000, percentage: 15, count: 2 },
      { category_id: uuid(4), category_name: 'bills', amount: 2000, percentage: 10, count: 1 },
    ],
    income_categories: [],
    category_trends: [],
    top_expenses: [],
    ...overrides,
  };
}

function findNodeByText(node: unknown, text: string): Record<string, unknown> | null {
  if (!node || typeof node !== 'object') {
    return null;
  }
  const obj = node as Record<string, unknown>;
  if (obj.text === text) {
    return obj;
  }
  if (Array.isArray(obj.contents)) {
    for (const child of obj.contents) {
      const found = findNodeByText(child, text);
      if (found) {
        return found;
      }
    }
  }
  for (const key of ['header', 'body', 'footer']) {
    if (obj[key]) {
      const found = findNodeByText(obj[key], text);
      if (found) {
        return found;
      }
    }
  }
  return null;
}

describe('buildAnalyticsFlexPayload', () => {
  it('builds a valid LINE Flex bubble with positive balance color and top 3 categories', () => {
    const payload = buildAnalyticsFlexPayload(makeAnalytics(), 'en', 'Alice');

    assert.equal(payload.contents.type, 'bubble');
    assert.equal(payload.contents.size, 'mega');
    assert.match(payload.altText, /March 2026/);
    assert.match(payload.fallbackText, /Alice/);

    const balanceNode = findNodeByText(payload.contents, 'NT$30,000');
    assert.ok(balanceNode, 'Expected positive balance node');
    assert.equal(balanceNode.color, '#0a9e4b');

    assert.ok(findNodeByText(payload.contents, 'Food'));
    assert.ok(findNodeByText(payload.contents, 'Transport'));
    assert.ok(findNodeByText(payload.contents, 'Shopping'));
    assert.equal(findNodeByText(payload.contents, 'Bills'), null, 'Only top 3 categories should be included');
  });

  it('titles the card with the month only and keeps the app name in the footer', () => {
    const payload = buildAnalyticsFlexPayload(makeAnalytics(), 'en', 'Alice');
    const header = payload.contents.header as { contents: Array<{ text?: string }> };

    assert.equal(header.contents[0].text, 'March 2026');
    assert.equal(findNodeByText(payload.contents, 'Money Manager • March 2026'), null);
    assert.ok(findNodeByText(payload.contents, 'Line Money Manager'), 'Footer keeps the app name');
    assert.equal(payload.fallbackText.split('\n')[0], 'March 2026 (Alice)');
  });

  it('colours income green, expenses red and categories in Spending Breakdown order', () => {
    const payload = buildAnalyticsFlexPayload(makeAnalytics(), 'en', 'Alice');

    assert.equal(findNodeByText(payload.contents, 'NT$50,000')?.color, '#0a9e4b');
    assert.equal(findNodeByText(payload.contents, 'NT$20,000')?.color, '#e5484d');

    const json = JSON.stringify(payload.contents);
    const dots = [...json.matchAll(/"width":"8px","height":"8px","cornerRadius":"4px","backgroundColor":"(#[0-9a-f]{6})"/g)].map(
      (match) => match[1],
    );
    assert.deepEqual(dots, ['#06c755', '#2f80ed', '#e5484d']);
    assert.doesNotMatch(json, /#0d6efd|#198754|#dc3545|#fd7e14/i, 'No Bootstrap colours left');
  });

  it('uses negative balance color and empty expense fallback when appropriate', () => {
    const negative = makeAnalytics({
      summary: {
        ...makeAnalytics().summary,
        income: 10000,
        expense: 15000,
        balance: -5000,
        savings_rate: -50,
      },
      expense_categories: [],
    });

    const payload = buildAnalyticsFlexPayload(negative, 'zh-TW', '');
    const balanceNode = findNodeByText(payload.contents, '-NT$5,000');
    assert.ok(balanceNode, 'Expected negative balance node');
    assert.equal(balanceNode.color, '#e5484d');
    assert.ok(findNodeByText(payload.contents, '本月尚無支出紀錄。'));
  });
});

describe('share card palette', () => {
  function themeTokens(css: string, themeName: string): Record<string, string> {
    const block = css.match(new RegExp(`name: '${themeName}';([\\s\\S]*?)\\n}`));
    assert.ok(block, `Theme ${themeName} not found in app.css`);
    return Object.fromEntries(
      [...block[1].matchAll(/--color-([a-z0-9-]+):\s*(#[0-9a-f]{6});/gi)].map((m) => [m[1], m[2].toLowerCase()]),
    );
  }

  it('mirrors the lmm-light and lmm-dark tokens in app.css', () => {
    const css = readFileSync(resolve(process.cwd(), 'src/app.css'), 'utf8');
    const keyMap: Record<string, string> = {
      base100: 'base-100',
      base200: 'base-200',
      base300: 'base-300',
      baseContent: 'base-content',
      primary: 'primary',
      neutral: 'neutral',
      info: 'info',
      success: 'success',
      warning: 'warning',
      error: 'error',
    };
    for (const [theme, cssName] of [['light', 'lmm-light'], ['dark', 'lmm-dark']] as const) {
      const cssTokens = themeTokens(css, cssName);
      for (const [key, cssKey] of Object.entries(keyMap)) {
        assert.equal(
          SHARE_CARD_THEME_TOKENS[theme][key as keyof (typeof SHARE_CARD_THEME_TOKENS)['light']],
          cssTokens[cssKey],
          `${theme}.${key} should match --color-${cssKey} in ${cssName}`,
        );
      }
    }
  });

  it('uses the Spending Breakdown category order', () => {
    assert.deepEqual(SHARE_CARD_CATEGORY_COLORS.light.slice(0, 6), [
      '#06c755',
      '#2f80ed',
      '#e5484d',
      '#f2a516',
      '#8e6ad8',
      '#14b8a6',
    ]);
    assert.equal(SHARE_CARD_CATEGORY_COLORS.light.length, 7);
    assert.equal(SHARE_CARD_CATEGORY_COLORS.dark.length, 7);
  });
});

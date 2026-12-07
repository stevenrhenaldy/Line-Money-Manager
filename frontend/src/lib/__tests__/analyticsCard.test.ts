/// <reference types="node" />
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { buildAnalyticsFlexPayload } from '../analyticsCard';
import type { AnalyticsResponse } from '../types';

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
      { category_id: 1, category_name: 'food', amount: 10000, percentage: 50, count: 10 },
      { category_id: 2, category_name: 'transport', amount: 5000, percentage: 25, count: 5 },
      { category_id: 3, category_name: 'shopping', amount: 3000, percentage: 15, count: 2 },
      { category_id: 4, category_name: 'bills', amount: 2000, percentage: 10, count: 1 },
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
    assert.equal(balanceNode.color, '#0d6efd');

    assert.ok(findNodeByText(payload.contents, 'Food'));
    assert.ok(findNodeByText(payload.contents, 'Transport'));
    assert.ok(findNodeByText(payload.contents, 'Shopping'));
    assert.equal(findNodeByText(payload.contents, 'Bills'), null, 'Only top 3 categories should be included');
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
    assert.equal(balanceNode.color, '#dc3545');
    assert.ok(findNodeByText(payload.contents, '本月尚無支出紀錄。'));
  });
});

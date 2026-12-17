/// <reference types="node" />
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import {
  daysBetween,
  expenseTextKeys,
  groupDebtsByPerson,
  parseDebtPrefill,
  recentPeople,
  sumAmounts,
} from '../debts';
import type { DebtItem } from '../types';
import { uuid } from './uuids';

function debt(partial: Partial<DebtItem> & Pick<DebtItem, 'id' | 'counterparty'>): DebtItem {
  return {
    direction: 'lent',
    amount: 100,
    paid_amount: 0,
    remaining: 100,
    date: '2026-12-01',
    note: '',
    status: 'open',
    payments: [],
    ...partial,
  };
}

describe('expenseTextKeys', () => {
  it('warns about double counting only for borrowed money', () => {
    assert.equal(expenseTextKeys('borrowed').confirm, 'debts.repaidExpenseConfirm');
    assert.equal(expenseTextKeys('lent').confirm, 'debts.expenseConfirm');
  });
});

describe('sumAmounts', () => {
  it('avoids floating-point drift', () => {
    assert.equal(sumAmounts([0.1, 0.2]), 0.3);
    assert.equal(sumAmounts([]), 0);
  });
});

describe('daysBetween', () => {
  it('counts whole days across months and in both directions', () => {
    assert.equal(daysBetween('2026-11-30', '2026-12-01'), 1);
    assert.equal(daysBetween('2026-12-08', '2026-12-01'), -7);
    assert.equal(daysBetween('2026-12-08', '2026-12-08'), 0);
  });
});

describe('groupDebtsByPerson', () => {
  const today = '2026-12-08';
  const debts = [
    debt({ id: uuid(1), counterparty: 'Kevin', remaining: 1000, date: '2026-11-20', due_date: '2026-12-01' }),
    debt({ id: uuid(2), counterparty: 'kevin ', remaining: 320, date: '2026-12-03' }),
    debt({ id: uuid(3), counterparty: 'Mom', direction: 'borrowed', remaining: 3000, date: '2026-10-15' }),
    debt({ id: uuid(4), counterparty: 'Mom', remaining: 500, date: '2026-11-01' }),
    debt({ id: uuid(5), counterparty: 'Amelia', remaining: 0, status: 'settled' }),
  ];

  it('groups case-insensitively and nets both directions', () => {
    const groups = groupDebtsByPerson(
      debts.filter((d) => d.status !== 'settled'),
      today,
    );
    assert.deepEqual(
      groups.map((g) => [g.counterparty, g.net, g.items.length, g.overdueCount]),
      [
        ['kevin', 1320, 2, 1],
        ['Mom', -2500, 2, 0],
      ],
    );
    assert.equal(groups[1].owedToYou, 500);
    assert.equal(groups[1].youOwe, 3000);
  });

  it('orders items newest first and names the group after the latest IOU', () => {
    const [kevin] = groupDebtsByPerson(debts, today);
    assert.deepEqual(kevin.items.map((d) => d.id), [uuid(2), uuid(1)]);
  });

  it('keeps settled groups with a zero balance last', () => {
    const groups = groupDebtsByPerson(debts, today);
    assert.equal(groups.at(-1)?.counterparty, 'Amelia');
    assert.equal(groups.at(-1)?.net, 0);
  });
});

describe('recentPeople', () => {
  it('returns distinct names, most recent first, capped by limit', () => {
    const debts = [
      debt({ id: uuid(1), counterparty: 'Kevin', date: '2026-11-01' }),
      debt({ id: uuid(2), counterparty: 'Mom', date: '2026-12-05' }),
      debt({ id: uuid(3), counterparty: 'kevin', date: '2026-12-06' }),
      debt({ id: uuid(4), counterparty: 'Jason', date: '2026-10-01' }),
    ];
    assert.deepEqual(recentPeople(debts), ['kevin', 'Mom', 'Jason']);
    assert.deepEqual(recentPeople(debts, 2), ['kevin', 'Mom']);
  });
});

describe('parseDebtPrefill', () => {
  it('reads every supported field', () => {
    assert.deepEqual(
      parseDebtPrefill(
        'person=Ani&amount=300.5&direction=borrowed&note=Dinner%20at%20Din%20Tai%20Fung&date=2026-12-09&due=2026-12-31',
      ),
      {
        direction: 'borrowed',
        counterparty: 'Ani',
        amount: '300.5',
        date: '2026-12-09',
        dueDate: '2026-12-31',
        note: 'Dinner at Din Tai Fung',
      },
    );
  });

  it('returns an empty prefill for an empty query', () => {
    assert.deepEqual(parseDebtPrefill(''), {});
  });

  it('drops invalid values instead of passing them on', () => {
    assert.deepEqual(
      parseDebtPrefill('direction=gift&amount=-5&date=2026-02-30&due=tomorrow&person=%20%20'),
      {},
    );
    assert.deepEqual(parseDebtPrefill('amount=0'), {});
    assert.deepEqual(parseDebtPrefill('amount=1e5'), {});
    assert.deepEqual(parseDebtPrefill('amount=10.123'), {});
  });

  it('trims names and notes to the form limits', () => {
    const prefill = parseDebtPrefill(
      `person=${'名'.repeat(200)}&note=${'a'.repeat(600)}`,
    );
    assert.equal(Array.from(prefill.counterparty ?? '').length, 128);
    assert.equal(prefill.note?.length, 500);
  });
});

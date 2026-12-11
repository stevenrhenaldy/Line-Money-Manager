/// <reference types="node" />
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { ledgerLabel, openLedgers, showLedgerSwitcher } from '../ledgers';
import type { LedgerItem } from '../types';
import { uuid } from './uuids';

function ledger(partial: Partial<LedgerItem> & Pick<LedgerItem, 'id'>): LedgerItem {
  return {
    name: '',
    display_name: 'TWD',
    currency_id: uuid(1),
    currency_code: 'TWD',
    currency_symbol: 'NT$',
    currency_decimals: 0,
    archived: false,
    active: false,
    line_default: false,
    hide_cents: false,
    ...partial,
  };
}

describe('openLedgers / showLedgerSwitcher', () => {
  it('hides the switcher until there is a second open ledger', () => {
    assert.equal(showLedgerSwitcher([]), false);
    assert.equal(showLedgerSwitcher([ledger({ id: uuid(1), active: true })]), false);
    assert.equal(
      showLedgerSwitcher([ledger({ id: uuid(1), active: true }), ledger({ id: uuid(2), archived: true })]),
      false,
    );
    assert.equal(showLedgerSwitcher([ledger({ id: uuid(1), active: true }), ledger({ id: uuid(2) })]), true);
  });

  it('keeps creation order and drops archived ledgers', () => {
    const list = [ledger({ id: uuid(1) }), ledger({ id: uuid(2), archived: true }), ledger({ id: uuid(3) })];
    assert.deepEqual(
      openLedgers(list).map((l) => l.id),
      [uuid(1), uuid(3)],
    );
  });
});

describe('ledgerLabel', () => {
  it('uses the display name, else the localized default', () => {
    assert.equal(ledgerLabel('en', 'Bali'), 'Bali');
    assert.equal(ledgerLabel('en', '  '), 'Main');
    assert.equal(ledgerLabel('zh-TW', ''), '主帳本');
    assert.equal(ledgerLabel('id', ''), 'Utama');
  });
});

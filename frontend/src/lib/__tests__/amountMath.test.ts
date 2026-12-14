/// <reference types="node" />
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import {
  cleanAmountText,
  deleteAmountKey,
  evaluateAmount,
  insertAmountKey,
  parseAmountField,
  roundAmount,
} from '../amountMath';

describe('evaluateAmount', () => {
  const cases: [string, number | null][] = [
    ['120', 120],
    ['85+120+45', 250],
    ['2+3×4', 14],
    ['10−4−3', 3],
    ['10÷4×2', 5],
    ['20−2×3+1', 15],
    ['12.5×3', 37.5],
    ['.5+1', 1.5],
    ['85+', null],
    ['+85', null],
    ['85+×2', null],
    ['5÷0', null],
    ['0÷0', null],
    ['1..2', null],
    ['.', null],
    ['', null],
  ];
  for (const [text, want] of cases) {
    it(`reads "${text}" as ${want}`, () => {
      assert.equal(evaluateAmount(text), want);
    });
  }

  it('accepts either decimal mark and grouped thousands', () => {
    assert.equal(evaluateAmount('12,5'), 12.5);
    assert.equal(evaluateAmount('12,50'), 12.5);
    assert.equal(evaluateAmount('50.000'), 50000);
    assert.equal(evaluateAmount('1,200÷3'), 400);
    assert.equal(evaluateAmount('1.250.000'), 1250000);
    assert.equal(evaluateAmount('1,234.50'), 1234.5);
    assert.equal(evaluateAmount('1.234,50'), 1234.5);
    assert.equal(evaluateAmount('0.500'), 0.5);
    assert.equal(evaluateAmount('1,23,4'), null);
  });

  it('reads three decimals in a factor as decimals', () => {
    assert.equal(evaluateAmount('1000×1.125'), 1125);
  });
});

describe('roundAmount', () => {
  it('rounds to the decimals of the ledger', () => {
    assert.equal(roundAmount(1000 / 3, 0), 333);
    assert.equal(roundAmount(1000 / 3, 2), 333.33);
    assert.equal(roundAmount(1.005, 2), 1.01);
    assert.equal(roundAmount(0.1 + 0.2, 2), 0.3);
  });
});

describe('parseAmountField', () => {
  it('rounds sums but rejects plain numbers with too many decimals', () => {
    assert.deepEqual(parseAmountField('1000÷3', 0), { value: 333, error: null });
    assert.deepEqual(parseAmountField('12.5', 0), { value: null, error: 'tx.valAmountInteger' });
    assert.deepEqual(parseAmountField('0.125', 2), { value: null, error: 'tx.valAmountDecimals' });
    assert.deepEqual(parseAmountField('12.5', 2), { value: 12.5, error: null });
  });

  it('explains unfinished, empty and non-positive amounts', () => {
    assert.equal(parseAmountField('85+', 0).error, 'tx.valAmountSum');
    assert.equal(parseAmountField('', 0).error, 'tx.valAmountInteger');
    assert.equal(parseAmountField('0', 2).error, 'tx.valAmountPositive');
    assert.equal(parseAmountField('5−9', 2).error, 'tx.valAmountPositive');
  });
});

describe('editing', () => {
  it('cleans typed and pasted text', () => {
    assert.equal(cleanAmountText('NT$ 85 + 3*2 - 4/2'), '85+3×2−4÷2');
  });

  it('inserts at the caret and replaces a repeated operator', () => {
    assert.deepEqual(insertAmountKey('12', 1, 1, '5'), { text: '152', caret: 2 });
    assert.deepEqual(insertAmountKey('85+', 3, 3, '×'), { text: '85×', caret: 3 });
    assert.deepEqual(insertAmountKey('', 0, 0, '+'), { text: '', caret: 0 });
    assert.deepEqual(insertAmountKey('123', 0, 3, '00'), { text: '00', caret: 2 });
  });

  it('deletes one character or the selection', () => {
    assert.deepEqual(deleteAmountKey('85+', 3, 3), { text: '85', caret: 2 });
    assert.deepEqual(deleteAmountKey('850', 0, 2), { text: '0', caret: 0 });
    assert.deepEqual(deleteAmountKey('85', 0, 0), { text: '85', caret: 0 });
  });
});

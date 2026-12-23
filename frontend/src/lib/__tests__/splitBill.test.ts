import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { addPeople, splitShares } from '../splitBill';

const alex = { name: 'Alex' };
const budi = { name: 'Budi' };

describe('splitShares', () => {
  it('splits equally and leaves the rest to you', () => {
    assert.deepEqual(splitShares(1200, [alex, budi], 0), { own: 400, each: 400, error: null });
    assert.deepEqual(splitShares(1000, [alex, budi], 0), { own: 334, each: 333, error: null });
    assert.deepEqual(splitShares(100, [alex, budi], 2), { own: 33.34, each: 33.33, error: null });
    assert.deepEqual(splitShares(0.3, [alex, budi], 2), { own: 0.1, each: 0.1, error: null });
  });

  it('shares what the set amounts leave', () => {
    const alex300 = { name: 'Alex', amount: 300 };
    assert.deepEqual(splitShares(1200, [alex300, budi], 0), { own: 450, each: 450, error: null });
    assert.deepEqual(splitShares(1200, [alex300, { name: 'Budi', amount: 500 }], 0), {
      own: 400,
      each: null,
      error: null,
    });
  });

  it('refuses amounts that leave nothing to share', () => {
    assert.deepEqual(splitShares(300, [{ name: 'Alex', amount: 300 }], 0), { error: 'split.valAmounts' });
    assert.deepEqual(splitShares(2, [alex, budi], 0), { error: 'split.valTooSmall' });
  });
});

describe('addPeople', () => {
  it('adds several names at once, skips repeats and keeps amounts', () => {
    assert.deepEqual(addPeople([{ name: 'Alex', amount: '300' }], ' budi,  Cindy  Lee、alex, '), [
      { name: 'Alex', amount: '300' },
      { name: 'budi', amount: '' },
      { name: 'Cindy Lee', amount: '' },
    ]);
  });
});

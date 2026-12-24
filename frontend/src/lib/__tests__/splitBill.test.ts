import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { addPeople, MAX_SPLIT_PEOPLE, peopleError, readSplit, splitShares } from '../splitBill';

const alex = { name: 'Alex' };
const budi = { name: 'Budi' };

describe('splitShares', () => {
  it('splits equally and leaves the rest to you', () => {
    const split = (total: number, decimals: number) => splitShares(total, undefined, [alex, budi], decimals);
    assert.deepEqual(split(1200, 0), { own: 400, shares: [400, 400], error: null });
    assert.deepEqual(split(1000, 0), { own: 334, shares: [333, 333], error: null });
    assert.deepEqual(split(100, 2), { own: 33.34, shares: [33.33, 33.33], error: null });
    assert.deepEqual(split(0.3, 2), { own: 0.1, shares: [0.1, 0.1], error: null });
  });

  it('shares what the set amounts leave', () => {
    const alex300 = { name: 'Alex', amount: 300 };
    assert.deepEqual(splitShares(1200, undefined, [alex300, budi], 0), { own: 450, shares: [300, 450], error: null });
    assert.deepEqual(splitShares(1200, undefined, [alex300, { name: 'Budi', amount: 500 }], 0), {
      own: 400,
      shares: [300, 500],
      error: null,
    });
  });

  it('divides the rest between the others when you set your own amount', () => {
    assert.deepEqual(splitShares(460, 100, [alex, budi], 0), { own: 100, shares: [180, 180], error: null });
    // Nobody but the others can pay the leftover, and nothing may get lost.
    assert.deepEqual(splitShares(461, 100, [alex, budi], 0), { own: 100, shares: [181, 180], error: null });
    assert.deepEqual(splitShares(100.01, 50, [alex, budi], 2), { own: 50, shares: [25.01, 25], error: null });
    assert.deepEqual(splitShares(100.5, 50, [alex, budi], 0), { own: 50, shares: [25.5, 25], error: null });
    const alex300 = { name: 'Alex', amount: 300 };
    assert.deepEqual(splitShares(460, 100, [alex300, budi], 0), { own: 100, shares: [300, 60], error: null });
  });

  it('needs amounts for everyone to add up to the total', () => {
    const alex300 = { name: 'Alex', amount: 300 };
    assert.deepEqual(splitShares(460, 160, [alex300], 0), { own: 160, shares: [300], error: null });
    assert.deepEqual(splitShares(460, 100, [alex300], 0), { error: 'split.valSum' });
    assert.deepEqual(splitShares(460, 200, [alex300], 0), { error: 'split.valSum' });
  });

  it('refuses amounts that leave nothing to share', () => {
    assert.deepEqual(splitShares(300, undefined, [{ name: 'Alex', amount: 300 }], 0), { error: 'split.valAmounts' });
    assert.deepEqual(splitShares(300, 300, [alex], 0), { error: 'split.valAmounts' });
    assert.deepEqual(splitShares(2, undefined, [alex, budi], 0), { error: 'split.valTooSmall' });
    assert.deepEqual(splitShares(3, 2, [alex, budi], 0), { error: 'split.valTooSmall' });
  });
});

describe('readSplit', () => {
  it('reads typed amounts and shares the rest', () => {
    const entries = [{ name: 'Alex', amount: '100+200' }, { name: 'Budi', amount: ' ' }];
    assert.deepEqual(readSplit(1200, ' ', entries, 0), {
      own: 450,
      shares: [300, 450],
      people: [{ name: 'Alex', amount: 300 }, { name: 'Budi' }],
      error: null,
    });
  });

  it('sends an amount for everyone when you set your own', () => {
    const entries = [{ name: 'Alex', amount: '' }, { name: 'Budi', amount: '' }];
    assert.deepEqual(readSplit(461, '60+40', entries, 0), {
      own: 100,
      shares: [181, 180],
      people: [{ name: 'Alex', amount: 181 }, { name: 'Budi', amount: 180 }],
      error: null,
    });
  });

  it('says what is wrong', () => {
    assert.deepEqual(readSplit(1200, '', [{ name: 'Alex', amount: '1200' }], 0), { error: 'split.valAmounts' });
    assert.notEqual(readSplit(1200, '', [{ name: 'Alex', amount: '0' }], 0).error, null);
    assert.notEqual(readSplit(1200, '0', [{ name: 'Alex', amount: '' }], 0).error, null);
  });
});

describe('peopleError', () => {
  it('needs at least one person and at most the limit', () => {
    const entries = (count: number) => Array.from({ length: count }, (_, i) => ({ name: `P${i}`, amount: '' }));
    assert.equal(peopleError([])?.key, 'split.valPeople');
    assert.equal(peopleError(entries(MAX_SPLIT_PEOPLE)), null);
    assert.equal(peopleError(entries(MAX_SPLIT_PEOPLE + 1))?.key, 'split.valTooMany');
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

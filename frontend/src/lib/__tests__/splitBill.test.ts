import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { addPeople, splitShares } from '../splitBill';

describe('splitShares', () => {
  it('splits equally and leaves the rest to you', () => {
    assert.deepEqual(splitShares(1200, 2, 0), { own: 400, each: 400 });
    assert.deepEqual(splitShares(1000, 2, 0), { own: 334, each: 333 });
    assert.deepEqual(splitShares(100, 2, 2), { own: 33.34, each: 33.33 });
    assert.deepEqual(splitShares(0.3, 2, 2), { own: 0.1, each: 0.1 });
  });

  it('has no shares without people or with too little money', () => {
    assert.equal(splitShares(1200, 0, 0), null);
    assert.equal(splitShares(2, 2, 0), null);
  });
});

describe('addPeople', () => {
  it('adds several names at once and skips repeats', () => {
    assert.deepEqual(addPeople(['Alex'], ' budi,  Cindy  Lee、alex, '), ['Alex', 'budi', 'Cindy Lee']);
  });
});

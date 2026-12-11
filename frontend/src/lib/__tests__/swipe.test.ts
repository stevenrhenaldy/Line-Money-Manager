/// <reference types="node" />
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { shouldSnapOpen, swipeIntent, swipeOffset } from '../swipe';

describe('swipeIntent', () => {
  it('waits until the finger has moved more than 10px', () => {
    assert.equal(swipeIntent(0, 0), 'pending');
    assert.equal(swipeIntent(10, 0), 'pending');
    assert.equal(swipeIntent(-9, 2), 'pending');
  });

  it('is horizontal when the movement is mostly sideways', () => {
    assert.equal(swipeIntent(15, 4), 'horizontal');
    assert.equal(swipeIntent(-40, 39), 'horizontal');
  });

  it('is vertical when the movement is mostly up or down, so scrolling works', () => {
    assert.equal(swipeIntent(4, 15), 'vertical');
    assert.equal(swipeIntent(12, 30), 'vertical');
  });
});

describe('swipeOffset', () => {
  it('follows the finger exactly while inside the actions, in both directions', () => {
    assert.equal(swipeOffset(60, 100), 60);
    assert.equal(swipeOffset(-80, 100), -80);
    assert.equal(swipeOffset(0, 100), 0);
  });

  it('resists movement beyond the actions width', () => {
    // 100 + (150 - 100) * 0.3
    assert.equal(swipeOffset(150, 100), 115);
    assert.equal(swipeOffset(-150, 100), -115);
  });

  it('caps the resistance so the card cannot be dragged far away', () => {
    // Overshoot is capped at a quarter of the width.
    assert.equal(swipeOffset(1000, 100), 125);
    assert.equal(swipeOffset(-1000, 100), -125);
  });

  it('does not move at all on a side with no actions', () => {
    assert.equal(swipeOffset(80, 0), 0);
    assert.equal(swipeOffset(-80, 0), 0);
  });
});

describe('shouldSnapOpen', () => {
  it('snaps open once past 40% of the actions width', () => {
    assert.equal(shouldSnapOpen(41, 100), true);
    assert.equal(shouldSnapOpen(-41, 100), true);
    assert.equal(shouldSnapOpen(120, 100), true);
  });

  it('snaps closed below 40% of the actions width', () => {
    assert.equal(shouldSnapOpen(40, 100), false);
    assert.equal(shouldSnapOpen(-20, 100), false);
    assert.equal(shouldSnapOpen(0, 100), false);
  });

  it('never snaps open when there are no actions', () => {
    assert.equal(shouldSnapOpen(50, 0), false);
  });
});

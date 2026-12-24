import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { shrunkSize } from '../photos';

describe('shrunkSize', () => {
  it('limits the area and keeps the shape', () => {
    assert.deepEqual(shrunkSize(4000, 3000), { width: 2000, height: 1500 });
    // The width of a long receipt decides whether its small print can be read.
    assert.deepEqual(shrunkSize(1000, 6000), { width: 707, height: 4243 });
  });

  it('never enlarges', () => {
    assert.deepEqual(shrunkSize(640, 480), { width: 640, height: 480 });
  });
});

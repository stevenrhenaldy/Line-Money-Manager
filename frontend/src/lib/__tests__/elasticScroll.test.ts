/// <reference types="node" />
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { bounceHeight, elasticOffset } from '../elasticScroll';

describe('elasticOffset', () => {
  it('follows the finger with growing resistance, in both directions', () => {
    const near = elasticOffset(50, 800);
    const far = elasticOffset(400, 800);
    assert.ok(near > 20 && near < 50);
    assert.ok(far > near && far / 400 < near / 50);
    assert.equal(elasticOffset(-50, 800), -near);
  });

  it('never leaves the screen', () => {
    assert.ok(elasticOffset(100_000, 800) < 800);
    assert.equal(elasticOffset(0, 800), 0);
    assert.equal(elasticOffset(50, 0), 0);
  });
});

describe('bounceHeight', () => {
  it('ignores slow arrivals and caps fast ones', () => {
    assert.equal(bounceHeight(0.2), 0);
    assert.equal(bounceHeight(-2), 24);
    assert.equal(bounceHeight(50), 36);
  });
});

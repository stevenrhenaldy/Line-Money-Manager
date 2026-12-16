/// <reference types="node" />
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { canReload } from '../staleBuild';

describe('canReload', () => {
  it('reloads once, then waits before trying again', () => {
    const now = 1_800_000_000_000;
    assert.equal(canReload(null, now), true);
    assert.equal(canReload(String(now - 5_000), now), false);
    assert.equal(canReload(String(now - 61_000), now), true);
  });
});

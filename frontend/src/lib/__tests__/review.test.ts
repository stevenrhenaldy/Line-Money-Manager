import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { quickCategories } from '../review';
import type { Category } from '../types';

function category(id: string, name: string, userId: string | null = null): Category {
  return { id, name, user_id: userId, type: 1 as Category['type'] };
}

describe('quickCategories', () => {
  it('keeps the fixed order and leaves the rest out', () => {
    const list = [category('1', 'bills'), category('2', 'health'), category('3', 'Food')];
    assert.deepEqual(quickCategories(list).map((c) => c.id), ['3', '1']);
  });

  it('ignores a custom category with the same name', () => {
    assert.deepEqual(quickCategories([category('1', 'food', 'user')]), []);
  });
});

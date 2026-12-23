import assert from 'node:assert/strict';
import { afterEach, test } from 'node:test';
import { readPanelOpen, savePanelOpen } from '../panelState';

const original = Object.getOwnPropertyDescriptor(globalThis, 'sessionStorage');

function useStorage(value: unknown): void {
  Object.defineProperty(globalThis, 'sessionStorage', { value, configurable: true });
}

afterEach(() => {
  if (original) {
    Object.defineProperty(globalThis, 'sessionStorage', original);
  } else {
    Reflect.deleteProperty(globalThis, 'sessionStorage');
  }
});

test('remembers each card on its own, over the fallback', () => {
  const store = new Map<string, string>();
  useStorage({
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => void store.set(key, value),
  });

  assert.equal(readPanelOpen('a', false), false);
  assert.equal(readPanelOpen('a', true), true);

  savePanelOpen('a', true);
  savePanelOpen('b', false);
  assert.equal(readPanelOpen('a', false), true);
  assert.equal(readPanelOpen('b', true), false);
});

test('uses the fallback when storage is blocked', () => {
  const blocked = () => {
    throw new Error('blocked');
  };
  useStorage({ getItem: blocked, setItem: blocked });

  assert.doesNotThrow(() => savePanelOpen('a', true));
  assert.equal(readPanelOpen('a', false), false);
});

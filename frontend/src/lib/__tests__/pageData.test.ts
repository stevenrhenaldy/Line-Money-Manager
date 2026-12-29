/// <reference types="node" />
import assert from 'node:assert/strict';
import { afterEach, beforeEach, describe, it } from 'node:test';
import { bulkDeleteTransactions, clearAuthToken, createTransaction, getDebts, restoreTransactions } from '../api';
import { forgetPageData, PageData } from '../pageData';
import type { AuthUser, CreateTransactionPayload } from '../types';

const user = { id: 'user-1', active_ledger_id: 'ledger-1' } as AuthUser;
const page = new PageData<string>('test');

const originalFetch = globalThis.fetch;

function answer(status: number, body: unknown): void {
  globalThis.fetch = async () => new Response(JSON.stringify(body), { status });
}

/** A promise that is settled by hand, to make things happen while a page is loading. */
function waiting(): { promise: Promise<string>; resolve: (value: string) => void } {
  let resolve!: (value: string) => void;
  const promise = new Promise<string>((done) => (resolve = done));
  return { promise, resolve };
}

beforeEach(async () => {
  forgetPageData();
  await page.load(user, '2026-12', async () => 'december');
});

afterEach(() => {
  globalThis.fetch = originalFetch;
});

describe('PageData', () => {
  it('remembers each view on its own', async () => {
    assert.equal(page.last(user, '2026-12'), 'december');
    assert.equal(page.last(user, '2026-11'), undefined);
    assert.equal(new PageData<string>('other').last(user, '2026-12'), undefined);
  });

  it('never shows data of another user or ledger', () => {
    assert.equal(page.last({ ...user, id: 'user-2' }, '2026-12'), undefined);
    assert.equal(page.last({ ...user, active_ledger_id: 'ledger-2' }, '2026-12'), undefined);
  });

  it('keeps the last data when loading fails', async () => {
    await assert.rejects(page.load(user, '2026-12', () => Promise.reject(new Error('offline'))));
    assert.equal(page.last(user, '2026-12'), 'december');
  });

  it('loads again when something changed while it was loading', async () => {
    const first = waiting();
    const answers = [first.promise, Promise.resolve('new')];
    const loading = page.load(user, '2026-12', () => answers.shift()!);
    forgetPageData();
    first.resolve('old');
    assert.equal(await loading, 'new');
    assert.equal(page.last(user, '2026-12'), 'new');
  });

  it('forgets the oldest pages first', async () => {
    for (let i = 0; i < 29; i++) {
      await page.load(user, i, async () => String(i));
    }
    assert.equal(page.last(user, '2026-12'), 'december');
    await page.load(user, 29, async () => '29');
    assert.equal(page.last(user, '2026-12'), undefined);
    assert.equal(page.last(user, 0), '0');
  });
});

describe('what forgets page data', () => {
  it('forgets after adding, deleting and undoing', async () => {
    const changes = [
      () => createTransaction({} as CreateTransactionPayload),
      () => bulkDeleteTransactions(['a']),
      () => restoreTransactions(['a']),
    ];
    for (const change of changes) {
      await page.load(user, '2026-12', async () => 'december');
      answer(200, {});
      await change();
      assert.equal(page.last(user, '2026-12'), undefined);
    }
  });

  it('forgets after a change whose answer was lost, as the server may have saved it', async () => {
    globalThis.fetch = async () => {
      throw new TypeError('Failed to fetch');
    };
    await assert.rejects(bulkDeleteTransactions(['a']));
    assert.equal(page.last(user, '2026-12'), undefined);
  });

  it('forgets when the user is signed out', () => {
    clearAuthToken();
    assert.equal(page.last(user, '2026-12'), undefined);
  });

  it('keeps the data after only reading', async () => {
    answer(200, { debts: [] });
    await getDebts('all');
    assert.equal(page.last(user, '2026-12'), 'december');
  });
});

/// <reference types="node" />
import assert from 'node:assert/strict';
import { afterEach, beforeEach, describe, it } from 'node:test';
import {
  ApiError,
  bulkDeleteTransactions,
  bulkRecategorizeTransactions,
  clearAuthToken,
  createDebt,
  deleteDebt,
  deleteMerchantRule,
  deleteMyAccount,
  exportTransactions,
  getAuthToken,
  getDebts,
  getMe,
  getMerchantRules,
  recordDebtPayment,
  scanReceipt,
  setAuthToken,
  updateCarrierCode,
  upsertMerchantRule,
  writeOffDebt,
} from '../api';
import { uuid } from './uuids';

class MemoryStorage implements Storage {
  private store = new Map<string, string>();

  get length(): number {
    return this.store.size;
  }

  clear(): void {
    this.store.clear();
  }

  getItem(key: string): string | null {
    return this.store.get(key) ?? null;
  }

  key(index: number): string | null {
    return Array.from(this.store.keys())[index] ?? null;
  }

  removeItem(key: string): void {
    this.store.delete(key);
  }

  setItem(key: string, value: string): void {
    this.store.set(key, value);
  }
}

const originalFetch = globalThis.fetch;
const originalSessionStorage = globalThis.sessionStorage;

beforeEach(() => {
  Object.defineProperty(globalThis, 'sessionStorage', {
    value: new MemoryStorage(),
    configurable: true,
    writable: true,
  });
  clearAuthToken();
});

afterEach(() => {
  clearAuthToken();
  globalThis.fetch = originalFetch;
  Object.defineProperty(globalThis, 'sessionStorage', {
    value: originalSessionStorage,
    configurable: true,
    writable: true,
  });
});

describe('ApiError', () => {
  it('stores status and message', () => {
    const err = new ApiError(404, 'Not found');
    assert.ok(err instanceof Error);
    assert.equal(err.name, 'ApiError');
    assert.equal(err.status, 404);
    assert.equal(err.message, 'Not found');
  });
});

describe('auth token lifecycle', () => {
  it('stores, reads, and clears token in sessionStorage', () => {
    assert.equal(getAuthToken(), null);
    setAuthToken('tok-123');
    assert.equal(getAuthToken(), 'tok-123');
    assert.equal(globalThis.sessionStorage.getItem('lmm_access_token'), 'tok-123');
    clearAuthToken();
    assert.equal(getAuthToken(), null);
    assert.equal(globalThis.sessionStorage.getItem('lmm_access_token'), null);
  });

  it('clears token on 401 response', async () => {
    setAuthToken('expired-token');
    globalThis.fetch = async () =>
      new Response(JSON.stringify({ error: 'Unauthorized' }), {
        status: 401,
        statusText: 'Unauthorized',
      });

    await assert.rejects(
      () => getMe(),
      (err: unknown) => err instanceof ApiError && err.status === 401 && err.message === 'Unauthorized',
    );
    assert.equal(getAuthToken(), null);
  });
});

describe('exportTransactions', () => {
  it('forwards format and email in POST body with auth header', async () => {
    setAuthToken('valid-token');
    let capturedUrl = '';
    let capturedInit: RequestInit | undefined;

    globalThis.fetch = async (input, init) => {
      capturedUrl = String(input);
      capturedInit = init;
      return new Response(JSON.stringify({ message: 'Sent' }), { status: 200 });
    };

    const res = await exportTransactions({
      email: 'test@example.com',
      start_date: '2026-01-01',
      end_date: '2026-01-31',
      format: 'csv',
    });

    assert.equal(res.message, 'Sent');
    assert.equal(capturedUrl, '/api/v1/export');
    assert.equal(capturedInit?.method, 'POST');
    const headers = new Headers(capturedInit?.headers);
    assert.equal(headers.get('Authorization'), 'Bearer valid-token');
    assert.equal(headers.get('Content-Type'), 'application/json');
    assert.deepEqual(JSON.parse(String(capturedInit?.body)), {
      email: 'test@example.com',
      start_date: '2026-01-01',
      end_date: '2026-01-31',
      format: 'csv',
    });
  });

  it('parses error from detail/message or falls back to statusText', async () => {
    globalThis.fetch = async () =>
      new Response(JSON.stringify({ detail: 'Invalid email' }), {
        status: 400,
        statusText: 'Bad Request',
      });

    await assert.rejects(
      () => exportTransactions({ email: 'bad', format: 'pdf' }),
      (err: unknown) => err instanceof ApiError && err.status === 400 && err.message === 'Invalid email',
    );

    globalThis.fetch = async () =>
      new Response('not-json', {
        status: 502,
        statusText: 'Bad Gateway',
      });

    await assert.rejects(
      () => exportTransactions({ email: 'a@b.com', format: 'xlsx' }),
      (err: unknown) => err instanceof ApiError && err.status === 502 && err.message === 'Bad Gateway',
    );
  });
});

describe('scanReceipt', () => {
  it('uploads multipart image with auth header and returns parsed receipt fields', async () => {
    setAuthToken('scan-token');
    let capturedUrl = '';
    let capturedInit: RequestInit | undefined;

    globalThis.fetch = async (input, init) => {
      capturedUrl = String(input);
      capturedInit = init;
      return new Response(
        JSON.stringify({
          source: 'taiwan_qr',
          amount: 185,
          date: '2026-12-07',
          note: 'Invoice AB12345678',
          category_id: uuid(2),
          category_name: 'other expense',
          invoice_number: 'AB12345678',
        }),
        { status: 200 },
      );
    };

    const file = new File([new Uint8Array([0xff, 0xd8, 0xff])], 'receipt.jpg', {
      type: 'image/jpeg',
    });
    const res = await scanReceipt(file);

    assert.equal(capturedUrl, '/api/v1/transactions/scan-receipt');
    assert.equal(capturedInit?.method, 'POST');
    const headers = new Headers(capturedInit?.headers);
    assert.equal(headers.get('Authorization'), 'Bearer scan-token');
    assert.ok(capturedInit?.body instanceof FormData);
    assert.equal(res.amount, 185);
    assert.equal(res.invoice_number, 'AB12345678');
  });
});

describe('deleteMyAccount', () => {
  it('calls DELETE /api/v1/auth/me and clears stored auth token', async () => {
    setAuthToken('del-token');
    let capturedUrl = '';
    let capturedMethod = '';

    globalThis.fetch = async (input, init) => {
      capturedUrl = String(input);
      capturedMethod = init?.method || '';
      return new Response(JSON.stringify({ status: 'deleted' }), { status: 200 });
    };

    await deleteMyAccount();
    assert.equal(capturedUrl, '/api/v1/auth/me');
    assert.equal(capturedMethod, 'DELETE');
    assert.equal(getAuthToken(), null);
  });
});

describe('bulk transaction actions', () => {
  it('calls bulk-recategorize and bulk-delete with expected payloads', async () => {
    setAuthToken('bulk-tok');
    const calls: Array<{ url: string; method: string; body: unknown }> = [];
    globalThis.fetch = async (input, init) => {
      calls.push({
        url: String(input),
        method: init?.method || '',
        body: JSON.parse(String(init?.body || '{}')),
      });
      return new Response(JSON.stringify({ affected: 2 }), { status: 200 });
    };

    const recat = await bulkRecategorizeTransactions([uuid(1), uuid(2)], uuid(5));
    assert.equal(recat.affected, 2);
    const del = await bulkDeleteTransactions([uuid(1), uuid(2)]);
    assert.equal(del.affected, 2);

    assert.equal(calls[0].url, '/api/v1/transactions/bulk-recategorize');
    assert.deepEqual(calls[0].body, { ids: [uuid(1), uuid(2)], category_id: uuid(5) });
    assert.equal(calls[1].url, '/api/v1/transactions/bulk-delete');
    assert.deepEqual(calls[1].body, { ids: [uuid(1), uuid(2)] });
  });
});

describe('updateCarrierCode', () => {
  it('calls PUT /api/v1/auth/me/carrier-code with carrier_code payload', async () => {
    setAuthToken('carrier-tok');
    let capturedUrl = '';
    let capturedMethod = '';
    let capturedBody = '';

    globalThis.fetch = async (input, init) => {
      capturedUrl = String(input);
      capturedMethod = init?.method || '';
      capturedBody = String(init?.body || '');
      return new Response(JSON.stringify({ id: uuid(1), carrier_code: '/AB12+-.' }), { status: 200 });
    };

    const user = await updateCarrierCode('/ab12+-.');
    assert.equal(capturedUrl, '/api/v1/auth/me/carrier-code');
    assert.equal(capturedMethod, 'PUT');
    assert.deepEqual(JSON.parse(capturedBody), { carrier_code: '/ab12+-.' });
    assert.equal(user.carrier_code, '/AB12+-.');
  });
});

describe('merchant rules API', () => {
  it('supports list, upsert, and delete endpoints', async () => {
    setAuthToken('rules-tok');
    const calls: Array<{ url: string; method: string; body?: string }> = [];
    globalThis.fetch = async (input, init) => {
      calls.push({
        url: String(input),
        method: init?.method || 'GET',
        body: init?.body ? String(init.body) : undefined,
      });
      if (init?.method === 'DELETE') {
        return new Response(JSON.stringify({ status: 'deleted' }), { status: 200 });
      }
      if (init?.method === 'PUT') {
        return new Response(JSON.stringify({ id: uuid(7), merchant_key: '統一超商', category_id: uuid(1) }), { status: 200 });
      }
      return new Response(JSON.stringify([]), { status: 200 });
    };

    await getMerchantRules();
    const saved = await upsertMerchantRule({ pattern: '統一超商', category_id: uuid(1) });
    await deleteMerchantRule(saved.id);

    assert.equal(calls[0].url, '/api/v1/merchant-rules');
    assert.equal(calls[0].method, 'GET');
    assert.equal(calls[1].url, '/api/v1/merchant-rules');
    assert.equal(calls[1].method, 'PUT');
    assert.deepEqual(JSON.parse(calls[1].body || '{}'), { pattern: '統一超商', category_id: uuid(1) });
    assert.equal(calls[2].url, `/api/v1/merchant-rules/${uuid(7)}`);
    assert.equal(calls[2].method, 'DELETE');
  });
});

describe('debts API', () => {
  it('supports list, create, payment, write-off, and delete endpoints', async () => {
    setAuthToken('debts-tok');
    const calls: Array<{ url: string; method: string }> = [];
    globalThis.fetch = async (input, init) => {
      calls.push({ url: String(input), method: init?.method || 'GET' });
      return new Response(JSON.stringify({ id: uuid(9), debts: [] }), { status: 200 });
    };

    await getDebts('open');
    await createDebt({ direction: 'lent', counterparty: 'Alex', amount: 500 });
    await recordDebtPayment(uuid(9), { amount: 200 });
    await writeOffDebt(uuid(9));
    await deleteDebt(uuid(9));

    assert.deepEqual(calls, [
      { url: '/api/v1/debts?status=open', method: 'GET' },
      { url: '/api/v1/debts', method: 'POST' },
      { url: `/api/v1/debts/${uuid(9)}/payments`, method: 'POST' },
      { url: `/api/v1/debts/${uuid(9)}/write-off`, method: 'POST' },
      { url: `/api/v1/debts/${uuid(9)}`, method: 'DELETE' },
    ]);
  });
});

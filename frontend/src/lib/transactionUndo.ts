import {
  bulkDeleteTransactions,
  mergeTransaction,
  restoreTransactions,
  undoRecategorize,
  updateTransaction,
} from './api';
import { t } from './i18n';
import { toasts } from './toast.svelte';
import type { RecategorizeUndo, UpdateTransactionPayload } from './types';

/** Messages with Undo for the things a user can do to transactions. */

export function toastTrashed(lang: string, ids: string[]): void {
  const count = ids.length;
  toasts.show(count === 1 ? t(lang, 'tx.trashed') : t(lang, 'bulk.deleted', { count }), async () => {
    await restoreTransactions(ids);
    return count === 1 ? t(lang, 'tx.restored') : t(lang, 'bulk.restored', { count });
  });
}

export function toastCreated(lang: string, id: string): void {
  toasts.show(t(lang, 'tx.created'), async () => {
    await bulkDeleteTransactions([id]);
    return t(lang, 'tx.trashed');
  });
}

export function toastSplit(lang: string, id: string): void {
  toasts.show(t(lang, 'split.saved'), async () => {
    await mergeTransaction(id);
    return t(lang, 'split.undone');
  });
}

/** `before` is the transaction as it was; null when it cannot be put back, and Undo is left out. */
export function toastUpdated(lang: string, id: string, before: UpdateTransactionPayload | null): void {
  toasts.show(
    t(lang, 'tx.updated'),
    before === null
      ? undefined
      : async () => {
          await updateTransaction(id, before);
          return t(lang, 'tx.changesUndone');
        },
  );
}

export function toastRecategorized(lang: string, count: number, undo: RecategorizeUndo | null): void {
  toasts.show(
    t(lang, 'bulk.recategorized', { count }),
    undo === null
      ? undefined
      : async () => {
          await undoRecategorize(undo);
          return t(lang, 'tx.changesUndone');
        },
  );
}

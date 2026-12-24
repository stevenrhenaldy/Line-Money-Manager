import { undoDebtPayment } from './api';
import { addedPayment, undoneTextKey } from './debts';
import { t } from './i18n';
import { toasts } from './toast.svelte';
import type { DebtItem } from './types';

/** Shows that a payment was saved, with Undo to take it back. */
export function toastPaid(lang: string, message: string, before: DebtItem, after: DebtItem): void {
  const payment = addedPayment(before, after);
  toasts.show(
    message,
    payment &&
      (async () => {
        const result = await undoDebtPayment(after.id, payment.id);
        return t(lang, undoneTextKey(after, payment, result));
      }),
  );
}

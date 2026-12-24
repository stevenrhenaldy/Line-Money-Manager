import { t } from './i18n';
import type { DebtDirection, DebtItem, DebtPaymentItem, UndoDebtPaymentResponse } from './types';

/** IOUs with one person, plus their outstanding net balance. */
export interface DebtPersonGroup {
  /** Display name, taken from the most recent IOU. */
  counterparty: string;
  /** Lowercased, trimmed name used for grouping. */
  key: string;
  /** IOUs, newest first (same order as the transaction list). */
  items: DebtItem[];
  /** Remaining amount they owe you (lent). */
  owedToYou: number;
  /** Remaining amount you owe them (borrowed). */
  youOwe: number;
  /** owedToYou - youOwe: positive means they owe you. */
  net: number;
  overdueCount: number;
}

/** Sums amounts in integer cents so floating-point error never accumulates. */
export function sumAmounts(values: number[]): number {
  const cents = values.reduce((acc, v) => acc + Math.round(v * 100), 0);
  return cents / 100;
}

export function personKey(name: string): string {
  return name.trim().toLowerCase();
}

export function isOverdue(debt: DebtItem, today: string): boolean {
  return Boolean(debt.due_date && debt.status !== 'settled' && debt.due_date < today);
}

/** Whole days from `fromISO` to `toISO` (both YYYY-MM-DD); negative when `toISO` is earlier. */
export function daysBetween(fromISO: string, toISO: string): number {
  const from = Date.UTC(...splitISO(fromISO));
  const to = Date.UTC(...splitISO(toISO));
  return Math.round((to - from) / 86_400_000);
}

/** Relative due-date label ("Due in 3 days", "Overdue 7 days"), or null when not applicable. */
export function describeDue(
  lang: string,
  debt: DebtItem,
  today: string,
): { text: string; overdue: boolean } | null {
  if (!debt.due_date || debt.status === 'settled') {
    return null;
  }
  const days = daysBetween(today, debt.due_date);
  if (days < 0) {
    const late = -days;
    return {
      text: late === 1 ? t(lang, 'debts.overdueOneDay') : t(lang, 'debts.overdueDays', { days: late }),
      overdue: true,
    };
  }
  if (days === 0) {
    return { text: t(lang, 'debts.dueToday'), overdue: false };
  }
  return {
    text: days === 1 ? t(lang, 'debts.dueTomorrow') : t(lang, 'debts.dueInDays', { days }),
    overdue: false,
  };
}

function splitISO(iso: string): [number, number, number] {
  const [y, m, d] = iso.split('-').map(Number);
  return [y, m - 1, d];
}

/**
 * Groups IOUs by person (case-insensitive). Groups with overdue items come first,
 * then the largest outstanding balance, then the most recent activity.
 */
export function groupDebtsByPerson(debts: DebtItem[], today: string): DebtPersonGroup[] {
  const groups = new Map<string, DebtItem[]>();
  for (const debt of debts) {
    const key = personKey(debt.counterparty);
    const list = groups.get(key);
    if (list) {
      list.push(debt);
    } else {
      groups.set(key, [debt]);
    }
  }

  const result: DebtPersonGroup[] = [];
  for (const [key, items] of groups) {
    items.sort((a, b) => b.date.localeCompare(a.date));
    const owedToYou = sumAmounts(items.filter((d) => d.direction === 'lent').map((d) => d.remaining));
    const youOwe = sumAmounts(items.filter((d) => d.direction === 'borrowed').map((d) => d.remaining));
    result.push({
      counterparty: items[0].counterparty.trim(),
      key,
      items,
      owedToYou,
      youOwe,
      net: sumAmounts([owedToYou, -youOwe]),
      overdueCount: items.filter((d) => isOverdue(d, today)).length,
    });
  }

  return result.sort(
    (a, b) =>
      Number(b.overdueCount > 0) - Number(a.overdueCount > 0) ||
      Math.abs(b.net) - Math.abs(a.net) ||
      b.items[0].date.localeCompare(a.items[0].date) ||
      a.counterparty.localeCompare(b.counterparty),
  );
}

/**
 * Text keys for counting the rest of an IOU as an expense. Lent money is written off;
 * borrowed money has been repaid, and may already be logged, so its text warns about that.
 */
export function expenseTextKeys(direction: DebtDirection): {
  action: string;
  title: string;
  confirm: string;
  done: string;
} {
  if (direction === 'borrowed') {
    return {
      action: 'debts.swipeExpense',
      title: 'debts.swipeExpense',
      confirm: 'debts.repaidExpenseConfirm',
      done: 'debts.repaidExpenseSuccess',
    };
  }
  return {
    action: 'debts.writeOff',
    title: 'debts.writeOffModalTitle',
    confirm: 'debts.expenseConfirm',
    done: 'debts.writeOffSuccess',
  };
}

/** Distinct people from all IOUs, most recent first, for quick-pick chips. */
export function recentPeople(debts: DebtItem[], limit = 6): string[] {
  const seen = new Set<string>();
  const names: string[] = [];
  const sorted = [...debts].sort((a, b) => b.date.localeCompare(a.date));
  for (const debt of sorted) {
    const key = personKey(debt.counterparty);
    if (!key || seen.has(key)) {
      continue;
    }
    seen.add(key);
    names.push(debt.counterparty.trim());
    if (names.length >= limit) {
      break;
    }
  }
  return names;
}

/** Values another app can hand to the New IOU form through the link query. */
export interface DebtPrefill {
  direction?: DebtDirection;
  counterparty?: string;
  amount?: string;
  date?: string;
  dueDate?: string;
  note?: string;
}

const PREFILL_PERSON_MAX = 128;
const PREFILL_NOTE_MAX = 500;

function isISODate(value: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) {
    return false;
  }
  const parsed = new Date(`${value}T00:00:00Z`);
  return !Number.isNaN(parsed.getTime()) && parsed.toISOString().startsWith(value);
}

/**
 * Reads a New IOU prefill from a link query such as
 * `person=Ani&amount=300&direction=lent&note=Dinner&date=2026-12-09&due=2026-12-31`.
 *
 * The query comes from outside the app, so every value is checked and anything
 * invalid is dropped rather than shown. It only fills the form: nothing is saved
 * until the user presses Save.
 */
export function parseDebtPrefill(query: string): DebtPrefill {
  const params = new URLSearchParams(query);
  const prefill: DebtPrefill = {};

  const direction = params.get('direction');
  if (direction === 'lent' || direction === 'borrowed') {
    prefill.direction = direction;
  }

  const person = params.get('person')?.trim();
  if (person) {
    prefill.counterparty = Array.from(person).slice(0, PREFILL_PERSON_MAX).join('');
  }

  const amount = params.get('amount')?.trim();
  if (amount && /^\d+(\.\d{1,2})?$/.test(amount) && Number(amount) > 0) {
    prefill.amount = amount;
  }

  const date = params.get('date')?.trim();
  if (date && isISODate(date)) {
    prefill.date = date;
  }

  const due = params.get('due')?.trim();
  if (due && isISODate(due)) {
    prefill.dueDate = due;
  }

  const note = params.get('note')?.trim();
  if (note) {
    prefill.note = Array.from(note).slice(0, PREFILL_NOTE_MAX).join('');
  }

  return prefill;
}

/** The payment that `after` has and `before` did not. */
export function addedPayment(before: DebtItem, after: DebtItem): DebtPaymentItem | undefined {
  const known = new Set(before.payments.map((p) => p.id));
  return after.payments.find((p) => !known.has(p.id));
}

/** Text key that tells what undoing a payment did, and what happened to its expense. */
export function undoneTextKey(
  before: DebtItem,
  payment: DebtPaymentItem,
  result: UndoDebtPaymentResponse,
): string {
  if (payment.counted_as_expense) {
    // Payments from before Trash existed do not know which expense they created.
    return result.expense_trashed ? 'debts.undoneExpenseTrashed' : 'debts.undoneExpenseStays';
  }
  return before.status === 'settled' ? 'debts.reopened' : 'debts.paymentUndone';
}

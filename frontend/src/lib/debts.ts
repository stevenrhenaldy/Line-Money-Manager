import { t } from './i18n';
import type { DebtItem } from './types';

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
    items.sort((a, b) => b.date.localeCompare(a.date) || b.id - a.id);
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

/** Distinct people from all IOUs, most recent first, for quick-pick chips. */
export function recentPeople(debts: DebtItem[], limit = 6): string[] {
  const seen = new Set<string>();
  const names: string[] = [];
  const sorted = [...debts].sort((a, b) => b.date.localeCompare(a.date) || b.id - a.id);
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

import { t } from './i18n';
import type { LedgerItem } from './types';

/** Ledgers that can be switched to: everything not archived, in creation order. */
export function openLedgers(ledgers: LedgerItem[]): LedgerItem[] {
  return ledgers.filter((l) => !l.archived);
}

/**
 * The switcher only appears once there is something to switch to, so people with a
 * single ledger see the app exactly as before ledgers existed.
 */
export function showLedgerSwitcher(ledgers: LedgerItem[]): boolean {
  return openLedgers(ledgers).length > 1;
}

/** A ledger's name, its currency code, or the localized default for an unnamed ledger. */
export function ledgerLabel(lang: string, displayName: string): string {
  return displayName.trim() || t(lang, 'ledgers.defaultName');
}

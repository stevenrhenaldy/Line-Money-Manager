import { personKey } from './debts';

/** The server's limit on how many people can share one bill with you. */
export const MAX_SPLIT_PEOPLE = 20;

export interface SplitShares {
  own: number;
  each: number;
}

/**
 * Splits a total equally between you and the others, like the server does: shares are whole
 * units of the currency, and yours takes what is left over. Null when nobody shares it or the
 * total is too small.
 */
export function splitShares(total: number, others: number, decimals: number): SplitShares | null {
  if (others < 1) {
    return null;
  }
  const unit = 10 ** Math.max(0, 2 - decimals);
  const cents = Math.round(total * 100);
  const each = Math.floor(cents / (others + 1) / unit) * unit;
  if (each <= 0) {
    return null;
  }
  return { own: (cents - each * others) / 100, each: each / 100 };
}

/** Adds the names typed in text, separated by commas, and skips the ones already there. */
export function addPeople(people: string[], text: string): string[] {
  const result = [...people];
  const seen = new Set(people.map(personKey));
  for (const part of text.split(/[,，、;；]/)) {
    const name = part.trim().replace(/\s+/g, ' ');
    if (name && !seen.has(personKey(name))) {
      seen.add(personKey(name));
      result.push(name);
    }
  }
  return result;
}

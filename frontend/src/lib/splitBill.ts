import { personKey } from './debts';
import type { SplitPerson } from './types';

/** The server's limit on how many people can share one bill with you. */
export const MAX_SPLIT_PEOPLE = 20;

/** A person in the form, with the amount as typed. Empty means an equal share. */
export interface SplitEntry {
  name: string;
  amount: string;
}

export type SplitErrorKey = 'split.valTooSmall' | 'split.valAmounts';

export type SplitShares =
  | {
      own: number;
      /** What everyone without an amount pays; null when nobody is left. */
      each: number | null;
      error: null;
    }
  | { error: SplitErrorKey };

/**
 * Works out the shares like the server does. People with an amount pay that, and the rest is
 * divided equally between you and the others: in whole units of the currency, with the leftover
 * on your share.
 */
export function splitShares(total: number, people: SplitPerson[], decimals: number): SplitShares {
  const set = people.flatMap((person) => (person.amount === undefined ? [] : [person.amount]));
  const others = people.length - set.length;
  const rest = set.reduce((cents, amount) => cents - Math.round(amount * 100), Math.round(total * 100));
  if (rest <= 0) {
    return { error: 'split.valAmounts' };
  }
  if (others === 0) {
    return { own: rest / 100, each: null, error: null };
  }
  const unit = 10 ** Math.max(0, 2 - decimals);
  const each = Math.floor(rest / (others + 1) / unit) * unit;
  if (each <= 0) {
    return { error: 'split.valTooSmall' };
  }
  return { own: (rest - each * others) / 100, each: each / 100, error: null };
}

/** Adds the names typed in text, separated by commas, and skips the ones already there. */
export function addPeople(people: SplitEntry[], text: string): SplitEntry[] {
  const result = [...people];
  const seen = new Set(people.map((person) => personKey(person.name)));
  for (const part of text.split(/[,，、;；]/)) {
    const name = part.trim().replace(/\s+/g, ' ');
    if (name && !seen.has(personKey(name))) {
      seen.add(personKey(name));
      result.push({ name, amount: '' });
    }
  }
  return result;
}

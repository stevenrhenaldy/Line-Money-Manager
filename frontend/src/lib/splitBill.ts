import { parseAmountField, type AmountErrorKey } from './amountMath';
import { personKey } from './debts';
import type { SplitPerson } from './types';

/** The server's limit on how many people can share one bill with you. */
export const MAX_SPLIT_PEOPLE = 20;

/** A person in the form, with the amount as typed. Empty means an equal share. */
export interface SplitEntry {
  name: string;
  amount: string;
}

export type SplitErrorKey = 'split.valTooSmall' | 'split.valAmounts' | 'split.valSum';

/** What you pay, and what each person pays, in the order of the people. */
export type SplitShares = { own: number; shares: number[]; error: null } | { error: SplitErrorKey };

/**
 * Works out the shares. Everyone with an amount pays that, and the rest is divided equally between
 * those without one, in whole units of the currency. `own` is your amount; undefined means you
 * share the rest too, and then you also pay the leftover, like on the server. Otherwise the first
 * people pay one unit more until nothing is left.
 */
export function splitShares(
  total: number,
  own: number | undefined,
  people: SplitPerson[],
  decimals: number,
): SplitShares {
  const toCents = (amount: number): number => Math.round(amount * 100);
  let rest = toCents(total) - toCents(own ?? 0);
  let others = 0;
  for (const { amount } of people) {
    rest -= toCents(amount ?? 0);
    others += amount === undefined ? 1 : 0;
  }
  if (own !== undefined && others === 0) {
    return rest === 0 ? { own, shares: people.map((person) => person.amount ?? 0), error: null } : { error: 'split.valSum' };
  }
  if (rest <= 0) {
    return { error: 'split.valAmounts' };
  }

  const unit = 10 ** Math.max(0, 2 - decimals);
  const each = Math.floor(rest / (own === undefined ? others + 1 : others) / unit) * unit;
  if (each <= 0) {
    return { error: 'split.valTooSmall' };
  }
  let leftover = own === undefined ? 0 : rest - each * others;
  const shares = people.map(({ amount }) => {
    if (amount !== undefined) {
      return amount;
    }
    const extra = Math.min(unit, leftover);
    leftover -= extra;
    return (each + extra) / 100;
  });
  return { own: own ?? (rest - each * others) / 100, shares, error: null };
}

/** A split read from the form: what everyone pays, and the people as the server wants them. */
export interface ReadSplit {
  own: number;
  shares: number[];
  people: SplitPerson[];
  error: null;
}

/** Reads the typed amounts and works out the shares, or returns what is wrong with them. */
export function readSplit(
  total: number,
  ownAmount: string,
  entries: SplitEntry[],
  decimals: number,
): ReadSplit | { error: SplitErrorKey | AmountErrorKey } {
  const amounts: (number | undefined)[] = [];
  for (const typed of [ownAmount, ...entries.map((entry) => entry.amount)]) {
    if (typed.trim() === '') {
      amounts.push(undefined);
      continue;
    }
    const parsed = parseAmountField(typed, decimals);
    if (parsed.error !== null) {
      return { error: parsed.error };
    }
    amounts.push(parsed.value);
  }
  const [own, ...others] = amounts;
  const people = entries.map(({ name }, i): SplitPerson => (others[i] === undefined ? { name } : { name, amount: others[i] }));
  const split = splitShares(total, own, people, decimals);
  if (split.error !== null) {
    return split;
  }
  // The server gives you what the others leave, so your own amount is sent as theirs.
  return { ...split, people: own === undefined ? people : people.map(({ name }, i) => ({ name, amount: split.shares[i] })) };
}

/** What is wrong with the number of people, or null. */
export function peopleError(people: SplitEntry[]): { key: string; params?: Record<string, number> } | null {
  if (people.length === 0) {
    return { key: 'split.valPeople' };
  }
  if (people.length > MAX_SPLIT_PEOPLE) {
    return { key: 'split.valTooMany', params: { max: MAX_SPLIT_PEOPLE } };
  }
  return null;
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

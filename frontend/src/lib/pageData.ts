/**
 * Remembers what each page last loaded, so opening it again shows that at once while the page
 * loads fresh data. It lives in memory only: nothing is written to the device, and closing or
 * reloading the app forgets it.
 *
 * Any change sent to the server forgets everything (see api.ts). One new expense can change the
 * dashboard, analytics, budgets and IOUs, so this is safer than listing which pages it affects.
 */

import type { AuthUser } from './types';

/** Enough for the pages and the last months someone looked at. */
const MAX_PAGES = 30;

const pages = new Map<string, unknown>();
/** Goes up with every change, to notice one that happened while a page was loading. */
let changes = 0;

export function forgetPageData(): void {
  changes += 1;
  pages.clear();
}

/** One kind of page. `name` must be unique, as it separates the pages from each other. */
export class PageData<T> {
  readonly #name: string;

  constructor(name: string) {
    this.#name = name;
  }

  /** What the page showed last for this user, ledger and `view` (such as a month), if known. */
  last(user: AuthUser, view: string | number = ''): T | undefined {
    return pages.get(this.#key(user, view)) as T | undefined;
  }

  /** Loads the page and remembers it. Loads again if something was changed in the meantime. */
  async load(user: AuthUser, view: string | number, fetchPage: () => Promise<T>): Promise<T> {
    const key = this.#key(user, view);
    let value: T;
    let changesBefore: number;
    do {
      changesBefore = changes;
      value = await fetchPage();
    } while (changesBefore !== changes);

    pages.delete(key); // Added again below, so the oldest page is always first.
    pages.set(key, value);
    if (pages.size > MAX_PAGES) {
      pages.delete(pages.keys().next().value as string);
    }
    return value;
  }

  /** Users and ledgers never share an entry, even if a change of either was missed. */
  #key(user: AuthUser, view: string | number): string {
    return [user.id, user.active_ledger_id, this.#name, view].join('|');
  }
}

import type { Category } from './types';

/** Built-in categories offered as one-tap buttons on the review page, in this order. */
const QUICK_CATEGORY_NAMES = ['food', 'shopping', 'transport', 'bills'];

/** The categories that get a button of their own; the rest are under "More…". */
export function quickCategories(categories: Category[]): Category[] {
  return QUICK_CATEGORY_NAMES.flatMap((name) => {
    const match = categories.find((c) => !c.user_id && c.name.toLowerCase() === name);
    return match ? [match] : [];
  });
}

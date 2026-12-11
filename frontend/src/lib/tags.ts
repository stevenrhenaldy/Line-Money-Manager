/** Tag rules shared by transactions and notes (the backend enforces the same limits). */
export const MAX_TAGS = 10;
export const MAX_TAG_LENGTH = 32;

/** Cleans what the user typed into a tag: no leading '#', lowercase, spaces become '-'. */
export function normalizeTag(raw: string): string {
  return raw.trim().replace(/^#+/, '').toLowerCase().replace(/\s+/g, '-');
}

/** Returns tags with the cleaned `raw` added, or the same list when it is empty, a duplicate or over the limit. */
export function appendTag(tags: string[], raw: string): string[] {
  const cleaned = normalizeTag(raw);
  if (!cleaned || tags.includes(cleaned) || tags.length >= MAX_TAGS) {
    return tags;
  }
  return [...tags, cleaned];
}

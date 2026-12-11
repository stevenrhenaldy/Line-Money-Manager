/**
 * Test fixture ids. Record ids are UUID strings, so fixtures use uuid(n): the same n
 * always gives the same id, and every value has the UUID layout the app checks for.
 */
export function uuid(n: number): string {
  return `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
}

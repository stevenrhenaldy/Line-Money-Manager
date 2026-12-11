/**
 * Record ids are UUID strings (RFC 4122 layout, lowercase or uppercase hex).
 * Routes, path parameters and stored values use this one shape everywhere.
 */

/** The UUID text, without anchors, for building route patterns. */
export const UUID_PATTERN = '[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}';

const UUID_RE = new RegExp(`^${UUID_PATTERN}$`, 'i');

/** True when value is a UUID string. Numbers, empty strings and other text are not ids. */
export function isUuid(value: unknown): value is string {
  return typeof value === 'string' && UUID_RE.test(value);
}

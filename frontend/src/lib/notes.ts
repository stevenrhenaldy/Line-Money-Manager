import { resolveLocale } from './format';
import type { Note } from './types';

/** Longest note body, counted in characters (the backend uses the same count). */
export const NOTE_MAX_CHARS = 2000;
/** Notes in Trash are removed after this many days. */
export const TRASH_RETENTION_DAYS = 7;
/** A note whose text runs past these limits gets a "Show more" toggle. */
const LONG_NOTE_CHARS = 240;
const LONG_NOTE_LINES = 4;

const DAY_MS = 86_400_000;

export type NoteBodyError = 'empty' | 'tooLong';

export function noteLength(body: string): number {
  return Array.from(body).length;
}

/** Checks a note body the way the server does; returns null when it is fine. */
export function validateNoteBody(body: string): NoteBodyError | null {
  const trimmed = body.trim();
  if (!trimmed) {
    return 'empty';
  }
  if (noteLength(trimmed) > NOTE_MAX_CHARS) {
    return 'tooLong';
  }
  return null;
}

/** The first line of a note is its title; the rest is the body below it. */
export function splitNoteTitle(body: string): { title: string; rest: string } {
  const trimmed = body.trim();
  const newline = trimmed.indexOf('\n');
  if (newline === -1) {
    return { title: trimmed, rest: '' };
  }
  return {
    title: trimmed.slice(0, newline).trim(),
    rest: trimmed.slice(newline + 1).trim(),
  };
}

/** True when the text under the title is long enough to need clamping. */
export function isLongNote(body: string): boolean {
  const { rest } = splitNoteTitle(body);
  return rest.length > LONG_NOTE_CHARS || rest.split('\n').length > LONG_NOTE_LINES;
}

/**
 * Whole days left before a trashed note is removed, from its purge_at time.
 * Zero means less than a full day is left (shown as "today").
 */
export function daysUntilPurge(purgeAt: string, now: Date): number {
  const remaining = Date.parse(purgeAt) - now.getTime();
  if (!Number.isFinite(remaining) || remaining <= 0) {
    return 0;
  }
  return Math.floor(remaining / DAY_MS);
}

/** Every distinct tag used by the given notes, sorted for the tag filter. */
export function uniqueTags(notes: Note[]): string[] {
  return [...new Set(notes.flatMap((note) => note.tags))].sort();
}

/** Short date and time for a note, in the user's language and timezone. */
export function formatNoteDate(iso: string, lang: string, timeZone?: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return '';
  }
  const options: Intl.DateTimeFormatOptions = {
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
    timeZone,
  };
  try {
    return new Intl.DateTimeFormat(resolveLocale(lang), options).format(date);
  } catch {
    // An unknown timezone name falls back to the browser's own.
    return new Intl.DateTimeFormat(resolveLocale(lang), { ...options, timeZone: undefined }).format(date);
  }
}

/** Actions a note card can ask the page to perform. */
export type NoteAction = 'pin' | 'archive' | 'unarchive' | 'delete' | 'restore' | 'deleteForever';

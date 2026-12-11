/// <reference types="node" />
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import {
  daysUntilPurge,
  isLongNote,
  NOTE_MAX_CHARS,
  noteLength,
  splitNoteTitle,
  uniqueTags,
  validateNoteBody,
} from '../notes';
import type { Note } from '../types';

function note(partial: Partial<Note> & Pick<Note, 'id' | 'body'>): Note {
  return {
    tags: [],
    pinned: false,
    archived_at: null,
    deleted_at: null,
    purge_at: null,
    source: 'web',
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
    ...partial,
  };
}

describe('daysUntilPurge', () => {
  const now = new Date('2026-12-10T12:00:00Z');

  it('counts whole days left before the purge time', () => {
    assert.equal(daysUntilPurge('2026-12-17T12:00:00Z', now), 7);
    assert.equal(daysUntilPurge('2026-12-14T13:00:00Z', now), 4);
  });

  it('returns zero when less than a day is left or the time has passed', () => {
    assert.equal(daysUntilPurge('2026-12-10T20:00:00Z', now), 0);
    assert.equal(daysUntilPurge('2026-12-09T00:00:00Z', now), 0);
  });

  it('returns zero for an unreadable time', () => {
    assert.equal(daysUntilPurge('not a date', now), 0);
  });
});

describe('splitNoteTitle', () => {
  it('uses the first line as the title and the rest as the body', () => {
    assert.deepEqual(splitNoteTitle('  call the landlord \nabout the deposit\n\nthanks  '), {
      title: 'call the landlord',
      rest: 'about the deposit\n\nthanks',
    });
  });

  it('has no body for a single line', () => {
    assert.deepEqual(splitNoteTitle('passport renewal'), { title: 'passport renewal', rest: '' });
    assert.deepEqual(splitNoteTitle(''), { title: '', rest: '' });
  });
});

describe('isLongNote', () => {
  it('is false for short notes and true for long ones', () => {
    assert.equal(isLongNote('title\nshort body'), false);
    assert.equal(isLongNote('title\n1\n2\n3\n4\n5'), true);
    assert.equal(isLongNote(`title\n${'a'.repeat(300)}`), true);
    assert.equal(isLongNote('a very long single line '.repeat(20)), false);
  });
});

describe('validateNoteBody', () => {
  it('rejects empty and whitespace-only notes', () => {
    assert.equal(validateNoteBody('   \n '), 'empty');
  });

  it('counts characters, not UTF-16 units', () => {
    assert.equal(validateNoteBody('名'.repeat(NOTE_MAX_CHARS)), null);
    assert.equal(validateNoteBody('名'.repeat(NOTE_MAX_CHARS + 1)), 'tooLong');
    assert.equal(noteLength('名😀'), 2);
  });
});

describe('uniqueTags', () => {
  it('returns each tag once, sorted', () => {
    const notes = [
      note({ id: 1, body: 'a', tags: ['travel', 'home'] }),
      note({ id: 2, body: 'b', tags: ['home'] }),
    ];
    assert.deepEqual(uniqueTags(notes), ['home', 'travel']);
  });
});

/// <reference types="node" />
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import {
  daysUntilPurge,
  NOTE_MAX_CHARS,
  noteLength,
  noteViewOf,
  notesListHash,
  parseNoteTab,
  splitNoteTitle,
  takeNoteNotice,
  setNoteNotice,
  trashCountdown,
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

describe('noteViewOf', () => {
  it('puts a trashed note in Trash even if it was archived', () => {
    assert.equal(noteViewOf({ archived_at: null, deleted_at: null }), 'active');
    assert.equal(noteViewOf({ archived_at: '2026-12-01T00:00:00Z', deleted_at: null }), 'archived');
    assert.equal(noteViewOf({ archived_at: '2026-12-01T00:00:00Z', deleted_at: '2026-12-02T00:00:00Z' }), 'trash');
  });
});

describe('parseNoteTab and notesListHash', () => {
  it('maps the ?tab= values to views, and unknown values to Notes', () => {
    assert.equal(parseNoteTab('archive'), 'archived');
    assert.equal(parseNoteTab('trash'), 'trash');
    assert.equal(parseNoteTab('archived'), 'active');
    assert.equal(parseNoteTab(null), 'active');
  });

  it('builds the list hash each view goes back to', () => {
    assert.equal(notesListHash('active'), '#/notes');
    assert.equal(notesListHash('archived'), '#/notes?tab=archive');
    assert.equal(notesListHash('trash'), '#/notes?tab=trash');
    assert.equal(parseNoteTab(notesListHash('archived').split('tab=')[1] ?? null), 'archived');
  });
});

describe('trashCountdown', () => {
  const now = new Date('2026-12-10T12:00:00Z');

  it('chooses the key for today, one day and several days', () => {
    assert.deepEqual(trashCountdown('2026-12-10T20:00:00Z', now), { key: 'notes.deletesToday', days: 0 });
    assert.deepEqual(trashCountdown('2026-12-11T13:00:00Z', now), { key: 'notes.deletesInOne', days: 1 });
    assert.deepEqual(trashCountdown('2026-12-17T12:00:00Z', now), { key: 'notes.deletesInDays', days: 7 });
  });
});

describe('takeNoteNotice', () => {
  it('returns the notice once, then nothing', () => {
    setNoteNotice('Note saved.');
    assert.equal(takeNoteNotice(), 'Note saved.');
    assert.equal(takeNoteNotice(), '');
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
      note({ id: '00000001-0000-4000-8000-000000000000', body: 'a', tags: ['travel', 'home'] }),
      note({ id: '00000002-0000-4000-8000-000000000000', body: 'b', tags: ['home'] }),
    ];
    assert.deepEqual(uniqueTags(notes), ['home', 'travel']);
  });
});

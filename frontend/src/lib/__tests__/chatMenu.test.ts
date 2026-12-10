/// <reference types="node" />
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { shouldReportAppTheme } from '../chatMenu';

describe('shouldReportAppTheme', () => {
  it('reports only for users whose chat menu follows the app', () => {
    assert.equal(shouldReportAppTheme({ chat_menu_theme: 'auto' }, 'dark', null), true);
    assert.equal(shouldReportAppTheme({}, 'dark', null), true);
    assert.equal(shouldReportAppTheme({ chat_menu_theme: 'light' }, 'dark', null), false);
    assert.equal(shouldReportAppTheme({ chat_menu_theme: 'dark' }, 'light', null), false);
    assert.equal(shouldReportAppTheme(null, 'dark', null), false);
  });

  it('skips a theme that was already reported in this page session', () => {
    assert.equal(shouldReportAppTheme({ chat_menu_theme: 'auto' }, 'dark', 'dark'), false);
    assert.equal(shouldReportAppTheme({ chat_menu_theme: 'auto' }, 'light', 'dark'), true);
  });
});

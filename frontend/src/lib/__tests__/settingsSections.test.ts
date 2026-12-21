/// <reference types="node" />
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { asSettingsSection, EDIT_EMAIL_HREF, SETTINGS_SECTIONS, settingsHref } from '../settingsSections';

const query = (href: string) => new URLSearchParams(href.split('?')[1]);

describe('settings links', () => {
  it('name a tab the Settings page knows', () => {
    for (const section of SETTINGS_SECTIONS) {
      assert.equal(asSettingsSection(query(settingsHref(section)).get('section') ?? ''), section);
    }
    assert.equal(query(EDIT_EMAIL_HREF).get('section'), 'account');
    assert.equal(query(EDIT_EMAIL_HREF).get('email'), 'edit');
  });

  it('treats an unknown or missing tab as none', () => {
    assert.equal(asSettingsSection(''), null);
    assert.equal(asSettingsSection('nope'), null);
  });
});

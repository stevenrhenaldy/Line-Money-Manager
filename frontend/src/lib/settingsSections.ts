/** The tabs of the Settings page, in the order they are shown. */
export const SETTINGS_SECTIONS = [
  'general',
  'ledgers',
  'categories',
  'rules',
  'budgets',
  'recurring',
  'account',
] as const;

export type SettingsSection = (typeof SETTINGS_SECTIONS)[number];

export function asSettingsSection(value: string): SettingsSection | null {
  return (SETTINGS_SECTIONS as readonly string[]).includes(value) ? (value as SettingsSection) : null;
}

/**
 * Link to one Settings tab. Use it for every link that is about a certain setting: plain
 * "#/settings" opens the tab that was used last.
 */
export function settingsHref(section: SettingsSection): string {
  return `#/settings?section=${section}`;
}

/** Opens the Account tab with the email field ready to type in. */
export const EDIT_EMAIL_HREF = `${settingsHref('account')}&email=edit`;

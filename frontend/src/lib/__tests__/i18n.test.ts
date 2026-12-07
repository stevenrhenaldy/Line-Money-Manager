/// <reference types="node" />
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { TRANSLATIONS, normalizeLang, t, translateCategory } from '../i18n';

describe('i18n translation completeness', () => {
  it('has identical key sets across en, zh-TW, and id', () => {
    const enKeys = Object.keys(TRANSLATIONS.en).sort();
    const zhKeys = Object.keys(TRANSLATIONS['zh-TW']).sort();
    const idKeys = Object.keys(TRANSLATIONS.id).sort();

    assert.deepEqual(zhKeys, enKeys, 'zh-TW keys must match en keys');
    assert.deepEqual(idKeys, enKeys, 'id keys must match en keys');

    for (const lang of ['en', 'zh-TW', 'id'] as const) {
      for (const key of enKeys) {
        assert.ok(
          TRANSLATIONS[lang][key].length > 0,
          `Empty translation for ${lang}.${key}`,
        );
      }
    }
  });
});

describe('t', () => {
  it('interpolates parameters', () => {
    assert.equal(
      t('en', 'dashboard.empty', { month: 'March 2026' }),
      'No transactions recorded for March 2026.',
    );
    assert.equal(
      t('zh-TW', 'export.emailSuccess', { email: 'user@example.com' }),
      'Excel 匯出檔案已寄送至 user@example.com。',
    );
  });

  it('falls back to en for unsupported language and key for missing key', () => {
    assert.equal(normalizeLang('fr'), 'en');
    assert.equal(t('fr', 'app.title'), TRANSLATIONS.en['app.title']);
    assert.equal(t('en', 'non.existent.key'), 'non.existent.key');
  });
});

describe('translateCategory', () => {
  it('translates built-in categories case-insensitively', () => {
    assert.equal(translateCategory('en', 'food'), 'Food');
    assert.equal(translateCategory('zh-TW', 'Food'), '餐飲');
    assert.equal(translateCategory('id', 'FOOD'), 'Makanan');
  });

  it('returns uncategorized label for empty input', () => {
    assert.equal(translateCategory('en', '   '), 'Uncategorized');
    assert.equal(translateCategory('zh-TW', ''), '未分類');
  });

  it('preserves CJK custom categories and capitalizes Latin custom categories', () => {
    assert.equal(translateCategory('zh-TW', '珍奶'), '珍奶');
    assert.equal(translateCategory('en', '手搖飲'), '手搖飲');
    assert.equal(translateCategory('en', 'bubble tea'), 'Bubble Tea');
  });
});

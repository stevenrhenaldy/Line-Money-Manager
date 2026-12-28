/// <reference types="node" />
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { ASSISTANT_IDS, assistantAddress, connectGuides, isExpired, maskToken } from '../assistants';
import { TRANSLATIONS } from '../i18n';

const ORIGIN = 'https://money.example';
const TOKEN = 'lmm_abc-DEF_123';

function copied(id: (typeof ASSISTANT_IDS)[number]): string[] {
  return connectGuides(ORIGIN, TOKEN)[id].steps.flatMap((step) => (step.copy ? [step.copy.value] : []));
}

describe('assistant connection', () => {
  it('builds the address', () => {
    assert.equal(assistantAddress(ORIGIN), 'https://money.example/mcp');
  });

  it('fills the address and token into what each assistant needs', () => {
    assert.deepEqual(copied('claude'), ['https://money.example/mcp', TOKEN, `Bearer ${TOKEN}`]);
    assert.deepEqual(copied('claudeCode'), [
      `claude mcp add --scope user --transport http money https://money.example/mcp --header "Authorization: Bearer ${TOKEN}"`,
    ]);
    assert.deepEqual(copied('chatgpt'), [
      `[mcp_servers.money]\nurl = "https://money.example/mcp"\nhttp_headers = { "Authorization" = "Bearer ${TOKEN}" }`,
    ]);
    assert.deepEqual(copied('gemini'), [
      `agy mcp add --type http -H "Authorization: Bearer ${TOKEN}" money https://money.example/mcp`,
    ]);
  });

  it('never puts the token in an address or shows it on screen', () => {
    for (const id of ASSISTANT_IDS) {
      for (const text of copied(id)) {
        assert.doesNotMatch(text, new RegExp(`https?://\\S*${TOKEN}`));
        assert.ok(!maskToken(text, TOKEN).includes(TOKEN));
      }
    }
  });

  it('has every text in every language', () => {
    const keys = Object.values(connectGuides(ORIGIN, TOKEN)).flatMap(({ note, steps }) => [
      ...(note ? [note] : []),
      ...steps.flatMap(({ text, copy, link }) => [text, ...(copy ? [copy.label] : []), ...(link ? [link.label] : [])]),
    ]);
    for (const [lang, texts] of Object.entries(TRANSLATIONS)) {
      assert.deepEqual(keys.filter((key) => !texts[key]), [], lang);
    }
  });

  it('tells expired tokens apart', () => {
    const now = Date.parse('2026-12-28T00:00:00Z');
    assert.equal(isExpired({ expires_at: '2026-12-28T00:00:01Z' }, now), false);
    assert.equal(isExpired({ expires_at: '2026-12-28T00:00:00Z' }, now), true);
  });
});

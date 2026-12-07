/// <reference types="node" />
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { encodeCode39, isValidCarrierCode, normalizeCarrierCode } from '../code39';

describe('carrier code validation', () => {
  it('normalizes whitespace and lowercase letters', () => {
    assert.equal(normalizeCarrierCode(' /ab12+-. '), '/AB12+-.');
  });

  it('validates Taiwan mobile carrier format /XXXXXXX', () => {
    assert.equal(isValidCarrierCode('/AB12+-.'), true);
    assert.equal(isValidCarrierCode(' /123abcd '), true);
    assert.equal(isValidCarrierCode('AB123456'), false);
    assert.equal(isValidCarrierCode('/123456'), false);
    assert.equal(isValidCarrierCode('/12345678'), false);
    assert.equal(isValidCarrierCode('/ABC$DEF'), false);
  });
});

describe('encodeCode39', () => {
  it('encodes /AB12+-. with start/stop sentinels and quiet zones', () => {
    const layout = encodeCode39('/ab12+-.');
    assert.ok(layout !== null);
    // 8 chars + 2 '*' sentinels = 10 symbols; each symbol has 5 bars -> 50 bars total
    assert.equal(layout.bars.length, 50);
    assert.equal(layout.bars[0].x, 20);
    assert.equal(layout.height, 72);

    const lastBar = layout.bars[layout.bars.length - 1];
    assert.equal(lastBar.x + lastBar.width + 20, layout.width);
  });

  it('returns null for empty input or unsupported characters', () => {
    assert.equal(encodeCode39(''), null);
    assert.equal(encodeCode39('   '), null);
    assert.equal(encodeCode39('/ABC_DEF'), null);
  });
});

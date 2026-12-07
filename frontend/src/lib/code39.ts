export const CARRIER_CODE_REGEX = /^\/[0-9A-Z.+\-]{7}$/;

const CODE39_PATTERNS: Record<string, string> = {
  '0': 'nnnwwnwnn',
  '1': 'wnnwnnnnw',
  '2': 'nnwwnnnnw',
  '3': 'wnwwnnnnn',
  '4': 'nnnwwnnnw',
  '5': 'wnnwwnnnn',
  '6': 'nnwwwnnnn',
  '7': 'nnnwnnwnw',
  '8': 'wnnwnnwnn',
  '9': 'nnwwnnwnn',
  A: 'wnnnnwnnw',
  B: 'nnwnnwnnw',
  C: 'wnwnnwnnn',
  D: 'nnnnwwnnw',
  E: 'wnnnwwnnn',
  F: 'nnwnwwnnn',
  G: 'nnnnnwwnw',
  H: 'wnnnnwwnn',
  I: 'nnwnnwwnn',
  J: 'nnnnwwwnn',
  K: 'wnnnnnnww',
  L: 'nnwnnnnww',
  M: 'wnwnnnnwn',
  N: 'nnnnwnnww',
  O: 'wnnnwnnwn',
  P: 'nnwnwnnwn',
  Q: 'nnnnnnwww',
  R: 'wnnnnnwwn',
  S: 'nnwnnnwwn',
  T: 'nnnnwnwwn',
  U: 'wwnnnnnnw',
  V: 'nwwnnnnnw',
  W: 'wwwnnnnnn',
  X: 'nwnnwnnnw',
  Y: 'wwnnwnnnn',
  Z: 'nwwnwnnnn',
  '-': 'nwnnnnwnw',
  '.': 'wwnnnnwnn',
  ' ': 'nwwnnnwnn',
  $: 'nwnwnwnnn',
  '/': 'nwnwnnnwn',
  '+': 'nwnnnwnwn',
  '%': 'nnnwnwnwn',
  '*': 'nwnnwnwnn',
};

export interface Code39Bar {
  x: number;
  width: number;
}

export interface Code39Layout {
  bars: Code39Bar[];
  width: number;
  height: number;
}

export interface Code39Options {
  narrowWidth?: number;
  wideWidth?: number;
  quietZone?: number;
  height?: number;
}

export function normalizeCarrierCode(raw: string): string {
  return raw.trim().toUpperCase();
}

export function isValidCarrierCode(raw: string): boolean {
  return CARRIER_CODE_REGEX.test(normalizeCarrierCode(raw));
}

export function encodeCode39(text: string, options: Code39Options = {}): Code39Layout | null {
  const normalized = normalizeCarrierCode(text);
  if (!normalized) {
    return null;
  }

  const narrowWidth = options.narrowWidth ?? 2;
  const wideWidth = options.wideWidth ?? 5;
  const quietZone = options.quietZone ?? 20;
  const height = options.height ?? 72;

  const fullText = `*${normalized}*`;
  const bars: Code39Bar[] = [];
  let cursorX = quietZone;

  for (let i = 0; i < fullText.length; i++) {
    const ch = fullText[i];
    const pattern = CODE39_PATTERNS[ch];
    if (!pattern) {
      return null;
    }

    for (let j = 0; j < pattern.length; j++) {
      const unitWidth = pattern[j] === 'w' ? wideWidth : narrowWidth;
      if (j % 2 === 0) {
        bars.push({ x: cursorX, width: unitWidth });
      }
      cursorX += unitWidth;
    }

    if (i < fullText.length - 1) {
      cursorX += narrowWidth;
    }
  }

  return {
    bars,
    width: cursorX + quietZone,
    height,
  };
}

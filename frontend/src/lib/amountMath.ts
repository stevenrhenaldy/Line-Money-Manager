/**
 * Sums typed into an amount field, such as "85+120" or "1200÷3".
 * Parsed by hand: user text is never passed to eval.
 */

export type AmountOperator = '+' | '−' | '×' | '÷';

const OPERATOR_PATTERN = /[+−×÷]/;

/** True when the text is a sum and not just a number. */
export function isAmountSum(text: string): boolean {
  return OPERATOR_PATTERN.test(text);
}

/** Turns typed or pasted text into the characters an amount can hold: digits, separators and + − × ÷. */
export function cleanAmountText(text: string): string {
  return text
    .replace(/[*x]/gi, '×')
    .replace(/\//g, '÷')
    .replace(/[-–—]/g, '−')
    .replace(/[^\d.,+−×÷]/g, '');
}

/**
 * Reads one number. Phone keyboards offer "." or "," depending on the phone's language,
 * so both can be the decimal mark. A separator in front of exactly three digits groups
 * thousands ("50.000" is fifty thousand), except in a factor: "850×1.125" means 1.125.
 */
function parseNumber(text: string, isFactor: boolean): number | null {
  if (!/^[\d.,]*\d[\d.,]*$/.test(text)) {
    return null;
  }
  const lastSeparator = Math.max(text.lastIndexOf('.'), text.lastIndexOf(','));
  if (lastSeparator < 0) {
    return Number(text);
  }
  const isSingle = text.search(/[.,]/) === lastSeparator;
  const isGrouped = /^[1-9]\d{0,2}(?:(?:\.\d{3})+|(?:,\d{3})+)$/.test(text);
  if (isGrouped && !(isFactor && isSingle)) {
    return Number(text.replace(/[.,]/g, ''));
  }

  const mark = text[lastSeparator];
  const whole = text.slice(0, lastSeparator);
  const fraction = text.slice(lastSeparator + 1);
  // Any separators left in the whole part must be the other mark, grouping thousands.
  const group = mark === '.' ? ',' : '\\.';
  if (!new RegExp(`^(?:\\d*|\\d{1,3}(?:${group}\\d{3})+)$`).test(whole)) {
    return null;
  }
  return Number(`${whole.replace(/[.,]/g, '') || '0'}.${fraction || '0'}`);
}

/** Works out a sum, × and ÷ before + and −. Null when it is unfinished or not valid. */
export function evaluateAmount(text: string): number | null {
  const tokens = text.split(/([+−×÷])/);
  let total = 0;
  let term = 0;
  let sign = 1;

  for (let i = 0; i < tokens.length; i += 2) {
    const operator = i === 0 ? '+' : tokens[i - 1];
    const isFactor = operator === '×' || operator === '÷';
    const value = parseNumber(tokens[i], isFactor);
    if (value === null) {
      return null;
    }
    if (operator === '×') {
      term *= value;
    } else if (operator === '÷') {
      term /= value;
    } else {
      total += sign * term;
      sign = operator === '−' ? -1 : 1;
      term = value;
    }
  }

  total += sign * term;
  return Number.isFinite(total) ? total : null;
}

/** Rounds to the ledger's decimals, so 1.005 becomes 1.01 and not 1.00. */
export function roundAmount(value: number, decimals: number): number {
  const factor = 10 ** decimals;
  const rounded = Math.round(Number((value * factor).toPrecision(15))) / factor;
  return rounded === 0 ? 0 : rounded;
}

export type AmountErrorKey =
  | 'tx.valAmountSum'
  | 'tx.valAmountInteger'
  | 'tx.valAmountPositive'
  | 'tx.valAmountDecimals';

export type AmountResult = { value: number; error: null } | { value: null; error: AmountErrorKey };

/**
 * Checks an amount field before saving. The result of a sum is rounded to the ledger's
 * decimals; a plain number with too many decimals is an error, as it is likely a typo.
 */
export function parseAmountField(text: string, decimals: number): AmountResult {
  const notPositive: AmountErrorKey = decimals === 0 ? 'tx.valAmountInteger' : 'tx.valAmountPositive';
  const isSum = isAmountSum(text);
  const raw = evaluateAmount(text);
  if (raw === null) {
    return { value: null, error: isSum ? 'tx.valAmountSum' : notPositive };
  }
  const value = roundAmount(raw, decimals);
  if (!isSum && Math.abs(raw - value) > 1e-9) {
    return { value: null, error: decimals === 0 ? 'tx.valAmountInteger' : 'tx.valAmountDecimals' };
  }
  return value > 0 ? { value, error: null } : { value: null, error: notPositive };
}

export interface AmountEdit {
  text: string;
  caret: number;
}

/** Puts a key's text at the caret. An operator typed after another one replaces it. */
export function insertAmountKey(text: string, start: number, end: number, key: string): AmountEdit {
  let from = start;
  if (isAmountSum(key)) {
    if (from === 0) {
      return { text, caret: start };
    }
    if (isAmountSum(text[from - 1])) {
      from -= 1;
    }
  }
  return { text: text.slice(0, from) + key + text.slice(end), caret: from + key.length };
}

/** Deletes the selection, or the character before the caret. */
export function deleteAmountKey(text: string, start: number, end: number): AmountEdit {
  const from = start === end ? Math.max(0, start - 1) : start;
  return { text: text.slice(0, from) + text.slice(end), caret: from };
}

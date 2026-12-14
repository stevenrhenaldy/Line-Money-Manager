/**
 * Sums typed into an amount field, such as "85+120" or "(850+120)÷3".
 * Parsed by hand: user text is never passed to eval.
 */

export type AmountOperator = '+' | '−' | '×' | '÷';

const OPERATOR_PATTERN = /[+−×÷]/;

/** Far longer than any real sum; keeps pasted text from nesting brackets without end. */
const MAX_SUM_LENGTH = 200;

interface Operand {
  value: number;
  isPercent: boolean;
}

/** True when the text is a sum and not just a number. */
export function isAmountSum(text: string): boolean {
  return /[^\d.,]/.test(text);
}

/**
 * Tidies typed or pasted text: full-width characters become plain ones, * and / become × and ÷,
 * and currency signs, letters, spaces and "=" go. Other symbols stay, so that the sum is
 * refused: dropping the ^ from "2^3" would quietly make it 23.
 */
export function cleanAmountText(text: string): string {
  return text
    .normalize('NFKC')
    .replace(/[*x]/gi, '×')
    .replace(/\//g, '÷')
    .replace(/[-–—]/g, '−')
    .replace(/[\p{L}\p{M}\p{Sc}\p{Cf}\s=]/gu, '');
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

/**
 * Works out a sum: brackets first, then × and ÷, then + and −. Null when it is unfinished or
 * not valid. "10%" is a tenth, but added or taken off it is a share of the amount before it,
 * as on a phone calculator: "850+10%" is 935.
 */
export function evaluateAmount(text: string): number | null {
  if (text.length > MAX_SUM_LENGTH) {
    return null;
  }
  const tokens = text.match(/[\d.,]+|[^\d.,]/g) ?? [];
  let position = 0;

  function readSum(): number | null {
    const first = readProduct();
    if (first === null) {
      return null;
    }
    let total = first.value;
    while (tokens[position] === '+' || tokens[position] === '−') {
      const sign = tokens[position++] === '−' ? -1 : 1;
      const next = readProduct();
      if (next === null) {
        return null;
      }
      total += sign * (next.isPercent ? total * next.value : next.value);
    }
    return total;
  }

  function readProduct(): Operand | null {
    const first = readOperand(false);
    if (first === null) {
      return null;
    }
    let { value, isPercent } = first;
    while (tokens[position] === '×' || tokens[position] === '÷') {
      const operator = tokens[position++];
      const next = readOperand(true);
      if (next === null) {
        return null;
      }
      value = operator === '×' ? value * next.value : value / next.value;
      isPercent = false;
    }
    return { value, isPercent };
  }

  /** A number or a sum in brackets, with an optional % after it. */
  function readOperand(isFactor: boolean): Operand | null {
    const token = tokens[position++];
    let value: number | null;
    if (token === '(') {
      value = readSum();
      if (tokens[position++] !== ')') {
        return null;
      }
    } else {
      value = parseNumber(token ?? '', isFactor || tokens[position] === '%');
    }
    if (value === null) {
      return null;
    }
    const isPercent = tokens[position] === '%';
    if (isPercent) {
      position += 1;
    }
    return { value: isPercent ? value / 100 : value, isPercent };
  }

  const result = readSum();
  return result !== null && position === tokens.length && Number.isFinite(result) ? result : null;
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
  if (OPERATOR_PATTERN.test(key)) {
    if (from === 0 || text[from - 1] === '(') {
      return { text, caret: start };
    }
    if (OPERATOR_PATTERN.test(text[from - 1])) {
      from -= 1;
    }
  }
  return { text: text.slice(0, from) + key + text.slice(end), caret: from + key.length };
}

/**
 * The one bracket key: closes the open bracket once there is a value in it, otherwise opens
 * a new one. A bracket opened right after a value multiplies it.
 */
export function insertAmountBracket(text: string, start: number, end: number): AmountEdit {
  const before = text.slice(0, start);
  const followsValue = /[\d.,)%]$/.test(before);
  const hasOpenBracket = before.split('(').length > before.split(')').length;
  const key = followsValue ? (hasOpenBracket ? ')' : '×(') : '(';
  return { text: before + key + text.slice(end), caret: start + key.length };
}

/** Deletes the selection, or the character before the caret. */
export function deleteAmountKey(text: string, start: number, end: number): AmountEdit {
  const from = start === end ? Math.max(0, start - 1) : start;
  return { text: text.slice(0, from) + text.slice(end), caret: from };
}

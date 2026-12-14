import type { AmountOperator } from '../../lib/amountMath';

/** The math keys, in the order the key row shows them. */
export const AMOUNT_OPERATORS: readonly { symbol: AmountOperator; labelKey: string }[] = [
  { symbol: '+', labelKey: 'amount.plus' },
  { symbol: '−', labelKey: 'amount.minus' },
  { symbol: '×', labelKey: 'amount.times' },
  { symbol: '÷', labelKey: 'amount.divide' },
];

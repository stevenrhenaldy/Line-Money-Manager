<script lang="ts">
  import { isAmountSum } from '../../lib/amountMath';
  import { t } from '../../lib/i18n';
  import { AMOUNT_OPERATORS } from './operators';

  interface Props {
    lang: string;
    /** The sum so far, shown while there is one. */
    text: string;
    /** The formatted result, or "…" while the sum is unfinished. */
    result: string;
    /** Height of the keypad, so the page can leave room for it. */
    height: number;
    onKey: (key: string) => void;
    onBracket: () => void;
    onBackspace: () => void;
    onClear: () => void;
    onDone: () => void;
    onUseKeyboard: () => void;
  }

  let {
    lang,
    text,
    result,
    height = $bindable(),
    onKey,
    onBracket,
    onBackspace,
    onClear,
    onDone,
    onUseKeyboard,
  }: Props = $props();

  const [plus, minus, times, divide] = AMOUNT_OPERATORS;
  const rows = [
    { digits: ['7', '8', '9'], operator: times },
    { digits: ['4', '5', '6'], operator: minus },
    { digits: ['1', '2', '3'], operator: plus },
  ];
</script>

{#snippet digitKey(key: string)}
  <button type="button" tabindex="-1" class="btn h-12 text-xl bg-base-200" onclick={() => onKey(key)}>{key}</button>
{/snippet}

{#snippet operatorKey(operator: (typeof AMOUNT_OPERATORS)[number])}
  <button
    type="button"
    tabindex="-1"
    class="btn h-12 text-xl bg-base-300"
    aria-label={t(lang, operator.labelKey)}
    onclick={() => onKey(operator.symbol)}
  >
    {operator.symbol}
  </button>
{/snippet}

<div
  class="motion-sheet fixed inset-x-0 bottom-0 z-40 mx-auto max-w-md rounded-t-box border border-b-0 border-base-300 bg-base-100 px-3 pt-2 shadow-lg select-none touch-manipulation"
  style:padding-bottom="calc(0.75rem + env(safe-area-inset-bottom))"
  data-fixed-panel
  role="group"
  aria-label={t(lang, 'amount.keypad')}
  bind:offsetHeight={height}
>
  <div class="flex items-center justify-between gap-3 min-h-11 mb-1">
    <button type="button" tabindex="-1" class="btn btn-ghost btn-sm shrink-0 px-2" onclick={onUseKeyboard}>
      {t(lang, 'amount.useKeyboard')}
    </button>
    <div class="min-w-0 text-end">
      {#if isAmountSum(text)}
        <div class="text-xs text-base-content/60 truncate" dir="ltr">{text}</div>
      {/if}
      <div class="amount text-2xl font-bold leading-tight">{result}</div>
    </div>
  </div>

  <div class="grid grid-cols-4 gap-1.5">
    <button type="button" tabindex="-1" class="btn h-12 px-1 bg-base-300" onclick={onClear}>
      {t(lang, 'amount.clear')}
    </button>
    <button
      type="button"
      tabindex="-1"
      class="btn h-12 text-xl bg-base-300"
      aria-label={t(lang, 'amount.brackets')}
      onclick={onBracket}
    >
      ( )
    </button>
    <button
      type="button"
      tabindex="-1"
      class="btn h-12 text-xl bg-base-300"
      aria-label={t(lang, 'amount.percent')}
      onclick={() => onKey('%')}
    >
      %
    </button>
    {@render operatorKey(divide)}
    {#each rows as row (row.operator.symbol)}
      {#each row.digits as digit (digit)}
        {@render digitKey(digit)}
      {/each}
      {@render operatorKey(row.operator)}
    {/each}
    {@render digitKey('0')}
    {@render digitKey('.')}
    <button
      type="button"
      tabindex="-1"
      class="btn h-12 text-xl bg-base-200"
      aria-label={t(lang, 'amount.backspace')}
      onclick={onBackspace}
    >
      ⌫
    </button>
    <button type="button" tabindex="-1" class="btn btn-primary h-12 px-1" onclick={onDone}>
      {t(lang, 'amount.done')}
    </button>
  </div>
</div>

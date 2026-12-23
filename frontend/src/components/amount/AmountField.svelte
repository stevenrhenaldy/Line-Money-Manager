<!--
  Amount field that also works out sums. While it has focus it shows either a row of math
  keys under the field or the app's calculator keypad; see lib/amountEntry.ts.
  `value` holds the text as typed, so check it with parseAmountField() before saving.
-->
<script lang="ts">
  import { flushSync, onDestroy, tick } from 'svelte';
  import { readAmountEntryMode, saveAmountEntryMode, type AmountEntryMode } from '../../lib/amountEntry';
  import {
    cleanAmountText,
    deleteAmountKey,
    evaluateAmount,
    insertAmountBracket,
    insertAmountKey,
    isAmountSum,
    parseAmountField,
    roundAmount,
    type AmountEdit,
    type AmountErrorKey,
  } from '../../lib/amountMath';
  import { formatNumber } from '../../lib/format';
  import { t } from '../../lib/i18n';
  import AmountKeypad from './AmountKeypad.svelte';
  import { AMOUNT_OPERATORS } from './operators';

  /** Lets a tap on another control finish before the keys disappear and the page moves. */
  const CLOSE_DELAY_MS = 120;

  interface Props {
    lang: string;
    id: string;
    symbol: string;
    decimals: number;
    value: string;
    /** Replaces the "Amount" label. */
    label?: string;
  }

  let { lang, id, symbol, decimals, value = $bindable(), label }: Props = $props();

  let input = $state<HTMLInputElement>();
  let root = $state<HTMLDivElement>();
  let mode = $state<AmountEntryMode>(readAmountEntryMode());
  let open = $state(false);
  let keypadHeight = $state(0);
  let errorKey = $state<AmountErrorKey | null>(null);

  let pointerDown = false;
  let closeWaiting = false;
  let closeTimer: ReturnType<typeof setTimeout> | undefined;

  const sum = $derived(evaluateAmount(value));
  const result = $derived(
    sum === null && value !== ''
      ? '…'
      : `${(sum ?? 0) < 0 ? '−' : ''}${symbol}${formatNumber(Math.abs(roundAmount(sum ?? 0, decimals)), decimals)}`,
  );
  const keypadOpen = $derived(open && mode === 'keypad');

  // Leave room under the page for the keypad and keep the field above it.
  $effect(() => {
    if (!keypadOpen || keypadHeight === 0) {
      return;
    }
    document.body.style.paddingBottom = `${keypadHeight}px`;
    const overlap = (root?.getBoundingClientRect().bottom ?? 0) + 16 - (window.innerHeight - keypadHeight);
    if (overlap > 0) {
      window.scrollBy({ top: overlap });
    }
    return () => {
      document.body.style.paddingBottom = '';
    };
  });

  onDestroy(() => clearTimeout(closeTimer));

  function handleFocus(): void {
    clearTimeout(closeTimer);
    closeWaiting = false;
    errorKey = null;
    open = true;
  }

  function scheduleClose(): void {
    clearTimeout(closeTimer);
    closeTimer = setTimeout(close, CLOSE_DELAY_MS);
  }

  function handleBlur(): void {
    if (pointerDown) {
      closeWaiting = true;
    } else {
      scheduleClose();
    }
  }

  function close(): void {
    closeWaiting = false;
    open = false;
    settle();
  }

  /** Replaces a finished sum with its result, or says why it can't. */
  function settle(): void {
    if (!isAmountSum(value)) {
      return;
    }
    const parsed = parseAmountField(value, decimals);
    errorKey = parsed.error;
    if (parsed.value !== null) {
      value = String(parsed.value);
    }
  }

  function handlePointerDown(event: PointerEvent): void {
    pointerDown = true;
    // Phones keep the focus when empty space is tapped; close the keypad as a keyboard would.
    if (keypadOpen && event.target instanceof Node && !root?.contains(event.target)) {
      input?.blur();
    }
  }

  function handlePointerEnd(): void {
    pointerDown = false;
    if (closeWaiting) {
      scheduleClose();
    }
  }

  function handleInput(event: Event & { currentTarget: HTMLInputElement }): void {
    const el = event.currentTarget;
    const caret = cleanAmountText(el.value.slice(0, el.selectionStart ?? el.value.length)).length;
    value = cleanAmountText(el.value);
    errorKey = null;
    if (el.value !== value) {
      el.value = value;
      el.setSelectionRange(caret, caret);
    }
  }

  function handleKeydown(event: KeyboardEvent): void {
    if (event.key === 'Enter' && isAmountSum(value)) {
      // The first Enter works out the sum, the next one submits the form.
      event.preventDefault();
      settle();
    } else if (event.key === 'Escape') {
      input?.blur();
    }
  }

  async function edit(change: (text: string, start: number, end: number) => AmountEdit): Promise<void> {
    const start = input?.selectionStart ?? value.length;
    const next = change(value, start, input?.selectionEnd ?? start);
    value = next.text;
    errorKey = null;
    await tick();
    input?.setSelectionRange(next.caret, next.caret);
  }

  function pressKey(key: string): void {
    void edit((text, start, end) => insertAmountKey(text, start, end, key));
  }

  function pressBracket(): void {
    void edit(insertAmountBracket);
  }

  function switchMode(next: AmountEntryMode): void {
    saveAmountEntryMode(next);
    // Phones only swap keyboards on a new focus, within the same tap.
    flushSync(() => (mode = next));
    input?.blur();
    input?.focus();
  }

  /** Keeps the focus, and the caret, in the field while keys are pressed. */
  function keepFocus(node: HTMLElement): { destroy: () => void } {
    const prevent = (event: Event): void => event.preventDefault();
    node.addEventListener('mousedown', prevent);
    return { destroy: () => node.removeEventListener('mousedown', prevent) };
  }
</script>

<svelte:window
  onpointerdowncapture={handlePointerDown}
  onpointerupcapture={handlePointerEnd}
  onpointercancelcapture={handlePointerEnd}
/>

<div class="mb-4" bind:this={root}>
  <label for={id} class="block text-sm font-medium mb-1.5">{label ?? t(lang, 'tx.amount')}</label>
  <label class="input w-full font-semibold" class:input-error={errorKey !== null}>
    <span class="font-medium opacity-60">{symbol}</span>
    <input
      {id}
      type="text"
      inputmode={mode === 'keypad' ? 'none' : 'decimal'}
      autocomplete="off"
      class="grow"
      placeholder={decimals > 0 ? '0.00' : '0'}
      aria-invalid={errorKey !== null}
      aria-describedby={`${id}-status`}
      {value}
      oninput={handleInput}
      onkeydown={handleKeydown}
      onfocus={handleFocus}
      onblur={handleBlur}
      bind:this={input}
      required
    />
  </label>

  {#if open && mode === 'keys'}
    <div class="flex gap-1.5 mt-2" use:keepFocus>
      {#each AMOUNT_OPERATORS as operator (operator.symbol)}
        <button
          type="button"
          tabindex="-1"
          class="btn flex-1 min-w-0 px-0 text-xl"
          aria-label={t(lang, operator.labelKey)}
          onclick={() => pressKey(operator.symbol)}
        >
          {operator.symbol}
        </button>
      {/each}
      <button
        type="button"
        tabindex="-1"
        class="btn flex-1 min-w-0 px-0 text-lg"
        aria-label={t(lang, 'amount.brackets')}
        onclick={pressBracket}
      >
        ( )
      </button>
      <button
        type="button"
        tabindex="-1"
        class="btn flex-1 min-w-0 px-0 text-lg"
        aria-label={t(lang, 'amount.percent')}
        onclick={() => pressKey('%')}
      >
        %
      </button>
      <button type="button" tabindex="-1" class="btn btn-ghost px-1 text-xs" onclick={() => switchMode('keypad')}>
        {t(lang, 'amount.useKeypad')}
      </button>
    </div>
  {/if}

  <div id={`${id}-status`} aria-live="polite">
    {#if errorKey !== null}
      <p class="text-sm text-error mt-1.5 mb-0">{t(lang, errorKey)}</p>
    {:else if open && mode === 'keys' && isAmountSum(value) && sum !== null}
      <p class="amount text-sm font-semibold text-success mt-1.5 mb-0">= {result}</p>
    {/if}
  </div>

  {#if keypadOpen}
    <div use:keepFocus>
      <AmountKeypad
        {lang}
        text={value}
        {result}
        bind:height={keypadHeight}
        onKey={pressKey}
        onBracket={pressBracket}
        onBackspace={() => void edit(deleteAmountKey)}
        onClear={() => (value = '')}
        onDone={() => input?.blur()}
        onUseKeyboard={() => switchMode('keys')}
      />
    </div>
  {/if}
</div>

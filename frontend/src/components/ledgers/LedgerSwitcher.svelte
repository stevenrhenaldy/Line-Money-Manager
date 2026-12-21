<script lang="ts">
  import { t } from '../../lib/i18n';
  import { settingsHref } from '../../lib/settingsSections';
  import { ledgerLabel, openLedgers } from '../../lib/ledgers';
  import type { LedgerItem } from '../../lib/types';

  interface Props {
    lang: string;
    ledgers: LedgerItem[];
    /** Resolves once the switch is done; the app then reloads the current view. */
    onSwitch: (ledgerId: string) => Promise<void>;
  }

  let { lang, ledgers, onSwitch }: Props = $props();

  let open = $state(false);
  let switchingId = $state<string | null>(null);
  let errorMessage = $state('');
  let container = $state<HTMLDivElement | undefined>(undefined);

  const choices = $derived(openLedgers(ledgers));
  const active = $derived(ledgers.find((l) => l.active));
  const activeLabel = $derived(active ? ledgerLabel(lang, active.display_name) : '');

  function close(): void {
    open = false;
    errorMessage = '';
  }

  function handleWindowClick(event: MouseEvent): void {
    if (open && container && !container.contains(event.target as Node)) {
      close();
    }
  }

  function handleWindowKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape') {
      close();
    }
  }

  async function choose(ledger: LedgerItem): Promise<void> {
    if (ledger.active) {
      close();
      return;
    }
    switchingId = ledger.id;
    errorMessage = '';
    try {
      await onSwitch(ledger.id);
      close();
    } catch {
      errorMessage = t(lang, 'ledgers.switchError');
    } finally {
      switchingId = null;
    }
  }
</script>

<svelte:window onclick={handleWindowClick} onkeydown={handleWindowKeydown} />

<div class="relative" bind:this={container}>
  <button
    id="ledger-switcher-btn"
    type="button"
    class="btn btn-sm btn-ghost gap-1 font-medium ledger-switcher-btn max-md:px-2"
    aria-haspopup="menu"
    aria-expanded={open}
    aria-label={`${t(lang, 'ledgers.switcherLabel')}: ${activeLabel}`}
    title={t(lang, 'ledgers.switcherLabel')}
    onclick={() => (open = !open)}
  >
    <!-- On phones the ledger name gives way first, so the app title in the navbar stays readable. -->
    <span class="truncate max-md:max-w-24">{activeLabel}</span>
    {#if active?.currency_symbol}
      <span class="text-base-content/60 shrink-0 max-[400px]:hidden">{active.currency_symbol}</span>
    {/if}
    <svg
      xmlns="http://www.w3.org/2000/svg"
      width="12"
      height="12"
      fill="currentColor"
      viewBox="0 0 16 16"
      aria-hidden="true"
      class="shrink-0 opacity-60"
    >
      <path
        fill-rule="evenodd"
        d="M1.646 4.646a.5.5 0 0 1 .708 0L8 10.293l5.646-5.647a.5.5 0 0 1 .708.708l-6 6a.5.5 0 0 1-.708 0l-6-6a.5.5 0 0 1 0-.708"
      />
    </svg>
  </button>

  {#if open}
    <div
      class="motion-pop absolute end-0 top-full mt-2 z-50 w-56 rounded-box bg-base-100 shadow-lg border border-base-300 p-1"
      role="menu"
    >
      <div class="px-3 py-1.5 text-xs font-semibold text-base-content/60 truncate">{t(lang, 'ledgers.switcherLabel')}</div>
      {#each choices as ledger (ledger.id)}
        <button
          type="button"
          class="flex w-full items-center justify-between gap-3 rounded-field px-3 py-2 text-sm text-start hover:bg-base-200 disabled:opacity-60 {ledger.active ? 'bg-primary/10 text-primary font-semibold' : ''}"
          role="menuitemradio"
          aria-checked={ledger.active}
          disabled={switchingId !== null}
          onclick={() => choose(ledger)}
        >
          <span class="truncate">{ledgerLabel(lang, ledger.display_name)}</span>
          <span class="flex shrink-0 items-center gap-2 text-sm {ledger.active ? '' : 'text-base-content/60'}">
            {#if ledger.line_default}
              <span class="badge badge-success badge-sm">{t(lang, 'ledgers.lineBadge')}</span>
            {/if}
            {#if switchingId === ledger.id}
              <span class="loading loading-spinner loading-sm" aria-hidden="true"></span>
            {:else if ledger.display_name !== ledger.currency_code}
              {ledger.currency_code}
            {/if}
          </span>
        </button>
      {/each}
      {#if errorMessage}
        <div class="px-3 py-1 text-sm text-error" role="alert">{errorMessage}</div>
      {/if}
      <hr class="my-1 border-base-300" />
      <a
        class="flex w-full items-center rounded-field px-3 py-2 text-sm hover:bg-base-200"
        href={settingsHref('ledgers')}
        role="menuitem"
        onclick={close}
      >
        {t(lang, 'ledgers.manage')}
      </a>
    </div>
  {/if}
</div>

<style>
  .ledger-switcher-btn {
    max-width: 10rem;
  }
</style>

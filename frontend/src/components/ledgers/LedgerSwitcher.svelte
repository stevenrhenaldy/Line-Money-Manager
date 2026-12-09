<script lang="ts">
  import { t } from '../../lib/i18n';
  import { ledgerLabel, openLedgers } from '../../lib/ledgers';
  import type { LedgerItem } from '../../lib/types';

  interface Props {
    lang: string;
    ledgers: LedgerItem[];
    /** Resolves once the switch is done; the app then reloads the current view. */
    onSwitch: (ledgerId: number) => Promise<void>;
  }

  let { lang, ledgers, onSwitch }: Props = $props();

  let open = $state(false);
  let switchingId = $state<number | null>(null);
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

<div class="position-relative" bind:this={container}>
  <button
    id="ledger-switcher-btn"
    type="button"
    class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-1 ledger-switcher-btn"
    aria-haspopup="menu"
    aria-expanded={open}
    aria-label={`${t(lang, 'ledgers.switcherLabel')}: ${activeLabel}`}
    title={t(lang, 'ledgers.switcherLabel')}
    onclick={() => (open = !open)}
  >
    <span class="text-truncate">{activeLabel}</span>
    {#if active?.currency_symbol}
      <span class="text-body-secondary flex-shrink-0">{active.currency_symbol}</span>
    {/if}
    <svg
      xmlns="http://www.w3.org/2000/svg"
      width="12"
      height="12"
      fill="currentColor"
      viewBox="0 0 16 16"
      aria-hidden="true"
      class="flex-shrink-0 text-body-secondary"
    >
      <path
        fill-rule="evenodd"
        d="M1.646 4.646a.5.5 0 0 1 .708 0L8 10.293l5.646-5.647a.5.5 0 0 1 .708.708l-6 6a.5.5 0 0 1-.708 0l-6-6a.5.5 0 0 1 0-.708"
      />
    </svg>
  </button>

  {#if open}
    <div
      class="dropdown-menu dropdown-menu-end show shadow-sm mt-2"
      role="menu"
      style="min-width: 220px; top: 100%; right: 0; left: auto;"
    >
      <div class="dropdown-header">{t(lang, 'ledgers.switcherLabel')}</div>
      {#each choices as ledger (ledger.id)}
        <button
          type="button"
          class="dropdown-item d-flex align-items-center justify-content-between gap-3"
          class:active={ledger.active}
          role="menuitemradio"
          aria-checked={ledger.active}
          disabled={switchingId !== null}
          onclick={() => choose(ledger)}
        >
          <span class="text-truncate">{ledgerLabel(lang, ledger.display_name)}</span>
          <span class="small flex-shrink-0 d-flex align-items-center gap-2" class:text-body-secondary={!ledger.active}>
            {#if ledger.line_default}
              <span class="badge text-bg-success">{t(lang, 'ledgers.lineBadge')}</span>
            {/if}
            {#if switchingId === ledger.id}
              <span class="spinner-border spinner-border-sm" aria-hidden="true"></span>
            {:else if ledger.display_name !== ledger.currency_code}
              {ledger.currency_code}
            {/if}
          </span>
        </button>
      {/each}
      {#if errorMessage}
        <div class="px-3 py-1 small text-danger" role="alert">{errorMessage}</div>
      {/if}
      <hr class="dropdown-divider my-1" />
      <a class="dropdown-item small" href="#/settings?section=ledgers" role="menuitem" onclick={close}>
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

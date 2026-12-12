<script lang="ts">
  import PlusIcon from './PlusIcon.svelte';
  import { onMount } from 'svelte';
  import { ApiError, getDebts } from '../lib/api';
  import { groupDebtsByPerson } from '../lib/debts';
  import { fitText } from '../lib/fitText';
  import { formatNumber, todayISO } from '../lib/format';
  import { t } from '../lib/i18n';
  import type { AuthUser, DebtListResponse } from '../lib/types';
  import DebtPersonList from './debts/DebtPersonList.svelte';

  interface Props {
    user: AuthUser;
    onUnauthorized: () => void;
  }

  let { user, onUnauthorized }: Props = $props();

  const lang = $derived(user.language_code);
  const today = $derived(todayISO(user.timezone));

  let loading = $state(true);
  let loadError = $state('');
  let data = $state<DebtListResponse | null>(null);
  let statusFilter = $state<'open' | 'settled'>('open');

  const symbol = $derived(data?.currency_symbol || user.currency_symbol || '$');
  const decimals = $derived(data?.currency_decimals ?? user.currency_decimals ?? 0);
  const owedToYouText = $derived(data ? `${symbol}${formatNumber(data.total_owed_to_you, decimals)}` : '');
  const youOweText = $derived(data ? `${symbol}${formatNumber(data.total_you_owe, decimals)}` : '');
  const netBalanceText = $derived(
    data
      ? `${data.net_balance < 0 ? '-' : ''}${symbol}${formatNumber(Math.abs(data.net_balance), decimals)}`
      : '',
  );

  const settledCount = $derived(data ? data.debts.filter((d) => d.status === 'settled').length : 0);
  const groups = $derived(
    data
      ? groupDebtsByPerson(
          data.debts.filter((d) => (statusFilter === 'settled') === (d.status === 'settled')),
          today,
        )
      : [],
  );

  async function loadDebts(): Promise<void> {
    loading = true;
    loadError = '';
    try {
      data = await getDebts('all');
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      loadError = err instanceof Error ? err.message : t(lang, 'debts.loadError');
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    void loadDebts();
  });
</script>

<div class="flex items-center justify-between gap-2 mb-4">
  <div class="min-w-0">
    <h1 class="text-lg font-semibold">{t(lang, 'debts.title')}</h1>
    <p class="text-sm text-base-content/60">{t(lang, 'debts.subtitle')}</p>
  </div>
  <a href="#/debts/new" class="btn btn-primary btn-sm font-semibold px-3 whitespace-nowrap">
    <PlusIcon />
    {t(lang, 'debts.addBtn')}
  </a>
</div>

{#if loadError}
  <div class="alert alert-error alert-soft flex items-center justify-between gap-2 mb-4" role="alert">
    <span>{loadError}</span>
    <button type="button" class="btn btn-outline btn-error btn-sm" onclick={() => loadDebts()}>
      {t(lang, 'dashboard.retry')}
    </button>
  </div>
{/if}

{#if loading}
  <div class="card bg-base-100 shadow-sm">
    <div class="p-4 py-12 text-center text-base-content/60 flex items-center justify-center gap-2" role="status">
      <span class="loading loading-spinner loading-sm text-primary"></span>
      <span>{t(lang, 'dashboard.loading')}</span>
      <span class="sr-only">{t(lang, 'dashboard.loading')}</span>
    </div>
  </div>
{:else if data}
  <div
    class="grid grid-cols-3 gap-2 mb-4"
    use:fitText={{ text: `${owedToYouText} ${youOweText} ${netBalanceText}` }}
  >
    <div class="card bg-base-100 shadow-sm h-full text-center">
      <div class="px-4 py-3.5">
        <div class="text-xs text-base-content/60">{t(lang, 'debts.owedToYou')}</div>
        <div class="font-bold text-success amount" data-fit-text>
          {owedToYouText}
        </div>
      </div>
    </div>
    <div class="card bg-base-100 shadow-sm h-full text-center">
      <div class="px-4 py-3.5">
        <div class="text-xs text-base-content/60">{t(lang, 'debts.youOwe')}</div>
        <div class="font-bold text-error amount" data-fit-text>
          {youOweText}
        </div>
      </div>
    </div>
    <div class="card bg-base-100 shadow-sm h-full text-center">
      <div class="px-4 py-3.5">
        <div class="text-xs text-base-content/60">{t(lang, 'debts.netBalance')}</div>
        <div
          class="font-bold amount"
          data-fit-text
          class:text-primary={data.net_balance >= 0}
          class:text-error={data.net_balance < 0}
        >
          {netBalanceText}
        </div>
      </div>
    </div>
  </div>

  <div class="join w-full mb-4" role="group" aria-label={t(lang, 'debts.filterAria')}>
    <button
      type="button"
      class="btn btn-sm join-item flex-1 gap-2"
      class:btn-primary={statusFilter === 'open'}
      aria-pressed={statusFilter === 'open'}
      onclick={() => (statusFilter = 'open')}
    >
      {t(lang, 'debts.filterOpen')} <span class="badge badge-sm">{data.open_count}</span>
    </button>
    <button
      type="button"
      class="btn btn-sm join-item flex-1 gap-2"
      class:btn-primary={statusFilter === 'settled'}
      aria-pressed={statusFilter === 'settled'}
      onclick={() => (statusFilter = 'settled')}
    >
      {t(lang, 'debts.filterSettled')} <span class="badge badge-sm">{settledCount}</span>
    </button>
  </div>

  {#if groups.length === 0}
    <div class="card bg-base-100 shadow-sm">
      <div class="p-4 py-12 text-center text-base-content/60 text-sm">
        {statusFilter === 'open' ? t(lang, 'debts.empty') : t(lang, 'debts.emptySettled')}
      </div>
    </div>
  {:else}
    <DebtPersonList {groups} {lang} {symbol} {decimals} {today} />
  {/if}
{/if}

<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, getDebts } from '../lib/api';
  import { groupDebtsByPerson } from '../lib/debts';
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

<div class="d-flex align-items-center justify-content-between gap-2 mb-3">
  <div class="min-w-0">
    <h1 class="h5 fw-semibold mb-0">{t(lang, 'debts.title')}</h1>
    <p class="text-body-secondary small mb-0">{t(lang, 'debts.subtitle')}</p>
  </div>
  <a href="#/debts/new" class="btn btn-primary btn-sm fw-semibold px-3 text-nowrap">
    {t(lang, 'debts.addBtn')}
  </a>
</div>

{#if loadError}
  <div class="alert alert-danger d-flex align-items-center justify-content-between gap-2" role="alert">
    <span>{loadError}</span>
    <button type="button" class="btn btn-outline-danger btn-sm" onclick={() => loadDebts()}>
      {t(lang, 'dashboard.retry')}
    </button>
  </div>
{/if}

{#if loading}
  <div class="card card-compact border-0 shadow-sm">
    <div class="card-body py-5 text-center text-muted">
      <div class="spinner-border spinner-border-sm text-primary me-2" role="status">
        <span class="visually-hidden">{t(lang, 'dashboard.loading')}</span>
      </div>
      <span>{t(lang, 'dashboard.loading')}</span>
    </div>
  </div>
{:else if data}
  <div class="row g-2 mb-3">
    <div class="col-4">
      <div class="card card-compact summary-card border-0 shadow-sm h-100">
        <div class="card-body">
          <div class="text-body-secondary small">{t(lang, 'debts.owedToYou')}</div>
          <div class="fw-bold text-success text-truncate">
            {symbol}{formatNumber(data.total_owed_to_you, decimals)}
          </div>
        </div>
      </div>
    </div>
    <div class="col-4">
      <div class="card card-compact summary-card border-0 shadow-sm h-100">
        <div class="card-body">
          <div class="text-body-secondary small">{t(lang, 'debts.youOwe')}</div>
          <div class="fw-bold text-danger text-truncate">
            {symbol}{formatNumber(data.total_you_owe, decimals)}
          </div>
        </div>
      </div>
    </div>
    <div class="col-4">
      <div class="card card-compact summary-card border-0 shadow-sm h-100">
        <div class="card-body">
          <div class="text-body-secondary small">{t(lang, 'debts.netBalance')}</div>
          <div
            class="fw-bold text-truncate"
            class:text-primary={data.net_balance >= 0}
            class:text-danger={data.net_balance < 0}
          >
            {data.net_balance < 0 ? '-' : ''}{symbol}{formatNumber(Math.abs(data.net_balance), decimals)}
          </div>
        </div>
      </div>
    </div>
  </div>

  <div class="btn-group w-100 mb-3" role="group" aria-label={t(lang, 'debts.filterAria')}>
    <button
      type="button"
      class="btn btn-sm"
      class:btn-primary={statusFilter === 'open'}
      class:btn-outline-secondary={statusFilter !== 'open'}
      aria-pressed={statusFilter === 'open'}
      onclick={() => (statusFilter = 'open')}
    >
      {t(lang, 'debts.filterOpen')} ({data.open_count})
    </button>
    <button
      type="button"
      class="btn btn-sm"
      class:btn-primary={statusFilter === 'settled'}
      class:btn-outline-secondary={statusFilter !== 'settled'}
      aria-pressed={statusFilter === 'settled'}
      onclick={() => (statusFilter = 'settled')}
    >
      {t(lang, 'debts.filterSettled')} ({settledCount})
    </button>
  </div>

  {#if groups.length === 0}
    <div class="card card-compact border-0 shadow-sm">
      <div class="card-body py-5 text-center text-body-secondary small">
        {statusFilter === 'open' ? t(lang, 'debts.empty') : t(lang, 'debts.emptySettled')}
      </div>
    </div>
  {:else}
    <DebtPersonList {groups} {lang} {symbol} {decimals} {today} />
  {/if}
{/if}

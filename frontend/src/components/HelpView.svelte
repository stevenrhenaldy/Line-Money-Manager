<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, getCategories } from '../lib/api';
  import { t, translateCategory } from '../lib/i18n';
  import {
    TRANSACTION_TYPE_EXPENSE,
    TRANSACTION_TYPE_INCOME,
    type AuthUser,
    type Category,
  } from '../lib/types';

  interface Props {
    user: AuthUser;
    onUnauthorized: () => void;
  }

  interface QuickExample {
    input: string;
    isIncome: boolean;
    categoryKey: string;
    amount: string;
    note: string;
  }

  let { user, onUnauthorized }: Props = $props();

  const lang = $derived(user.language_code);

  let loading = $state(true);
  let loadError = $state('');
  let categories = $state<Category[]>([]);

  const expenseCategories = $derived(
    categories.filter((c) => c.type === TRANSACTION_TYPE_EXPENSE),
  );
  const incomeCategories = $derived(
    categories.filter((c) => c.type === TRANSACTION_TYPE_INCOME),
  );

  const examples: QuickExample[] = [
    {
      input: 'lunch 150 beef noodles',
      isIncome: false,
      categoryKey: 'food',
      amount: '150',
      note: 'beef noodles',
    },
    {
      input: 'coffee 12.50 oat latte',
      isIncome: false,
      categoryKey: 'food',
      amount: '12.50',
      note: 'oat latte',
    },
    {
      input: 'mrt 45',
      isIncome: false,
      categoryKey: 'transport',
      amount: '45',
      note: 'mrt',
    },
    {
      input: 'salary 45000 December',
      isIncome: true,
      categoryKey: 'salary',
      amount: '45000',
      note: 'December',
    },
  ];

  async function loadCategories(): Promise<void> {
    loading = true;
    loadError = '';
    try {
      categories = await getCategories();
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      loadError = err instanceof Error ? err.message : t(lang, 'help.loadError');
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    void loadCategories();
  });
</script>

<div class="d-flex align-items-center justify-content-between mb-3">
  <h1 class="h5 fw-semibold mb-0">{t(lang, 'help.title')}</h1>
  <a href="#/" class="btn btn-outline-secondary btn-sm">{t(lang, 'help.backToDashboard')}</a>
</div>

<div class="card card-compact border-0 shadow-sm mb-3">
  <div class="card-body p-3 p-sm-4">
    <h2 class="h6 fw-semibold mb-2">{t(lang, 'help.formatTitle')}</h2>
    <div class="bg-body-tertiary border rounded px-3 py-2 mb-2">
      <code class="fs-6 text-primary fw-semibold">{t(lang, 'help.formatPattern')}</code>
    </div>
    <p class="text-muted small mb-0">{t(lang, 'help.formatDesc')}</p>
  </div>
</div>

<div class="card card-compact border-0 shadow-sm mb-3">
  <div class="card-body p-3 p-sm-4">
    <h2 class="h6 fw-semibold mb-3">{t(lang, 'help.examplesTitle')}</h2>
    <div class="list-group list-group-flush">
      {#each examples as ex (ex.input)}
        <div class="list-group-item px-0 py-2">
          <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-1">
            <code class="bg-body-tertiary border rounded px-2 py-1 text-body fw-medium">{ex.input}</code>
            <span
              class="badge rounded-pill"
              class:text-bg-success={ex.isIncome}
              class:text-bg-danger={!ex.isIncome}
            >
              {t(lang, ex.isIncome ? 'help.exTypeIncome' : 'help.exTypeExpense')}
            </span>
          </div>
          <div class="d-flex flex-wrap gap-3 small text-muted">
            <span>
              {t(lang, 'help.exCategory')}:
              <strong class="text-body fw-medium">{translateCategory(lang, ex.categoryKey)}</strong>
            </span>
            <span>
              {t(lang, 'help.exAmount')}:
              <strong class="text-body fw-medium">{ex.amount}</strong>
            </span>
            <span>
              {t(lang, 'help.exNote')}:
              <strong class="text-body fw-medium">{ex.note}</strong>
            </span>
          </div>
        </div>
      {/each}
    </div>
  </div>
</div>

<div class="card card-compact border-0 shadow-sm mb-3">
  <div class="card-body p-3 p-sm-4">
    <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-2">
      <h2 class="h6 fw-semibold mb-0">{t(lang, 'help.aliasesTitle')}</h2>
      <a href="#/settings" class="btn btn-outline-primary btn-sm">
        {t(lang, 'help.manageAliasesBtn')}
      </a>
    </div>
    <p class="text-muted small mb-3">{t(lang, 'help.aliasesDesc')}</p>

    {#if loading}
      <div class="py-3 text-center text-muted small">
        <div class="spinner-border spinner-border-sm text-primary me-2" role="status">
          <span class="visually-hidden">{t(lang, 'help.loadingCategories')}</span>
        </div>
        <span>{t(lang, 'help.loadingCategories')}</span>
      </div>
    {:else if loadError}
      <div class="alert alert-danger d-flex align-items-center justify-content-between gap-2 mb-0" role="alert">
        <span class="small">{loadError}</span>
        <button type="button" class="btn btn-outline-danger btn-sm" onclick={() => loadCategories()}>
          {t(lang, 'dashboard.retry')}
        </button>
      </div>
    {:else}
      {#each [
        { labelKey: 'help.exTypeExpense', isIncome: false, items: expenseCategories },
        { labelKey: 'help.exTypeIncome', isIncome: true, items: incomeCategories },
      ] as group (group.labelKey)}
        {#if group.items.length > 0}
          <div class:mb-3={!group.isIncome}>
            <div class="small fw-semibold text-uppercase text-muted mb-2">
              {t(lang, group.labelKey)}
            </div>
            <div class="list-group list-group-flush">
              {#each group.items as cat (cat.id)}
                <div class="list-group-item px-0 py-2">
                  <div class="d-flex flex-wrap align-items-center gap-2">
                    <span
                      class="badge rounded-pill"
                      class:text-bg-success={group.isIncome}
                      class:text-bg-danger={!group.isIncome}
                    >
                      {t(lang, group.labelKey)}
                    </span>
                    <span class="fw-medium">{translateCategory(lang, cat.name)}</span>
                    {#if cat.user_id != null}
                      <span class="badge bg-body-secondary text-body border fw-normal">
                        {t(lang, 'help.customBadge')}
                      </span>
                    {/if}
                  </div>
                  {#if cat.aliases && cat.aliases.length > 0}
                    <div class="d-flex flex-wrap gap-1 mt-2">
                      {#each cat.aliases as alias (alias)}
                        <span class="badge rounded-pill bg-body-secondary text-body border fw-normal">
                          {alias}
                        </span>
                      {/each}
                    </div>
                  {/if}
                </div>
              {/each}
            </div>
          </div>
        {/if}
      {/each}
    {/if}
  </div>
</div>

<div class="card card-compact border-0 shadow-sm mb-3">
  <div class="card-body p-3 p-sm-4">
    <h2 class="h6 fw-semibold mb-3">{t(lang, 'help.commandsTitle')}</h2>
    <div class="list-group list-group-flush">
      <div class="list-group-item px-0 py-2">
        <div class="d-flex flex-wrap align-items-center gap-1 mb-1">
          <code class="bg-body-tertiary border rounded px-2 py-0 text-body">report</code>
          <span class="text-muted small">/</span>
          <code class="bg-body-tertiary border rounded px-2 py-0 text-body">summary</code>
          <span class="text-muted small">(<code>報表</code> / <code>laporan</code>)</span>
        </div>
        <div class="small text-muted">{t(lang, 'help.cmdReportDesc')}</div>
      </div>

      <div class="list-group-item px-0 py-2">
        <div class="mb-1">
          <code class="bg-body-tertiary border rounded px-2 py-0 text-body">!cancel</code>
        </div>
        <div class="small text-muted">{t(lang, 'help.cmdCancelDesc')}</div>
      </div>

      <div class="list-group-item px-0 py-2">
        <div class="mb-1">
          <code class="bg-body-tertiary border rounded px-2 py-0 text-body">help</code>
        </div>
        <div class="small text-muted">{t(lang, 'help.cmdHelpDesc')}</div>
      </div>

      <div class="list-group-item px-0 py-2">
        <div class="mb-1">
          <span class="badge text-bg-secondary">{t(lang, 'help.cmdUndoTitle')}</span>
        </div>
        <div class="small text-muted">{t(lang, 'help.cmdUndoDesc')}</div>
      </div>
    </div>
  </div>
</div>

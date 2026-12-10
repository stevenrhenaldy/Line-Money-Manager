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

<div class="flex items-center justify-between mb-4">
  <h1 class="text-lg font-semibold">{t(lang, 'help.title')}</h1>
  <a href="#/" class="btn btn-sm">{t(lang, 'help.backToDashboard')}</a>
</div>

<div class="card bg-base-100 shadow-sm mb-4">
  <div class="p-4 sm:p-6">
    <h2 class="text-base font-semibold mb-2">{t(lang, 'help.formatTitle')}</h2>
    <div class="bg-base-200 border border-base-300 rounded-field px-4 py-2 mb-2">
      <code class="font-mono text-base text-primary font-semibold">{t(lang, 'help.formatPattern')}</code>
    </div>
    <p class="text-sm text-base-content/60 mb-0">{t(lang, 'help.formatDesc')}</p>
  </div>
</div>

<div class="card bg-base-100 shadow-sm mb-4">
  <div class="p-4 sm:p-6">
    <h2 class="text-base font-semibold mb-4">{t(lang, 'help.examplesTitle')}</h2>
    <div class="flex flex-col">
      {#each examples as ex (ex.input)}
        <div class="px-0 py-2 border-b border-base-300 last:border-b-0">
          <div class="flex flex-wrap items-center justify-between gap-2 mb-1">
            <code class="font-mono text-sm bg-base-200 rounded px-1.5 py-0.5 font-medium">{ex.input}</code>
            <span
              class="badge badge-sm"
              class:badge-success={ex.isIncome}
              class:badge-error={!ex.isIncome}
            >
              {t(lang, ex.isIncome ? 'help.exTypeIncome' : 'help.exTypeExpense')}
            </span>
          </div>
          <div class="flex flex-wrap gap-4 text-sm text-base-content/60">
            <span>
              {t(lang, 'help.exCategory')}:
              <strong class="text-base-content font-medium">{translateCategory(lang, ex.categoryKey)}</strong>
            </span>
            <span>
              {t(lang, 'help.exAmount')}:
              <strong class="text-base-content font-medium">{ex.amount}</strong>
            </span>
            <span>
              {t(lang, 'help.exNote')}:
              <strong class="text-base-content font-medium">{ex.note}</strong>
            </span>
          </div>
        </div>
      {/each}
    </div>
  </div>
</div>

<div class="card bg-base-100 shadow-sm mb-4">
  <div class="p-4 sm:p-6">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-2">
      <h2 class="text-base font-semibold">{t(lang, 'help.aliasesTitle')}</h2>
      <a href="#/settings" class="btn btn-outline btn-primary btn-sm">
        {t(lang, 'help.manageAliasesBtn')}
      </a>
    </div>
    <p class="text-sm text-base-content/60 mb-4">{t(lang, 'help.aliasesDesc')}</p>

    {#if loading}
      <div class="py-4 text-center text-sm text-base-content/60 flex items-center justify-center gap-2">
        <span class="loading loading-spinner loading-sm text-primary" role="status">
          <span class="sr-only">{t(lang, 'help.loadingCategories')}</span>
        </span>
        <span>{t(lang, 'help.loadingCategories')}</span>
      </div>
    {:else if loadError}
      <div class="alert alert-error alert-soft flex items-center justify-between gap-2 mb-0" role="alert">
        <span class="text-sm">{loadError}</span>
        <button type="button" class="btn btn-outline btn-error btn-sm" onclick={() => loadCategories()}>
          {t(lang, 'dashboard.retry')}
        </button>
      </div>
    {:else}
      {#each [
        { labelKey: 'help.exTypeExpense', isIncome: false, items: expenseCategories },
        { labelKey: 'help.exTypeIncome', isIncome: true, items: incomeCategories },
      ] as group (group.labelKey)}
        {#if group.items.length > 0}
          <div class:mb-4={!group.isIncome}>
            <div class="text-sm font-semibold uppercase text-base-content/60 mb-2">
              {t(lang, group.labelKey)}
            </div>
            <div class="flex flex-col">
              {#each group.items as cat (cat.id)}
                <div class="px-0 py-2 border-b border-base-300 last:border-b-0">
                  <div class="flex flex-wrap items-center gap-2">
                    <span
                      class="badge badge-sm"
                      class:badge-success={group.isIncome}
                      class:badge-error={!group.isIncome}
                    >
                      {t(lang, group.labelKey)}
                    </span>
                    <span class="font-medium">{translateCategory(lang, cat.name)}</span>
                    {#if cat.user_id != null}
                      <span class="badge badge-sm badge-ghost font-normal">
                        {t(lang, 'help.customBadge')}
                      </span>
                    {/if}
                  </div>
                  {#if cat.aliases && cat.aliases.length > 0}
                    <div class="flex flex-wrap gap-1 mt-2">
                      {#each cat.aliases as alias (alias)}
                        <span class="badge badge-sm badge-ghost">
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

<div class="card bg-base-100 shadow-sm mb-4">
  <div class="p-4 sm:p-6">
    <h2 class="text-base font-semibold mb-4">{t(lang, 'help.commandsTitle')}</h2>
    <div class="flex flex-col">
      <div class="px-0 py-2 border-b border-base-300 last:border-b-0">
        <div class="flex flex-wrap items-center gap-1 mb-1">
          <code class="font-mono text-sm bg-base-200 rounded px-1.5 py-0.5">report</code>
          <span class="text-sm text-base-content/60">/</span>
          <code class="font-mono text-sm bg-base-200 rounded px-1.5 py-0.5">summary</code>
          <span class="text-sm text-base-content/60">(<code class="font-mono text-sm bg-base-200 rounded px-1.5 py-0.5">報表</code> / <code class="font-mono text-sm bg-base-200 rounded px-1.5 py-0.5">laporan</code>)</span>
        </div>
        <div class="text-sm text-base-content/60">{t(lang, 'help.cmdReportDesc')}</div>
      </div>

      <div class="px-0 py-2 border-b border-base-300 last:border-b-0">
        <div class="mb-1">
          <code class="font-mono text-sm bg-base-200 rounded px-1.5 py-0.5">!cancel</code>
        </div>
        <div class="text-sm text-base-content/60">{t(lang, 'help.cmdCancelDesc')}</div>
      </div>

      <div class="px-0 py-2 border-b border-base-300 last:border-b-0">
        <div class="mb-1">
          <code class="font-mono text-sm bg-base-200 rounded px-1.5 py-0.5">help</code>
        </div>
        <div class="text-sm text-base-content/60">{t(lang, 'help.cmdHelpDesc')}</div>
      </div>

      <div class="px-0 py-2 border-b border-base-300 last:border-b-0">
        <div class="mb-1">
          <span class="badge badge-neutral">{t(lang, 'help.cmdUndoTitle')}</span>
        </div>
        <div class="text-sm text-base-content/60">{t(lang, 'help.cmdUndoDesc')}</div>
      </div>
    </div>
  </div>
</div>

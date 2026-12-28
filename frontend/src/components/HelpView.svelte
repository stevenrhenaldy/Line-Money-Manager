<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, getCategories } from '../lib/api';
  import { t, translateCategory } from '../lib/i18n';
  import { settingsHref } from '../lib/settingsSections';
  import { TRASH_RETENTION_DAYS } from '../lib/notes';
  import {
    TRANSACTION_TRASH_DAYS,
    TRANSACTION_TYPE_EXPENSE,
    TRANSACTION_TYPE_INCOME,
    type AuthUser,
    type Category,
  } from '../lib/types';
  import AssistantsHelpCard from './help/AssistantsHelpCard.svelte';
  import PhotosHelpCard from './help/PhotosHelpCard.svelte';
  import SplitHelpCard from './help/SplitHelpCard.svelte';
  import SwipeHelpCard from './help/SwipeHelpCard.svelte';

  interface Props {
    user: AuthUser;
    onUnauthorized: () => void;
  }

  interface QuickExample {
    category: string;
    amount: string;
    note: string;
    isIncome: boolean;
    categoryKey: string;
    display: string;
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
      category: 'lunch',
      amount: '150',
      note: 'beef noodles',
      isIncome: false,
      categoryKey: 'food',
      display: '150',
    },
    {
      category: 'coffee',
      amount: '12.50',
      note: 'oat latte',
      isIncome: false,
      categoryKey: 'food',
      display: '12.50',
    },
    {
      category: 'mrt',
      amount: '45',
      note: '',
      isIncome: false,
      categoryKey: 'transport',
      display: '45',
    },
    {
      category: 'salary',
      amount: '45000',
      note: 'Dec',
      isIncome: true,
      categoryKey: 'salary',
      display: '45,000',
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
    <div class="flex flex-wrap items-center gap-1.5 mb-2">
      <span class="badge badge-primary badge-soft font-medium">{t(lang, 'help.slotCategory')}</span>
      <span class="badge badge-info badge-soft font-medium">{t(lang, 'help.exAmount')}</span>
      <span class="badge badge-ghost border border-dashed border-base-content/30 font-medium gap-1">
        {t(lang, 'help.exNote')}<span class="opacity-60 font-normal">· {t(lang, 'export.optional')}</span>
      </span>
    </div>
    <p class="text-sm text-base-content/60 mb-4">{t(lang, 'help.formatDesc')}</p>

    <h3 class="text-xs font-semibold uppercase tracking-wide text-base-content/50 mb-1">{t(lang, 'help.examplesTitle')}</h3>
    <div class="flex flex-col">
      {#each examples as ex (`${ex.category} ${ex.amount}`)}
        <div class="flex items-center gap-2 sm:gap-3 py-2 border-b border-base-300 last:border-b-0">
          <div class="flex min-w-0 items-baseline gap-1.5 whitespace-nowrap rounded-box rounded-bl-sm bg-base-200 px-3 py-1.5 text-sm tabular-nums">
            <span class="font-semibold text-primary">{ex.category}</span>
            <span class="font-semibold text-info">{ex.amount}</span>
            {#if ex.note}<span class="truncate text-base-content/60">{ex.note}</span>{/if}
          </div>
          <svg class="hidden sm:block size-4 shrink-0 text-base-content/30" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h14M13 6l6 6-6 6"/></svg>
          <div class="ms-auto flex shrink-0 items-baseline gap-2 whitespace-nowrap text-sm">
            <span class="text-base-content/70">{translateCategory(lang, ex.categoryKey)}</span>
            <span class="amount font-semibold" class:text-success={ex.isIncome} class:text-error={!ex.isIncome}>{ex.isIncome ? '+' : '−'}{ex.display}</span>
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
      <a href={settingsHref('categories')} class="btn btn-outline btn-primary btn-sm">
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
            <div class="flex items-center gap-2 text-xs font-semibold uppercase tracking-wide text-base-content/50 mb-1">
              <span class="size-2 rounded-full" class:bg-success={group.isIncome} class:bg-error={!group.isIncome}></span>
              {t(lang, group.labelKey)}
            </div>
            <div class="flex flex-col">
              {#each group.items as cat (cat.id)}
                <div class="flex flex-wrap items-center gap-1.5 py-2 border-b border-base-300 last:border-b-0">
                  <span class="badge badge-primary badge-soft font-medium">{translateCategory(lang, cat.name)}</span>
                  {#each cat.aliases ?? [] as alias (alias)}
                    <span class="badge badge-primary badge-soft badge-sm opacity-80">{alias}</span>
                  {/each}
                  {#if cat.user_id != null}<span class="badge badge-sm badge-ghost ms-auto">{t(lang, 'help.customBadge')}</span>{/if}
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
        <div class="flex flex-wrap items-center gap-1.5 mb-1">
          <code class="badge badge-ghost font-mono">report</code>
          <code class="badge badge-ghost font-mono">summary</code>
          <span class="text-xs text-base-content/50 ms-1">{t(lang, 'help.alsoWorks')}</span>
          <code class="badge badge-ghost badge-sm font-mono">報表</code>
          <code class="badge badge-ghost badge-sm font-mono">laporan</code>
        </div>
        <div class="text-sm text-base-content/60">{t(lang, 'help.cmdReportDesc')}</div>
      </div>

      <div class="px-0 py-2 border-b border-base-300 last:border-b-0">
        <div class="mb-1">
          <code class="badge badge-ghost font-mono">!cancel</code>
        </div>
        <div class="text-sm text-base-content/60">{t(lang, 'help.cmdCancelDesc')}</div>
      </div>

      <div class="px-0 py-2 border-b border-base-300 last:border-b-0">
        <div class="mb-1">
          <code class="badge badge-ghost font-mono">help</code>
        </div>
        <div class="text-sm text-base-content/60">{t(lang, 'help.cmdHelpDesc')}</div>
      </div>

      <div class="px-0 py-2 border-b border-base-300 last:border-b-0">
        <div class="mb-1">
          <span class="badge badge-outline gap-1"><svg class="size-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 14 4 9l5-5"/><path d="M4 9h10.5a5.5 5.5 0 0 1 0 11H11"/></svg>{t(lang, 'help.cmdUndoTitle')}</span>
        </div>
        <div class="text-sm text-base-content/60">{t(lang, 'help.cmdUndoDesc')}</div>
        <div class="text-sm text-base-content/60 mt-1">{t(lang, 'help.txTrashHint', { days: TRANSACTION_TRASH_DAYS })}</div>
      </div>
    </div>
  </div>
</div>

<SplitHelpCard {lang} />

{#if user.photos_enabled}
  <PhotosHelpCard {lang} />
{/if}

{#if user.assistants_enabled}
  <AssistantsHelpCard {lang} />
{/if}

<div class="card bg-base-100 shadow-sm mb-4">
  <div class="p-4 sm:p-6">
    <h2 class="text-base font-semibold mb-2">{t(lang, 'help.notesTitle')}</h2>
    <p class="text-sm text-base-content/60 mb-3">{t(lang, 'help.notesIntro')}</p>
    <div class="flex flex-wrap items-center gap-1.5 mb-3">
      <code class="badge badge-ghost font-mono">note ...</code>
      <code class="badge badge-ghost font-mono">catatan ...</code>
      <code class="badge badge-ghost font-mono">筆記 ...</code>
    </div>
    <p class="text-sm text-base-content/60 mb-1">{t(lang, 'help.notesTagHint')}</p>
    <p class="text-sm text-base-content/60">{t(lang, 'help.notesTrashHint', { days: TRASH_RETENTION_DAYS })}</p>
  </div>
</div>

<SwipeHelpCard {lang} />

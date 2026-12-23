<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, applyReview, getCategories, getReview, undoReview } from '../lib/api';
  import { formatDayMonth, formatNumber } from '../lib/format';
  import { t, translateCategory } from '../lib/i18n';
  import { quickCategories } from '../lib/review';
  import {
    TRANSACTION_TYPE_EXPENSE,
    type AuthUser,
    type Category,
    type ReviewGroup,
    type ReviewResponse,
    type ReviewUndo,
  } from '../lib/types';
  import ListSkeleton from './ListSkeleton.svelte';
  import CategoryPicker from './review/CategoryPicker.svelte';
  import ReviewStoreCard from './review/ReviewStoreCard.svelte';

  interface Props {
    user: AuthUser;
    onUnauthorized: () => void;
  }

  let { user, onUnauthorized }: Props = $props();

  const lang = $derived(user.language_code);

  let loading = $state(true);
  let loadError = $state('');
  let actionError = $state('');
  let data = $state<ReviewResponse | null>(null);
  let categories = $state<Category[]>([]);
  /** True while a choice is being saved, so it cannot be sent twice. */
  let busy = $state(false);
  /** The group the category picker is open for. */
  let picking = $state<ReviewGroup | null>(null);
  /** The last choice, which can still be taken back. */
  let last = $state<{ message: string; undo: ReviewUndo } | null>(null);

  const quick = $derived(quickCategories(categories));
  const stores = $derived(data?.groups.filter((g) => g.merchant !== '') ?? []);
  const unnamed = $derived(data?.groups.filter((g) => g.merchant === '') ?? []);

  function amount(value: number): string {
    return `${data?.currency_symbol ?? ''}${formatNumber(value, data?.currency_decimals ?? 0)}`;
  }

  function nameOf(group: ReviewGroup): string {
    return group.merchant || group.note || t(lang, 'review.noNote');
  }

  function handleError(err: unknown, fallbackKey: string): string {
    if (err instanceof ApiError && err.status === 401) {
      onUnauthorized();
      return '';
    }
    return err instanceof Error && err.message ? err.message : t(lang, fallbackKey);
  }

  async function load(): Promise<void> {
    loading = data === null;
    loadError = '';
    try {
      const [review, list] = await Promise.all([getReview(), getCategories(TRANSACTION_TYPE_EXPENSE)]);
      categories = list.filter((c) => c.id !== review.other_category_id);
      data = review;
    } catch (err) {
      loadError = handleError(err, 'review.loadError');
    } finally {
      loading = false;
    }
  }

  async function runAction(action: () => Promise<void>): Promise<void> {
    if (busy) {
      return;
    }
    busy = true;
    actionError = '';
    try {
      await action();
    } catch (err) {
      actionError = handleError(err, 'review.actionError');
    } finally {
      busy = false;
    }
  }

  /** Files a group under a category; null keeps it under "Other Expense" for good. */
  function choose(group: ReviewGroup, category: Category | null): void {
    picking = null;
    void runAction(async () => {
      const result = await applyReview(group.ids, category?.id ?? data?.other_category_id ?? '');
      last = { message: doneMessage(group, category, result.affected), undo: result.undo };
      if (data) {
        const groups = data.groups.filter((g) => g !== group);
        data = { ...data, groups, count: data.count - group.ids.length };
      }
    });
  }

  function doneMessage(group: ReviewGroup, category: Category | null, count: number): string {
    const name = nameOf(group);
    if (!category) {
      return group.merchant ? t(lang, 'review.kept', { name }) : t(lang, 'review.keptUnnamed');
    }
    const key = count === 1 ? 'review.doneOne' : 'review.done';
    return t(lang, key, { name, category: translateCategory(lang, category.name), count });
  }

  function undoLast(): void {
    void runAction(async () => {
      if (last) {
        await undoReview(last.undo);
        last = null;
        await load();
      }
    });
  }

  onMount(() => {
    void load();
  });
</script>

<div class="flex items-center justify-between gap-2">
  <h1 class="text-lg font-semibold">{t(lang, 'review.title')}</h1>
  <a href="#/" class="btn btn-sm btn-outline border-base-300">{t(lang, 'tx.back')}</a>
</div>
<p class="text-sm text-base-content/60 mt-1 mb-4">{t(lang, 'review.subtitle')}</p>

{#if actionError}
  <div class="alert alert-error alert-soft text-sm mb-4" role="alert">{actionError}</div>
{/if}

{#if loadError}
  <div class="alert alert-error alert-soft flex items-center justify-between gap-2 mb-4" role="alert">
    <span>{loadError}</span>
    <button type="button" class="btn btn-outline btn-error btn-sm" onclick={() => load()}>
      {t(lang, 'dashboard.retry')}
    </button>
  </div>
{/if}

{#if loading}
  <ListSkeleton {lang} variant="cards" />
{:else if data}
  <!-- The space at the end keeps the message with Undo from covering the last row. -->
  <div class="motion-fade" class:pb-24={last !== null}>
    {#if data.groups.length === 0}
      <div class="card bg-base-100 shadow-sm p-4 py-12 text-center text-base-content/60 text-sm">
        {t(lang, 'review.empty')}
      </div>
    {/if}

    {#if stores.length > 0}
      <ul class="flex flex-col gap-3 mb-4">
        {#each stores as group (group.ids[0])}
          <ReviewStoreCard
            {group}
            {lang}
            {quick}
            {busy}
            totalText={amount(group.total)}
            onPick={(category) => choose(group, category)}
            onMore={() => (picking = group)}
            onKeepAsOther={() => choose(group, null)}
          />
        {/each}
      </ul>
    {/if}

    {#if unnamed.length > 0}
      <h2 class="text-xs font-semibold text-base-content/60 mb-2">{t(lang, 'review.unnamed')}</h2>
      <ul class="card bg-base-100 shadow-sm divide-y divide-base-300">
        {#each unnamed as group (group.ids[0])}
          <li class="flex items-center gap-3 px-4 py-3">
            <div class="flex-1 min-w-0">
              <div class="text-sm font-medium truncate">{nameOf(group)}</div>
              <div class="text-xs text-base-content/60">{formatDayMonth(group.last_date, lang, 'short')}</div>
            </div>
            <span class="font-semibold text-sm amount">{amount(group.total)}</span>
            <button
              type="button"
              class="btn btn-sm btn-outline border-base-300 rounded-full"
              disabled={busy}
              onclick={() => (picking = group)}
            >
              {t(lang, 'review.choose')}
            </button>
          </li>
        {/each}
      </ul>
    {/if}
  </div>
{/if}

{#if last}
  <div class="fixed inset-x-4 bottom-4 z-20 mx-auto max-w-lg">
    <div class="alert bg-neutral text-neutral-content shadow-lg flex justify-between py-3" role="status">
      <span class="text-sm">{last.message}</span>
      <button type="button" class="btn btn-sm btn-ghost text-neutral-content hover:text-base-content" disabled={busy} onclick={undoLast}>
        {t(lang, 'notes.undo')}
      </button>
    </div>
  </div>
{/if}

{#if picking}
  {@const group = picking}
  <CategoryPicker
    {lang}
    {categories}
    subject={nameOf(group)}
    onPick={(category) => choose(group, category)}
    onKeepAsOther={() => choose(group, null)}
    onClose={() => (picking = null)}
  />
{/if}

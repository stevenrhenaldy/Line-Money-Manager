<script lang="ts">
  import { flip } from 'svelte/animate';
  import { untrack } from 'svelte';
  import {
    ApiError,
    deleteTransactionForever,
    emptyTransactionTrash,
    getTransactionTrash,
    restoreTransactions,
  } from '../lib/api';
  import { formatDayMonth, formatNumber } from '../lib/format';
  import { t, translateCategory } from '../lib/i18n';
  import { ICON } from '../lib/icons';
  import { motionMs } from '../lib/motion';
  import { trashCountdown } from '../lib/notes';
  import type { SwipeAction } from '../lib/swipe';
  import { toasts } from '../lib/toast.svelte';
  import {
    TRANSACTION_TRASH_DAYS,
    TRANSACTION_TYPE_INCOME,
    type AuthUser,
    type TrashedTransaction,
  } from '../lib/types';
  import ConfirmModal from './ConfirmModal.svelte';
  import ListSkeleton from './ListSkeleton.svelte';
  import SwipeRow from './SwipeRow.svelte';

  interface Props {
    user: AuthUser;
    onUnauthorized: () => void;
  }

  let { user, onUnauthorized }: Props = $props();

  const lang = $derived(user.language_code);

  let items = $state<TrashedTransaction[] | null>(null);
  let total = $state(0);
  let loadError = $state('');
  let busy = $state(false);
  /** What the confirmation is about: one transaction, or everything in Trash. */
  let confirming = $state<TrashedTransaction | 'all' | null>(null);

  function handleError(err: unknown, fallbackKey: string): string {
    if (err instanceof ApiError && err.status === 401) {
      onUnauthorized();
      return '';
    }
    return err instanceof Error && err.message ? err.message : t(lang, fallbackKey);
  }

  let loadSeq = 0;

  async function load(): Promise<void> {
    const seq = ++loadSeq;
    loadError = '';
    try {
      const res = await getTransactionTrash();
      if (seq === loadSeq) {
        items = res.items;
        total = res.total;
      }
    } catch (err) {
      if (seq === loadSeq) {
        loadError = handleError(err, 'trash.loadError');
      }
    }
  }

  // Load at first, and again when an Undo elsewhere changed what is in Trash.
  $effect(() => {
    void toasts.undoCount;
    untrack(() => void load());
  });

  async function run(action: () => Promise<string>): Promise<void> {
    if (busy) {
      return;
    }
    busy = true;
    try {
      toasts.show(await action());
      await load();
    } catch (err) {
      const message = handleError(err, 'trash.actionError');
      if (message) {
        toasts.showError(message);
      }
    } finally {
      busy = false;
      confirming = null;
    }
  }

  function restore(item: TrashedTransaction): void {
    void run(async () => {
      await restoreTransactions([item.id]);
      return t(lang, 'tx.restored');
    });
  }

  function confirmDelete(): void {
    const target = confirming;
    if (target === 'all') {
      void run(async () => {
        await emptyTransactionTrash();
        return t(lang, 'trash.emptied');
      });
    } else if (target) {
      void run(async () => {
        await deleteTransactionForever(target.id);
        return t(lang, 'trash.deletedForever');
      });
    }
  }

  function rowActions(item: TrashedTransaction): SwipeAction[] {
    return [
      {
        id: 'restore',
        label: t(lang, 'notes.restore'),
        tone: 'primary',
        icon: ICON.restore,
        onSelect: () => restore(item),
      },
      {
        id: 'deleteForever',
        label: t(lang, 'notes.deleteForever'),
        tone: 'error',
        icon: ICON.trash,
        onSelect: () => (confirming = item),
      },
    ];
  }
</script>

<div class="flex items-center justify-between gap-2">
  <h1 class="text-lg font-semibold">{t(lang, 'trash.title')}</h1>
  <a href="#/" class="btn btn-ghost btn-sm">{t(lang, 'tx.back')}</a>
</div>
<p class="text-sm text-base-content/60 mt-1 mb-4">{t(lang, 'trash.subtitle', { days: TRANSACTION_TRASH_DAYS })}</p>

{#if loadError}
  <div class="alert alert-error alert-soft flex items-center justify-between gap-2 mb-4" role="alert">
    <span>{loadError}</span>
    <button type="button" class="btn btn-outline btn-error btn-sm" onclick={() => load()}>
      {t(lang, 'dashboard.retry')}
    </button>
  </div>
{/if}

{#if items === null}
  {#if !loadError}
    <ListSkeleton {lang} variant="cards" />
  {/if}
{:else if items.length === 0}
  <div class="card bg-base-100 shadow-sm">
    <div class="p-4 py-12 text-center text-base-content/60 text-sm">{t(lang, 'trash.empty')}</div>
  </div>
{:else}
  <div class="flex items-center justify-between gap-2 mb-3">
    <span class="text-sm text-base-content/60">
      {total > items.length ? t(lang, 'trash.capped', { shown: items.length, total }) : ''}
    </span>
    <button type="button" class="btn btn-outline btn-error btn-sm" disabled={busy} onclick={() => (confirming = 'all')}>
      {t(lang, 'notes.emptyTrash')}
    </button>
  </div>

  <ul class="motion-fade flex flex-col gap-2" aria-label={t(lang, 'trash.title')} data-swipe-list>
    {#each items as item (item.id)}
      {@const isIncome = item.type === TRANSACTION_TYPE_INCOME}
      {@const countdown = trashCountdown(item.purge_at, new Date())}
      <li animate:flip={{ duration: motionMs() }}>
        <SwipeRow rightActions={rowActions(item)} moreLabel={t(lang, 'notes.moreActions')}>
          <div class="flex items-center justify-between gap-3 px-4 py-2.5 min-h-20 pointer-fine:pe-12">
            <div class="min-w-0 grow">
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="badge badge-sm" class:badge-success={isIncome} class:badge-neutral={!isIncome}>
                  {item.category_name ? translateCategory(lang, item.category_name) : t(lang, 'dashboard.uncategorized')}
                </span>
                <span class="text-xs text-base-content/60">{formatDayMonth(item.date, lang, 'short')}</span>
              </div>
              {#if item.note}
                <div class="text-sm truncate mt-1">{item.note}</div>
              {/if}
              <div class="text-xs text-error mt-0.5">{t(lang, countdown.key, { days: countdown.days })}</div>
              {#if item.debt_count > 0}
                <div class="text-xs text-base-content/60">{t(lang, 'trash.withDebts', { count: item.debt_count })}</div>
              {/if}
            </div>
            <div class="font-semibold amount shrink-0" class:text-success={isIncome} class:text-error={!isIncome}>
              {isIncome ? '+' : '-'}{item.currency_symbol}{formatNumber(item.amount, item.currency_decimals)}
            </div>
          </div>
        </SwipeRow>
      </li>
    {/each}
  </ul>
{/if}

<ConfirmModal
  open={confirming !== null}
  {lang}
  title={t(lang, confirming === 'all' ? 'notes.emptyTrashModalTitle' : 'trash.permanentTitle')}
  body={t(lang, confirming === 'all' ? 'trash.emptyConfirm' : 'trash.permanentConfirm')}
  confirmLabel={t(lang, confirming === 'all' ? 'notes.emptyTrash' : 'notes.deleteForever')}
  {busy}
  onCancel={() => (confirming = null)}
  onConfirm={confirmDelete}
/>

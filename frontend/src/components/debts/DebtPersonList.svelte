<script lang="ts">
  import { flip } from 'svelte/animate';
  import { describeDue, type DebtPersonGroup } from '../../lib/debts';
  import { formatNumber } from '../../lib/format';
  import { t } from '../../lib/i18n';
  import { ICON as SHARED_ICON } from '../../lib/icons';
  import { motionMs } from '../../lib/motion';
  import type { SwipeAction } from '../../lib/swipe';
  import type { DebtItem } from '../../lib/types';
  import SwipeRow from '../SwipeRow.svelte';

  interface Props {
    groups: DebtPersonGroup[];
    lang: string;
    symbol: string;
    decimals: number;
    today: string;
    /** Marks the rest of an IOU as paid. */
    onSettle: (debt: DebtItem) => void;
    /** Marks the rest of an IOU as paid and records it as an expense. */
    onCountAsExpense: (debt: DebtItem) => void;
    /** Takes back the latest payment of a settled IOU. */
    onReopen: (debt: DebtItem) => void;
  }

  let { groups, lang, symbol, decimals, today, onSettle, onCountAsExpense, onReopen }: Props = $props();

  /** 24 by 24 stroke icon paths for the swipe buttons. */
  const ICON = {
    settle: 'M5 12.5l4.5 4.5L19 7.5',
    expense: 'M6 3h12v18l-3-2-3 2-3-2-3 2zM9 8h6M9 12h6',
  } as const;

  function settleActions(debt: DebtItem): SwipeAction[] {
    if (debt.status === 'settled') {
      return debt.payments.length === 0
        ? []
        : [
            {
              id: 'reopen',
              label: t(lang, 'debts.reopen'),
              tone: 'primary',
              icon: SHARED_ICON.restore,
              onSelect: () => onReopen(debt),
            },
          ];
    }
    return [
      {
        id: 'settle',
        label: t(lang, 'debts.swipeSettle'),
        tone: 'primary',
        icon: ICON.settle,
        onSelect: () => onSettle(debt),
      },
    ];
  }

  function expenseActions(debt: DebtItem): SwipeAction[] {
    if (debt.status === 'settled') {
      return [];
    }
    return [
      {
        id: 'expense',
        label: t(lang, 'debts.swipeExpense'),
        tone: 'error',
        icon: ICON.expense,
        onSelect: () => onCountAsExpense(debt),
      },
    ];
  }
</script>

<!-- One heading per person, then a card per IOU: each row needs its own card to slide, as on the Notes page. -->
<div class="flex flex-col gap-5" data-swipe-list>
  {#each groups as group (group.key)}
    <section aria-label={group.counterparty} animate:flip={{ duration: motionMs() }}>
      <div class="flex flex-wrap items-center justify-between gap-2 px-1 mb-2">
        <h2 class="font-semibold text-sm truncate">{group.counterparty}</h2>
        <div class="flex items-center gap-4 text-sm">
          {#if group.owedToYou > 0}
            <span class="text-success font-medium amount">+{symbol}{formatNumber(group.owedToYou, decimals)}</span>
          {/if}
          {#if group.youOwe > 0}
            <span class="text-error font-medium amount">-{symbol}{formatNumber(group.youOwe, decimals)}</span>
          {/if}
        </div>
      </div>
      <ul class="flex flex-col gap-2">
        {#each group.items as debt (debt.id)}
          {@const isLent = debt.direction === 'lent'}
          {@const isSettled = debt.status === 'settled'}
          {@const due = describeDue(lang, debt, today)}
          <li animate:flip={{ duration: motionMs() }}>
            <SwipeRow
              leftActions={settleActions(debt)}
              rightActions={expenseActions(debt)}
              moreLabel={t(lang, 'notes.moreActions')}
            >
              <!-- Rows are tall enough for the swipe buttons and leave room for the ⋯ button shown with a mouse. -->
              <a
                href={`#/debts/${debt.id}`}
                class="flex items-center justify-between gap-2 rounded-box px-4 py-2.5 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary min-h-20 pointer-fine:pe-12"
              >
                <div class="min-w-0 grow overflow-hidden">
                  <div class="flex flex-wrap items-center gap-1">
                    <span
                      class="badge badge-sm badge-soft"
                      class:badge-success={isLent}
                      class:badge-error={!isLent}
                    >
                      {t(lang, isLent ? 'debts.badgeLent' : 'debts.badgeBorrowed')}
                    </span>
                    {#if due}
                      <span
                        class="badge badge-sm text-[0.7rem]"
                        class:badge-warning={due.overdue}
                        class:badge-ghost={!due.overdue}
                      >
                        {due.text}
                      </span>
                    {/if}
                    {#if debt.paid_amount > 0 && !isSettled}
                      <span class="badge badge-sm badge-ghost h-auto py-0.5 whitespace-normal text-start text-[0.7rem]">
                        {t(lang, 'debts.paidOf', {
                          paid: `${symbol}${formatNumber(debt.paid_amount, decimals)}`,
                          total: `${symbol}${formatNumber(debt.amount, decimals)}`,
                        })}
                      </span>
                    {/if}
                  </div>
                  {#if debt.note}
                    <div class="text-sm text-base-content/60 truncate mt-1">{debt.note}</div>
                  {/if}
                </div>

                <div
                  class="font-semibold amount shrink-0"
                  class:text-success={isLent && !isSettled}
                  class:text-error={!isLent && !isSettled}
                  class:text-base-content={isSettled}
                  class:opacity-60={isSettled}
                >
                  {isLent ? '+' : '-'}{symbol}{formatNumber(isSettled ? debt.amount : debt.remaining, decimals)}
                </div>
              </a>
            </SwipeRow>
          </li>
        {/each}
      </ul>
    </section>
  {/each}
</div>

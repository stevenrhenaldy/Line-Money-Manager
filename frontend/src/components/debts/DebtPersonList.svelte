<script lang="ts">
  import { describeDue, type DebtPersonGroup } from '../../lib/debts';
  import { formatNumber } from '../../lib/format';
  import { t } from '../../lib/i18n';

  interface Props {
    groups: DebtPersonGroup[];
    lang: string;
    symbol: string;
    decimals: number;
    today: string;
  }

  let { groups, lang, symbol, decimals, today }: Props = $props();
</script>

<!-- Same card-per-group layout as the Dashboard's per-day transaction list. -->
<div class="flex flex-col gap-4">
  {#each groups as group (group.key)}
    <div class="card bg-base-100 shadow-sm overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-2 px-4 py-2 bg-base-200 border-b border-base-300">
        <span class="font-semibold text-sm truncate">{group.counterparty}</span>
        <div class="flex items-center gap-4 text-sm">
          {#if group.owedToYou > 0}
            <span class="text-success font-medium amount">+{symbol}{formatNumber(group.owedToYou, decimals)}</span>
          {/if}
          {#if group.youOwe > 0}
            <span class="text-error font-medium amount">-{symbol}{formatNumber(group.youOwe, decimals)}</span>
          {/if}
        </div>
      </div>
      <div class="flex flex-col">
        {#each group.items as debt (debt.id)}
          {@const isLent = debt.direction === 'lent'}
          {@const isSettled = debt.status === 'settled'}
          {@const due = describeDue(lang, debt, today)}
          <a
            href={`#/debts/${debt.id}`}
            class="flex w-full items-center justify-between gap-2 px-4 py-2 border-b border-base-300 last:border-b-0 bg-base-100 text-base-content text-start no-underline cursor-pointer hover:bg-base-200 active:bg-base-300 transition-colors"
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
                    class="badge badge-sm"
                    class:badge-warning={due.overdue}
                    class:badge-ghost={!due.overdue}
                    style="font-size: 0.7rem;"
                  >
                    {due.text}
                  </span>
                {/if}
                {#if debt.paid_amount > 0 && !isSettled}
                  <span class="badge badge-sm badge-ghost" style="font-size: 0.7rem;">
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
        {/each}
      </div>
    </div>
  {/each}
</div>

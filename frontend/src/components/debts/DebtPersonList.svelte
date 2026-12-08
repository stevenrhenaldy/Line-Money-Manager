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
<div class="d-flex flex-column gap-3">
  {#each groups as group (group.key)}
    <div class="card card-compact border-0 shadow-sm overflow-hidden">
      <div class="card-header bg-body-tertiary border-bottom py-2 px-3 d-flex flex-wrap align-items-center justify-content-between gap-2">
        <span class="fw-semibold small text-truncate">{group.counterparty}</span>
        <div class="d-flex align-items-center gap-3 small">
          {#if group.owedToYou > 0}
            <span class="text-success fw-medium">+{symbol}{formatNumber(group.owedToYou, decimals)}</span>
          {/if}
          {#if group.youOwe > 0}
            <span class="text-danger fw-medium">-{symbol}{formatNumber(group.youOwe, decimals)}</span>
          {/if}
        </div>
      </div>
      <div class="list-group list-group-flush">
        {#each group.items as debt (debt.id)}
          {@const isLent = debt.direction === 'lent'}
          {@const isSettled = debt.status === 'settled'}
          {@const due = describeDue(lang, debt, today)}
          <a
            href={`#/debts/${debt.id}`}
            class="list-group-item list-group-item-action bg-body text-body tx-row px-3 py-2 d-flex align-items-center justify-content-between gap-2 text-start"
          >
            <div class="min-w-0 flex-grow-1 overflow-hidden">
              <div class="d-flex flex-wrap align-items-center gap-1">
                <span
                  class="badge rounded-pill"
                  class:text-bg-success={isLent}
                  class:text-bg-secondary={!isLent}
                >
                  {t(lang, isLent ? 'debts.badgeLent' : 'debts.badgeBorrowed')}
                </span>
                {#if due}
                  <span
                    class="badge rounded-pill"
                    class:text-bg-warning={due.overdue}
                    class:bg-body-secondary={!due.overdue}
                    class:text-body-secondary={!due.overdue}
                    style="font-size: 0.7rem;"
                  >
                    {due.text}
                  </span>
                {/if}
                {#if debt.paid_amount > 0 && !isSettled}
                  <span class="badge rounded-pill bg-body-secondary text-body-secondary" style="font-size: 0.7rem;">
                    {t(lang, 'debts.paidOf', {
                      paid: `${symbol}${formatNumber(debt.paid_amount, decimals)}`,
                      total: `${symbol}${formatNumber(debt.amount, decimals)}`,
                    })}
                  </span>
                {/if}
              </div>
              {#if debt.note}
                <div class="small text-body-secondary text-truncate mt-1">{debt.note}</div>
              {/if}
            </div>

            <div
              class="fw-semibold text-nowrap flex-shrink-0"
              class:text-success={isLent && !isSettled}
              class:text-danger={!isLent && !isSettled}
              class:text-body-secondary={isSettled}
            >
              {isLent ? '+' : '-'}{symbol}{formatNumber(isSettled ? debt.amount : debt.remaining, decimals)}
            </div>
          </a>
        {/each}
      </div>
    </div>
  {/each}
</div>

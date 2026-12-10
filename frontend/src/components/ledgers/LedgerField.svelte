<script lang="ts">
  import { t } from '../../lib/i18n';
  import { ledgerLabel } from '../../lib/ledgers';
  import type { LedgerItem } from '../../lib/types';

  interface Props {
    lang: string;
    ledgers: LedgerItem[];
    /** The ledger the transaction is in now; it stays listed even if archived. */
    originalId: number;
    value: number;
    disabled?: boolean;
  }

  let { lang, ledgers, originalId, value = $bindable(), disabled = false }: Props = $props();

  const choices = $derived(ledgers.filter((l) => !l.archived || l.id === originalId));
  const target = $derived(value !== originalId ? ledgers.find((l) => l.id === value) : undefined);
</script>

<div class="mb-4">
  <label for="tx-ledger" class="block text-sm font-medium mb-1.5">{t(lang, 'tx.ledger')}</label>
  <select id="tx-ledger" class="select w-full" bind:value {disabled}>
    {#each choices as ledger (ledger.id)}
      <option value={ledger.id}>
        {ledgerLabel(lang, ledger.display_name)}{ledger.display_name !== ledger.currency_code
          ? ` (${ledger.currency_code})`
          : ''}
      </option>
    {/each}
  </select>
  {#if target}
    <div class="block text-xs text-base-content/60 mt-1">
      {t(lang, 'tx.ledgerMoveHint', { name: ledgerLabel(lang, target.display_name) })}
    </div>
  {/if}
</div>

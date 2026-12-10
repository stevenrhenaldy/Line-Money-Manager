<script lang="ts">
  import { t } from '../../lib/i18n';
  import type { Currency } from '../../lib/types';

  interface Props {
    lang: string;
    id: string;
    /** The ledger's currency; one without cents needs no checkbox. */
    currency: Currency | undefined;
    checked: boolean;
    disabled?: boolean;
  }

  let { lang, id, currency, checked = $bindable(), disabled = false }: Props = $props();

  const noCents = $derived(currency?.decimals === 0);
</script>

<div>
  <label class="flex items-center justify-between gap-3 cursor-pointer" for={id}>
    <span class="text-sm">{t(lang, 'ledgers.hideCents')}</span>
    {#if noCents}
      <input {id} class="toggle toggle-sm toggle-primary" type="checkbox" checked disabled />
    {:else}
      <input {id} class="toggle toggle-sm toggle-primary" type="checkbox" bind:checked {disabled} />
    {/if}
  </label>
  <div class="block text-xs text-base-content/60 mt-1">
    {noCents ? t(lang, 'ledgers.noCentsHint', { code: currency?.code ?? '' }) : t(lang, 'ledgers.hideCentsHint')}
  </div>
</div>

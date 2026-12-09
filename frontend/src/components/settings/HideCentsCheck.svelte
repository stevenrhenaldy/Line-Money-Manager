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

<div class="form-check mb-0">
  {#if noCents}
    <input {id} class="form-check-input" type="checkbox" checked disabled />
  {:else}
    <input {id} class="form-check-input" type="checkbox" bind:checked {disabled} />
  {/if}
  <label class="form-check-label small" for={id}>{t(lang, 'ledgers.hideCents')}</label>
  <div class="form-text small mt-0">
    {noCents ? t(lang, 'ledgers.noCentsHint', { code: currency?.code ?? '' }) : t(lang, 'ledgers.hideCentsHint')}
  </div>
</div>

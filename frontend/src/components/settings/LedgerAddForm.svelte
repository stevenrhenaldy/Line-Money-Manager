<script lang="ts">
  import { t } from '../../lib/i18n';
  import { LEDGER_NAME_MAX, MAX_LEDGERS } from '../../lib/ledgers';
  import type { CreateLedgerPayload, Currency } from '../../lib/types';
  import HideCentsCheck from './HideCentsCheck.svelte';

  interface Props {
    lang: string;
    currencies: Currency[];
    /** True when no more ledgers can be added. */
    disabled: boolean;
    /** Creates the ledger; resolves true on success so the form can reset. */
    onAdd: (payload: CreateLedgerPayload) => Promise<boolean>;
  }

  let { lang, currencies, disabled, onAdd }: Props = $props();

  let name = $state('');
  let currencyId = $state<number | ''>('');
  let hideCents = $state(false);
  let adding = $state(false);

  const currency = $derived(currencies.find((c) => c.id === currencyId));

  $effect(() => {
    if (currencyId === '' && currencies.length > 0) {
      currencyId = currencies[0].id;
    }
  });

  async function handleSubmit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (currencyId === '') {
      return;
    }
    adding = true;
    const ok = await onAdd({ name: name.trim(), currency_id: currencyId, hide_cents: hideCents });
    adding = false;
    if (ok) {
      name = '';
      hideCents = false;
    }
  }
</script>

<form onsubmit={handleSubmit} class="grid grid-cols-12 gap-2 items-end">
  <div class="col-span-12 sm:col-span-6">
    <label for="ledger-new-name" class="block text-xs font-medium mb-1">{t(lang, 'ledgers.nameLabel')}</label>
    <input
      id="ledger-new-name"
      type="text"
      class="input input-sm w-full"
      maxlength={LEDGER_NAME_MAX}
      placeholder={t(lang, 'ledgers.namePlaceholder')}
      bind:value={name}
      disabled={adding || disabled}
    />
  </div>
  <div class="col-span-12 sm:col-span-6">
    <label for="ledger-new-currency" class="block text-xs font-medium mb-1">
      {t(lang, 'ledgers.currencyLabel')}
    </label>
    <select
      id="ledger-new-currency"
      class="select select-sm w-full"
      bind:value={currencyId}
      disabled={adding || disabled}
    >
      {#each currencies as c (c.id)}
        <option value={c.id}>{c.code} — {c.name} ({c.symbol})</option>
      {/each}
    </select>
  </div>
  <div class="col-span-12">
    <button type="submit" class="btn btn-primary btn-sm w-full" disabled={adding || disabled}>
      {adding ? t(lang, 'ledgers.adding') : t(lang, 'ledgers.add')}
    </button>
  </div>
  <div class="col-span-12">
    <HideCentsCheck
      {lang}
      id="ledger-new-hide-cents"
      {currency}
      bind:checked={hideCents}
      disabled={adding || disabled}
    />
  </div>
  <div class="col-span-12">
    <span class="block text-xs text-base-content/60">
      {t(lang, 'ledgers.nameHint')}
      {t(lang, 'ledgers.limitHint', { max: MAX_LEDGERS })}
    </span>
  </div>
</form>

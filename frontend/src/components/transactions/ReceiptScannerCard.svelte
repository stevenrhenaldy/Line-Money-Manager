<script lang="ts">
  import { ApiError, scanReceipt } from '../../lib/api';
  import { t } from '../../lib/i18n';
  import type { ReceiptScanResult } from '../../lib/types';

  interface Props {
    lang: string;
    onUnauthorized: () => void;
    onScanned: (result: ReceiptScanResult, photo: File) => void;
  }

  let { lang, onUnauthorized, onScanned }: Props = $props();

  const maxReceiptBytes = 8 * 1024 * 1024;

  let fileInput: HTMLInputElement | undefined = $state();
  let scanning = $state(false);
  let errorMsg = $state('');
  let lastResult = $state<ReceiptScanResult | null>(null);

  async function handleFileChange(event: Event): Promise<void> {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) {
      return;
    }

    errorMsg = '';
    if (file.size > maxReceiptBytes) {
      errorMsg = t(lang, 'tx.scanReceiptTooLarge');
      return;
    }

    scanning = true;
    try {
      const result = await scanReceipt(file);
      lastResult = result;
      onScanned(result, file);
    } catch (err) {
      lastResult = null;
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      errorMsg = err instanceof Error && err.message ? err.message : t(lang, 'tx.scanReceiptFailed');
    } finally {
      scanning = false;
    }
  }
</script>

<div class="mb-4 p-3 rounded-box border border-base-300 bg-base-200">
  <div class="flex flex-wrap items-center justify-between gap-2">
    <div>
      <div class="text-sm font-medium">{t(lang, 'tx.scanReceiptTitle')}</div>
      <div class="text-xs text-base-content/60">{t(lang, 'tx.scanReceiptHint')}</div>
    </div>
    <div>
      <input
        bind:this={fileInput}
        type="file"
        accept="image/*"
        class="hidden"
        onchange={handleFileChange}
        disabled={scanning}
      />
      <button
        type="button"
        class="btn btn-outline btn-primary btn-sm"
        onclick={() => fileInput?.click()}
        disabled={scanning}
      >
        {#if scanning}
          <span class="loading loading-spinner loading-sm me-1" role="status" aria-hidden="true"></span>
          {t(lang, 'tx.scanningReceipt')}
        {:else}
          {t(lang, 'tx.scanReceiptBtn')}
        {/if}
      </button>
    </div>
  </div>

  {#if errorMsg}
    <div class="alert alert-error alert-soft py-2 px-3 mt-2 mb-0 text-sm" role="alert">
      {errorMsg}
    </div>
  {/if}

  {#if lastResult}
    <div class="alert alert-success alert-soft py-2 px-3 mt-2 mb-0 text-sm" role="status">
      <div class="flex flex-wrap items-center gap-2">
        <span>{t(lang, 'tx.scanReceiptSuccess')}</span>
        <span class="badge badge-ghost border border-base-300">
          {lastResult.source === 'taiwan_qr'
            ? t(lang, 'tx.scanReceiptSourceQR')
            : t(lang, 'tx.scanReceiptSourceOCR')}
        </span>
        {#if lastResult.invoice_number}
          <span class="badge badge-neutral">
            {t(lang, 'tx.invoiceNumberBadge', { invoice: lastResult.invoice_number })}
          </span>
        {/if}
      </div>
    </div>

    {#if lastResult.duplicate_of_date && lastResult.invoice_number}
      <div class="alert alert-warning alert-soft py-2 px-3 mt-2 mb-0 text-sm" role="alert">
        {t(lang, 'tx.scanReceiptDuplicate', {
          invoice: lastResult.invoice_number,
          date: lastResult.duplicate_of_date,
        })}
      </div>
    {/if}
  {/if}
</div>

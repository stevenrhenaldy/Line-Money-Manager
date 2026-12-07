<script lang="ts">
  import { ApiError, scanReceipt } from '../../lib/api';
  import { t } from '../../lib/i18n';
  import type { ReceiptScanResult } from '../../lib/types';

  interface Props {
    lang: string;
    onUnauthorized: () => void;
    onScanned: (result: ReceiptScanResult) => void;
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
      onScanned(result);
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

<div class="mb-3 p-3 rounded-3 border bg-body-tertiary">
  <div class="d-flex flex-wrap align-items-center justify-content-between gap-2">
    <div>
      <div class="fw-medium small">{t(lang, 'tx.scanReceiptTitle')}</div>
      <div class="text-muted" style="font-size: 0.78rem;">{t(lang, 'tx.scanReceiptHint')}</div>
    </div>
    <div>
      <input
        bind:this={fileInput}
        type="file"
        accept="image/*"
        class="d-none"
        onchange={handleFileChange}
        disabled={scanning}
      />
      <button
        type="button"
        class="btn btn-outline-primary btn-sm"
        onclick={() => fileInput?.click()}
        disabled={scanning}
      >
        {#if scanning}
          <span class="spinner-border spinner-border-sm me-1" role="status" aria-hidden="true"></span>
          {t(lang, 'tx.scanningReceipt')}
        {:else}
          {t(lang, 'tx.scanReceiptBtn')}
        {/if}
      </button>
    </div>
  </div>

  {#if errorMsg}
    <div class="alert alert-danger py-2 px-3 mt-2 mb-0 small" role="alert">
      {errorMsg}
    </div>
  {/if}

  {#if lastResult}
    <div class="alert alert-success py-2 px-3 mt-2 mb-0 small" role="status">
      <div class="d-flex flex-wrap align-items-center gap-2">
        <span>{t(lang, 'tx.scanReceiptSuccess')}</span>
        <span class="badge text-bg-light border">
          {lastResult.source === 'taiwan_qr'
            ? t(lang, 'tx.scanReceiptSourceQR')
            : t(lang, 'tx.scanReceiptSourceOCR')}
        </span>
        {#if lastResult.invoice_number}
          <span class="badge text-bg-secondary">
            {t(lang, 'tx.invoiceNumberBadge', { invoice: lastResult.invoice_number })}
          </span>
        {/if}
      </div>
    </div>

    {#if lastResult.duplicate_of_date && lastResult.invoice_number}
      <div class="alert alert-warning py-2 px-3 mt-2 mb-0 small" role="alert">
        {t(lang, 'tx.scanReceiptDuplicate', {
          invoice: lastResult.invoice_number,
          date: lastResult.duplicate_of_date,
        })}
      </div>
    {/if}
  {/if}
</div>

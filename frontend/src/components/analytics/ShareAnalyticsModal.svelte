<script lang="ts">
  import {
    buildAnalyticsFlexPayload,
    renderAnalyticsCardDataUrl,
  } from '../../lib/analyticsCard';
  import { t } from '../../lib/i18n';
  import { canShareTargetPicker, shareFlexMessage } from '../../lib/liff';
  import { getResolvedTheme } from '../../lib/theme';
  import type { AnalyticsResponse } from '../../lib/types';

  interface Props {
    open: boolean;
    analyticsData: AnalyticsResponse | null;
    year: number;
    month: number;
    lang: string;
    displayName: string;
    onClose: () => void;
  }

  let { open, analyticsData, year, month, lang, displayName, onClose }: Props = $props();

  let cardPreviewUrl = $state('');
  let shareFeedback = $state<{ type: 'success' | 'info' | 'danger'; message: string } | null>(null);
  let sharingBusy = $state(false);

  $effect(() => {
    if (open && analyticsData) {
      cardPreviewUrl = renderAnalyticsCardDataUrl(
        analyticsData,
        lang,
        displayName,
        getResolvedTheme(),
      );
      shareFeedback = null;
    }
  });

  function downloadCardPng(): void {
    if (!cardPreviewUrl) {
      return;
    }
    const link = document.createElement('a');
    link.href = cardPreviewUrl;
    link.download = `analytics-${year}-${String(month).padStart(2, '0')}.png`;
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
  }

  async function handleShareCard(): Promise<void> {
    if (!analyticsData || sharingBusy) {
      return;
    }
    sharingBusy = true;
    shareFeedback = null;
    try {
      const { altText, contents, fallbackText } = buildAnalyticsFlexPayload(
        analyticsData,
        lang,
        displayName,
      );
      const outcome = await shareFlexMessage(altText, contents, fallbackText);
      if (outcome === 'shared') {
        shareFeedback = { type: 'success', message: t(lang, 'analytics.cardShared') };
      } else if (outcome === 'copied') {
        shareFeedback = { type: 'success', message: t(lang, 'analytics.cardCopied') };
      } else {
        shareFeedback = { type: 'info', message: t(lang, 'liff.actionFailed') };
      }
    } catch {
      shareFeedback = { type: 'danger', message: t(lang, 'liff.actionFailed') };
    } finally {
      sharingBusy = false;
    }
  }
</script>

<svelte:window
  onkeydown={(e) => {
    if (open && e.key === 'Escape') {
      onClose();
    }
  }}
/>

{#if open}
  <div class="modal-backdrop fade show"></div>
  <div
    id="share-card-modal"
    class="modal fade show d-block"
    tabindex="-1"
    role="dialog"
    aria-modal="true"
    aria-labelledby="shareCardModalTitle"
    onclick={(e) => {
      if (e.target === e.currentTarget) {
        onClose();
      }
    }}
    onkeydown={(e) => {
      if (e.key === 'Escape') {
        onClose();
      }
    }}
  >
    <div class="modal-dialog modal-dialog-centered">
      <div class="modal-content">
        <div class="modal-header">
          <h2 class="modal-title fs-5" id="shareCardModalTitle">
            {t(lang, 'analytics.shareCardTitle')}
          </h2>
          <button
            type="button"
            class="btn-close"
            aria-label={t(lang, 'tx.close')}
            onclick={onClose}
          ></button>
        </div>
        <div class="modal-body">
          <img
            src={cardPreviewUrl}
            alt={t(lang, 'analytics.shareCardTitle')}
            class="img-fluid rounded-3 border shadow-sm w-100"
          />
          {#if shareFeedback}
            <div class="alert alert-{shareFeedback.type} py-2 px-3 small mt-3 mb-0" role="alert">
              {shareFeedback.message}
            </div>
          {/if}
        </div>
        <div class="modal-footer">
          <button
            id="download-card-png-btn"
            type="button"
            class="btn btn-outline-secondary btn-sm"
            disabled={!cardPreviewUrl}
            onclick={downloadCardPng}
          >
            {t(lang, 'analytics.downloadPng')}
          </button>
          <button
            id="share-card-line-btn"
            type="button"
            class="btn btn-primary btn-sm"
            disabled={sharingBusy || !analyticsData}
            onclick={handleShareCard}
          >
            {#if sharingBusy}
              <span class="spinner-border spinner-border-sm me-1" role="status" aria-hidden="true"></span>
            {/if}
            {canShareTargetPicker()
              ? t(lang, 'analytics.shareToLine')
              : t(lang, 'analytics.copySummary')}
          </button>
        </div>
      </div>
    </div>
  </div>
{/if}

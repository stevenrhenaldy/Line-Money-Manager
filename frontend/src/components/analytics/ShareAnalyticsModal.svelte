<script lang="ts">
  import {
    buildAnalyticsFlexPayload,
    loadShareCardLogo,
    renderAnalyticsCardDataUrl,
  } from '../../lib/analyticsCard';
  import { t } from '../../lib/i18n';
  import { canShareTargetPicker, shareFlexMessage } from '../../lib/liff.svelte';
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

  // Loaded once per modal instance; null when the logo is unavailable.
  const logoPromise = loadShareCardLogo();

  $effect(() => {
    if (open && analyticsData) {
      const data = analyticsData;
      const cardLang = lang;
      const name = displayName;
      const theme = getResolvedTheme();
      let stale = false;
      shareFeedback = null;
      void logoPromise.then((logo) => {
        if (!stale) {
          cardPreviewUrl = renderAnalyticsCardDataUrl(data, cardLang, name, theme, logo);
        }
      });
      return () => {
        stale = true;
      };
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
  <div
    id="share-card-modal"
    class="modal modal-open modal-bottom sm:modal-middle"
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
    <div class="modal-box">
      <div class="flex items-center justify-between gap-2 mb-3">
        <h2 class="text-lg font-semibold" id="shareCardModalTitle">
          {t(lang, 'analytics.shareCardTitle')}
        </h2>
        <button
          type="button"
          class="btn btn-ghost btn-circle text-lg"
          aria-label={t(lang, 'tx.close')}
          onclick={onClose}
        >✕</button>
      </div>
      <div>
        <img
          src={cardPreviewUrl}
          alt={t(lang, 'analytics.shareCardTitle')}
          class="max-w-full h-auto w-full rounded-box border border-base-300 shadow-sm"
        />
        {#if shareFeedback}
          <div
            class="alert alert-soft py-2 px-3 text-sm mt-4 mb-0 {shareFeedback.type === 'success'
              ? 'alert-success'
              : shareFeedback.type === 'info'
                ? 'alert-info'
                : 'alert-error'}"
            role="alert"
          >
            {shareFeedback.message}
          </div>
        {/if}
      </div>
      <div class="modal-action">
        <button
          id="download-card-png-btn"
          type="button"
          class="btn btn-sm"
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
            <span class="loading loading-spinner loading-sm me-1" role="status" aria-hidden="true"></span>
          {/if}
          {canShareTargetPicker()
            ? t(lang, 'analytics.shareToLine')
            : t(lang, 'analytics.copySummary')}
        </button>
      </div>
    </div>
  </div>
{/if}

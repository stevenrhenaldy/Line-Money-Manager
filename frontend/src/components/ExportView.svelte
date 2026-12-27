<script lang="ts">
  import { ApiError, downloadExport, exportTransactions } from '../lib/api';
  import { t } from '../lib/i18n';
  import { isLineAppBrowser } from '../lib/liff.svelte';
  import { EDIT_EMAIL_HREF } from '../lib/settingsSections';
  import type { AuthUser, ExportFormat, ExportPayload } from '../lib/types';

  interface Props {
    user: AuthUser;
    onUnauthorized: () => void;
  }

  let { user, onUnauthorized }: Props = $props();

  const langCode = $derived(user.language_code);
  /** LINE's built-in browser cannot save files, so only email works there. */
  const canDownload = !isLineAppBrowser();

  let startDate = $state('');
  let endDate = $state('');
  let tagFilter = $state('');
  let format = $state<ExportFormat>('xlsx');
  let submitting = $state(false);
  let downloading = $state(false);
  let successMessage = $state('');
  let errorMessage = $state('');

  function validateDateRange(): boolean {
    if (startDate && endDate && startDate > endDate) {
      errorMessage = t(langCode, 'export.valDateRange');
      return false;
    }
    return true;
  }

  async function handleDownload(): Promise<void> {
    successMessage = '';
    errorMessage = '';

    if (!validateDateRange()) {
      return;
    }

    downloading = true;
    try {
      const cleanTag = tagFilter.trim().replace(/^#+/, '');
      await downloadExport(startDate || undefined, endDate || undefined, format, cleanTag || undefined);
      successMessage = t(langCode, 'export.downloadSuccess');
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      errorMessage =
        err instanceof Error ? err.message : t(langCode, 'export.downloadError');
    } finally {
      downloading = false;
    }
  }

  async function handleSubmit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    successMessage = '';
    errorMessage = '';

    if (!validateDateRange()) {
      return;
    }

    const payload: ExportPayload = { format };
    if (startDate) {
      payload.start_date = startDate;
    }
    if (endDate) {
      payload.end_date = endDate;
    }
    const cleanTag = tagFilter.trim().replace(/^#+/, '');
    if (cleanTag) {
      payload.tag = cleanTag;
    }

    submitting = true;
    try {
      await exportTransactions(payload);
      successMessage = t(langCode, 'export.emailSuccess', { email: user.email ?? '' });
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      errorMessage =
        err instanceof Error ? err.message : t(langCode, 'export.emailError');
    } finally {
      submitting = false;
    }
  }
</script>

<div class="flex items-center justify-between mb-4">
  <h1 class="text-lg font-semibold">{t(langCode, 'export.title')}</h1>
  <a href="#/" class="btn btn-sm">{t(langCode, 'export.back')}</a>
</div>

<div class="card bg-base-100 shadow-sm">
  <div class="p-4 sm:p-6">
    <p class="text-sm text-base-content/60 mb-4">
      {t(langCode, canDownload ? 'export.description' : 'export.descriptionEmailOnly')}
    </p>

    {#if successMessage}
      <div class="alert alert-success alert-soft mb-4" role="alert">
        <span>{successMessage}</span>
        <button
          type="button"
          class="btn btn-sm btn-ghost btn-circle"
          aria-label={t(langCode, 'export.close')}
          onclick={() => (successMessage = '')}
        >✕</button>
      </div>
    {/if}

    {#if errorMessage}
      <div class="alert alert-error alert-soft mb-4" role="alert">
        <span>{errorMessage}</span>
        <button
          type="button"
          class="btn btn-sm btn-ghost btn-circle"
          aria-label={t(langCode, 'export.close')}
          onclick={() => (errorMessage = '')}
        >✕</button>
      </div>
    {/if}

    <form onsubmit={handleSubmit} novalidate>
      <div class="grid grid-cols-12 gap-4 mb-4">
        <div class="col-span-12 sm:col-span-6">
          <label for="export-start-date" class="block text-sm font-medium mb-1.5">
            {t(langCode, 'export.startDate')}
            <span class="text-base-content/60 font-normal">{t(langCode, 'export.optional')}</span>
          </label>
          <input
            id="export-start-date"
            type="date"
            class="input w-full"
            bind:value={startDate}
          />
        </div>

        <div class="col-span-12 sm:col-span-6">
          <label for="export-end-date" class="block text-sm font-medium mb-1.5">
            {t(langCode, 'export.endDate')}
            <span class="text-base-content/60 font-normal">{t(langCode, 'export.optional')}</span>
          </label>
          <input
            id="export-end-date"
            type="date"
            class="input w-full"
            bind:value={endDate}
          />
        </div>
      </div>

      <div class="mb-4">
        <label for="export-tag" class="block text-sm font-medium mb-1.5">
          {t(langCode, 'export.tagLabel')}
          <span class="text-base-content/60 font-normal">{t(langCode, 'export.optional')}</span>
        </label>
        <div class="join w-full">
          <span class="join-item flex items-center px-3 bg-base-200 border border-base-300 text-sm">#</span>
          <input
            id="export-tag"
            type="text"
            class="input join-item flex-1"
            maxlength="32"
            placeholder={t(langCode, 'export.tagPlaceholder')}
            bind:value={tagFilter}
          />
        </div>
      </div>

      <div class="mb-6">
        <label class="block text-sm font-medium mb-1.5" for="export-format-group">
          {t(langCode, 'export.formatLabel')}
        </label>
        <div
          id="export-format-group"
          class="join w-full"
          role="group"
          aria-label={t(langCode, 'export.formatLabel')}
        >
          <button
            type="button"
            class="btn join-item flex-1 gap-1"
            class:btn-primary={format === 'xlsx'}
            onclick={() => (format = 'xlsx')}
          >
            {t(langCode, 'export.formatXlsx')} <span class="text-xs opacity-60 font-normal">.xlsx</span>
          </button>
          <button
            type="button"
            class="btn join-item flex-1 gap-1"
            class:btn-primary={format === 'csv'}
            onclick={() => (format = 'csv')}
          >
            {t(langCode, 'export.formatCsv')} <span class="text-xs opacity-60 font-normal">.csv</span>
          </button>
          <button
            type="button"
            class="btn join-item flex-1 gap-1"
            class:btn-primary={format === 'pdf'}
            onclick={() => (format = 'pdf')}
          >
            {t(langCode, 'export.formatPdf')} <span class="text-xs opacity-60 font-normal">.pdf</span>
          </button>
        </div>
      </div>

      <div class="grid gap-2">
        {#if canDownload}
          <button
            id="export-download-btn"
            type="button"
            class="btn btn-success"
            disabled={downloading || submitting}
            onclick={handleDownload}
          >
            {#if downloading}
              <span class="loading loading-spinner loading-sm me-2" role="status" aria-hidden="true"></span>
              {t(langCode, 'export.downloading')}
            {:else}
              {t(langCode, 'export.downloadBtn')}
            {/if}
          </button>
        {/if}

        {#if user.email}
          <button type="submit" class="btn btn-primary" disabled={submitting || downloading}>
            {#if submitting}
              <span class="loading loading-spinner loading-sm me-2" role="status" aria-hidden="true"></span>
              {t(langCode, 'export.sendingEmail')}
            {:else}
              {t(langCode, 'export.sendEmailBtn')}
            {/if}
          </button>
          <p class="text-sm text-base-content/60 text-center break-all">
            {t(langCode, 'export.sendTo')}
            <span class="font-medium text-base-content">{user.email}</span> ·
            <a href={EDIT_EMAIL_HREF} class="link">{t(langCode, 'email.change')}</a>
          </p>
        {:else}
          <a href={EDIT_EMAIL_HREF} class="btn btn-primary">{t(langCode, 'export.addEmail')}</a>
        {/if}
      </div>
    </form>
  </div>
</div>

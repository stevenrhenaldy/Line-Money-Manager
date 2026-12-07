<script lang="ts">
  import { ApiError, downloadExport, exportTransactions } from '../lib/api';
  import { t } from '../lib/i18n';
  import type { ExportFormat, ExportPayload } from '../lib/types';

  interface Props {
    langCode?: string;
    onUnauthorized: () => void;
  }

  let { langCode = 'en', onUnauthorized }: Props = $props();

  let email = $state('');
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

    const trimmedEmail = email.trim();
    if (!trimmedEmail || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(trimmedEmail)) {
      errorMessage = t(langCode, 'export.valEmail');
      return;
    }

    if (!validateDateRange()) {
      return;
    }

    const payload: ExportPayload = {
      email: trimmedEmail,
      format,
    };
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
      const result = await exportTransactions(payload);
      successMessage =
        result?.message || t(langCode, 'export.emailSuccess', { email: trimmedEmail });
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

<div class="d-flex align-items-center justify-content-between mb-3">
  <h1 class="h5 fw-semibold mb-0">{t(langCode, 'export.title')}</h1>
  <a href="#/" class="btn btn-outline-secondary btn-sm">{t(langCode, 'export.back')}</a>
</div>

<div class="card card-compact border-0 shadow-sm">
  <div class="card-body p-3 p-sm-4">
    <p class="text-muted small mb-3">
      {t(langCode, 'export.description')}
    </p>

    {#if successMessage}
      <div class="alert alert-success alert-dismissible fade show" role="alert">
        <span>{successMessage}</span>
        <button
          type="button"
          class="btn-close"
          aria-label={t(langCode, 'export.close')}
          onclick={() => (successMessage = '')}
        ></button>
      </div>
    {/if}

    {#if errorMessage}
      <div class="alert alert-danger alert-dismissible fade show" role="alert">
        <span>{errorMessage}</span>
        <button
          type="button"
          class="btn-close"
          aria-label={t(langCode, 'export.close')}
          onclick={() => (errorMessage = '')}
        ></button>
      </div>
    {/if}

    <form onsubmit={handleSubmit} novalidate>
      <div class="mb-3">
        <label for="export-email" class="form-label fw-medium">
          {t(langCode, 'export.emailLabel')}
        </label>
        <input
          id="export-email"
          type="email"
          class="form-control"
          placeholder={t(langCode, 'export.emailPlaceholder')}
          bind:value={email}
          required
        />
      </div>

      <div class="row g-3 mb-3">
        <div class="col-12 col-sm-6">
          <label for="export-start-date" class="form-label fw-medium">
            {t(langCode, 'export.startDate')}
            <span class="text-muted fw-normal">{t(langCode, 'export.optional')}</span>
          </label>
          <input
            id="export-start-date"
            type="date"
            class="form-control"
            bind:value={startDate}
          />
        </div>

        <div class="col-12 col-sm-6">
          <label for="export-end-date" class="form-label fw-medium">
            {t(langCode, 'export.endDate')}
            <span class="text-muted fw-normal">{t(langCode, 'export.optional')}</span>
          </label>
          <input
            id="export-end-date"
            type="date"
            class="form-control"
            bind:value={endDate}
          />
        </div>
      </div>

      <div class="mb-3">
        <label for="export-tag" class="form-label fw-medium">
          {t(langCode, 'export.tagLabel')}
          <span class="text-muted fw-normal">{t(langCode, 'export.optional')}</span>
        </label>
        <div class="input-group">
          <span class="input-group-text">#</span>
          <input
            id="export-tag"
            type="text"
            class="form-control"
            maxlength="32"
            placeholder={t(langCode, 'export.tagPlaceholder')}
            bind:value={tagFilter}
          />
        </div>
      </div>

      <div class="mb-4">
        <label class="form-label fw-medium" for="export-format-group">
          {t(langCode, 'export.formatLabel')}
        </label>
        <div
          id="export-format-group"
          class="btn-group w-100"
          role="group"
          aria-label={t(langCode, 'export.formatLabel')}
        >
          <button
            type="button"
            class="btn"
            class:btn-primary={format === 'xlsx'}
            class:btn-outline-secondary={format !== 'xlsx'}
            onclick={() => (format = 'xlsx')}
          >
            {t(langCode, 'export.formatXlsx')}
          </button>
          <button
            type="button"
            class="btn"
            class:btn-primary={format === 'csv'}
            class:btn-outline-secondary={format !== 'csv'}
            onclick={() => (format = 'csv')}
          >
            {t(langCode, 'export.formatCsv')}
          </button>
          <button
            type="button"
            class="btn"
            class:btn-primary={format === 'pdf'}
            class:btn-outline-secondary={format !== 'pdf'}
            onclick={() => (format = 'pdf')}
          >
            {t(langCode, 'export.formatPdf')}
          </button>
        </div>
      </div>

      <div class="d-grid gap-2">
        <button
          id="export-download-btn"
          type="button"
          class="btn btn-success"
          disabled={downloading || submitting}
          onclick={handleDownload}
        >
          {#if downloading}
            <span class="spinner-border spinner-border-sm me-2" role="status" aria-hidden="true"></span>
            {t(langCode, 'export.downloading')}
          {:else}
            {t(langCode, 'export.downloadBtn')}
          {/if}
        </button>

        <button type="submit" class="btn btn-primary" disabled={submitting || downloading}>
          {#if submitting}
            <span class="spinner-border spinner-border-sm me-2" role="status" aria-hidden="true"></span>
            {t(langCode, 'export.sendingEmail')}
          {:else}
            {t(langCode, 'export.sendEmailBtn')}
          {/if}
        </button>
      </div>
    </form>
  </div>
</div>

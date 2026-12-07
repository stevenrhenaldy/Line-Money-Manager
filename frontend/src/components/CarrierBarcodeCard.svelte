<script lang="ts">
  import { ApiError, updateCarrierCode } from '../lib/api';
  import { encodeCode39, isValidCarrierCode, normalizeCarrierCode } from '../lib/code39';
  import { t } from '../lib/i18n';
  import type { AuthUser } from '../lib/types';

  interface Props {
    user: AuthUser;
    compact?: boolean;
    onUserUpdated: (user: AuthUser) => void;
    onUnauthorized: () => void;
  }

  let { user, compact = false, onUserUpdated, onUnauthorized }: Props = $props();

  let editing = $state(false);
  let draftCode = $state('');
  let saving = $state(false);
  let errorMessage = $state('');
  let enlarged = $state(false);

  const lang = $derived(user.language_code);
  const isTwdUser = $derived(user.currency_code === 'TWD');
  const savedCode = $derived(normalizeCarrierCode(user.carrier_code ?? ''));
  const barcodeLayout = $derived(savedCode ? encodeCode39(savedCode) : null);

  function startEditing(): void {
    draftCode = savedCode || '/';
    errorMessage = '';
    editing = true;
  }

  function cancelEditing(): void {
    editing = false;
    errorMessage = '';
  }

  async function saveCode(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    const normalized = normalizeCarrierCode(draftCode);
    if (normalized !== '' && !isValidCarrierCode(normalized)) {
      errorMessage = t(lang, 'carrier.invalidFormat');
      return;
    }

    saving = true;
    errorMessage = '';
    try {
      const updated = await updateCarrierCode(normalized);
      onUserUpdated(updated);
      editing = false;
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      errorMessage = err instanceof Error ? err.message : t(lang, 'carrier.saveError');
    } finally {
      saving = false;
    }
  }

  async function clearCode(): Promise<void> {
    saving = true;
    errorMessage = '';
    try {
      const updated = await updateCarrierCode('');
      onUserUpdated(updated);
      editing = false;
      enlarged = false;
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      errorMessage = err instanceof Error ? err.message : t(lang, 'carrier.saveError');
    } finally {
      saving = false;
    }
  }

  function handleWindowKeydown(event: KeyboardEvent): void {
    if (enlarged && event.key === 'Escape') {
      enlarged = false;
    }
  }
</script>

<svelte:window onkeydown={handleWindowKeydown} />

{#if isTwdUser}
  <div id="carrier-barcode-card" class="card card-compact border-0 shadow-sm mb-3">
    <div class={compact ? 'card-body p-3' : 'card-body p-3 p-sm-4'}>
      <div class="d-flex align-items-start justify-content-between gap-2 mb-2">
        <div>
          <h2 class="h6 fw-semibold mb-0">{t(lang, 'carrier.title')}</h2>
          {#if !compact}
            <p class="text-body-secondary small mb-0">{t(lang, 'carrier.subtitle')}</p>
          {/if}
        </div>

        {#if savedCode && !editing}
          <button
            type="button"
            class="btn btn-outline-secondary btn-sm"
            onclick={startEditing}
          >
            {t(lang, 'carrier.edit')}
          </button>
        {/if}
      </div>

      {#if editing}
        {#if errorMessage}
          <div class="alert alert-danger small py-2 mb-2" role="alert">
            {errorMessage}
          </div>
        {/if}

        <form onsubmit={saveCode} class="d-flex flex-column gap-2">
          <div>
            <label for="carrier-code-input" class="form-label small fw-medium mb-1">
              {t(lang, 'carrier.inputLabel')}
            </label>
            <input
              id="carrier-code-input"
              type="text"
              class="form-control form-control-sm font-monospace text-uppercase"
              maxlength="8"
              autocomplete="off"
              autocapitalize="characters"
              spellcheck="false"
              placeholder={t(lang, 'carrier.placeholder')}
              bind:value={draftCode}
              disabled={saving}
            />
            <div class="form-text small">{t(lang, 'carrier.formatHint')}</div>
          </div>

          <div class="d-flex flex-wrap gap-2">
            <button type="submit" class="btn btn-primary btn-sm" disabled={saving}>
              {saving ? t(lang, 'carrier.saving') : t(lang, 'carrier.save')}
            </button>
            <button
              type="button"
              class="btn btn-outline-secondary btn-sm"
              onclick={cancelEditing}
              disabled={saving}
            >
              {t(lang, 'carrier.cancel')}
            </button>
            {#if savedCode}
              <button
                type="button"
                class="btn btn-outline-danger btn-sm ms-auto"
                onclick={clearCode}
                disabled={saving}
              >
                {t(lang, 'carrier.clear')}
              </button>
            {/if}
          </div>
        </form>
      {:else if savedCode && barcodeLayout}
        <button
          type="button"
          class="carrier-barcode-surface w-100 border rounded-3 p-3 text-center"
          onclick={() => (enlarged = true)}
          aria-label={t(lang, 'carrier.tapToEnlarge')}
        >
          <svg
            viewBox={`0 0 ${barcodeLayout.width} ${barcodeLayout.height}`}
            class="carrier-barcode-svg d-block mx-auto"
            role="img"
            aria-label={savedCode}
          >
            <rect x="0" y="0" width={barcodeLayout.width} height={barcodeLayout.height} fill="#ffffff" />
            {#each barcodeLayout.bars as bar}
              <rect x={bar.x} y="4" width={bar.width} height={barcodeLayout.height - 8} fill="#000000" />
            {/each}
          </svg>
          <div class="carrier-code-text font-monospace fw-semibold mt-1">{savedCode}</div>
        </button>
        <div class="text-body-secondary small text-center mt-1">
          {t(lang, 'carrier.tapToEnlarge')}
        </div>
      {:else}
        <div class="d-flex flex-wrap align-items-center justify-content-between gap-2">
          <span class="text-body-secondary small">{t(lang, 'carrier.addPrompt')}</span>
          <button
            type="button"
            class="btn btn-outline-primary btn-sm"
            onclick={startEditing}
          >
            {t(lang, 'carrier.setUp')}
          </button>
        </div>
      {/if}
    </div>
  </div>
{/if}

{#if enlarged && savedCode && barcodeLayout}
  <div
    class="modal fade show d-block"
    tabindex="-1"
    role="dialog"
    aria-modal="true"
    aria-labelledby="carrier-modal-title"
    style="background: rgba(0, 0, 0, 0.65);"
  >
    <div class="modal-dialog modal-dialog-centered">
      <div class="modal-content border-0 shadow">
        <div class="modal-header border-0 pb-1">
          <h3 id="carrier-modal-title" class="modal-title h6 fw-semibold">
            {t(lang, 'carrier.fullscreenTitle')}
          </h3>
          <button
            type="button"
            class="btn-close"
            aria-label={t(lang, 'carrier.close')}
            onclick={() => (enlarged = false)}
          ></button>
        </div>
        <div class="modal-body pt-2 pb-4">
          <div class="carrier-barcode-surface rounded-3 p-4 text-center border">
            <svg
              viewBox={`0 0 ${barcodeLayout.width} ${barcodeLayout.height}`}
              class="carrier-barcode-svg-lg d-block mx-auto"
              role="img"
              aria-label={savedCode}
            >
              <rect x="0" y="0" width={barcodeLayout.width} height={barcodeLayout.height} fill="#ffffff" />
              {#each barcodeLayout.bars as bar}
                <rect x={bar.x} y="4" width={bar.width} height={barcodeLayout.height - 8} fill="#000000" />
              {/each}
            </svg>
            <div class="carrier-code-text-lg font-monospace fw-bold mt-2">{savedCode}</div>
          </div>
        </div>
      </div>
    </div>
  </div>
{/if}

<style>
  .carrier-barcode-surface {
    background-color: #ffffff;
    color: #111827;
    cursor: pointer;
  }

  .carrier-barcode-svg {
    width: 100%;
    max-width: 320px;
    height: auto;
  }

  .carrier-barcode-svg-lg {
    width: 100%;
    max-width: 420px;
    height: auto;
  }

  .carrier-code-text {
    color: #111827;
    letter-spacing: 0.16em;
    font-size: 0.95rem;
  }

  .carrier-code-text-lg {
    color: #111827;
    letter-spacing: 0.2em;
    font-size: 1.25rem;
  }
</style>

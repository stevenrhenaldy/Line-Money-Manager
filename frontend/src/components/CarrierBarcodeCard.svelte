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
  <div id="carrier-barcode-card" class="card bg-base-100 shadow-sm mb-4">
    <div class={compact ? 'p-4' : 'p-4 sm:p-6'}>
      <div class="flex items-start justify-between gap-2 mb-2">
        <div>
          <h2 class="text-base font-semibold">{t(lang, 'carrier.title')}</h2>
          {#if !compact}
            <p class="text-sm text-base-content/60 mb-0">{t(lang, 'carrier.subtitle')}</p>
          {/if}
        </div>

        {#if savedCode && !editing}
          <button
            type="button"
            class="btn btn-sm"
            onclick={startEditing}
          >
            {t(lang, 'carrier.edit')}
          </button>
        {/if}
      </div>

      {#if editing}
        {#if errorMessage}
          <div class="alert alert-error alert-soft text-sm py-2 mb-2" role="alert">
            {errorMessage}
          </div>
        {/if}

        <form onsubmit={saveCode} class="flex flex-col gap-2">
          <div>
            <label for="carrier-code-input" class="block text-sm font-medium mb-1">
              {t(lang, 'carrier.inputLabel')}
            </label>
            <input
              id="carrier-code-input"
              type="text"
              class="input input-sm w-full font-mono uppercase"
              maxlength="8"
              autocomplete="off"
              autocapitalize="characters"
              spellcheck="false"
              placeholder={t(lang, 'carrier.placeholder')}
              bind:value={draftCode}
              disabled={saving}
            />
            <div class="block text-xs text-base-content/60 mt-1">{t(lang, 'carrier.formatHint')}</div>
          </div>

          <div class="flex flex-wrap gap-2">
            <button type="submit" class="btn btn-primary btn-sm" disabled={saving}>
              {saving ? t(lang, 'carrier.saving') : t(lang, 'carrier.save')}
            </button>
            <button
              type="button"
              class="btn btn-sm"
              onclick={cancelEditing}
              disabled={saving}
            >
              {t(lang, 'carrier.cancel')}
            </button>
            {#if savedCode}
              <button
                type="button"
                class="btn btn-outline btn-error btn-sm ms-auto"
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
          class="carrier-barcode-surface w-full border border-base-300 rounded-box p-4 text-center"
          onclick={() => (enlarged = true)}
          aria-label={t(lang, 'carrier.tapToEnlarge')}
        >
          <svg
            viewBox={`0 0 ${barcodeLayout.width} ${barcodeLayout.height}`}
            class="carrier-barcode-svg block mx-auto"
            role="img"
            aria-label={savedCode}
          >
            <rect x="0" y="0" width={barcodeLayout.width} height={barcodeLayout.height} fill="#ffffff" />
            {#each barcodeLayout.bars as bar}
              <rect x={bar.x} y="4" width={bar.width} height={barcodeLayout.height - 8} fill="#000000" />
            {/each}
          </svg>
          <div class="carrier-code-text font-mono font-semibold mt-1">{savedCode}</div>
        </button>
        <div class="text-sm text-base-content/60 text-center mt-1">
          {t(lang, 'carrier.tapToEnlarge')}
        </div>
      {:else}
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="text-sm text-base-content/60">{t(lang, 'carrier.addPrompt')}</span>
          <button
            type="button"
            class="btn btn-outline btn-primary btn-sm"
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
    class="modal modal-open modal-bottom sm:modal-middle"
    tabindex="-1"
    role="dialog"
    aria-modal="true"
    aria-labelledby="carrier-modal-title"
    style="background: rgba(0, 0, 0, 0.65);"
  >
    <div class="modal-box shadow">
      <div class="flex items-center justify-between gap-2 pb-1">
        <h3 id="carrier-modal-title" class="text-base font-semibold">
          {t(lang, 'carrier.fullscreenTitle')}
        </h3>
        <button
          type="button"
          class="btn btn-sm btn-ghost btn-circle"
          aria-label={t(lang, 'carrier.close')}
          onclick={() => (enlarged = false)}
        >✕</button>
      </div>
      <div class="pt-2 pb-4">
        <div class="carrier-barcode-surface rounded-box p-6 text-center border border-base-300">
          <svg
            viewBox={`0 0 ${barcodeLayout.width} ${barcodeLayout.height}`}
            class="carrier-barcode-svg-lg block mx-auto"
            role="img"
            aria-label={savedCode}
          >
            <rect x="0" y="0" width={barcodeLayout.width} height={barcodeLayout.height} fill="#ffffff" />
            {#each barcodeLayout.bars as bar}
              <rect x={bar.x} y="4" width={bar.width} height={barcodeLayout.height - 8} fill="#000000" />
            {/each}
          </svg>
          <div class="carrier-code-text-lg font-mono font-bold mt-2">{savedCode}</div>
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

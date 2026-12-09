<script lang="ts">
  import { untrack } from 'svelte';
  import {
    ApiError,
    createTransaction,
    deleteTransaction,
    getCategories,
    getTransaction,
    updateTransaction,
  } from '../lib/api';
  import { formatNumber, todayISO } from '../lib/format';
  import { t, translateCategory } from '../lib/i18n';
  import { showLedgerSwitcher } from '../lib/ledgers';
  import { isInLiffClient, sendTextToChat } from '../lib/liff';
  import {
    TRANSACTION_TYPE_EXPENSE,
    TRANSACTION_TYPE_INCOME,
    type AuthUser,
    type Category,
    type LedgerItem,
    type ReceiptScanResult,
    type TransactionType,
  } from '../lib/types';
  import LedgerField from './ledgers/LedgerField.svelte';
  import ReceiptScannerCard from './transactions/ReceiptScannerCard.svelte';

  interface Props {
    user: AuthUser;
    transactionId?: number;
    /** The user's ledgers; when editing, the transaction can move to another one. */
    ledgers?: LedgerItem[];
    onUnauthorized: () => void;
  }

  let { user, transactionId, ledgers = [], onUnauthorized }: Props = $props();

  const isEdit = $derived(transactionId !== undefined);
  const lang = $derived(user.language_code);

  // Ledger of the transaction being edited, and the one it will be saved to.
  let originalLedgerId = $state<number | null>(null);
  let ledgerId = $state<number | null>(null);
  const selectedLedger = $derived(ledgers.find((l) => l.id === ledgerId));
  const decimals = $derived(selectedLedger?.currency_decimals ?? user.currency_decimals ?? 2);

  let type = $state<TransactionType>(TRANSACTION_TYPE_EXPENSE);
  let date = $state(untrack(() => todayISO(user.timezone)));
  let categoryId = $state<number | ''>('');
  let amount = $state('');
  let note = $state('');
  let tags = $state<string[]>([]);
  let tagInput = $state('');
  let invoiceNumber = $state('');
  let scannedMerchant = $state('');
  let scannedSellerTaxID = $state('');
  let scannedInitialCategoryId = $state<number | null>(null);
  let currencySymbol = $state('');

  let categories = $state<Category[]>([]);
  let loadingTx = $state(false);
  let loadingCategories = $state(false);
  let saving = $state(false);
  let deleting = $state(false);
  let sendReceipt = $state(false);
  let errorMessage = $state('');

  let deleteModalOpen = $state(false);

  const activeCurrencySymbol = $derived(
    selectedLedger?.currency_symbol || currencySymbol || user.currency_symbol || '$',
  );

  let txLoadSeq = 0;
  let catLoadSeq = 0;

  async function loadExistingTransaction(id: number): Promise<void> {
    const seq = ++txLoadSeq;
    loadingTx = true;
    errorMessage = '';

    try {
      const tx = await getTransaction(id);
      if (seq !== txLoadSeq) {
        return;
      }
      type = tx.type;
      date = tx.date || todayISO(user.timezone);
      categoryId = tx.category_id ?? '';
      amount = String(tx.amount);
      note = tx.note;
      tags = tx.tags ? [...tx.tags] : [];
      tagInput = '';
      currencySymbol = tx.currency_symbol;
      originalLedgerId = tx.ledger_id ?? null;
      ledgerId = originalLedgerId;
    } catch (err) {
      if (seq !== txLoadSeq) {
        return;
      }
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      errorMessage = err instanceof Error ? err.message : t(lang, 'tx.loadTxError');
    } finally {
      if (seq === txLoadSeq) {
        loadingTx = false;
      }
    }
  }

  async function loadCategoriesForType(targetType: TransactionType): Promise<void> {
    const seq = ++catLoadSeq;
    loadingCategories = true;

    try {
      const items = await getCategories(targetType);
      if (seq !== catLoadSeq) {
        return;
      }
      categories = items;

      const hasSelected = items.some((cat) => cat.id === categoryId);
      if (!hasSelected) {
        categoryId = items.length > 0 ? items[0].id : '';
      }
    } catch (err) {
      if (seq !== catLoadSeq) {
        return;
      }
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      errorMessage =
        err instanceof Error ? err.message : t(lang, 'tx.loadCategoriesError');
    } finally {
      if (seq === catLoadSeq) {
        loadingCategories = false;
      }
    }
  }

  $effect(() => {
    const id = transactionId;
    if (id !== undefined) {
      void loadExistingTransaction(id);
    } else {
      type = TRANSACTION_TYPE_EXPENSE;
      date = todayISO(user.timezone);
      categoryId = '';
      amount = '';
      note = '';
      tags = [];
      tagInput = '';
      invoiceNumber = '';
      scannedMerchant = '';
      scannedSellerTaxID = '';
      scannedInitialCategoryId = null;
      currencySymbol = user.currency_symbol || '$';
      sendReceipt = false;
      errorMessage = '';
    }
  });

  $effect(() => {
    void loadCategoriesForType(type);
  });

  function switchType(nextType: TransactionType): void {
    if (type !== nextType) {
      type = nextType;
      categoryId = '';
    }
  }

  function addTagFromInput(): void {
    const cleaned = tagInput
      .trim()
      .replace(/^#+/, '')
      .toLowerCase()
      .replace(/\s+/g, '-');
    if (!cleaned || tags.includes(cleaned) || tags.length >= 10) {
      tagInput = '';
      return;
    }
    tags = [...tags, cleaned];
    tagInput = '';
  }

  function handleTagKeydown(event: KeyboardEvent): void {
    if (event.key === 'Enter' || event.key === ',') {
      event.preventDefault();
      addTagFromInput();
    }
  }

  function removeTag(tag: string): void {
    tags = tags.filter((item) => item !== tag);
  }

  function handleReceiptScanned(res: ReceiptScanResult): void {
    errorMessage = '';
    type = TRANSACTION_TYPE_EXPENSE;
    date = res.date || todayISO(user.timezone);
    amount = decimals === 0 ? String(Math.round(res.amount)) : String(res.amount);
    note = res.note;
    invoiceNumber = res.invoice_number || '';
    scannedMerchant = res.merchant || '';
    scannedSellerTaxID = res.seller_tax_id || '';
    scannedInitialCategoryId = res.category_id;
    if (res.category_id !== null && res.category_id > 0) {
      categoryId = res.category_id;
    }
  }

  function validateForm(): number | null {
    if (!date) {
      errorMessage = t(lang, 'tx.valDate');
      return null;
    }
    if (categoryId === '' || Number(categoryId) <= 0) {
      errorMessage = t(lang, 'tx.valCategory');
      return null;
    }
    const parsedAmount = Number(amount);
    if (!Number.isFinite(parsedAmount) || parsedAmount <= 0) {
      errorMessage =
        decimals === 0 ? t(lang, 'tx.valAmountInteger') : t(lang, 'tx.valAmountPositive');
      return null;
    }
    let validatedAmount: number;
    if (decimals === 0) {
      if (!Number.isInteger(parsedAmount)) {
        errorMessage = t(lang, 'tx.valAmountInteger');
        return null;
      }
      validatedAmount = parsedAmount;
    } else {
      const rounded = Math.round(parsedAmount * 100) / 100;
      if (rounded <= 0 || Math.abs(parsedAmount - rounded) > 1e-9) {
        errorMessage = t(lang, 'tx.valAmountDecimals');
        return null;
      }
      validatedAmount = rounded;
    }
    const trimmedNote = note.trim();
    if (!trimmedNote) {
      errorMessage = t(lang, 'tx.valNoteRequired');
      return null;
    }
    if (trimmedNote.length > 500) {
      errorMessage = t(lang, 'tx.valNoteMax');
      return null;
    }
    return validatedAmount;
  }

  async function handleSubmit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    errorMessage = '';

    const parsedAmount = validateForm();
    if (parsedAmount === null) {
      return;
    }

    const shouldLearnReceipt =
      !isEdit &&
      type === TRANSACTION_TYPE_EXPENSE &&
      scannedInitialCategoryId !== null &&
      Number(categoryId) !== scannedInitialCategoryId;

    const payload = {
      type,
      date,
      category_id: Number(categoryId),
      amount: parsedAmount,
      note: note.trim(),
      tags,
      ...(!isEdit && invoiceNumber ? { invoice_number: invoiceNumber } : {}),
      ...(isEdit && ledgerId !== null && ledgerId !== originalLedgerId ? { ledger_id: ledgerId } : {}),
      ...(shouldLearnReceipt && scannedSellerTaxID ? { seller_tax_id: scannedSellerTaxID } : {}),
      ...(shouldLearnReceipt && scannedMerchant ? { learn_merchant: scannedMerchant } : {}),
    };

    saving = true;
    try {
      if (isEdit && transactionId !== undefined) {
        await updateTransaction(transactionId, payload);
      } else {
        await createTransaction(payload);
        if (sendReceipt && isInLiffClient()) {
          try {
            const selectedCategory = categories.find((c) => c.id === Number(categoryId));
            const categoryLabel = selectedCategory
              ? translateCategory(lang, selectedCategory.name)
              : t(lang, 'dashboard.uncategorized');
            const typeLabel = t(
              lang,
              type === TRANSACTION_TYPE_INCOME ? 'tx.income' : 'tx.expense',
            );
            const sign = type === TRANSACTION_TYPE_INCOME ? '+' : '-';
            const receiptText = [
              t(lang, 'liff.receiptHeader', { type: typeLabel }),
              `${categoryLabel}: ${sign}${activeCurrencySymbol}${formatNumber(parsedAmount, decimals)}`,
              `${t(lang, 'tx.date')}: ${date}`,
              `${t(lang, 'tx.note')}: ${payload.note}`,
            ].join('\n');
            await sendTextToChat(receiptText);
          } catch {
            // Keep navigation smooth if sending receipt to chat fails
          }
        }
      }
      window.location.hash = '#/';
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      errorMessage = err instanceof Error ? err.message : t(lang, 'tx.saveError');
    } finally {
      saving = false;
    }
  }

  function openDeleteModal(): void {
    deleteModalOpen = true;
  }

  function hideDeleteModal(): void {
    if (deleting) {
      return;
    }
    deleteModalOpen = false;
  }

  async function confirmDelete(): Promise<void> {
    if (transactionId === undefined) {
      return;
    }
    deleting = true;
    errorMessage = '';

    try {
      await deleteTransaction(transactionId);
      hideDeleteModal();
      window.location.hash = '#/';
    } catch (err) {
      hideDeleteModal();
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      errorMessage = err instanceof Error ? err.message : t(lang, 'tx.deleteError');
    } finally {
      deleting = false;
    }
  }
</script>

<svelte:window
  onkeydown={(e) => {
    if (isEdit && deleteModalOpen && e.key === 'Escape') {
      hideDeleteModal();
    }
  }}
/>

<div class="d-flex align-items-center justify-content-between mb-3">
  <h1 class="h5 fw-semibold mb-0">
    {isEdit ? t(lang, 'tx.editTitle') : t(lang, 'tx.newTitle')}
  </h1>
  <a href="#/" class="btn btn-outline-secondary btn-sm">{t(lang, 'tx.back')}</a>
</div>

<div class="card card-compact border-0 shadow-sm">
  <div class="card-body p-3 p-sm-4">
    {#if errorMessage}
      <div class="alert alert-danger" role="alert">
        {errorMessage}
      </div>
    {/if}

    {#if loadingTx}
      <div class="py-5 text-center text-muted">
        <div class="spinner-border spinner-border-sm text-primary me-2" role="status">
          <span class="visually-hidden">{t(lang, 'tx.loading')}</span>
        </div>
        <span>{t(lang, 'tx.loadingTx')}</span>
      </div>
    {:else}
      {#if !isEdit}
        <ReceiptScannerCard {lang} {onUnauthorized} onScanned={handleReceiptScanned} />
      {/if}
      <form onsubmit={handleSubmit} novalidate>
        <div class="mb-3">
          <label class="form-label fw-medium" for="tx-type-group">{t(lang, 'tx.type')}</label>
          <div id="tx-type-group" class="btn-group w-100" role="group" aria-label={t(lang, 'tx.typeAria')}>
            <button
              type="button"
              class="btn"
              class:btn-danger={type === TRANSACTION_TYPE_EXPENSE}
              class:btn-outline-secondary={type !== TRANSACTION_TYPE_EXPENSE}
              onclick={() => switchType(TRANSACTION_TYPE_EXPENSE)}
            >
              {t(lang, 'tx.expense')}
            </button>
            <button
              type="button"
              class="btn"
              class:btn-success={type === TRANSACTION_TYPE_INCOME}
              class:btn-outline-secondary={type !== TRANSACTION_TYPE_INCOME}
              onclick={() => switchType(TRANSACTION_TYPE_INCOME)}
            >
              {t(lang, 'tx.income')}
            </button>
          </div>
        </div>

        <div class="mb-3">
          <label for="tx-date" class="form-label fw-medium">{t(lang, 'tx.date')}</label>
          <input
            id="tx-date"
            type="date"
            class="form-control"
            bind:value={date}
            required
          />
        </div>

        <div class="mb-3">
          <label for="tx-category" class="form-label fw-medium">{t(lang, 'tx.category')}</label>
          <select
            id="tx-category"
            class="form-select"
            bind:value={categoryId}
            disabled={loadingCategories}
            required
          >
            {#if loadingCategories}
              <option value="">{t(lang, 'tx.loadingCategories')}</option>
            {:else if categories.length === 0}
              <option value="">{t(lang, 'tx.noCategories')}</option>
            {:else}
              {#each categories as cat (cat.id)}
                <option value={cat.id}>{translateCategory(lang, cat.name)}</option>
              {/each}
            {/if}
          </select>
        </div>

        <div class="mb-3">
          <label for="tx-amount" class="form-label fw-medium">{t(lang, 'tx.amount')}</label>
          <div class="input-group">
            <span class="input-group-text fw-semibold">{activeCurrencySymbol}</span>
            <input
              id="tx-amount"
              type="number"
              inputmode={decimals > 0 ? 'decimal' : 'numeric'}
              min={decimals > 0 ? '0.01' : '1'}
              step={decimals > 0 ? '0.01' : '1'}
              class="form-control"
              placeholder={decimals > 0 ? '0.00' : '0'}
              bind:value={amount}
              required
            />
          </div>
        </div>

        {#if isEdit && ledgerId !== null && originalLedgerId !== null && showLedgerSwitcher(ledgers)}
          <LedgerField {lang} {ledgers} originalId={originalLedgerId} bind:value={ledgerId} disabled={saving} />
        {/if}

        <div class="mb-3">
          <label for="tx-note" class="form-label fw-medium">{t(lang, 'tx.note')}</label>
          <textarea
            id="tx-note"
            class="form-control"
            rows="3"
            maxlength="500"
            placeholder={t(lang, 'tx.notePlaceholder')}
            bind:value={note}
            required
          ></textarea>
          <div class="form-text text-end">{note.trim().length}/500</div>
        </div>

        <div class={!isEdit && isInLiffClient() ? 'mb-3' : 'mb-4'}>
          <label for="tx-tags-input" class="form-label fw-medium">
            {t(lang, 'tx.tagsLabel')}
            <span class="text-muted fw-normal">{t(lang, 'export.optional')}</span>
          </label>
          <div class="input-group input-group-sm">
            <span class="input-group-text">#</span>
            <input
              id="tx-tags-input"
              type="text"
              class="form-control"
              maxlength="32"
              placeholder={t(lang, 'tx.tagsPlaceholder')}
              bind:value={tagInput}
              onkeydown={handleTagKeydown}
            />
            <button
              type="button"
              class="btn btn-outline-secondary"
              onclick={addTagFromInput}
              disabled={!tagInput.trim() || tags.length >= 10}
            >
              {t(lang, 'tx.tagsAdd')}
            </button>
          </div>
          {#if tags.length > 0}
            <div class="d-flex flex-wrap gap-1 mt-2">
              {#each tags as tag (tag)}
                <span class="badge rounded-pill text-bg-primary d-inline-flex align-items-center gap-1">
                  #{tag}
                  <button
                    type="button"
                    class="btn-close btn-close-white"
                    style="font-size: 0.55rem;"
                    aria-label={`Remove ${tag}`}
                    onclick={() => removeTag(tag)}
                  ></button>
                </span>
              {/each}
            </div>
          {/if}
          <div class="form-text">{t(lang, 'tx.tagsHint')}</div>
        </div>

        {#if !isEdit && isInLiffClient()}
          <div class="form-check mb-4">
            <input
              id="send-receipt-check"
              class="form-check-input"
              type="checkbox"
              bind:checked={sendReceipt}
              disabled={saving || deleting}
            />
            <label class="form-check-label" for="send-receipt-check">
              {t(lang, 'liff.sendReceiptCheckbox')}
            </label>
          </div>
        {/if}

        <div class="d-flex flex-wrap align-items-center justify-content-between gap-2">
          {#if isEdit}
            <button
              type="button"
              class="btn btn-outline-danger"
              disabled={saving || deleting}
              onclick={openDeleteModal}
            >
              {t(lang, 'tx.delete')}
            </button>
          {:else}
            <span></span>
          {/if}

          <div class="d-flex align-items-center gap-2">
            <a href="#/" class="btn btn-outline-secondary">{t(lang, 'tx.cancel')}</a>
            <button
              type="submit"
              class="btn btn-primary"
              disabled={saving || deleting || loadingCategories}
            >
              {#if saving}
                <span class="spinner-border spinner-border-sm me-1" role="status" aria-hidden="true"></span>
              {/if}
              {isEdit ? t(lang, 'tx.saveChanges') : t(lang, 'tx.createTransaction')}
            </button>
          </div>
        </div>
      </form>
    {/if}
  </div>
</div>

{#if isEdit && deleteModalOpen}
  <div
    class="modal fade show d-block"
    id="deleteTransactionModal"
    tabindex="-1"
    role="dialog"
    aria-modal="true"
    aria-labelledby="deleteTransactionModalLabel"
    onclick={(e) => {
      if (e.target === e.currentTarget) {
        hideDeleteModal();
      }
    }}
    onkeydown={(e) => {
      if (e.key === 'Escape') {
        hideDeleteModal();
      }
    }}
  >
    <div class="modal-dialog modal-dialog-centered">
      <div class="modal-content">
        <div class="modal-header">
          <h2 class="modal-title fs-5" id="deleteTransactionModalLabel">
            {t(lang, 'tx.deleteModalTitle')}
          </h2>
          <button
            type="button"
            class="btn-close"
            aria-label={t(lang, 'tx.close')}
            disabled={deleting}
            onclick={hideDeleteModal}
          ></button>
        </div>
        <div class="modal-body">
          {t(lang, 'tx.deleteConfirm')}
        </div>
        <div class="modal-footer">
          <button
            type="button"
            class="btn btn-secondary"
            disabled={deleting}
            onclick={hideDeleteModal}
          >
            {t(lang, 'tx.cancel')}
          </button>
          <button
            type="button"
            class="btn btn-danger"
            disabled={deleting}
            onclick={confirmDelete}
          >
            {#if deleting}
              <span class="spinner-border spinner-border-sm me-1" role="status" aria-hidden="true"></span>
            {/if}
            {t(lang, 'tx.delete')}
          </button>
        </div>
      </div>
    </div>
  </div>
  <div class="modal-backdrop fade show"></div>
{/if}

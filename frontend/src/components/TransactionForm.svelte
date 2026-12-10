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

<div class="flex items-center justify-between gap-2 mb-4">
  <h1 class="text-lg font-semibold">
    {isEdit ? t(lang, 'tx.editTitle') : t(lang, 'tx.newTitle')}
  </h1>
  <a href="#/" class="btn btn-ghost btn-sm">{t(lang, 'tx.back')}</a>
</div>

<div class="card bg-base-100 shadow-sm">
  <div class="p-4 sm:p-6">
    {#if errorMessage}
      <div class="alert alert-error alert-soft" role="alert">
        {errorMessage}
      </div>
    {/if}

    {#if loadingTx}
      <div class="p-4 py-12 text-center text-base-content/60 flex items-center justify-center gap-2" role="status">
        <span class="loading loading-spinner loading-sm text-primary"></span>
        <span>{t(lang, 'tx.loadingTx')}</span>
        <span class="sr-only">{t(lang, 'tx.loading')}</span>
      </div>
    {:else}
      {#if !isEdit}
        <ReceiptScannerCard {lang} {onUnauthorized} onScanned={handleReceiptScanned} />
      {/if}
      <form onsubmit={handleSubmit} novalidate>
        <div class="mb-4">
          <label class="block text-sm font-medium mb-1.5" for="tx-type-group">{t(lang, 'tx.type')}</label>
          <div id="tx-type-group" class="join w-full" role="group" aria-label={t(lang, 'tx.typeAria')}>
            <button
              type="button"
              class="btn join-item flex-1"
              class:btn-error={type === TRANSACTION_TYPE_EXPENSE}
              onclick={() => switchType(TRANSACTION_TYPE_EXPENSE)}
            >
              {t(lang, 'tx.expense')}
            </button>
            <button
              type="button"
              class="btn join-item flex-1"
              class:btn-success={type === TRANSACTION_TYPE_INCOME}
              onclick={() => switchType(TRANSACTION_TYPE_INCOME)}
            >
              {t(lang, 'tx.income')}
            </button>
          </div>
        </div>

        <div class="mb-4">
          <label for="tx-date" class="block text-sm font-medium mb-1.5">{t(lang, 'tx.date')}</label>
          <input
            id="tx-date"
            type="date"
            class="input w-full"
            bind:value={date}
            required
          />
        </div>

        <div class="mb-4">
          <label for="tx-category" class="block text-sm font-medium mb-1.5">{t(lang, 'tx.category')}</label>
          <select
            id="tx-category"
            class="select w-full"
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

        <div class="mb-4">
          <label for="tx-amount" class="block text-sm font-medium mb-1.5">{t(lang, 'tx.amount')}</label>
          <label class="input input-lg w-full font-semibold">
            <span class="font-medium opacity-60">{activeCurrencySymbol}</span>
            <input
              id="tx-amount"
              type="number"
              inputmode={decimals > 0 ? 'decimal' : 'numeric'}
              min={decimals > 0 ? '0.01' : '1'}
              step={decimals > 0 ? '0.01' : '1'}
              class="grow"
              placeholder={decimals > 0 ? '0.00' : '0'}
              bind:value={amount}
              required
            />
          </label>
        </div>

        {#if isEdit && ledgerId !== null && originalLedgerId !== null && showLedgerSwitcher(ledgers)}
          <LedgerField {lang} {ledgers} originalId={originalLedgerId} bind:value={ledgerId} disabled={saving} />
        {/if}

        <div class="mb-4">
          <label for="tx-note" class="block text-sm font-medium mb-1.5">{t(lang, 'tx.note')}</label>
          <textarea
            id="tx-note"
            class="textarea w-full"
            rows="3"
            maxlength="500"
            placeholder={t(lang, 'tx.notePlaceholder')}
            bind:value={note}
            required
          ></textarea>
          <span class="block text-xs text-base-content/60 text-end mt-1">{note.trim().length}/500</span>
        </div>

        <div class={!isEdit && isInLiffClient() ? 'mb-4' : 'mb-6'}>
          <label for="tx-tags-input" class="block text-sm font-medium mb-1.5">
            {t(lang, 'tx.tagsLabel')}
            <span class="font-normal text-base-content/60">{t(lang, 'export.optional')}</span>
          </label>
          <div class="join w-full">
            <label class="input input-sm join-item flex-1">
              <span class="opacity-60">#</span>
              <input
                id="tx-tags-input"
                type="text"
                class="grow"
                maxlength="32"
                placeholder={t(lang, 'tx.tagsPlaceholder')}
                bind:value={tagInput}
                onkeydown={handleTagKeydown}
              />
            </label>
            <button
              type="button"
              class="btn btn-sm join-item"
              onclick={addTagFromInput}
              disabled={!tagInput.trim() || tags.length >= 10}
            >
              {t(lang, 'tx.tagsAdd')}
            </button>
          </div>
          {#if tags.length > 0}
            <div class="flex flex-wrap gap-1 mt-2">
              {#each tags as tag (tag)}
                <span class="badge badge-soft badge-primary gap-1">
                  #{tag}
                  <button
                    type="button"
                    class="btn btn-ghost btn-xs btn-circle min-h-0 h-5 w-5 p-0"
                    aria-label={`Remove ${tag}`}
                    onclick={() => removeTag(tag)}
                  >✕</button>
                </span>
              {/each}
            </div>
          {/if}
          <span class="block text-xs text-base-content/60 mt-1">{t(lang, 'tx.tagsHint')}</span>
        </div>

        {#if !isEdit && isInLiffClient()}
          <div class="flex items-center gap-2 mb-6">
            <input
              id="send-receipt-check"
              class="checkbox checkbox-sm checkbox-primary"
              type="checkbox"
              bind:checked={sendReceipt}
              disabled={saving || deleting}
            />
            <label class="text-sm cursor-pointer" for="send-receipt-check">
              {t(lang, 'liff.sendReceiptCheckbox')}
            </label>
          </div>
        {/if}

        <div class="flex flex-wrap items-center justify-between gap-2">
          {#if isEdit}
            <button
              type="button"
              class="btn btn-outline btn-error"
              disabled={saving || deleting}
              onclick={openDeleteModal}
            >
              {t(lang, 'tx.delete')}
            </button>
          {:else}
            <span></span>
          {/if}

          <div class="flex items-center gap-2">
            <a href="#/" class="btn btn-ghost">{t(lang, 'tx.cancel')}</a>
            <button
              type="submit"
              class="btn btn-primary"
              disabled={saving || deleting || loadingCategories}
            >
              {#if saving}
                <span class="loading loading-spinner loading-sm me-1" role="status" aria-hidden="true"></span>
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
    class="modal modal-open modal-bottom sm:modal-middle"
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
    <div class="modal-box">
      <div class="flex items-center justify-between gap-2 mb-3">
        <h2 class="text-lg font-semibold" id="deleteTransactionModalLabel">
          {t(lang, 'tx.deleteModalTitle')}
        </h2>
        <button
          type="button"
          class="btn btn-sm btn-ghost btn-circle"
          aria-label={t(lang, 'tx.close')}
          disabled={deleting}
          onclick={hideDeleteModal}
        >✕</button>
      </div>
      <div class="py-3 text-sm">
        {t(lang, 'tx.deleteConfirm')}
      </div>
      <div class="modal-action">
        <button
          type="button"
          class="btn btn-ghost"
          disabled={deleting}
          onclick={hideDeleteModal}
        >
          {t(lang, 'tx.cancel')}
        </button>
        <button
          type="button"
          class="btn btn-error"
          disabled={deleting}
          onclick={confirmDelete}
        >
          {#if deleting}
            <span class="loading loading-spinner loading-sm me-1" role="status" aria-hidden="true"></span>
          {/if}
          {t(lang, 'tx.delete')}
        </button>
      </div>
    </div>
  </div>
{/if}

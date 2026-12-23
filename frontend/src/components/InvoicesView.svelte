<script lang="ts">
  import { untrack } from 'svelte';
  import {
    ApiError,
    checkInvoiceLottery,
    getInvoiceDraw,
    getInvoices,
    getReview,
    importInvoicesCSV,
  } from '../lib/api';
  import { formatDayHeader, formatNumber, todayISO } from '../lib/format';
  import { t, translateCategory } from '../lib/i18n';
  import { settingsHref } from '../lib/settingsSections';
  import ListSkeleton from './ListSkeleton.svelte';
  import CarrierBarcodeCard from './CarrierBarcodeCard.svelte';
  import type {
    AuthUser,
    CheckLotteryResponse,
    InvoiceDrawDTO,
    InvoiceItem,
    InvoicePrizeResult,
  } from '../lib/types';

  interface Props {
    user: AuthUser;
    onUserUpdated: (user: AuthUser) => void;
    onUnauthorized: () => void;
  }

  let { user, onUserUpdated, onUnauthorized }: Props = $props();

  const [initYear, initMonth] = untrack(() => todayISO(user.timezone))
    .split('-')
    .map(Number);
  const fallbackNow = new Date();
  const resolvedYear = initYear || fallbackNow.getFullYear();
  const resolvedMonth = initMonth || fallbackNow.getMonth() + 1;
  const initialStartMonth = resolvedMonth % 2 === 1 ? resolvedMonth : resolvedMonth - 1;

  let year = $state(resolvedYear);
  let startMonth = $state(initialStartMonth);

  let loading = $state(true);
  let loadError = $state('');
  let invoices = $state<InvoiceItem[]>([]);
  let listCurrencySymbol = $state('');
  let listCurrencyDecimals = $state<number | null>(null);

  let specialPrize = $state('');
  let grandPrize = $state('');
  let firstPrizesText = $state('');
  let officialDrawLoaded = $state(false);
  let fallbackDraw = $state<InvoiceDrawDTO | null>(null);
  let checking = $state(false);
  let checkError = $state('');
  let checkResult = $state<CheckLotteryResponse | null>(null);

  let selectedCsvFile = $state<File | null>(null);
  let fileInputEl = $state<HTMLInputElement | null>(null);
  let importing = $state(false);
  let importSuccess = $state('');
  /** Expenses left to review after an import. */
  let reviewCount = $state(0);
  let importError = $state('');

  const lang = $derived(user.language_code);
  const isTwdUser = $derived(user.currency_code === 'TWD');
  const symbol = $derived(listCurrencySymbol || user.currency_symbol || 'NT$');
  const decimals = $derived(listCurrencyDecimals ?? user.currency_decimals ?? 0);

  function formatBiMonthlyPeriod(targetYear: number, targetStartMonth: number, code: string): string {
    const targetEndMonth = targetStartMonth + 1;
    if (code === 'zh-TW') {
      return t(code, 'invoices.periodFormat', {
        year: targetYear,
        startMonth: targetStartMonth,
        endMonth: targetEndMonth,
      });
    }
    const locale = code === 'id' ? 'id-ID' : 'en-US';
    const startLabel = new Intl.DateTimeFormat(locale, { month: 'short' }).format(
      new Date(targetYear, targetStartMonth - 1, 1),
    );
    const endLabel = new Intl.DateTimeFormat(locale, { month: 'short' }).format(
      new Date(targetYear, targetEndMonth - 1, 1),
    );
    return t(code, 'invoices.periodFormat', {
      year: targetYear,
      startMonth: startLabel,
      endMonth: endLabel,
    });
  }

  const periodLabel = $derived(formatBiMonthlyPeriod(year, startMonth, lang));

  function getPrevBiMonthlyPeriod(targetYear: number, targetStartMonth: number): { year: number; startMonth: number } {
    if (targetStartMonth <= 1) {
      return { year: targetYear - 1, startMonth: 11 };
    }
    return { year: targetYear, startMonth: targetStartMonth - 2 };
  }

  function getDrawDateForPeriod(targetYear: number, targetStartMonth: number): { year: number; month: number; day: number } {
    if (targetStartMonth >= 11) {
      return { year: targetYear + 1, month: 1, day: 25 };
    }
    return { year: targetYear, month: targetStartMonth + 2, day: 25 };
  }

  function getDaysUntilDraw(drawDate: { year: number; month: number; day: number }, tz?: string): number {
    const [nowY, nowM, nowD] = todayISO(tz).split('-').map(Number);
    if (!nowY || !nowM || !nowD) {
      return -1;
    }
    const todayUtc = Date.UTC(nowY, nowM - 1, nowD);
    const drawUtc = Date.UTC(drawDate.year, drawDate.month - 1, drawDate.day);
    return Math.round((drawUtc - todayUtc) / 86400000);
  }

  const nextDrawInfo = $derived.by(() => {
    const d = getDrawDateForPeriod(year, startMonth);
    const daysLeft = getDaysUntilDraw(d, user.timezone);
    const dateStr = `${d.year}-${String(d.month).padStart(2, '0')}-${String(d.day).padStart(2, '0')}`;
    return { dateStr, daysLeft };
  });

  const fallbackPeriodLabel = $derived(
    fallbackDraw ? formatBiMonthlyPeriod(fallbackDraw.year, fallbackDraw.start_month, lang) : '',
  );

  const prizeMap = $derived.by(() => {
    const map = new Map<string, InvoicePrizeResult>();
    if (!checkResult) {
      return map;
    }
    for (const item of checkResult.results ?? []) {
      map.set(item.id, item);
    }
    for (const winner of checkResult.winners) {
      map.set(winner.id, winner);
    }
    return map;
  });

  let loadSeq = 0;

  async function loadInvoicesForPeriod(targetYear: number, targetStartMonth: number): Promise<void> {
    if (!isTwdUser) {
      return;
    }
    const seq = ++loadSeq;
    loading = true;
    loadError = '';
    checkError = '';
    checkResult = null;
    officialDrawLoaded = false;
    fallbackDraw = null;

    try {
      const [res, drawRes] = await Promise.all([
        getInvoices(targetYear, targetStartMonth),
        getInvoiceDraw(targetYear, targetStartMonth),
      ]);
      if (seq !== loadSeq) {
        return;
      }

      const loadedInvoices = res.invoices ?? [];
      invoices = loadedInvoices;
      listCurrencySymbol = res.currency_symbol || '';
      listCurrencyDecimals = res.currency_decimals ?? null;
      loading = false;

      if (drawRes.draw) {
        specialPrize = drawRes.draw.special_prize;
        grandPrize = drawRes.draw.grand_prize;
        firstPrizesText = drawRes.draw.first_prizes.join(', ');
        officialDrawLoaded = true;

        if (loadedInvoices.length > 0) {
          checking = true;
          try {
            const lotteryRes = await checkInvoiceLottery({
              year: targetYear,
              start_month: targetStartMonth,
              special_prize: drawRes.draw.special_prize,
              grand_prize: drawRes.draw.grand_prize,
              first_prizes: drawRes.draw.first_prizes,
            });
            if (seq !== loadSeq) {
              return;
            }
            checkResult = lotteryRes;
          } catch (err) {
            if (seq !== loadSeq) {
              return;
            }
            if (err instanceof ApiError && err.status === 401) {
              onUnauthorized();
              return;
            }
            checkError = err instanceof Error ? err.message : t(lang, 'invoices.checkError');
          } finally {
            if (seq === loadSeq) {
              checking = false;
            }
          }
        }
      } else {
        specialPrize = '';
        grandPrize = '';
        firstPrizesText = '';
        checkResult = null;
        officialDrawLoaded = false;

        const prev = getPrevBiMonthlyPeriod(targetYear, targetStartMonth);
        try {
          const prevDrawRes = await getInvoiceDraw(prev.year, prev.startMonth);
          if (seq === loadSeq && prevDrawRes.draw) {
            fallbackDraw = prevDrawRes.draw;
          }
        } catch {
          // Best-effort reference draw lookup
        }
      }
    } catch (err) {
      if (seq !== loadSeq) {
        return;
      }
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      loadError = err instanceof Error ? err.message : t(lang, 'invoices.loadError');
    } finally {
      if (seq === loadSeq) {
        loading = false;
      }
    }
  }

  $effect(() => {
    if (!isTwdUser) {
      loadSeq += 1;
      loading = false;
      loadError = '';
      invoices = [];
      specialPrize = '';
      grandPrize = '';
      firstPrizesText = '';
      checkResult = null;
      checkError = '';
      officialDrawLoaded = false;
      fallbackDraw = null;
      selectedCsvFile = null;
      importing = false;
      importSuccess = '';
      importError = '';
      return;
    }
    void loadInvoicesForPeriod(year, startMonth);
  });

  function prevPeriod(): void {
    if (startMonth <= 1) {
      startMonth = 11;
      year -= 1;
    } else {
      startMonth -= 2;
    }
  }

  function nextPeriod(): void {
    if (startMonth >= 11) {
      startMonth = 1;
      year += 1;
    } else {
      startMonth += 2;
    }
  }

  function handleCsvFileChange(event: Event): void {
    const input = event.currentTarget as HTMLInputElement;
    selectedCsvFile = input.files?.[0] ?? null;
    if (selectedCsvFile) {
      importError = '';
    }
  }

  async function loadReviewCount(): Promise<void> {
    try {
      reviewCount = (await getReview()).count;
    } catch {
      // The link to the review page is an extra; the import itself went well.
      reviewCount = 0;
    }
  }

  async function handleImportCsv(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    importError = '';
    importSuccess = '';

    if (!selectedCsvFile) {
      importError = t(lang, 'invoices.importSelectFile');
      return;
    }

    importing = true;
    try {
      const res = await importInvoicesCSV(selectedCsvFile);
      importSuccess = t(lang, 'invoices.importResult', {
        imported: res.imported,
        duplicates: res.skipped_duplicates,
      });
      selectedCsvFile = null;
      if (fileInputEl) {
        fileInputEl.value = '';
      }
      await Promise.all([loadInvoicesForPeriod(year, startMonth), loadReviewCount()]);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      importError = err instanceof Error ? err.message : t(lang, 'invoices.loadError');
    } finally {
      importing = false;
    }
  }

  function prizeLabel(tier: string): string {
    switch (tier.toLowerCase()) {
      case 'special':
      case 'special_prize':
        return t(lang, 'invoices.prizeSpecial');
      case 'grand':
      case 'grand_prize':
        return t(lang, 'invoices.prizeGrand');
      case 'first':
      case '1':
        return t(lang, 'invoices.prizeFirst');
      case 'second':
      case '2':
        return t(lang, 'invoices.prizeSecond');
      case 'third':
      case '3':
        return t(lang, 'invoices.prizeThird');
      case 'fourth':
      case '4':
        return t(lang, 'invoices.prizeFourth');
      case 'fifth':
      case '5':
        return t(lang, 'invoices.prizeFifth');
      case 'sixth':
      case '6':
        return t(lang, 'invoices.prizeSixth');
      default:
        return t(lang, 'invoices.noMatch');
    }
  }

  function isWinningResult(result: InvoicePrizeResult | undefined): boolean {
    if (!result) {
      return false;
    }
    return result.prize_amount > 0 && result.prize_tier.toLowerCase() !== 'none';
  }
</script>

{#if !isTwdUser}
  <div class="card bg-base-100 shadow-sm">
    <div class="p-6 text-center">
      <h1 class="text-lg font-semibold mb-2">{t(lang, 'invoices.twdOnlyTitle')}</h1>
      <p class="text-sm text-base-content/60 mb-4">{t(lang, 'invoices.twdOnlyDesc')}</p>
      <a href={settingsHref('general')} class="btn btn-primary btn-sm">{t(lang, 'invoices.goToSettings')}</a>
    </div>
  </div>
{:else}
  <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
    <div>
      <h1 class="text-lg font-semibold">{t(lang, 'invoices.title')}</h1>
      <p class="text-sm text-base-content/60 mb-0">{t(lang, 'invoices.subtitle')}</p>
    </div>

    <div class="join" role="group" aria-label={t(lang, 'invoices.periodNav')}>
      <button
        type="button"
        class="btn btn-sm join-item px-3"
        aria-label={t(lang, 'invoices.prevPeriod')}
        onclick={prevPeriod}
      >
        &lt;
      </button>
      <span class="btn btn-sm join-item px-3 font-semibold pointer-events-none">
        {periodLabel}
      </span>
      <button
        type="button"
        class="btn btn-sm join-item px-3"
        aria-label={t(lang, 'invoices.nextPeriod')}
        onclick={nextPeriod}
      >
        &gt;
      </button>
    </div>
  </div>

  <CarrierBarcodeCard {user} {onUserUpdated} {onUnauthorized} />

  <div id="invoice-csv-import-card" class="card bg-base-100 shadow-sm mb-4">
    <div class="p-4 sm:p-6">
      <h2 class="text-base font-semibold mb-1">{t(lang, 'invoices.importTitle')}</h2>
      <p class="text-sm text-base-content/60 mb-4">
        {t(lang, 'invoices.importHint')}<a
          href="https://www.einvoice.nat.gov.tw/portal/btc/mobile/btc502w/search"
          target="_blank"
          rel="noopener noreferrer"
          class="link link-primary"
        >{t(lang, 'invoices.importPortalLink')}</a>.
      </p>

      {#if importError}
        <div class="alert alert-error alert-soft text-sm py-2 mb-4" role="alert">
          <span>{importError}</span>
          <button
            type="button"
            class="btn btn-sm btn-ghost btn-circle"
            aria-label={t(lang, 'settings.close')}
            onclick={() => (importError = '')}
          >✕</button>
        </div>
      {/if}

      {#if importSuccess}
        <div class="alert alert-success alert-soft text-sm py-2 mb-4" role="alert">
          <span>
            {importSuccess}
            {#if reviewCount > 0}
              <a href="#/review" class="link font-medium block mt-1">
                {t(lang, 'review.importLink', { count: reviewCount })}
              </a>
            {/if}
          </span>
          <button
            type="button"
            class="btn btn-sm btn-ghost btn-circle"
            aria-label={t(lang, 'settings.close')}
            onclick={() => (importSuccess = '')}
          >✕</button>
        </div>
      {/if}

      <form
        onsubmit={handleImportCsv}
        class="flex flex-col items-stretch gap-2 sm:flex-row sm:items-center"
      >
        <input
          id="invoice-csv-file"
          bind:this={fileInputEl}
          type="file"
          accept=".csv,.txt"
          class="file-input file-input-sm w-full"
          disabled={importing}
          onchange={handleCsvFileChange}
        />
        <button
          id="import-csv-btn"
          type="submit"
          class="btn btn-outline btn-primary btn-sm text-nowrap"
          disabled={importing}
        >
          {#if importing}
            <span class="loading loading-spinner loading-sm me-1" role="status" aria-hidden="true"></span>
            {t(lang, 'invoices.importing')}
          {:else}
            {t(lang, 'invoices.importBtn')}
          {/if}
        </button>
      </form>
    </div>
  </div>

  <div class="card bg-base-100 shadow-sm mb-4">
    <div class="p-4 sm:p-6">
      {#if checkError}
        <div class="alert alert-error alert-soft text-sm mb-4" role="alert">
          <span>{checkError}</span>
          <button
            type="button"
            class="btn btn-sm btn-ghost btn-circle"
            aria-label={t(lang, 'settings.close')}
            onclick={() => (checkError = '')}
          >✕</button>
        </div>
      {/if}

      {#if officialDrawLoaded}
        <div class="flex flex-wrap items-center justify-between gap-2 mb-2">
          <span class="badge badge-success">
            {t(lang, 'invoices.officialNumbersLoaded')}
          </span>
        </div>

        <div class="grid grid-cols-12 gap-2 text-sm">
          <div class="col-span-6 sm:col-span-4">
            <div class="text-base-content/60">{t(lang, 'invoices.specialPrize')} <span class="text-xs text-base-content/50">· {t(lang, 'invoices.specialPrizeAmount')}</span></div>
            <div class="font-semibold font-mono">{specialPrize}</div>
          </div>
          <div class="col-span-6 sm:col-span-4">
            <div class="text-base-content/60">{t(lang, 'invoices.grandPrize')} <span class="text-xs text-base-content/50">· {t(lang, 'invoices.grandPrizeAmount')}</span></div>
            <div class="font-semibold font-mono">{grandPrize}</div>
          </div>
          <div class="col-span-12 sm:col-span-4">
            <div class="text-base-content/60">{t(lang, 'invoices.firstPrizes')} <span class="text-xs text-base-content/50">· {t(lang, 'invoices.firstPrizesHint')}</span></div>
            <div class="font-semibold font-mono">{firstPrizesText}</div>
          </div>
        </div>

        {#if checking}
          <div class="flex items-center gap-2 text-base-content/60 text-sm mt-4">
            <span class="loading loading-spinner loading-sm text-primary" role="status" aria-hidden="true"></span>
            <span>{t(lang, 'invoices.checking')}</span>
          </div>
        {/if}
      {:else if !loading && !loadError}
        <div class="alert py-2 px-3 text-sm" class:mb-4={Boolean(fallbackDraw)} class:mb-0={!fallbackDraw} role="status">
          <div class="min-w-0">
            <div>{t(lang, 'invoices.notDrawnYet')}</div>
            {#if nextDrawInfo.daysLeft > 0}
              <div class="flex flex-wrap items-center gap-x-1 gap-y-1 font-semibold text-primary mt-1" id="next-draw-countdown">
                {t(lang, 'invoices.nextDrawCountdown', { date: nextDrawInfo.dateStr })}
                <span class="badge badge-sm badge-primary badge-soft">{t(lang, 'invoices.daysLeft', { days: nextDrawInfo.daysLeft })}</span>
              </div>
            {:else if nextDrawInfo.daysLeft === 0}
              <div class="font-semibold text-success mt-1" id="next-draw-countdown">
                {t(lang, 'invoices.nextDrawToday', { date: nextDrawInfo.dateStr })}
              </div>
            {/if}
          </div>
        </div>

        {#if fallbackDraw}
          <div class="border border-base-300 rounded-box p-4 bg-base-200" id="fallback-draw-card">
            <div class="flex flex-wrap items-center justify-between gap-2 mb-2">
              <span class="badge badge-info">
                {t(lang, 'invoices.prevPeriodReference', { period: fallbackPeriodLabel })}
              </span>
              <button
                type="button"
                class="btn btn-outline btn-primary btn-sm"
                onclick={() => {
                  year = fallbackDraw!.year;
                  startMonth = fallbackDraw!.start_month;
                }}
              >
                {t(lang, 'invoices.viewPeriod', { period: fallbackPeriodLabel })}
              </button>
            </div>
            <div class="grid grid-cols-12 gap-2 text-sm">
              <div class="col-span-6 sm:col-span-4">
                <div class="text-base-content/60">{t(lang, 'invoices.specialPrize')} <span class="text-xs text-base-content/50">· {t(lang, 'invoices.specialPrizeAmount')}</span></div>
                <div class="font-semibold font-mono">{fallbackDraw.special_prize}</div>
              </div>
              <div class="col-span-6 sm:col-span-4">
                <div class="text-base-content/60">{t(lang, 'invoices.grandPrize')} <span class="text-xs text-base-content/50">· {t(lang, 'invoices.grandPrizeAmount')}</span></div>
                <div class="font-semibold font-mono">{fallbackDraw.grand_prize}</div>
              </div>
              <div class="col-span-12 sm:col-span-4">
                <div class="text-base-content/60">{t(lang, 'invoices.firstPrizes')} <span class="text-xs text-base-content/50">· {t(lang, 'invoices.firstPrizesHint')}</span></div>
                <div class="font-semibold font-mono">{fallbackDraw.first_prizes.join(', ')}</div>
              </div>
            </div>
          </div>
        {/if}
      {/if}
    </div>
  </div>

  {#if checkResult}
    {#if checkResult.winners.length > 0}
      <div class="alert alert-success alert-soft flex items-center justify-between gap-2 mb-4" role="alert">
        <div class="font-semibold">
          {t(lang, 'invoices.totalWon', {
            amount: `NT$${formatNumber(checkResult.total_prize, 0)}`,
          })}
        </div>
        <span class="badge badge-success">
          {checkResult.winners.length} / {checkResult.total_checked}
        </span>
      </div>
    {:else}
      <div class="alert mb-4" role="status">
        {t(lang, 'invoices.noWinners')}
      </div>
    {/if}
  {/if}

  {#if loadError}
    <div class="alert alert-error alert-soft flex items-center justify-between gap-2" role="alert">
      <span>{loadError}</span>
      <button
        type="button"
        class="btn btn-outline btn-error btn-sm"
        onclick={() => loadInvoicesForPeriod(year, startMonth)}
      >
        {t(lang, 'dashboard.retry')}
      </button>
    </div>
  {/if}

  {#if loading}
    <ListSkeleton {lang} variant="groups" />
  {:else if invoices.length === 0}
    <div class="card bg-base-100 shadow-sm">
      <div class="p-4 py-12 text-center text-base-content/60">
        <p class="mb-0">{t(lang, 'invoices.empty')}</p>
      </div>
    </div>
  {:else}
    <div class="motion-fade card bg-base-100 shadow-sm overflow-hidden">
      <div class="flex items-center justify-between gap-2 px-4 py-2 bg-base-200 border-b border-base-300">
        <span class="font-semibold text-sm">{periodLabel}</span>
        <span class="badge badge-ghost">
          {t(lang, 'invoices.scannedCount', { count: invoices.length })}
        </span>
      </div>

      <div class="flex flex-col">
        {#each invoices as inv (inv.id)}
          {@const itemSymbol = inv.currency_symbol || symbol}
          {@const itemDecimals = inv.currency_decimals ?? decimals}
          {@const prize = prizeMap.get(inv.id)}
          {@const won = isWinningResult(prize)}
          <div class="flex items-center justify-between gap-2 px-4 py-2 bg-base-100 border-b border-base-300 last:border-b-0">
            <div class="min-w-0 grow overflow-hidden">
              <div class="flex flex-wrap items-center gap-2">
                <span class="badge badge-ghost font-mono">
                  {inv.invoice_number}
                </span>
                {#if inv.category_name}
                  <span class="badge badge-neutral">
                    {translateCategory(lang, inv.category_name)}
                  </span>
                {/if}
                {#if checkResult}
                  {#if won && prize}
                    <span class="badge badge-success">
                      {prizeLabel(prize.prize_tier)} (+NT${formatNumber(prize.prize_amount, 0)})
                    </span>
                  {:else}
                    <span class="badge badge-ghost font-normal">
                      {t(lang, 'invoices.noMatch')}
                    </span>
                  {/if}
                {/if}
              </div>
              <div class="text-sm text-base-content/60 truncate mt-1">
                <span>{formatDayHeader(inv.date, lang)}</span>
                {#if inv.note}
                  <span> · {inv.note}</span>
                {/if}
              </div>
            </div>

            <div class="amount font-semibold shrink-0 text-error">
              {itemSymbol}{formatNumber(inv.amount, itemDecimals)}
            </div>
          </div>
        {/each}
      </div>
    </div>
  {/if}
{/if}

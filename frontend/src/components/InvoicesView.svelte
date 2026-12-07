<script lang="ts">
  import { untrack } from 'svelte';
  import {
    ApiError,
    checkInvoiceLottery,
    getInvoiceDraw,
    getInvoices,
    importInvoicesCSV,
  } from '../lib/api';
  import { formatDayHeader, formatNumber, todayISO } from '../lib/format';
  import { t, translateCategory } from '../lib/i18n';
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
    const map = new Map<number, InvoicePrizeResult>();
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
      await loadInvoicesForPeriod(year, startMonth);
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
  <div class="card card-compact border-0 shadow-sm">
    <div class="card-body p-4 text-center">
      <h1 class="h5 fw-semibold mb-2">{t(lang, 'invoices.twdOnlyTitle')}</h1>
      <p class="text-body-secondary small mb-3">{t(lang, 'invoices.twdOnlyDesc')}</p>
      <a href="#/settings" class="btn btn-primary btn-sm">{t(lang, 'invoices.goToSettings')}</a>
    </div>
  </div>
{:else}
  <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-3">
    <div>
      <h1 class="h5 fw-semibold mb-0">{t(lang, 'invoices.title')}</h1>
      <p class="text-body-secondary small mb-0">{t(lang, 'invoices.subtitle')}</p>
    </div>

    <div class="btn-group" role="group" aria-label={t(lang, 'invoices.periodNav')}>
      <button
        type="button"
        class="btn btn-outline-secondary btn-sm px-3"
        aria-label={t(lang, 'invoices.prevPeriod')}
        onclick={prevPeriod}
      >
        &lt;
      </button>
      <span class="btn month-label border btn-sm fw-semibold px-3 pe-none">
        {periodLabel}
      </span>
      <button
        type="button"
        class="btn btn-outline-secondary btn-sm px-3"
        aria-label={t(lang, 'invoices.nextPeriod')}
        onclick={nextPeriod}
      >
        &gt;
      </button>
    </div>
  </div>

  <CarrierBarcodeCard {user} {onUserUpdated} {onUnauthorized} />

  <div id="invoice-csv-import-card" class="card card-compact border-0 shadow-sm mb-3">
    <div class="card-body p-3 p-sm-4">
      <h2 class="h6 fw-semibold mb-1">{t(lang, 'invoices.importTitle')}</h2>
      <p class="text-body-secondary small mb-3">
        {t(lang, 'invoices.importHint')}<a
          href="https://www.einvoice.nat.gov.tw/portal/btc/mobile/btc502w/search"
          target="_blank"
          rel="noopener noreferrer"
          class="link-primary"
        >{t(lang, 'invoices.importPortalLink')}</a>.
      </p>

      {#if importError}
        <div class="alert alert-danger alert-dismissible fade show small py-2 mb-3" role="alert">
          <span>{importError}</span>
          <button
            type="button"
            class="btn-close"
            aria-label={t(lang, 'settings.close')}
            onclick={() => (importError = '')}
          ></button>
        </div>
      {/if}

      {#if importSuccess}
        <div class="alert alert-success alert-dismissible fade show small py-2 mb-3" role="alert">
          <span>{importSuccess}</span>
          <button
            type="button"
            class="btn-close"
            aria-label={t(lang, 'settings.close')}
            onclick={() => (importSuccess = '')}
          ></button>
        </div>
      {/if}

      <form
        onsubmit={handleImportCsv}
        class="d-flex flex-column flex-sm-row align-items-stretch align-items-sm-center gap-2"
      >
        <input
          id="invoice-csv-file"
          bind:this={fileInputEl}
          type="file"
          accept=".csv,.txt"
          class="form-control form-control-sm"
          disabled={importing}
          onchange={handleCsvFileChange}
        />
        <button
          id="import-csv-btn"
          type="submit"
          class="btn btn-outline-primary btn-sm text-nowrap"
          disabled={importing}
        >
          {#if importing}
            <span class="spinner-border spinner-border-sm me-1" role="status" aria-hidden="true"></span>
            {t(lang, 'invoices.importing')}
          {:else}
            {t(lang, 'invoices.importBtn')}
          {/if}
        </button>
      </form>
    </div>
  </div>

  <div class="card card-compact border-0 shadow-sm mb-3">
    <div class="card-body p-3 p-sm-4">
      {#if checkError}
        <div class="alert alert-danger alert-dismissible fade show small" role="alert">
          <span>{checkError}</span>
          <button
            type="button"
            class="btn-close"
            aria-label={t(lang, 'settings.close')}
            onclick={() => (checkError = '')}
          ></button>
        </div>
      {/if}

      {#if officialDrawLoaded}
        <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-2">
          <span class="badge rounded-pill text-bg-success">
            {t(lang, 'invoices.officialNumbersLoaded')}
          </span>
        </div>

        <div class="row g-2 small">
          <div class="col-6 col-sm-4">
            <div class="text-body-secondary">{t(lang, 'invoices.specialPrize')}</div>
            <div class="fw-semibold font-monospace">{specialPrize}</div>
          </div>
          <div class="col-6 col-sm-4">
            <div class="text-body-secondary">{t(lang, 'invoices.grandPrize')}</div>
            <div class="fw-semibold font-monospace">{grandPrize}</div>
          </div>
          <div class="col-12 col-sm-4">
            <div class="text-body-secondary">{t(lang, 'invoices.firstPrizes')}</div>
            <div class="fw-semibold font-monospace">{firstPrizesText}</div>
          </div>
        </div>

        {#if checking}
          <div class="d-flex align-items-center gap-2 text-body-secondary small mt-3">
            <span class="spinner-border spinner-border-sm text-primary" role="status" aria-hidden="true"></span>
            <span>{t(lang, 'invoices.checking')}</span>
          </div>
        {/if}
      {:else if !loading && !loadError}
        <div class="alert alert-secondary py-2 px-3 small" class:mb-3={Boolean(fallbackDraw)} class:mb-0={!fallbackDraw} role="status">
          <div>{t(lang, 'invoices.notDrawnYet')}</div>
          {#if nextDrawInfo.daysLeft > 0}
            <div class="fw-semibold text-primary mt-1" id="next-draw-countdown">
              {t(lang, 'invoices.nextDrawCountdown', {
                date: nextDrawInfo.dateStr,
                days: nextDrawInfo.daysLeft,
              })}
            </div>
          {:else if nextDrawInfo.daysLeft === 0}
            <div class="fw-semibold text-success mt-1" id="next-draw-countdown">
              {t(lang, 'invoices.nextDrawToday', { date: nextDrawInfo.dateStr })}
            </div>
          {/if}
        </div>

        {#if fallbackDraw}
          <div class="border rounded p-3 bg-body-tertiary" id="fallback-draw-card">
            <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-2">
              <span class="badge rounded-pill text-bg-info">
                {t(lang, 'invoices.prevPeriodReference', { period: fallbackPeriodLabel })}
              </span>
              <button
                type="button"
                class="btn btn-outline-primary btn-sm"
                onclick={() => {
                  year = fallbackDraw!.year;
                  startMonth = fallbackDraw!.start_month;
                }}
              >
                {t(lang, 'invoices.viewPeriod', { period: fallbackPeriodLabel })}
              </button>
            </div>
            <div class="row g-2 small">
              <div class="col-6 col-sm-4">
                <div class="text-body-secondary">{t(lang, 'invoices.specialPrize')}</div>
                <div class="fw-semibold font-monospace">{fallbackDraw.special_prize}</div>
              </div>
              <div class="col-6 col-sm-4">
                <div class="text-body-secondary">{t(lang, 'invoices.grandPrize')}</div>
                <div class="fw-semibold font-monospace">{fallbackDraw.grand_prize}</div>
              </div>
              <div class="col-12 col-sm-4">
                <div class="text-body-secondary">{t(lang, 'invoices.firstPrizes')}</div>
                <div class="fw-semibold font-monospace">{fallbackDraw.first_prizes.join(', ')}</div>
              </div>
            </div>
          </div>
        {/if}
      {/if}
    </div>
  </div>

  {#if checkResult}
    {#if checkResult.winners.length > 0}
      <div class="alert alert-success d-flex align-items-center justify-content-between gap-2 mb-3" role="alert">
        <div class="fw-semibold">
          {t(lang, 'invoices.totalWon', {
            amount: `NT$${formatNumber(checkResult.total_prize, 0)}`,
          })}
        </div>
        <span class="badge rounded-pill text-bg-success">
          {checkResult.winners.length} / {checkResult.total_checked}
        </span>
      </div>
    {:else}
      <div class="alert alert-secondary mb-3" role="status">
        {t(lang, 'invoices.noWinners')}
      </div>
    {/if}
  {/if}

  {#if loadError}
    <div class="alert alert-danger d-flex align-items-center justify-content-between gap-2" role="alert">
      <span>{loadError}</span>
      <button
        type="button"
        class="btn btn-outline-danger btn-sm"
        onclick={() => loadInvoicesForPeriod(year, startMonth)}
      >
        {t(lang, 'dashboard.retry')}
      </button>
    </div>
  {/if}

  {#if loading}
    <div class="card card-compact border-0 shadow-sm">
      <div class="card-body py-5 text-center text-body-secondary">
        <div class="spinner-border spinner-border-sm text-primary me-2" role="status">
          <span class="visually-hidden">{t(lang, 'dashboard.loading')}</span>
        </div>
        <span>{t(lang, 'dashboard.loading')}</span>
      </div>
    </div>
  {:else if invoices.length === 0}
    <div class="card card-compact border-0 shadow-sm">
      <div class="card-body py-5 text-center text-body-secondary">
        <p class="mb-0">{t(lang, 'invoices.empty')}</p>
      </div>
    </div>
  {:else}
    <div class="card card-compact border-0 shadow-sm overflow-hidden">
      <div class="card-header bg-body-tertiary border-bottom py-2 px-3 d-flex align-items-center justify-content-between gap-2">
        <span class="fw-semibold small">{periodLabel}</span>
        <span class="badge rounded-pill bg-body-secondary text-body border fw-normal">
          {t(lang, 'invoices.scannedCount', { count: invoices.length })}
        </span>
      </div>

      <div class="list-group list-group-flush">
        {#each invoices as inv (inv.id)}
          {@const itemSymbol = inv.currency_symbol || symbol}
          {@const itemDecimals = inv.currency_decimals ?? decimals}
          {@const prize = prizeMap.get(inv.id)}
          {@const won = isWinningResult(prize)}
          <div class="list-group-item bg-body text-body px-3 py-2 d-flex align-items-center justify-content-between gap-2">
            <div class="min-w-0 flex-grow-1 overflow-hidden">
              <div class="d-flex flex-wrap align-items-center gap-2">
                <span class="badge bg-body-secondary text-body border font-monospace">
                  {inv.invoice_number}
                </span>
                {#if inv.category_name}
                  <span class="badge rounded-pill text-bg-secondary">
                    {translateCategory(lang, inv.category_name)}
                  </span>
                {/if}
                {#if checkResult}
                  {#if won && prize}
                    <span class="badge rounded-pill text-bg-success">
                      {prizeLabel(prize.prize_tier)} (+NT${formatNumber(prize.prize_amount, 0)})
                    </span>
                  {:else}
                    <span class="badge rounded-pill bg-body-secondary text-body-secondary border fw-normal">
                      {t(lang, 'invoices.noMatch')}
                    </span>
                  {/if}
                {/if}
              </div>
              <div class="small text-body-secondary text-truncate mt-1">
                <span>{formatDayHeader(inv.date, lang)}</span>
                {#if inv.note}
                  <span> · {inv.note}</span>
                {/if}
              </div>
            </div>

            <div class="fw-semibold text-nowrap flex-shrink-0 text-danger">
              {itemSymbol}{formatNumber(inv.amount, itemDecimals)}
            </div>
          </div>
        {/each}
      </div>
    </div>
  {/if}
{/if}

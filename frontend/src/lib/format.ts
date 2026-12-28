export function resolveLocale(langCode = 'en'): string {
  if (langCode === 'zh-TW') {
    return 'zh-TW';
  }
  if (langCode === 'id') {
    return 'id-ID';
  }
  return 'en-US';
}

export function formatNumber(n: number, decimals = 0): string {
  const safeDecimals = Number.isInteger(decimals) && decimals >= 0 && decimals <= 20 ? decimals : 0;
  const value = Number.isFinite(n) ? n : 0;
  return new Intl.NumberFormat('en-US', {
    minimumFractionDigits: safeDecimals,
    maximumFractionDigits: safeDecimals,
  }).format(value);
}

export function formatDayHeader(dateStr: string, langCode = 'en'): string {
  const parts = dateStr.split('-').map(Number);
  if (parts.length !== 3 || parts.some((p) => Number.isNaN(p))) {
    return dateStr;
  }
  const [year, month, day] = parts;
  const date = new Date(year, month - 1, day);
  if (Number.isNaN(date.getTime())) {
    return dateStr;
  }
  return new Intl.DateTimeFormat(resolveLocale(langCode), {
    weekday: 'short',
    month: 'short',
    day: 'numeric',
    year: 'numeric',
  }).format(date);
}

export function formatMonthYear(year: number, month: number, langCode = 'en'): string {
  const date = new Date(year, month - 1, 1);
  return new Intl.DateTimeFormat(resolveLocale(langCode), {
    month: 'long',
    year: 'numeric',
  }).format(date);
}

/** Day and month of an ISO date without the year, e.g. "December 31" or "Dec 31". */
export function formatDayMonth(dateStr: string, langCode = 'en', month: 'long' | 'short' = 'long'): string {
  const date = new Date(`${dateStr}T00:00:00`);
  if (Number.isNaN(date.getTime())) {
    return dateStr;
  }
  return new Intl.DateTimeFormat(resolveLocale(langCode), { month, day: 'numeric' }).format(date);
}

/** Date of a point in time, on this device's calendar, e.g. "Dec 28, 2026". */
export function formatTimestampDate(timestamp: string, langCode = 'en'): string {
  const date = new Date(timestamp);
  if (Number.isNaN(date.getTime())) {
    return '';
  }
  return new Intl.DateTimeFormat(resolveLocale(langCode), { dateStyle: 'medium' }).format(date);
}

/** Short month name (e.g. "Jan", "1月", "Jan") for the month picker. */
export function formatMonthShort(month: number, langCode = 'en'): string {
  return new Intl.DateTimeFormat(resolveLocale(langCode), { month: 'short' }).format(
    new Date(2000, month - 1, 1),
  );
}

export function capitalize(s: string): string {
  const trimmed = s.trim();
  if (!trimmed) {
    return '';
  }
  return trimmed
    .split(/\s+/)
    .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
    .join(' ');
}

function localTodayISO(): string {
  const now = new Date();
  const year = now.getFullYear();
  const month = String(now.getMonth() + 1).padStart(2, '0');
  const day = String(now.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
}

export function todayISO(timeZone?: string): string {
  const tz = timeZone?.trim();
  if (!tz) {
    return localTodayISO();
  }
  try {
    return new Intl.DateTimeFormat('en-CA', {
      timeZone: tz,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
    }).format(new Date());
  } catch {
    return localTodayISO();
  }
}

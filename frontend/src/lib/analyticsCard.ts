import { formatMonthYear, formatNumber } from './format';
import { t, translateCategory } from './i18n';
import type { AnalyticsResponse } from './types';

const CARD_WIDTH = 800;
const CARD_HEIGHT = 480;
const CARD_RADIUS = 16;
const TOP_BAR_HEIGHT = 6;
const FOOTER_LOGO_SIZE = 20;
const FOOTER_LOGO_GAP = 6;
/** App logo drawn beside "Line Money Manager" in the card footer (served from public/). */
export const SHARE_CARD_LOGO_URL = '/icon/money_manager_trans_v1.png';
const FONT_FAMILY =
  '"Plus Jakarta Sans Variable", -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Noto Sans TC", "Helvetica Neue", Arial, sans-serif';

/**
 * Hex copies of the daisyUI theme tokens in app.css ("lmm-light" / "lmm-dark").
 * Canvas and LINE Flex messages cannot use CSS variables, so the card keeps its
 * own copy; analyticsCard.test.ts checks these stay in step with app.css.
 */
export const SHARE_CARD_THEME_TOKENS = {
  light: {
    base100: '#ffffff',
    base200: '#f3f6f4',
    base300: '#e3e9e5',
    baseContent: '#17201b',
    primary: '#06c755',
    neutral: '#17201b',
    info: '#2f80ed',
    success: '#0a9e4b',
    warning: '#f2a516',
    error: '#e5484d',
  },
  dark: {
    base100: '#1b211e',
    base200: '#131815',
    base300: '#2a332e',
    baseContent: '#e8efea',
    primary: '#06c755',
    neutral: '#2a332e',
    info: '#5aa2ff',
    success: '#2fd477',
    warning: '#f5b83d',
    error: '#ff6b6f',
  },
} as const;

type ThemeName = keyof typeof SHARE_CARD_THEME_TOKENS;

/**
 * Category colours in the same order as the Spending Breakdown
 * (lib/chartColors.ts): primary, info, error, warning, two fixed hues, then a
 * muted grey (base-content at 45% over base-100, pre-mixed for canvas).
 */
export const SHARE_CARD_CATEGORY_COLORS: Record<ThemeName, readonly string[]> = {
  light: [
    SHARE_CARD_THEME_TOKENS.light.primary,
    SHARE_CARD_THEME_TOKENS.light.info,
    SHARE_CARD_THEME_TOKENS.light.error,
    SHARE_CARD_THEME_TOKENS.light.warning,
    '#8e6ad8',
    '#14b8a6',
    '#979b98',
  ],
  dark: [
    SHARE_CARD_THEME_TOKENS.dark.primary,
    SHARE_CARD_THEME_TOKENS.dark.info,
    SHARE_CARD_THEME_TOKENS.dark.error,
    SHARE_CARD_THEME_TOKENS.dark.warning,
    '#8e6ad8',
    '#14b8a6',
    '#777e7a',
  ],
};

function shareCardCategoryColor(theme: ThemeName, idx: number): string {
  const colors = SHARE_CARD_CATEGORY_COLORS[theme];
  return colors[idx % colors.length];
}

export interface CardThemePalette {
  cardBg: string;
  cardBorder: string;
  kpiBg: string;
  kpiBorder: string;
  textPrimary: string;
  textSecondary: string;
  textMuted: string;
  divider: string;
  trackBg: string;
  accentBar: string;
  /** Income and a positive balance. The darker "success" green keeps text readable on white. */
  positiveColor: string;
  expenseColor: string;
  pillPositiveBg: string;
  pillNegativeBg: string;
}

/** Muted text colours are base-content at 80% / 60% over base-100, pre-mixed. */
export const SHARE_CARD_PALETTES: Record<ThemeName, CardThemePalette> = {
  light: {
    cardBg: SHARE_CARD_THEME_TOKENS.light.base100,
    cardBorder: SHARE_CARD_THEME_TOKENS.light.base300,
    kpiBg: SHARE_CARD_THEME_TOKENS.light.base200,
    kpiBorder: SHARE_CARD_THEME_TOKENS.light.base300,
    textPrimary: SHARE_CARD_THEME_TOKENS.light.baseContent,
    textSecondary: '#454d49',
    textMuted: '#747976',
    divider: SHARE_CARD_THEME_TOKENS.light.base300,
    trackBg: SHARE_CARD_THEME_TOKENS.light.base300,
    accentBar: SHARE_CARD_THEME_TOKENS.light.primary,
    positiveColor: SHARE_CARD_THEME_TOKENS.light.success,
    expenseColor: SHARE_CARD_THEME_TOKENS.light.error,
    pillPositiveBg: '#daf0e4',
    pillNegativeBg: '#fbe4e4',
  },
  dark: {
    cardBg: SHARE_CARD_THEME_TOKENS.dark.base100,
    cardBorder: SHARE_CARD_THEME_TOKENS.dark.base300,
    kpiBg: SHARE_CARD_THEME_TOKENS.dark.base200,
    kpiBorder: SHARE_CARD_THEME_TOKENS.dark.base300,
    textPrimary: SHARE_CARD_THEME_TOKENS.dark.baseContent,
    textSecondary: '#bfc6c1',
    textMuted: '#969d98',
    divider: SHARE_CARD_THEME_TOKENS.dark.base300,
    trackBg: SHARE_CARD_THEME_TOKENS.dark.base300,
    accentBar: SHARE_CARD_THEME_TOKENS.dark.primary,
    positiveColor: SHARE_CARD_THEME_TOKENS.dark.success,
    expenseColor: SHARE_CARD_THEME_TOKENS.dark.error,
    pillPositiveBg: 'rgba(47, 212, 119, 0.16)',
    pillNegativeBg: 'rgba(255, 107, 111, 0.16)',
  },
};

/**
 * Loads the footer logo for renderAnalyticsCardDataUrl. Resolves to null when
 * the image cannot be loaded, so the card is still drawn with the text alone.
 */
export function loadShareCardLogo(src: string = SHARE_CARD_LOGO_URL): Promise<HTMLImageElement | null> {
  return new Promise((resolve) => {
    const image = new Image();
    image.onload = () => resolve(image);
    image.onerror = () => resolve(null);
    image.src = src;
  });
}

function formatCurrencyAmount(
  amount: number,
  symbol: string,
  decimals: number,
  allowNegative = false,
): string {
  const safeAmount = Number.isFinite(amount) ? amount : 0;
  if (allowNegative && safeAmount < 0) {
    return `-${symbol}${formatNumber(Math.abs(safeAmount), decimals)}`;
  }
  return `${symbol}${formatNumber(safeAmount, decimals)}`;
}

function drawRoundedRectPath(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  width: number,
  height: number,
  radius: number,
): void {
  const r = Math.min(radius, width / 2, height / 2);
  ctx.beginPath();
  ctx.moveTo(x + r, y);
  ctx.lineTo(x + width - r, y);
  ctx.arcTo(x + width, y, x + width, y + r, r);
  ctx.lineTo(x + width, y + height - r);
  ctx.arcTo(x + width, y + height, x + width - r, y + height, r);
  ctx.lineTo(x + r, y + height);
  ctx.arcTo(x, y + height, x, y + height - r, r);
  ctx.lineTo(x, y + r);
  ctx.arcTo(x, y, x + r, y, r);
  ctx.closePath();
}

function truncateText(
  ctx: CanvasRenderingContext2D,
  text: string,
  maxWidth: number,
): string {
  if (maxWidth <= 0) {
    return '';
  }
  if (ctx.measureText(text).width <= maxWidth) {
    return text;
  }
  const ellipsis = '…';
  let end = text.length;
  while (end > 0 && ctx.measureText(`${text.slice(0, end)}${ellipsis}`).width > maxWidth) {
    end -= 1;
  }
  return end > 0 ? `${text.slice(0, end)}${ellipsis}` : ellipsis;
}

function fitFontText(
  ctx: CanvasRenderingContext2D,
  text: string,
  maxWidth: number,
  startSize: number,
  minSize: number,
  weight: string,
): { fontSize: number; text: string } {
  let fontSize = startSize;
  while (fontSize > minSize) {
    ctx.font = `${weight} ${fontSize}px ${FONT_FAMILY}`;
    if (ctx.measureText(text).width <= maxWidth) {
      return { fontSize, text };
    }
    fontSize -= 1;
  }
  ctx.font = `${weight} ${minSize}px ${FONT_FAMILY}`;
  return { fontSize: minSize, text: truncateText(ctx, text, maxWidth) };
}

/**
 * Renders a 2x retina monthly analytics summary card onto an HTML5 Canvas
 * and returns a PNG data URL. Pass the image from loadShareCardLogo to draw
 * the app logo in the footer; without it the footer shows the app name only.
 */
export function renderAnalyticsCardDataUrl(
  analytics: AnalyticsResponse,
  lang: string,
  displayName: string,
  theme: 'light' | 'dark',
  logo: CanvasImageSource | null = null,
): string {
  const canvas = document.createElement('canvas');
  canvas.width = CARD_WIDTH * 2;
  canvas.height = CARD_HEIGHT * 2;

  const ctx = canvas.getContext('2d');
  if (!ctx) {
    return '';
  }

  ctx.scale(2, 2);

  const palette = SHARE_CARD_PALETTES[theme];
  const padX = 36;
  const contentWidth = CARD_WIDTH - padX * 2;
  const monthLabel = formatMonthYear(analytics.year, analytics.month, lang);
  const accountName = displayName.trim() || t(lang, 'nav.defaultUser');
  const symbol = analytics.currency_symbol;
  const decimals = analytics.currency_decimals;

  // Clip to rounded card bounds and fill card background + top accent bar
  ctx.save();
  drawRoundedRectPath(ctx, 0.5, 0.5, CARD_WIDTH - 1, CARD_HEIGHT - 1, CARD_RADIUS);
  ctx.clip();

  ctx.fillStyle = palette.cardBg;
  ctx.fillRect(0, 0, CARD_WIDTH, CARD_HEIGHT);

  ctx.fillStyle = palette.accentBar;
  ctx.fillRect(0, 0, CARD_WIDTH, TOP_BAR_HEIGHT);
  ctx.restore();

  // Subtle card border
  drawRoundedRectPath(ctx, 0.5, 0.5, CARD_WIDTH - 1, CARD_HEIGHT - 1, CARD_RADIUS);
  ctx.strokeStyle = palette.cardBorder;
  ctx.lineWidth = 1;
  ctx.stroke();

  // Header: Savings Rate pill badge on right
  let pillWidth = 0;
  const { savings_rate: savingsRate } = analytics.summary;
  if (savingsRate !== null) {
    const isPositive = savingsRate >= 0;
    const pillText = `${savingsRate.toFixed(1)}% ${t(lang, 'analytics.savingsRate')}`;
    ctx.font = `600 13px ${FONT_FAMILY}`;
    const textMetrics = ctx.measureText(pillText);
    const pillPadX = 14;
    const pillHeight = 30;
    pillWidth = textMetrics.width + pillPadX * 2;
    const pillX = CARD_WIDTH - padX - pillWidth;
    const pillY = 30;

    drawRoundedRectPath(ctx, pillX, pillY, pillWidth, pillHeight, 15);
    ctx.fillStyle = isPositive ? palette.pillPositiveBg : palette.pillNegativeBg;
    ctx.fill();

    ctx.fillStyle = isPositive ? palette.positiveColor : palette.expenseColor;
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.fillText(pillText, pillX + pillWidth / 2, pillY + pillHeight / 2 + 0.5);
  }

  // Header: month & account name on left (the app name sits in the footer)
  const headerMaxWidth = pillWidth > 0 ? contentWidth - pillWidth - 16 : contentWidth;
  ctx.textAlign = 'left';
  ctx.textBaseline = 'alphabetic';

  ctx.font = `700 22px ${FONT_FAMILY}`;
  ctx.fillStyle = palette.textPrimary;
  ctx.fillText(truncateText(ctx, monthLabel, headerMaxWidth), padX, 46);

  ctx.font = `500 14px ${FONT_FAMILY}`;
  ctx.fillStyle = palette.textMuted;
  ctx.fillText(truncateText(ctx, accountName, headerMaxWidth), padX, 70);

  // Header divider
  ctx.strokeStyle = palette.divider;
  ctx.lineWidth = 1;
  ctx.beginPath();
  ctx.moveTo(padX, 92);
  ctx.lineTo(CARD_WIDTH - padX, 92);
  ctx.stroke();

  // 3 KPI boxes side-by-side
  const kpiTop = 112;
  const kpiHeight = 90;
  const kpiGap = 16;
  const kpiWidth = (contentWidth - kpiGap * 2) / 3;
  const netBalance = analytics.summary.balance;

  const kpis = [
    {
      label: t(lang, 'dashboard.income'),
      value: formatCurrencyAmount(analytics.summary.income, symbol, decimals),
      color: palette.positiveColor,
    },
    {
      label: t(lang, 'dashboard.expenses'),
      value: formatCurrencyAmount(analytics.summary.expense, symbol, decimals),
      color: palette.expenseColor,
    },
    {
      label: t(lang, 'analytics.netBalance'),
      value: formatCurrencyAmount(netBalance, symbol, decimals, true),
      color: netBalance >= 0 ? palette.positiveColor : palette.expenseColor,
    },
  ];

  kpis.forEach((kpi, index) => {
    const x = padX + index * (kpiWidth + kpiGap);
    drawRoundedRectPath(ctx, x, kpiTop, kpiWidth, kpiHeight, 12);
    ctx.fillStyle = palette.kpiBg;
    ctx.fill();
    ctx.strokeStyle = palette.kpiBorder;
    ctx.lineWidth = 1;
    ctx.stroke();

    ctx.textAlign = 'left';
    ctx.textBaseline = 'alphabetic';
    ctx.font = `600 12px ${FONT_FAMILY}`;
    ctx.fillStyle = palette.textMuted;
    ctx.fillText(truncateText(ctx, kpi.label, kpiWidth - 32), x + 16, kpiTop + 28);

    const fitted = fitFontText(ctx, kpi.value, kpiWidth - 32, 22, 14, '700');
    ctx.font = `700 ${fitted.fontSize}px ${FONT_FAMILY}`;
    ctx.fillStyle = kpi.color;
    ctx.fillText(fitted.text, x + 16, kpiTop + 64);
  });

  // Top 3 Spending Categories section
  const catSectionTop = 232;
  ctx.textAlign = 'left';
  ctx.textBaseline = 'alphabetic';
  ctx.font = `600 14px ${FONT_FAMILY}`;
  ctx.fillStyle = palette.textSecondary;
  ctx.fillText(t(lang, 'analytics.topCategories'), padX, catSectionTop);

  const topCategories = analytics.expense_categories.slice(0, 3);
  if (topCategories.length === 0) {
    ctx.font = `400 14px ${FONT_FAMILY}`;
    ctx.fillStyle = palette.textMuted;
    ctx.textAlign = 'center';
    ctx.fillText(t(lang, 'analytics.noExpenses'), CARD_WIDTH / 2, 326);
  } else {
    topCategories.forEach((cat, idx) => {
      const rowY = 262 + idx * 50;
      const dotColor = shareCardCategoryColor(theme, idx);
      const catLabel = translateCategory(lang, cat.category_name);
      const amountLabel = formatCurrencyAmount(cat.amount, symbol, decimals);
      const pctLabel = `${cat.percentage.toFixed(1)}%`;
      const rightLabel = `${amountLabel} (${pctLabel})`;

      // Colored dot
      ctx.beginPath();
      ctx.arc(padX + 5, rowY - 4, 5, 0, Math.PI * 2);
      ctx.fillStyle = dotColor;
      ctx.fill();

      // Right-aligned amount + percentage
      ctx.font = `600 13px ${FONT_FAMILY}`;
      const rightWidth = ctx.measureText(rightLabel).width;
      ctx.textAlign = 'right';
      ctx.fillStyle = palette.textPrimary;
      ctx.fillText(rightLabel, CARD_WIDTH - padX, rowY);

      // Left-aligned category name
      ctx.textAlign = 'left';
      ctx.font = `500 14px ${FONT_FAMILY}`;
      ctx.fillStyle = palette.textPrimary;
      const maxCatWidth = contentWidth - rightWidth - 32;
      ctx.fillText(truncateText(ctx, catLabel, maxCatWidth), padX + 18, rowY);

      // Proportional progress bar
      const barY = rowY + 12;
      const barHeight = 8;
      drawRoundedRectPath(ctx, padX, barY, contentWidth, barHeight, 4);
      ctx.fillStyle = palette.trackBg;
      ctx.fill();

      const clampedPct = Math.max(0, Math.min(100, cat.percentage));
      if (clampedPct > 0) {
        const fillWidth = Math.max(8, (clampedPct / 100) * contentWidth);
        drawRoundedRectPath(ctx, padX, barY, fillWidth, barHeight, 4);
        ctx.fillStyle = dotColor;
        ctx.fill();
      }
    });
  }

  // Footer
  ctx.strokeStyle = palette.divider;
  ctx.lineWidth = 1;
  ctx.beginPath();
  ctx.moveTo(padX, 424);
  ctx.lineTo(CARD_WIDTH - padX, 424);
  ctx.stroke();

  const txCountText = t(lang, 'analytics.transactionsCount', {
    count: analytics.summary.transaction_count,
  });
  const dailyAvgLabel = t(lang, 'analytics.dailyAvgSpend');
  const dailyAvgValue = formatCurrencyAmount(
    analytics.summary.daily_avg_expense,
    symbol,
    decimals,
  );
  const footerLeft = `${txCountText} • ${dailyAvgLabel}: ${dailyAvgValue}`;
  const footerRight = t(lang, 'analytics.generatedBy');

  const footerBaseline = 452;
  ctx.font = `600 12px ${FONT_FAMILY}`;
  const footerTextWidth = ctx.measureText(footerRight).width;
  const footerRightWidth = logo ? footerTextWidth + FOOTER_LOGO_GAP + FOOTER_LOGO_SIZE : footerTextWidth;

  ctx.textAlign = 'right';
  ctx.fillStyle = palette.textSecondary;
  ctx.fillText(footerRight, CARD_WIDTH - padX, footerBaseline);

  if (logo) {
    const logoX = CARD_WIDTH - padX - footerTextWidth - FOOTER_LOGO_GAP - FOOTER_LOGO_SIZE;
    // Centre the logo on the text's x-height rather than its baseline.
    const logoY = footerBaseline - 4 - FOOTER_LOGO_SIZE / 2;
    ctx.drawImage(logo, logoX, logoY, FOOTER_LOGO_SIZE, FOOTER_LOGO_SIZE);
  }

  ctx.font = `500 12px ${FONT_FAMILY}`;

  ctx.textAlign = 'left';
  ctx.fillStyle = palette.textMuted;
  ctx.fillText(
    truncateText(ctx, footerLeft, contentWidth - footerRightWidth - 16),
    padX,
    footerBaseline,
  );

  return canvas.toDataURL('image/png');
}

/**
 * Builds a LINE Flex Message bubble payload and plain-text clipboard fallback
 * for sharing a monthly analytics summary.
 */
export function buildAnalyticsFlexPayload(
  analytics: AnalyticsResponse,
  lang: string,
  displayName: string,
): { altText: string; contents: Record<string, unknown>; fallbackText: string } {
  const monthLabel = formatMonthYear(analytics.year, analytics.month, lang);
  const accountName = displayName.trim() || t(lang, 'nav.defaultUser');
  const symbol = analytics.currency_symbol;
  const decimals = analytics.currency_decimals;

  const incomeText = formatCurrencyAmount(analytics.summary.income, symbol, decimals);
  const expenseText = formatCurrencyAmount(analytics.summary.expense, symbol, decimals);
  const balanceText = formatCurrencyAmount(analytics.summary.balance, symbol, decimals, true);
  const tokens = SHARE_CARD_THEME_TOKENS.light;
  const palette = SHARE_CARD_PALETTES.light;
  const balanceColor = analytics.summary.balance >= 0 ? tokens.success : tokens.error;

  const savingsRateText =
    analytics.summary.savings_rate !== null
      ? `${analytics.summary.savings_rate.toFixed(1)}% ${t(lang, 'analytics.savingsRate')}`
      : null;

  const topCategories = analytics.expense_categories.slice(0, 3);

  const headerContents: Record<string, unknown>[] = [
    {
      type: 'text',
      text: monthLabel,
      weight: 'bold',
      size: 'md',
      color: '#ffffff',
      wrap: true,
    },
    {
      type: 'text',
      text: accountName,
      size: 'xs',
      color: SHARE_CARD_PALETTES.dark.textSecondary,
      margin: 'xs',
      wrap: true,
    },
  ];

  if (savingsRateText) {
    headerContents.push({
      type: 'text',
      text: savingsRateText,
      size: 'xs',
      weight: 'bold',
      color:
        analytics.summary.savings_rate! >= 0
          ? SHARE_CARD_THEME_TOKENS.dark.success
          : SHARE_CARD_THEME_TOKENS.dark.error,
      margin: 'sm',
      wrap: true,
    });
  }

  const categoryRows: Record<string, unknown>[] =
    topCategories.length > 0
      ? topCategories.map((cat, idx) => ({
          type: 'box',
          layout: 'horizontal',
          margin: 'sm',
          alignItems: 'center',
          contents: [
            {
              type: 'box',
              layout: 'vertical',
              width: '8px',
              height: '8px',
              cornerRadius: '4px',
              backgroundColor: shareCardCategoryColor('light', idx),
              contents: [],
            },
            {
              type: 'text',
              text: translateCategory(lang, cat.category_name),
              size: 'sm',
              color: palette.textSecondary,
              margin: 'sm',
              flex: 1,
              wrap: true,
            },
            {
              type: 'text',
              text: `${formatCurrencyAmount(cat.amount, symbol, decimals)} (${cat.percentage.toFixed(1)}%)`,
              size: 'sm',
              weight: 'bold',
              color: palette.textPrimary,
              align: 'end',
              flex: 0,
            },
          ],
        }))
      : [
          {
            type: 'text',
            text: t(lang, 'analytics.noExpenses'),
            size: 'xs',
            color: palette.textMuted,
            margin: 'sm',
            wrap: true,
          },
        ];

  const txCountText = t(lang, 'analytics.transactionsCount', {
    count: analytics.summary.transaction_count,
  });
  const dailyAvgText = `${t(lang, 'analytics.dailyAvgSpend')}: ${formatCurrencyAmount(
    analytics.summary.daily_avg_expense,
    symbol,
    decimals,
  )}`;

  const contents: Record<string, unknown> = {
    type: 'bubble',
    size: 'mega',
    header: {
      type: 'box',
      layout: 'vertical',
      backgroundColor: tokens.neutral,
      paddingAll: '16px',
      contents: headerContents,
    },
    body: {
      type: 'box',
      layout: 'vertical',
      paddingAll: '16px',
      spacing: 'sm',
      contents: [
        {
          type: 'box',
          layout: 'horizontal',
          contents: [
            {
              type: 'text',
              text: t(lang, 'dashboard.income'),
              size: 'sm',
              color: palette.textMuted,
              flex: 1,
            },
            {
              type: 'text',
              text: incomeText,
              size: 'sm',
              weight: 'bold',
              color: tokens.success,
              align: 'end',
              flex: 0,
            },
          ],
        },
        {
          type: 'box',
          layout: 'horizontal',
          contents: [
            {
              type: 'text',
              text: t(lang, 'dashboard.expenses'),
              size: 'sm',
              color: palette.textMuted,
              flex: 1,
            },
            {
              type: 'text',
              text: expenseText,
              size: 'sm',
              weight: 'bold',
              color: tokens.error,
              align: 'end',
              flex: 0,
            },
          ],
        },
        {
          type: 'box',
          layout: 'horizontal',
          contents: [
            {
              type: 'text',
              text: t(lang, 'analytics.netBalance'),
              size: 'sm',
              weight: 'bold',
              color: palette.textPrimary,
              flex: 1,
            },
            {
              type: 'text',
              text: balanceText,
              size: 'sm',
              weight: 'bold',
              color: balanceColor,
              align: 'end',
              flex: 0,
            },
          ],
        },
        {
          type: 'separator',
          margin: 'md',
        },
        {
          type: 'text',
          text: t(lang, 'analytics.topCategories'),
          size: 'xs',
          weight: 'bold',
          color: palette.textMuted,
          margin: 'md',
        },
        ...categoryRows,
      ],
    },
    footer: {
      type: 'box',
      layout: 'horizontal',
      paddingAll: '12px',
      paddingStart: '16px',
      paddingEnd: '16px',
      backgroundColor: palette.kpiBg,
      contents: [
        {
          type: 'text',
          text: `${txCountText} • ${dailyAvgText}`,
          size: 'xxs',
          color: palette.textMuted,
          flex: 1,
          wrap: true,
        },
        {
          type: 'text',
          text: t(lang, 'analytics.generatedBy'),
          size: 'xxs',
          color: palette.textMuted,
          align: 'end',
          flex: 0,
        },
      ],
    },
  };

  const rawAltText = `${t(lang, 'analytics.shareCardTitle')} — ${monthLabel}`;
  const altText = rawAltText.length > 400 ? `${rawAltText.slice(0, 397)}...` : rawAltText;

  const fallbackLines: string[] = [
    `${monthLabel} (${accountName})`,
    `${t(lang, 'dashboard.income')}: ${incomeText}`,
    `${t(lang, 'dashboard.expenses')}: ${expenseText}`,
    `${t(lang, 'analytics.netBalance')}: ${balanceText}`,
  ];
  if (savingsRateText) {
    fallbackLines.push(savingsRateText);
  }
  fallbackLines.push('', t(lang, 'analytics.topCategories'));
  if (topCategories.length > 0) {
    for (const cat of topCategories) {
      fallbackLines.push(
        `• ${translateCategory(lang, cat.category_name)}: ${formatCurrencyAmount(
          cat.amount,
          symbol,
          decimals,
        )} (${cat.percentage.toFixed(1)}%)`,
      );
    }
  } else {
    fallbackLines.push(`• ${t(lang, 'analytics.noExpenses')}`);
  }
  fallbackLines.push('', `${txCountText} • ${dailyAvgText}`, t(lang, 'analytics.generatedBy'));

  return {
    altText,
    contents,
    fallbackText: fallbackLines.join('\n'),
  };
}

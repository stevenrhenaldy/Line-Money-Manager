import { formatMonthYear, formatNumber } from './format';
import { t, translateCategory } from './i18n';
import type { AnalyticsResponse } from './types';

const CARD_WIDTH = 800;
const CARD_HEIGHT = 480;
const CARD_RADIUS = 16;
const TOP_BAR_HEIGHT = 6;
const CATEGORY_PALETTE = ['#0d6efd', '#dc3545', '#fd7e14'] as const;
const FONT_FAMILY =
  '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Noto Sans TC", "Helvetica Neue", Arial, sans-serif';

interface CardThemePalette {
  cardBg: string;
  cardBorder: string;
  kpiBg: string;
  kpiBorder: string;
  textPrimary: string;
  textSecondary: string;
  textMuted: string;
  divider: string;
  trackBg: string;
  incomeColor: string;
  expenseColor: string;
  balancePositiveColor: string;
  pillPositiveBg: string;
  pillNegativeBg: string;
}

const LIGHT_PALETTE: CardThemePalette = {
  cardBg: '#ffffff',
  cardBorder: '#e2e8f0',
  kpiBg: '#f8fafc',
  kpiBorder: '#e2e8f0',
  textPrimary: '#0f172a',
  textSecondary: '#334155',
  textMuted: '#64748b',
  divider: '#e2e8f0',
  trackBg: '#e9ecef',
  incomeColor: '#198754',
  expenseColor: '#dc3545',
  balancePositiveColor: '#0d6efd',
  pillPositiveBg: '#d1e7dd',
  pillNegativeBg: '#f8d7da',
};

const DARK_PALETTE: CardThemePalette = {
  cardBg: '#1e2228',
  cardBorder: '#343a40',
  kpiBg: '#262b33',
  kpiBorder: '#343a40',
  textPrimary: '#f8fafc',
  textSecondary: '#cbd5e1',
  textMuted: '#94a3b8',
  divider: '#343a40',
  trackBg: '#313742',
  incomeColor: '#2fb380',
  expenseColor: '#ea868f',
  balancePositiveColor: '#6ea8fe',
  pillPositiveBg: 'rgba(47, 179, 128, 0.18)',
  pillNegativeBg: 'rgba(234, 134, 143, 0.18)',
};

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
 * and returns a PNG data URL.
 */
export function renderAnalyticsCardDataUrl(
  analytics: AnalyticsResponse,
  lang: string,
  displayName: string,
  theme: 'light' | 'dark',
): string {
  const canvas = document.createElement('canvas');
  canvas.width = CARD_WIDTH * 2;
  canvas.height = CARD_HEIGHT * 2;

  const ctx = canvas.getContext('2d');
  if (!ctx) {
    return '';
  }

  ctx.scale(2, 2);

  const palette = theme === 'dark' ? DARK_PALETTE : LIGHT_PALETTE;
  const padX = 36;
  const contentWidth = CARD_WIDTH - padX * 2;
  const monthLabel = formatMonthYear(analytics.year, analytics.month, lang);
  const accountName = displayName.trim() || t(lang, 'nav.defaultUser');
  const symbol = analytics.currency_symbol;
  const decimals = analytics.currency_decimals;

  // Clip to rounded card bounds and fill card background + top accent gradient
  ctx.save();
  drawRoundedRectPath(ctx, 0.5, 0.5, CARD_WIDTH - 1, CARD_HEIGHT - 1, CARD_RADIUS);
  ctx.clip();

  ctx.fillStyle = palette.cardBg;
  ctx.fillRect(0, 0, CARD_WIDTH, CARD_HEIGHT);

  const accentGradient = ctx.createLinearGradient(0, 0, CARD_WIDTH, 0);
  accentGradient.addColorStop(0, '#198754');
  accentGradient.addColorStop(1, '#0d6efd');
  ctx.fillStyle = accentGradient;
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

    ctx.fillStyle = isPositive ? palette.incomeColor : palette.expenseColor;
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.fillText(pillText, pillX + pillWidth / 2, pillY + pillHeight / 2 + 0.5);
  }

  // Header: Title & account name on left
  const headerMaxWidth = pillWidth > 0 ? contentWidth - pillWidth - 16 : contentWidth;
  ctx.textAlign = 'left';
  ctx.textBaseline = 'alphabetic';

  const headerTitle = `${t(lang, 'app.title')} • ${monthLabel}`;
  ctx.font = `700 20px ${FONT_FAMILY}`;
  ctx.fillStyle = palette.textPrimary;
  ctx.fillText(truncateText(ctx, headerTitle, headerMaxWidth), padX, 46);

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
      color: palette.incomeColor,
    },
    {
      label: t(lang, 'dashboard.expenses'),
      value: formatCurrencyAmount(analytics.summary.expense, symbol, decimals),
      color: palette.expenseColor,
    },
    {
      label: t(lang, 'analytics.netBalance'),
      value: formatCurrencyAmount(netBalance, symbol, decimals, true),
      color: netBalance >= 0 ? palette.balancePositiveColor : palette.expenseColor,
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
      const dotColor = CATEGORY_PALETTE[idx % CATEGORY_PALETTE.length];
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

  ctx.font = `500 12px ${FONT_FAMILY}`;
  const footerRightWidth = ctx.measureText(footerRight).width;

  ctx.textAlign = 'right';
  ctx.fillStyle = palette.textMuted;
  ctx.fillText(footerRight, CARD_WIDTH - padX, 452);

  ctx.textAlign = 'left';
  ctx.fillStyle = palette.textMuted;
  ctx.fillText(
    truncateText(ctx, footerLeft, contentWidth - footerRightWidth - 16),
    padX,
    452,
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
  const balanceColor = analytics.summary.balance >= 0 ? '#0d6efd' : '#dc3545';

  const savingsRateText =
    analytics.summary.savings_rate !== null
      ? `${analytics.summary.savings_rate.toFixed(1)}% ${t(lang, 'analytics.savingsRate')}`
      : null;

  const topCategories = analytics.expense_categories.slice(0, 3);

  const headerContents: Record<string, unknown>[] = [
    {
      type: 'text',
      text: `${t(lang, 'app.title')} • ${monthLabel}`,
      weight: 'bold',
      size: 'md',
      color: '#ffffff',
      wrap: true,
    },
    {
      type: 'text',
      text: accountName,
      size: 'xs',
      color: '#cbd5e1',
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
      color: analytics.summary.savings_rate! >= 0 ? '#6ee7b7' : '#fca5a5',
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
              backgroundColor: CATEGORY_PALETTE[idx % CATEGORY_PALETTE.length],
              contents: [],
            },
            {
              type: 'text',
              text: translateCategory(lang, cat.category_name),
              size: 'sm',
              color: '#334155',
              margin: 'sm',
              flex: 1,
              wrap: true,
            },
            {
              type: 'text',
              text: `${formatCurrencyAmount(cat.amount, symbol, decimals)} (${cat.percentage.toFixed(1)}%)`,
              size: 'sm',
              weight: 'bold',
              color: '#0f172a',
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
            color: '#64748b',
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
      backgroundColor: '#1e293b',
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
              color: '#64748b',
              flex: 1,
            },
            {
              type: 'text',
              text: incomeText,
              size: 'sm',
              weight: 'bold',
              color: '#198754',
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
              color: '#64748b',
              flex: 1,
            },
            {
              type: 'text',
              text: expenseText,
              size: 'sm',
              weight: 'bold',
              color: '#dc3545',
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
              color: '#0f172a',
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
          color: '#64748b',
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
      backgroundColor: '#f8fafc',
      contents: [
        {
          type: 'text',
          text: `${txCountText} • ${dailyAvgText}`,
          size: 'xxs',
          color: '#64748b',
          flex: 1,
          wrap: true,
        },
        {
          type: 'text',
          text: t(lang, 'analytics.generatedBy'),
          size: 'xxs',
          color: '#94a3b8',
          align: 'end',
          flex: 0,
        },
      ],
    },
  };

  const rawAltText = `${t(lang, 'analytics.shareCardTitle')} — ${monthLabel}`;
  const altText = rawAltText.length > 400 ? `${rawAltText.slice(0, 397)}...` : rawAltText;

  const fallbackLines: string[] = [
    `${t(lang, 'app.title')} — ${monthLabel} (${accountName})`,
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

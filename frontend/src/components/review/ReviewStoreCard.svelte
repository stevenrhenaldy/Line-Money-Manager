<script lang="ts">
  import { formatDayMonth } from '../../lib/format';
  import { t, translateCategory } from '../../lib/i18n';
  import type { Category, ReviewGroup } from '../../lib/types';

  interface Props {
    group: ReviewGroup;
    lang: string;
    totalText: string;
    quick: Category[];
    busy: boolean;
    onPick: (category: Category) => void;
    onMore: () => void;
    onKeepAsOther: () => void;
  }

  let { group, lang, totalText, quick, busy, onPick, onMore, onKeepAsOther }: Props = $props();

  const purchases = $derived(
    group.ids.length === 1
      ? t(lang, 'review.onePurchase')
      : t(lang, 'review.purchases', { count: group.ids.length }),
  );
  const lastDate = $derived(formatDayMonth(group.last_date, lang, 'short'));
</script>

<li class="card bg-base-100 shadow-sm p-4">
  <div class="flex justify-between gap-3">
    <div class="min-w-0">
      <h2 class="font-semibold truncate">{group.merchant}</h2>
      <p class="mb-0 text-xs text-base-content/60">{purchases} · {t(lang, 'review.lastOn', { date: lastDate })}</p>
    </div>
    <div class="font-semibold shrink-0 amount">{totalText}</div>
  </div>
  <div class="flex flex-wrap gap-2 mt-3">
    {#each quick as category (category.id)}
      <button
        type="button"
        class="btn btn-sm btn-outline border-base-300 rounded-full"
        disabled={busy}
        onclick={() => onPick(category)}
      >
        {translateCategory(lang, category.name)}
      </button>
    {/each}
    <button type="button" class="btn btn-sm btn-outline border-base-300 rounded-full" disabled={busy} onclick={onMore}>
      {t(lang, 'review.more')}
    </button>
    <button type="button" class="btn btn-sm btn-ghost ms-auto text-base-content/60" disabled={busy} onclick={onKeepAsOther}>
      {t(lang, 'review.keepAsOther')}
    </button>
  </div>
</li>

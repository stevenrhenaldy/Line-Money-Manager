<script lang="ts">
  import { formatNumber } from '../../lib/format';
  import { t } from '../../lib/i18n';
  import type { ReadSplit } from '../../lib/splitBill';

  interface Props {
    lang: string;
    symbol: string;
    decimals: number;
    split: ReadSplit;
  }

  let { lang, symbol, decimals, split }: Props = $props();

  const othersLabel = $derived(
    split.people.length === 1
      ? t(lang, 'split.owesYou', { person: split.people[0].name })
      : t(lang, 'split.othersOwe'),
  );
  const othersOwe = $derived(split.shares.reduce((sum, share) => sum + share, 0));
</script>

{#snippet row(label: string, value: number)}
  <div class="flex justify-between gap-2 text-sm">
    <span class="font-medium min-w-0 break-words">{label}</span>
    <span class="font-semibold amount shrink-0">{symbol}{formatNumber(value, decimals)}</span>
  </div>
{/snippet}

<!-- What everyone pays, while the form is being filled in. -->
<div class="flex flex-col gap-2 rounded-box bg-base-200 p-3 mb-4" aria-live="polite">
  {@render row(t(lang, 'split.yourShare'), split.own)}
  {@render row(othersLabel, othersOwe)}
</div>

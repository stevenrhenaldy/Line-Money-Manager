<script lang="ts">
  import { t } from '../../lib/i18n';
  import SummaryCard from '../SummaryCard.svelte';
  import SummaryCardLink from '../SummaryCardLink.svelte';

  interface Props {
    lang: string;
    count: number;
  }

  let { lang, count }: Props = $props();
</script>

<SummaryCard title={t(lang, 'review.bannerTitle')}>
  {#snippet badge()}
    <span class="badge badge-sm badge-soft badge-warning">{count}</span>
  {/snippet}
  {#snippet action()}
    <SummaryCardLink href="#/review" label={t(lang, 'review.title')} wholeCard />
  {/snippet}
</SummaryCard>

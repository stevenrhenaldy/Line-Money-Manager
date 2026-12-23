<script lang="ts">
  import { t } from '../../lib/i18n';

  interface Props {
    lang: string;
    count: number;
  }

  let { lang, count }: Props = $props();
</script>

<a href="#/review" class="card bg-base-100 shadow-sm mb-4 hover:bg-base-200">
  <span class="p-4 flex items-center gap-3">
    <span class="badge badge-warning font-semibold">{count}</span>
    <span class="flex-1 min-w-0">
      <span class="block font-medium text-sm">{t(lang, 'review.bannerTitle')}</span>
      <span class="block text-xs text-base-content/60">{t(lang, 'review.bannerBody')}</span>
    </span>
    <span class="text-base-content/40 text-xl" aria-hidden="true">›</span>
  </span>
</a>

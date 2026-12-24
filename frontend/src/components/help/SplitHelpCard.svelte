<script lang="ts">
  import { t } from '../../lib/i18n';

  interface Props {
    lang: string;
  }

  let { lang }: Props = $props();

  const examples = [
    { textKey: 'help.splitEqualExample', descKey: 'help.splitEqualDesc' },
    { textKey: 'help.splitAmountExample', descKey: 'help.splitAmountDesc' },
  ];
</script>

<div class="card bg-base-100 shadow-sm mb-4">
  <div class="p-4 sm:p-6">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-2">
      <h2 class="text-base font-semibold">{t(lang, 'split.title')}</h2>
      <a href="#/debts/split" class="btn btn-outline btn-primary btn-sm">{t(lang, 'help.splitOpenBtn')}</a>
    </div>
    <p class="text-sm text-base-content/60 mb-2">{t(lang, 'help.splitIntro')}</p>
    <div class="flex flex-col mb-3">
      {#each examples as example (example.textKey)}
        <div class="py-2 border-b border-base-300 last:border-b-0">
          <code class="badge badge-ghost font-mono h-auto mb-1">{t(lang, example.textKey)}</code>
          <div class="text-sm text-base-content/60">{t(lang, example.descKey)}</div>
        </div>
      {/each}
    </div>
    <p class="text-sm text-base-content/60 mb-0">{t(lang, 'help.splitUndoHint')}</p>
  </div>
</div>

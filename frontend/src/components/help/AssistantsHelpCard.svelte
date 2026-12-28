<script lang="ts">
  import { t } from '../../lib/i18n';
  import { settingsHref } from '../../lib/settingsSections';

  let { lang }: { lang: string } = $props();
</script>

<div class="card bg-base-100 shadow-sm mb-4">
  <div class="p-4 sm:p-6">
    <h2 class="text-base font-semibold mb-2">{t(lang, 'assistants.title')}</h2>
    <p class="text-sm text-base-content/60 mb-3">{t(lang, 'assistants.help')}</p>
    <a href={settingsHref('account')} class="btn btn-sm">{t(lang, 'assistants.helpLink')}</a>
  </div>
</div>

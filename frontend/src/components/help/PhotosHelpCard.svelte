<script lang="ts">
  import { t } from '../../lib/i18n';
  import { MAX_PHOTOS } from '../../lib/photos';
  import { settingsHref } from '../../lib/settingsSections';

  interface Props {
    lang: string;
  }

  let { lang }: Props = $props();
</script>

<div class="card bg-base-100 shadow-sm mb-4">
  <div class="p-4 sm:p-6">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-2">
      <h2 class="text-base font-semibold">{t(lang, 'photos.title')}</h2>
      <a href={settingsHref('general')} class="btn btn-outline btn-primary btn-sm">{t(lang, 'settings.title')}</a>
    </div>
    <p class="text-sm text-base-content/60 mb-2">{t(lang, 'help.photosIntro', { max: MAX_PHOTOS })}</p>
    <p class="text-sm text-base-content/60 mb-2">{t(lang, 'help.photosReceipts')}</p>
    <p class="text-sm text-base-content/60 mb-0">{t(lang, 'help.photosPrivacy')}</p>
  </div>
</div>

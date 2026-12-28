<script lang="ts">
  import { assistantAddress, CLAUDE_CONNECTORS_URL } from '../../lib/assistants';
  import { t } from '../../lib/i18n';
  import CopyField from './CopyField.svelte';

  let { lang }: { lang: string } = $props();
</script>

<h3 class="text-sm font-semibold mb-2">{t(lang, 'connect.howTitle')}</h3>
<ol class="list-decimal pl-5 text-sm flex flex-col gap-3 mb-4">
  <li>
    {t(lang, 'connect.howOpen')}
    <a class="link link-primary" href={CLAUDE_CONNECTORS_URL} target="_blank" rel="noopener noreferrer">{t(lang, 'assistants.claudeLink')}</a>
  </li>
  <li>
    {t(lang, 'connect.howAddress')}
    <CopyField id="assistant-address" {lang} label={t(lang, 'assistants.addressLabel')} value={assistantAddress(window.location.origin)} />
  </li>
  <li>{t(lang, 'connect.howAllow')}</li>
</ol>

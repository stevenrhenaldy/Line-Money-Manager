<script lang="ts">
  import { t } from '../../lib/i18n';
  import { closeLiffWindow, getLiffEnvironment } from '../../lib/liff';

  interface Props {
    lang: string;
  }

  let { lang }: Props = $props();

  const liffEnv = getLiffEnvironment();
</script>

<div class="card card-compact border-0 shadow-sm">
  <div class="card-body p-3 p-sm-4">
    <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-3">
      <h2 class="h6 fw-semibold mb-0">{t(lang, 'liff.envCardTitle')}</h2>
      <span
        class="badge rounded-pill"
        class:text-bg-success={liffEnv.inClient}
        class:text-bg-secondary={!liffEnv.inClient}
      >
        {t(lang, liffEnv.inClient ? 'liff.inLineApp' : 'liff.externalBrowser')}
      </span>
    </div>

    <dl class="row mb-0 small">
      <dt class="col-5 text-muted fw-medium">{t(lang, 'liff.osLabel')}</dt>
      <dd class="col-7 mb-1 text-uppercase">{liffEnv.os}</dd>

      {#if liffEnv.lineVersion}
        <dt class="col-5 text-muted fw-medium">{t(lang, 'liff.lineVersionLabel')}</dt>
        <dd class="col-7 mb-1">{liffEnv.lineVersion}</dd>
      {/if}
    </dl>

    {#if liffEnv.inClient}
      <div class="mt-3">
        <button
          type="button"
          class="btn btn-outline-secondary btn-sm"
          onclick={() => closeLiffWindow()}
        >
          {t(lang, 'liff.closeWindow')}
        </button>
      </div>
    {/if}
  </div>
</div>

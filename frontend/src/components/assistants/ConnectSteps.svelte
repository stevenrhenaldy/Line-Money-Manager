<script lang="ts">
  import { ASSISTANT_IDS, connectGuides, type AssistantId } from '../../lib/assistants';
  import { t } from '../../lib/i18n';
  import type { CreatedApiToken } from '../../lib/types';
  import CopyField from './CopyField.svelte';

  interface Props {
    lang: string;
    created: CreatedApiToken;
    onDone: () => void;
  }

  let { lang, created, onDone }: Props = $props();

  let selected = $state<AssistantId>('claude');

  const guides = $derived(connectGuides(window.location.origin, created.token));
  const guide = $derived(guides[selected]);
</script>

<div class="rounded-box border border-success/40 p-4 mb-6 flex flex-col gap-3" role="region" aria-labelledby="assistant-created-title">
  <h3 id="assistant-created-title" class="text-sm font-semibold">{t(lang, 'assistants.createdTitle')}</h3>
  <div class="alert alert-warning alert-soft text-base-content text-sm py-2">{t(lang, 'assistants.createdOnce')}</div>

  <div class="grid grid-cols-2 gap-2" role="group" aria-label={t(lang, 'assistants.chooseAssistant')}>
    {#each ASSISTANT_IDS as id (id)}
      <button
        type="button"
        class={['btn btn-sm', selected === id && 'btn-primary']}
        aria-pressed={selected === id}
        onclick={() => (selected = id)}
      >
        {guides[id].name}
      </button>
    {/each}
  </div>

  {#if guide.note}
    <p class="text-sm text-base-content/70 m-0">{t(lang, guide.note)}</p>
  {/if}

  {#key selected}
    <ol class="list-decimal pl-5 text-sm flex flex-col gap-3">
      {#each guide.steps as step, index (step.text)}
        <li>
          {t(lang, step.text)}
          {#if step.link}
            <a class="link link-primary" href={step.link.href} target="_blank" rel="noopener noreferrer">{t(lang, step.link.label)}</a>
          {/if}
          {#if step.copy}
            <CopyField
              id={`assistant-copy-${index}`}
              {lang}
              label={t(lang, step.copy.label)}
              value={step.copy.value}
              token={created.token}
            />
          {/if}
        </li>
      {/each}
    </ol>
  {/key}

  <button type="button" class="btn btn-primary self-start" onclick={onDone}>{t(lang, 'assistants.done')}</button>
</div>

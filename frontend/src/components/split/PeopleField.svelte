<script lang="ts">
  import { personKey } from '../../lib/debts';
  import { t } from '../../lib/i18n';
  import { addPeople } from '../../lib/splitBill';

  interface Props {
    lang: string;
    /** Names from earlier IOUs, to add with one tap. */
    suggestions: string[];
    people: string[];
    /** A name that is typed but not added yet, so that saving can still include it. */
    draft: string;
  }

  let { lang, suggestions, people = $bindable(), draft = $bindable() }: Props = $props();

  const chosen = $derived(new Set(people.map(personKey)));
  const unused = $derived(suggestions.filter((name) => !chosen.has(personKey(name))));

  function addDraft(): void {
    people = addPeople(people, draft);
    draft = '';
  }

  function handleKeydown(event: KeyboardEvent): void {
    // While an input method is composing, Enter picks a character instead.
    if (event.isComposing) {
      return;
    }
    if (event.key === 'Enter' || event.key === ',') {
      event.preventDefault();
      addDraft();
    }
  }
</script>

<div class="mb-4">
  <label for="split-person" class="block text-sm font-medium mb-1.5">{t(lang, 'split.people')}</label>
  {#if people.length > 0}
    <ul class="flex flex-wrap gap-1.5 mb-2">
      {#each people as name (personKey(name))}
        <li>
          <button
            type="button"
            class="badge badge-primary h-auto min-h-7 max-w-full gap-1.5 border-0 cursor-pointer"
            aria-label={t(lang, 'split.removePerson', { person: name })}
            onclick={() => (people = people.filter((other) => other !== name))}
          >
            <span class="break-all">{name}</span>
            <span aria-hidden="true">✕</span>
          </button>
        </li>
      {/each}
    </ul>
  {/if}
  <div class="flex gap-2">
    <input
      id="split-person"
      type="text"
      class="input w-full"
      maxlength="128"
      autocomplete="off"
      enterkeyhint="done"
      placeholder={t(lang, 'debts.personPlaceholder')}
      bind:value={draft}
      onkeydown={handleKeydown}
    />
    <button type="button" class="btn" disabled={draft.trim() === ''} onclick={addDraft}>
      {t(lang, 'split.addPerson')}
    </button>
  </div>
  {#if unused.length > 0}
    <div class="flex flex-wrap gap-1.5 mt-2">
      {#each unused as name (name)}
        <button
          type="button"
          class="badge min-h-7 border-0 bg-base-300 cursor-pointer"
          onclick={() => (people = addPeople(people, name))}
        >
          + {name}
        </button>
      {/each}
    </div>
  {/if}
  <span class="block text-xs text-base-content/60 mt-1.5">{t(lang, 'split.peopleHint')}</span>
</div>

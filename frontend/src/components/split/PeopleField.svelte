<script lang="ts">
  import { personKey } from '../../lib/debts';
  import { formatNumber } from '../../lib/format';
  import { t } from '../../lib/i18n';
  import { addPeople, type SplitEntry } from '../../lib/splitBill';

  interface Props {
    lang: string;
    symbol: string;
    decimals: number;
    /** What a person without an amount pays, shown as the hint in their empty amount box. */
    equalShare: number | null;
    /** Names from earlier IOUs, to add with one tap. */
    suggestions: string[];
    people: SplitEntry[];
    /** A name that is typed but not added yet, so that saving can still include it. */
    draft: string;
  }

  let {
    lang,
    symbol,
    decimals,
    equalShare,
    suggestions,
    people = $bindable(),
    draft = $bindable(),
  }: Props = $props();

  const chosen = $derived(new Set(people.map((person) => personKey(person.name))));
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
    <ul class="flex flex-col gap-2 mb-2">
      {#each people as person (personKey(person.name))}
        <li class="flex items-center gap-2">
          <span class="flex-1 min-w-0 text-sm font-medium break-words">{person.name}</span>
          <label class="input input-sm w-32 shrink-0">
            <span class="text-base-content/60">{symbol}</span>
            <input
              type="text"
              inputmode="decimal"
              class="amount min-w-0"
              autocomplete="off"
              maxlength="20"
              aria-label={t(lang, 'split.amountFor', { person: person.name })}
              placeholder={equalShare === null ? '' : formatNumber(equalShare, decimals)}
              bind:value={person.amount}
            />
          </label>
          <button
            type="button"
            class="btn btn-ghost btn-sm btn-square"
            aria-label={t(lang, 'split.removePerson', { person: person.name })}
            onclick={() => (people = people.filter((other) => other !== person))}
          >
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

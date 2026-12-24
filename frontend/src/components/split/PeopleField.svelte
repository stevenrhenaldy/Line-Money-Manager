<script lang="ts">
  import { personKey } from '../../lib/debts';
  import { formatNumber } from '../../lib/format';
  import { t } from '../../lib/i18n';
  import { addPeople, type ReadSplit, type SplitEntry } from '../../lib/splitBill';

  interface Props {
    lang: string;
    symbol: string;
    decimals: number;
    /** What everyone pays, shown as the hint in an empty amount box; null while it is unknown. */
    split: ReadSplit | null;
    /** Names from earlier IOUs, to add with one tap. */
    suggestions: string[];
    /** The user's own amount as typed. Empty means they share the rest equally. */
    ownAmount: string;
    people: SplitEntry[];
    /** A name that is typed but not added yet, so that saving can still include it. */
    draft: string;
  }

  let {
    lang,
    symbol,
    decimals,
    split,
    suggestions,
    ownAmount = $bindable(),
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

{#snippet amountBox(person: string, share: number | undefined, get: () => string, set: (value: string) => void)}
  <label class="input input-sm w-32 shrink-0">
    <span class="text-base-content/60">{symbol}</span>
    <input
      type="text"
      inputmode="decimal"
      class="amount min-w-0"
      autocomplete="off"
      maxlength="20"
      aria-label={t(lang, 'split.amountFor', { person })}
      placeholder={share === undefined ? '' : formatNumber(share, decimals)}
      bind:value={get, set}
    />
  </label>
{/snippet}

<div class="mb-4">
  <label for="split-person" class="block text-sm font-medium mb-1.5">{t(lang, 'split.people')}</label>
  <ul class="flex flex-col gap-2 mb-2">
    <li class="flex items-center gap-2">
      <span class="flex-1 min-w-0 text-sm font-medium">{t(lang, 'split.me')}</span>
      {@render amountBox(t(lang, 'split.me'), split?.own, () => ownAmount, (value) => (ownAmount = value))}
      <!-- As wide as the remove buttons, so the amounts line up. -->
      <span class="size-8 shrink-0"></span>
    </li>
    {#each people as person, i (personKey(person.name))}
      <li class="flex items-center gap-2">
        <span class="flex-1 min-w-0 text-sm font-medium break-words">{person.name}</span>
        {@render amountBox(person.name, split?.shares[i], () => person.amount, (value) => (person.amount = value))}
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

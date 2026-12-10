<script lang="ts">
  import {
    ApiError,
    deleteMerchantRule,
    upsertMerchantRule,
  } from '../../lib/api';
  import { t, translateCategory } from '../../lib/i18n';
  import {
    TRANSACTION_TYPE_EXPENSE,
    type Category,
    type MerchantRuleItem,
  } from '../../lib/types';

  interface Props {
    lang: string;
    categories: Category[];
    rules: MerchantRuleItem[];
    onRulesChange: (rules: MerchantRuleItem[]) => void;
    onUnauthorized: () => void;
  }

  let { lang, categories, rules, onRulesChange, onUnauthorized }: Props = $props();

  const expenseCategories = $derived(
    categories.filter((c) => c.type === TRANSACTION_TYPE_EXPENSE),
  );

  let pattern = $state('');
  let selectedCategoryId = $state<number | ''>('');
  let saving = $state(false);
  let deletingId = $state<number | null>(null);
  let errorMessage = $state('');
  let successMessage = $state('');

  $effect(() => {
    if (selectedCategoryId === '' && expenseCategories.length > 0) {
      selectedCategoryId = expenseCategories[0].id;
    }
  });

  async function handleSave(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    errorMessage = '';
    successMessage = '';

    const trimmed = pattern.trim();
    if (trimmed.length < 2) {
      errorMessage = t(lang, 'rules.invalidPattern');
      return;
    }
    if (selectedCategoryId === '' || Number(selectedCategoryId) <= 0) {
      return;
    }

    saving = true;
    try {
      const saved = await upsertMerchantRule({
        pattern: trimmed,
        category_id: Number(selectedCategoryId),
      });
      const filtered = rules.filter((r) => r.id !== saved.id && r.merchant_key !== saved.merchant_key);
      onRulesChange([saved, ...filtered]);
      pattern = '';
      successMessage = t(lang, 'rules.saved');
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      errorMessage = err instanceof Error ? err.message : t(lang, 'rules.saveError');
    } finally {
      saving = false;
    }
  }

  async function handleDelete(id: number): Promise<void> {
    errorMessage = '';
    successMessage = '';
    deletingId = id;
    try {
      await deleteMerchantRule(id);
      onRulesChange(rules.filter((r) => r.id !== id));
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      errorMessage = err instanceof Error ? err.message : t(lang, 'rules.deleteError');
    } finally {
      deletingId = null;
    }
  }
</script>

<div class="card bg-base-100 shadow-sm">
  <div class="p-4 sm:p-6">
    <h2 class="text-base font-semibold mb-1">{t(lang, 'rules.title')}</h2>
    <p class="text-sm text-base-content/60 mb-4">{t(lang, 'rules.subtitle')}</p>

    {#if errorMessage}
      <div class="alert alert-error alert-soft text-sm py-2 mb-4" role="alert">
        {errorMessage}
      </div>
    {/if}

    {#if successMessage}
      <div class="alert alert-success alert-soft text-sm py-2 mb-4" role="status">
        {successMessage}
      </div>
    {/if}

    <form onsubmit={handleSave} class="grid grid-cols-12 gap-2 items-end mb-6">
      <div class="col-span-12 sm:col-span-6">
        <label for="merchant-rule-pattern" class="block text-sm font-medium mb-1">
          {t(lang, 'rules.patternLabel')}
        </label>
        <input
          id="merchant-rule-pattern"
          type="text"
          class="input input-sm w-full"
          maxlength="128"
          placeholder={t(lang, 'rules.patternPlaceholder')}
          bind:value={pattern}
          disabled={saving}
        />
      </div>

      <div class="col-span-12 sm:col-span-4">
        <label for="merchant-rule-category" class="block text-sm font-medium mb-1">
          {t(lang, 'rules.categoryLabel')}
        </label>
        <select
          id="merchant-rule-category"
          class="select select-sm w-full"
          bind:value={selectedCategoryId}
          disabled={saving || expenseCategories.length === 0}
        >
          {#each expenseCategories as cat (cat.id)}
            <option value={cat.id}>{translateCategory(lang, cat.name)}</option>
          {/each}
        </select>
      </div>

      <div class="col-span-12 sm:col-span-2 grid">
        <button type="submit" class="btn btn-primary btn-sm" disabled={saving}>
          {saving ? t(lang, 'rules.saving') : t(lang, 'rules.save')}
        </button>
      </div>

      <div class="col-span-12">
        <div class="block text-xs text-base-content/60 mt-0">{t(lang, 'rules.patternHint')}</div>
      </div>
    </form>

    {#if rules.length === 0}
      <div class="text-sm text-base-content/60 py-2">
        {t(lang, 'rules.empty')}
      </div>
    {:else}
      <div class="flex flex-col">
        {#each rules as rule (rule.id)}
          <div class="flex items-center justify-between gap-2 px-0 py-2 border-b border-base-300 last:border-b-0">
            <div class="min-w-0">
              <div class="flex items-center gap-2 flex-wrap">
                <span class="font-medium text-sm break-words">{rule.display_pattern}</span>
                {#if rule.merchant_key.startsWith('tax:')}
                  <span class="badge badge-sm badge-soft badge-info">
                    {t(lang, 'rules.taxBadge')}
                  </span>
                {/if}
                <span class="badge badge-sm badge-ghost">
                  → {translateCategory(lang, rule.category_name)}
                </span>
                <span class="text-xs text-base-content/60">
                  {t(lang, 'rules.hits', { count: rule.hit_count })}
                </span>
              </div>
            </div>

            <button
              type="button"
              class="btn btn-xs btn-ghost text-error shrink-0"
              disabled={deletingId === rule.id}
              onclick={() => handleDelete(rule.id)}
            >
              {t(lang, 'rules.delete')}
            </button>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</div>

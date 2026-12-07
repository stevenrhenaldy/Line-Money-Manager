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

<div class="card card-compact border-0 shadow-sm">
  <div class="card-body p-3 p-sm-4">
    <h2 class="h6 fw-semibold mb-1">{t(lang, 'rules.title')}</h2>
    <p class="text-body-secondary small mb-3">{t(lang, 'rules.subtitle')}</p>

    {#if errorMessage}
      <div class="alert alert-danger small py-2 mb-3" role="alert">
        {errorMessage}
      </div>
    {/if}

    {#if successMessage}
      <div class="alert alert-success small py-2 mb-3" role="status">
        {successMessage}
      </div>
    {/if}

    <form onsubmit={handleSave} class="row g-2 align-items-end mb-4">
      <div class="col-12 col-sm-6">
        <label for="merchant-rule-pattern" class="form-label small fw-medium mb-1">
          {t(lang, 'rules.patternLabel')}
        </label>
        <input
          id="merchant-rule-pattern"
          type="text"
          class="form-control form-control-sm"
          maxlength="128"
          placeholder={t(lang, 'rules.patternPlaceholder')}
          bind:value={pattern}
          disabled={saving}
        />
      </div>

      <div class="col-12 col-sm-4">
        <label for="merchant-rule-category" class="form-label small fw-medium mb-1">
          {t(lang, 'rules.categoryLabel')}
        </label>
        <select
          id="merchant-rule-category"
          class="form-select form-select-sm"
          bind:value={selectedCategoryId}
          disabled={saving || expenseCategories.length === 0}
        >
          {#each expenseCategories as cat (cat.id)}
            <option value={cat.id}>{translateCategory(lang, cat.name)}</option>
          {/each}
        </select>
      </div>

      <div class="col-12 col-sm-2 d-grid">
        <button type="submit" class="btn btn-primary btn-sm" disabled={saving}>
          {saving ? t(lang, 'rules.saving') : t(lang, 'rules.save')}
        </button>
      </div>

      <div class="col-12">
        <div class="form-text small mt-0">{t(lang, 'rules.patternHint')}</div>
      </div>
    </form>

    {#if rules.length === 0}
      <div class="text-body-secondary small py-2">
        {t(lang, 'rules.empty')}
      </div>
    {:else}
      <div class="list-group list-group-flush">
        {#each rules as rule (rule.id)}
          <div class="list-group-item px-0 py-2 d-flex align-items-center justify-content-between gap-2">
            <div class="min-w-0">
              <div class="d-flex align-items-center gap-2 flex-wrap">
                <span class="fw-medium small text-break">{rule.display_pattern}</span>
                {#if rule.merchant_key.startsWith('tax:')}
                  <span class="badge text-bg-info-subtle text-info-emphasis">
                    {t(lang, 'rules.taxBadge')}
                  </span>
                {/if}
                <span class="badge text-bg-secondary-subtle text-secondary-emphasis">
                  → {translateCategory(lang, rule.category_name)}
                </span>
                <span class="text-body-secondary" style="font-size: 0.75rem;">
                  {t(lang, 'rules.hits', { count: rule.hit_count })}
                </span>
              </div>
            </div>

            <button
              type="button"
              class="btn btn-outline-danger btn-sm flex-shrink-0"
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

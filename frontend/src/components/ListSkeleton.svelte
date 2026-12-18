<script lang="ts">
  import { t } from '../lib/i18n';

  interface Props {
    lang: string;
    /** 'cards': one card per item (Notes, Debts). 'groups': rows under a card heading (transactions, invoices). */
    variant: 'cards' | 'groups';
    /** Adds the page title's place, for a page whose own code is still loading. */
    title?: boolean;
    /** Adds the place of the three total cards and the tabs above the list. */
    totals?: boolean;
  }

  let { lang, variant, title = false, totals = false }: Props = $props();

  /** Text widths that vary, so the placeholder does not look like a table. */
  const WIDTHS = ['w-2/5', 'w-1/3', 'w-1/2', 'w-1/4'];
</script>

{#snippet row(width: string)}
  <div class="flex items-center justify-between gap-4">
    <div class="grow">
      <div class="skeleton h-4 {width}"></div>
      <div class="skeleton mt-2 h-3 w-3/5"></div>
    </div>
    <div class="skeleton h-4 w-16 shrink-0"></div>
  </div>
{/snippet}

<!-- Placeholder with the shape of a list, so the page does not jump when the data arrives. -->
<div class="motion-late" role="status">
  <span class="sr-only">{t(lang, 'dashboard.loading')}</span>
  <div aria-hidden="true">
    {#if title}
      <div class="skeleton mb-2 h-5 w-32"></div>
      <div class="skeleton mb-6 h-3 w-56"></div>
    {/if}

    {#if totals}
      <div class="grid grid-cols-3 gap-2 mb-4">
        {#each [0, 1, 2] as i (i)}
          <div class="card bg-base-100 shadow-sm items-center px-4 py-3.5">
            <div class="skeleton h-3 w-12"></div>
            <div class="skeleton mt-2 h-4 w-16"></div>
          </div>
        {/each}
      </div>
      <div class="skeleton mb-4 h-8 w-full"></div>
    {/if}

    {#if variant === 'cards'}
      <div class="flex flex-col gap-3">
        {#each WIDTHS as width (width)}
          <div class="card bg-base-100 shadow-sm min-h-20 justify-center p-4">{@render row(width)}</div>
        {/each}
      </div>
    {:else}
      <div class="flex flex-col gap-4">
        {#each [2, 3] as rows (rows)}
          <div class="card bg-base-100 shadow-sm overflow-hidden">
            <div class="flex justify-between bg-base-200/60 px-4 py-2.5">
              <div class="skeleton h-4 w-28"></div>
              <div class="skeleton h-4 w-16"></div>
            </div>
            {#each WIDTHS.slice(0, rows) as width (width)}
              <div class="border-b border-base-300 px-4 py-3 last:border-b-0">{@render row(width)}</div>
            {/each}
          </div>
        {/each}
      </div>
    {/if}
  </div>
</div>

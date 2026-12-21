<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { ApiError, getMe, removeEmail, requestEmailVerification, verifyEmailCode } from '../../lib/api';
  import {
    clearPendingEmail,
    isEmailAddress,
    loadPendingEmail,
    savePendingEmail,
  } from '../../lib/emailVerification';
  import { t } from '../../lib/i18n';
  import type { AuthUser } from '../../lib/types';

  interface Props {
    user: AuthUser;
    /** Show the field at once and move to it, for people who came from a link. */
    startEditing?: boolean;
    onUserUpdated: (user: AuthUser) => void;
    onUnauthorized: () => void;
  }

  let { user, startEditing = false, onUserUpdated, onUnauthorized }: Props = $props();

  const lang = $derived(user.language_code);

  /** The remembered address, unless its link was opened while the app was closed. */
  function waitingAddress(): string {
    const saved = loadPendingEmail();
    if (saved && saved === user.email) {
      clearPendingEmail();
      return '';
    }
    return saved;
  }

  /** The address an email was sent to, waiting for its link or code; "" when none. */
  let pending = $state(untrack(waitingAddress));
  let changing = $state(untrack(() => startEditing));
  let address = $state('');
  let code = $state('');
  let busy = $state(false);
  let error = $state('');

  const step = $derived(pending ? 'confirm' : user.email && !changing ? 'verified' : 'enter');

  function describeError(err: unknown, fallbackKey: string): string {
    if (err instanceof ApiError && err.status === 429) {
      return t(lang, 'email.tooMany');
    }
    if (err instanceof ApiError && err.status === 400) {
      return t(lang, fallbackKey);
    }
    return t(lang, 'email.unavailable');
  }

  /** Runs one request; a 401 signs in again and anything else is shown. */
  async function run(action: () => Promise<void>, badRequestKey: string): Promise<void> {
    if (busy) {
      return;
    }
    busy = true;
    error = '';
    try {
      await action();
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        onUnauthorized();
        return;
      }
      error = describeError(err, badRequestKey);
    } finally {
      busy = false;
    }
  }

  function finish(updated: AuthUser): void {
    clearPendingEmail();
    pending = '';
    changing = false;
    address = '';
    code = '';
    error = '';
    onUserUpdated(updated);
  }

  async function send(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    const trimmed = address.trim();
    if (!isEmailAddress(trimmed)) {
      error = t(lang, 'email.invalid');
      return;
    }
    await run(async () => {
      await requestEmailVerification(trimmed);
      savePendingEmail(trimmed);
      pending = trimmed;
      code = '';
    }, 'email.invalid');
  }

  async function confirmCode(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    const digits = code.replace(/\D/g, '');
    if (digits.length !== 6) {
      error = t(lang, 'email.codeWrong');
      return;
    }
    await run(async () => finish(await verifyEmailCode(digits)), 'email.codeWrong');
  }

  function startOver(): void {
    clearPendingEmail();
    address = pending;
    pending = '';
    changing = true;
    error = '';
  }

  function cancelChange(): void {
    changing = false;
    address = '';
    error = '';
  }

  let root = $state<HTMLElement | null>(null);

  onMount(() => {
    if (startEditing) {
      root?.scrollIntoView({ block: 'center' });
      root?.querySelector('input')?.focus({ preventScroll: true });
    }
  });

  // The link is usually opened in another app or tab, so look again when the person comes back.
  async function checkVerified(): Promise<void> {
    if (!pending || busy || document.visibilityState !== 'visible') {
      return;
    }
    try {
      const latest = await getMe();
      if (pending && latest.email?.toLowerCase() === pending.toLowerCase()) {
        finish(latest);
      }
    } catch {
      // Only a shortcut: the code still works, and the next visit looks again.
    }
  }
</script>

<svelte:window onfocus={checkVerified} />
<svelte:document onvisibilitychange={checkVerified} />

<div bind:this={root}>
  {#if error}
    <div class="alert alert-error alert-soft mb-3 text-sm" role="alert">{error}</div>
  {/if}

  {#if step === 'verified'}
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="min-w-0">
        <div class="text-sm font-medium break-all">{user.email}</div>
        <span class="badge badge-sm badge-success mt-1">{t(lang, 'email.verified')}</span>
      </div>
      <div class="flex gap-2">
        <button type="button" class="btn btn-sm" disabled={busy} onclick={() => (changing = true)}>
          {t(lang, 'email.change')}
        </button>
        <button
          type="button"
          class="btn btn-sm btn-ghost text-error"
          disabled={busy}
          onclick={() => run(async () => finish(await removeEmail()), 'email.unavailable')}
        >
          {t(lang, 'email.remove')}
        </button>
      </div>
    </div>
  {:else if step === 'enter'}
    <form onsubmit={send} novalidate>
      <label for="email-address" class="block text-sm font-medium mb-1.5">{t(lang, 'email.label')}</label>
      <div class="flex flex-col gap-2 sm:flex-row">
        <input
          id="email-address"
          type="email"
          class="input w-full sm:flex-1"
          autocomplete="email"
          maxlength="254"
          placeholder={t(lang, 'email.placeholder')}
          bind:value={address}
        />
        <button type="submit" class="btn btn-primary" disabled={busy}>
          {t(lang, busy ? 'email.sending' : 'email.send')}
        </button>
        {#if user.email}
          <button type="button" class="btn btn-ghost" disabled={busy} onclick={cancelChange}>
            {t(lang, 'email.cancel')}
          </button>
        {/if}
      </div>
      <p class="text-xs text-base-content/60 mt-1.5">{t(lang, 'email.hint')}</p>
    </form>
  {:else}
    <p class="text-sm mb-3" role="status">{t(lang, 'email.sent', { email: pending })}</p>
    <form onsubmit={confirmCode} novalidate>
      <label for="email-code" class="block text-sm font-medium mb-1.5">{t(lang, 'email.codeLabel')}</label>
      <div class="flex gap-2">
        <input
          id="email-code"
          type="text"
          class="input w-32 tracking-widest"
          inputmode="numeric"
          autocomplete="one-time-code"
          maxlength="6"
          bind:value={code}
        />
        <button type="submit" class="btn btn-primary" disabled={busy}>
          {t(lang, busy ? 'email.checking' : 'email.confirm')}
        </button>
      </div>
    </form>
    <button type="button" class="btn btn-sm btn-ghost mt-2 -ms-3" disabled={busy} onclick={startOver}>
      {t(lang, 'email.startOver')}
    </button>
  {/if}
</div>

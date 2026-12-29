<script lang="ts">
  import { onMount } from 'svelte';
  import Dashboard from './components/Dashboard.svelte';
  import ListSkeleton from './components/ListSkeleton.svelte';
  import Navbar from './components/Navbar.svelte';
  import ToastHost from './components/ToastHost.svelte';
  import TransactionForm from './components/TransactionForm.svelte';
  import { parseNoteTab } from './lib/notes';
  import { UUID_PATTERN } from './lib/ids';
  import {
    activateLedger,
    ApiError,
    getLedgers,
    getMe,
    loginWithLiff,
    logout,
    restoreUser,
  } from './lib/api';
  import { detectBrowserLang, t } from './lib/i18n';
  import { startChatMenuSync, syncChatMenuTheme } from './lib/chatMenu';
  import { elasticScroll } from './lib/elasticScroll';
  import { savePendingConnect, takePendingConnect } from './lib/connectRequest';
  import { fadeIn } from './lib/motion';
  import { preloadPages } from './lib/preloadPages';
  import {
    closeLiffWindow,
    getLiffIdToken,
    getLineAppUserId,
    initLiff,
    isInLiffClient,
    isLineAppBrowser,
  } from './lib/liff.svelte';
  import { hasLiffParams } from './lib/liffLogin';
  import { toasts } from './lib/toast.svelte';
  import type { AuthUser, LedgerItem, NoteView } from './lib/types';

  type ParsedRoute =
    | { name: 'dashboard' }
    | { name: 'analytics' }
    | { name: 'debts' }
    | { name: 'debtNew'; query: string }
    | { name: 'debtSplit' }
    | { name: 'debtEdit'; id: string }
    | { name: 'notes'; tab: NoteView }
    | { name: 'noteNew' }
    | { name: 'noteEdit'; id: string }
    | { name: 'new' }
    | { name: 'edit'; id: string }
    | { name: 'splitTx'; id: string }
    | { name: 'trash' }
    | { name: 'export' }
    | { name: 'invoices' }
    | { name: 'review' }
    | { name: 'settings'; section: string; editEmail: boolean }
    | { name: 'connect'; query: string }
    | { name: 'help' };

  function parseHashRoute(hash: string): ParsedRoute {
    const withoutHash = hash.replace(/^#/, '') || '/';
    const queryStart = withoutHash.indexOf('?');
    const clean = queryStart === -1 ? withoutHash : withoutHash.slice(0, queryStart);
    const query = queryStart === -1 ? '' : withoutHash.slice(queryStart + 1);
    if (clean === '/' || clean === '') {
      return { name: 'dashboard' };
    }
    if (clean === '/analytics') {
      return { name: 'analytics' };
    }
    if (clean === '/debts') {
      return { name: 'debts' };
    }
    if (clean === '/notes') {
      return { name: 'notes', tab: parseNoteTab(new URLSearchParams(query).get('tab')) };
    }
    if (clean === '/notes/new') {
      return { name: 'noteNew' };
    }
    if (clean === '/transactions/new') {
      return { name: 'new' };
    }
    if (clean === '/transactions/trash') {
      return { name: 'trash' };
    }
    if (clean === '/export') {
      return { name: 'export' };
    }
    if (clean === '/invoices') {
      return { name: 'invoices' };
    }
    if (clean === '/review') {
      return { name: 'review' };
    }
    if (clean === '/settings') {
      const params = new URLSearchParams(query);
      return {
        name: 'settings',
        section: params.get('section') ?? '',
        editEmail: params.get('email') === 'edit',
      };
    }
    if (clean === '/connect') {
      return { name: 'connect', query };
    }
    if (clean === '/help') {
      return { name: 'help' };
    }
    if (clean === '/debts/split') {
      return { name: 'debtSplit' };
    }
    if (clean === '/debts/new') {
      return { name: 'debtNew', query };
    }
    const debtEditMatch = new RegExp(`^/debts/(${UUID_PATTERN})$`, 'i').exec(clean);
    if (debtEditMatch) {
      return { name: 'debtEdit', id: debtEditMatch[1] };
    }
    const noteEditMatch = new RegExp(`^/notes/(${UUID_PATTERN})$`, 'i').exec(clean);
    if (noteEditMatch) {
      return { name: 'noteEdit', id: noteEditMatch[1] };
    }
    const splitMatch = new RegExp(`^/transactions/(${UUID_PATTERN})/split$`, 'i').exec(clean);
    if (splitMatch) {
      return { name: 'splitTx', id: splitMatch[1] };
    }
    const editMatch = new RegExp(`^/transactions/(${UUID_PATTERN})$`, 'i').exec(clean);
    if (editMatch) {
      return { name: 'edit', id: editMatch[1] };
    }
    return { name: 'dashboard' };
  }

  /** The navbar item a route belongs to; the add and edit pages stay under their list. */
  function navRouteOf(current: ParsedRoute): Exclude<ParsedRoute['name'], 'debtNew' | 'debtEdit' | 'debtSplit' | 'noteNew' | 'noteEdit' | 'review' | 'trash' | 'splitTx' | 'connect'> {
    switch (current.name) {
      case 'debtNew':
      case 'debtEdit':
      case 'debtSplit':
        return 'debts';
      case 'noteNew':
      case 'noteEdit':
        return 'notes';
      case 'review':
      case 'trash':
      case 'splitTx':
        return 'dashboard';
      case 'connect':
        return 'settings';
      default:
        return current.name;
    }
  }

  const fallbackLang = detectBrowserLang();

  let route = $state<ParsedRoute>(parseHashRoute(window.location.hash));
  let authStatus = $state<'loading' | 'authenticated' | 'logged_out' | 'account_deleted' | 'error'>('loading');
  let user = $state<AuthUser | null>(null);
  let authError = $state('');

  let pageEl = $state<HTMLElement | null>(null);
  const routeName = $derived(route.name);

  const uiLang = $derived(user?.language_code || fallbackLang);

  let ledgers = $state<LedgerItem[]>([]);
  let ledgerSeq = 0;

  /** Reloads the ledger list for the navbar switcher and Settings. */
  async function refreshLedgers(): Promise<void> {
    const seq = ++ledgerSeq;
    try {
      const res = await getLedgers();
      if (seq === ledgerSeq) {
        ledgers = res.ledgers;
      }
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        handleUnauthorized();
      }
      // Otherwise keep the last list: the switcher is optional and hides when empty.
    }
  }

  /**
   * Makes another ledger active for the app and the LINE bot. The profile is reloaded
   * so its currency follows the ledger, and the view below is re-created to load the
   * new ledger's data.
   */
  async function switchLedger(ledgerId: string): Promise<void> {
    try {
      await activateLedger(ledgerId);
      user = await getMe();
      await refreshLedgers();
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        handleUnauthorized();
        return;
      }
      throw err;
    }
  }

  $effect(() => {
    if (authStatus === 'authenticated') {
      void refreshLedgers();
      return preloadPages();
    }
  });

  // Fade the page in when another one opens, not when only its id or tab changes.
  $effect(() => {
    void routeName;
    if (pageEl) {
      fadeIn(pageEl);
    }
  });

  async function authenticate(): Promise<void> {
    authStatus = 'loading';
    if (route.name === 'connect' && savePendingConnect(route.query)) {
      // LINE Login gets this page's address; the request in it is long and none of its business.
      history.replaceState(null, '', window.location.pathname + window.location.search);
    }
    authError = '';

    try {
      if (hasLiffParams(window.location)) {
        // If this fails, a saved session can still sign the user in.
        await initLiff().catch(() => undefined);
      }

      const restored = await restoreUser();
      if (restored && !isOtherLineAccount(restored)) {
        showApp(restored);
        if (isLineAppBrowser()) {
          void startLineFeatures();
        }
        return;
      }

      const signedIn = await loginWithLine();
      if (signedIn) {
        showApp(signedIn);
      }
      // Otherwise the page is leaving for LINE Login.
    } catch (err) {
      user = null;
      const tokenRefused = err instanceof ApiError && err.status === 401;
      authError = err instanceof Error && !tokenRefused ? err.message : t(uiLang, 'app.signInError');
      authStatus = 'error';
    }
  }

  function showApp(signedIn: AuthUser): void {
    user = signedIn;
    authStatus = 'authenticated';
    syncChatMenuTheme(signedIn);
    returnToConnect();
  }

  /** Goes back to the assistant that was waiting while the user signed in. */
  function returnToConnect(): void {
    const query = takePendingConnect();
    if (query) {
      window.location.hash = `/connect?${query}`;
    }
  }

  /** Logs in with LINE's token, once more with a new one if the server refuses it. */
  async function loginWithLine(): Promise<AuthUser | null> {
    const idToken = await getLiffIdToken();
    if (!idToken) {
      return null;
    }
    try {
      return (await loginWithLiff(idToken)).user;
    } catch (err) {
      const refused = err instanceof ApiError && err.status === 401;
      if (refused && !(await getLiffIdToken(true))) {
        return null;
      }
      throw err;
    }
  }

  /** The saved session can belong to another LINE account that used this phone before. */
  function isOtherLineAccount(signedIn: AuthUser): boolean {
    const lineUserId = getLineAppUserId();
    return lineUserId !== null && lineUserId !== signedIn.line_user_id;
  }

  /** Share and chat buttons need LIFF, which a saved session does not start. */
  async function startLineFeatures(): Promise<void> {
    try {
      await initLiff();
    } catch {
      return; // The app works without them.
    }
    if (user && isOtherLineAccount(user)) {
      user = null;
      void authenticate();
    }
  }

  async function handleLogout(): Promise<void> {
    try {
      await logout();
    } catch {
      toasts.showError(t(uiLang, 'app.signOutError'));
      return;
    }
    user = null;
    authStatus = 'logged_out';
    // Forget the LINE login too, or the next visit would use it.
    await initLiff().catch(() => undefined);
    closeLiffWindow();
  }

  /**
   * The access token ended and could not be renewed, so sign in again. Several requests can fail
   * at once; only the first one starts the sign-in.
   */
  function handleUnauthorized(): void {
    if (authStatus !== 'authenticated') {
      return;
    }
    user = null;
    void authenticate();
  }

  onMount(() => {
    const onHashChange = () => {
      route = parseHashRoute(window.location.hash);
    };
    window.addEventListener('hashchange', onHashChange);

    void authenticate();
    const stopChatMenuSync = startChatMenuSync(() => user);

    return () => {
      window.removeEventListener('hashchange', onHashChange);
      stopChatMenuSync();
    };
  });
</script>

{#if authStatus === 'authenticated' && user}
  <Navbar
    {user}
    currentRoute={navRouteOf(route)}
    {ledgers}
    onSwitchLedger={switchLedger}
    onLogout={handleLogout}
  />

  <main class="app-container py-4" bind:this={pageEl} use:elasticScroll>
    <!-- Re-create the view when the ledger changes so it loads that ledger's data. -->
    {#key user.active_ledger_id}
      {#if route.name === 'dashboard'}
        <Dashboard
          {user}
          onUserUpdated={(u) => (user = u)}
          onUnauthorized={handleUnauthorized}
        />
      {:else if route.name === 'analytics'}
        {#await import('./components/AnalyticsView.svelte')}
          <div class="py-12 text-center text-base-content/60 flex items-center justify-center">
            <span class="loading loading-spinner loading-sm text-primary" role="status">
              <span class="sr-only">{t(uiLang, 'dashboard.loading')}</span>
            </span>
          </div>
        {:then { default: AnalyticsView }}
          <AnalyticsView {user} onUnauthorized={handleUnauthorized} />
        {/await}
      {:else if route.name === 'debts'}
        {#await import('./components/DebtsView.svelte')}
          <ListSkeleton lang={uiLang} variant="cards" title totals />
        {:then { default: DebtsView }}
          <DebtsView {user} onUnauthorized={handleUnauthorized} />
        {/await}
      {:else if route.name === 'notes'}
        {#await import('./components/NotesView.svelte')}
          <ListSkeleton lang={uiLang} variant="cards" title />
        {:then { default: NotesView }}
          <NotesView {user} initialTab={route.tab} onUnauthorized={handleUnauthorized} />
        {/await}
      {:else if route.name === 'noteNew' || route.name === 'noteEdit'}
        {#await import('./components/NoteForm.svelte')}
          <div class="py-12 text-center text-base-content/60 flex items-center justify-center">
            <span class="loading loading-spinner loading-sm text-primary" role="status">
              <span class="sr-only">{t(uiLang, 'dashboard.loading')}</span>
            </span>
          </div>
        {:then { default: NoteForm }}
          <NoteForm
            {user}
            noteId={route.name === 'noteEdit' ? route.id : undefined}
            onUnauthorized={handleUnauthorized}
          />
        {/await}
      {:else if route.name === 'debtSplit'}
        {#await import('./components/SplitBillForm.svelte')}
          <div class="py-12 text-center text-base-content/60 flex items-center justify-center">
            <span class="loading loading-spinner loading-sm text-primary" role="status">
              <span class="sr-only">{t(uiLang, 'dashboard.loading')}</span>
            </span>
          </div>
        {:then { default: SplitBillForm }}
          <SplitBillForm {user} onUnauthorized={handleUnauthorized} />
        {/await}
      {:else if route.name === 'splitTx'}
        {#await import('./components/SplitTransactionForm.svelte')}
          <div class="py-12 text-center text-base-content/60 flex items-center justify-center">
            <span class="loading loading-spinner loading-sm text-primary" role="status">
              <span class="sr-only">{t(uiLang, 'dashboard.loading')}</span>
            </span>
          </div>
        {:then { default: SplitTransactionForm }}
          <SplitTransactionForm {user} transactionId={route.id} onUnauthorized={handleUnauthorized} />
        {/await}
      {:else if route.name === 'debtNew' || route.name === 'debtEdit'}
        {#await import('./components/DebtForm.svelte')}
          <div class="py-12 text-center text-base-content/60 flex items-center justify-center">
            <span class="loading loading-spinner loading-sm text-primary" role="status">
              <span class="sr-only">{t(uiLang, 'dashboard.loading')}</span>
            </span>
          </div>
        {:then { default: DebtForm }}
          <DebtForm
            {user}
            debtId={route.name === 'debtEdit' ? route.id : undefined}
            prefillQuery={route.name === 'debtNew' ? route.query : ''}
            onUnauthorized={handleUnauthorized}
          />
        {/await}
      {:else if route.name === 'new'}
        <TransactionForm {user} onUnauthorized={handleUnauthorized} />
      {:else if route.name === 'edit'}
        <TransactionForm
          {user}
          transactionId={route.id}
          {ledgers}
          onUnauthorized={handleUnauthorized}
        />
      {:else if route.name === 'export'}
        {#await import('./components/ExportView.svelte')}
          <div class="py-12 text-center text-base-content/60 flex items-center justify-center">
            <span class="loading loading-spinner loading-sm text-primary" role="status">
              <span class="sr-only">{t(uiLang, 'dashboard.loading')}</span>
            </span>
          </div>
        {:then { default: ExportView }}
          <ExportView {user} onUnauthorized={handleUnauthorized} />
        {/await}
      {:else if route.name === 'invoices'}
        {#await import('./components/InvoicesView.svelte')}
          <ListSkeleton lang={uiLang} variant="groups" title />
        {:then { default: InvoicesView }}
          <InvoicesView
            {user}
            onUserUpdated={(u) => (user = u)}
            onUnauthorized={handleUnauthorized}
          />
        {/await}
      {:else if route.name === 'review'}
        {#await import('./components/ReviewView.svelte')}
          <ListSkeleton lang={uiLang} variant="cards" title />
        {:then { default: ReviewView }}
          <ReviewView {user} onUnauthorized={handleUnauthorized} />
        {/await}
      {:else if route.name === 'trash'}
        {#await import('./components/TransactionTrashView.svelte')}
          <ListSkeleton lang={uiLang} variant="cards" title />
        {:then { default: TransactionTrashView }}
          <TransactionTrashView {user} onUnauthorized={handleUnauthorized} />
        {/await}
      {:else if route.name === 'settings'}
        {#await import('./components/SettingsView.svelte')}
          <div class="py-12 text-center text-base-content/60 flex items-center justify-center">
            <span class="loading loading-spinner loading-sm text-primary" role="status">
              <span class="sr-only">{t(uiLang, 'dashboard.loading')}</span>
            </span>
          </div>
        {:then { default: SettingsView }}
          <SettingsView
            {user}
            section={route.section}
            editEmail={route.editEmail}
            {ledgers}
            onLedgersChanged={refreshLedgers}
            onSwitchLedger={switchLedger}
            onUserUpdated={(u) => {
              user = u;
              // A currency change in Preferences relabels the active ledger.
              void refreshLedgers();
            }}
            onAccountDeleted={() => {
              user = null;
              authStatus = 'account_deleted';
            }}
            onUnauthorized={handleUnauthorized}
          />
        {/await}
      {:else if route.name === 'connect'}
        {#await import('./components/assistants/ConnectView.svelte')}
          <ListSkeleton lang={uiLang} variant="cards" />
        {:then { default: ConnectView }}
          <ConnectView {user} query={route.query} onUnauthorized={handleUnauthorized} />
        {/await}
      {:else if route.name === 'help'}
        {#await import('./components/HelpView.svelte')}
          <div class="py-12 text-center text-base-content/60 flex items-center justify-center">
            <span class="loading loading-spinner loading-sm text-primary" role="status">
              <span class="sr-only">{t(uiLang, 'dashboard.loading')}</span>
            </span>
          </div>
        {:then { default: HelpView }}
          <HelpView {user} onUnauthorized={handleUnauthorized} />
        {/await}
      {/if}
    {/key}
  </main>

  <ToastHost lang={uiLang} onUnauthorized={handleUnauthorized} />
{:else}
  <main class="app-container min-h-screen flex items-center justify-center py-4">
    <div class="card bg-base-100 shadow-sm w-full" style="max-width: 420px;">
      <div class="p-6 text-center">
        <img
          src="/icon/money_manager_trans_v1.png"
          alt={t(uiLang, 'app.title')}
          width="56"
          height="56"
          class="mx-auto mb-4"
        />
        <h1 class="text-lg font-semibold mb-2">{t(uiLang, 'app.title')}</h1>

        {#if authStatus === 'loading'}
          <p class="text-sm text-base-content/60 mb-4">{t(uiLang, 'app.signingInLiff')}</p>
          <div class="loading loading-spinner text-primary" role="status">
            <span class="sr-only">{t(uiLang, 'app.signingIn')}</span>
          </div>
        {:else if authStatus === 'account_deleted'}
          <h2 class="text-base font-semibold mb-2">{t(uiLang, 'settings.deletedTitle')}</h2>
          <p class="text-sm text-base-content/60 mb-2">{t(uiLang, 'settings.deletedBody')}</p>
          <div class="alert alert-info alert-soft text-start text-sm mb-4" role="status">
            {t(uiLang, 'settings.deletedRejoinHint')}
          </div>
          {#if isInLiffClient()}
            <button type="button" class="btn w-full" onclick={() => closeLiffWindow()}>
              {t(uiLang, 'liff.closeWindow')}
            </button>
          {/if}
        {:else if authStatus === 'logged_out'}
          <p class="text-sm text-base-content/60 mb-4">{t(uiLang, 'app.signedOut')}</p>
          <button type="button" class="btn btn-primary w-full" onclick={() => authenticate()}>
            {t(uiLang, 'app.signInAgain')}
          </button>
        {:else}
          <div class="alert alert-error alert-soft text-start text-sm mb-4" role="alert">
            {authError}
          </div>
          <button type="button" class="btn btn-primary w-full" onclick={() => authenticate()}>
            {t(uiLang, 'app.retrySignIn')}
          </button>
        {/if}
      </div>
    </div>
  </main>
{/if}

import '@fontsource-variable/plus-jakarta-sans';
import './app.css';
import { mount } from 'svelte';
import App from './App.svelte';
import VerifyEmailPage from './components/email/VerifyEmailPage.svelte';
import { verifyLinkToken } from './lib/emailVerification';
import { reloadOnStaleBuild } from './lib/staleBuild';
import { initTheme } from './lib/theme';

reloadOnStaleBuild();
initTheme();

const target = document.getElementById('app');
if (!target) {
  throw new Error('Root element #app not found');
}

// The page behind an emailed link must open without signing in, so it replaces the whole app.
const linkToken = verifyLinkToken(window.location.hash);
const app =
  linkToken === null
    ? mount(App, { target })
    : mount(VerifyEmailPage, { target, props: { token: linkToken } });

// Opening such a link in a tab that already shows the app only changes the hash.
window.addEventListener('hashchange', () => {
  if ((verifyLinkToken(window.location.hash) === null) !== (linkToken === null)) {
    window.location.reload();
  }
});

export default app;

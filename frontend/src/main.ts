import '@fontsource-variable/plus-jakarta-sans';
import './app.css';
import { mount } from 'svelte';
import App from './App.svelte';
import { reloadOnStaleBuild } from './lib/staleBuild';
import { initTheme } from './lib/theme';

reloadOnStaleBuild();
initTheme();

const target = document.getElementById('app');
if (!target) {
  throw new Error('Root element #app not found');
}

const app = mount(App, {
  target,
});

export default app;

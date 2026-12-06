import 'bootstrap/dist/css/bootstrap.min.css';
import 'bootstrap/dist/js/bootstrap.bundle.min.js';
import './app.css';
import { mount } from 'svelte';
import App from './App.svelte';
import { initTheme } from './lib/theme';

initTheme();

const target = document.getElementById('app');
if (!target) {
  throw new Error('Root element #app not found');
}

const app = mount(App, {
  target,
});

export default app;

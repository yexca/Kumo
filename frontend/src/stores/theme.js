import { writable } from 'svelte/store';

const storageKey = 'image_host_theme';
const modes = ['auto', 'light', 'dark'];
const browser = typeof window !== 'undefined';
const mediaQuery = browser ? window.matchMedia('(prefers-color-scheme: dark)') : null;

function storedMode() {
  if (!browser) return 'auto';
  const saved = localStorage.getItem(storageKey);
  return modes.includes(saved) ? saved : 'auto';
}

function systemTheme() {
  return mediaQuery?.matches ? 'dark' : 'light';
}

function resolveTheme(mode) {
  return mode === 'auto' ? systemTheme() : mode;
}

function applyTheme(mode) {
  if (!browser) return;
  const resolved = resolveTheme(mode);
  document.documentElement.dataset.theme = resolved;
  document.documentElement.dataset.themeMode = mode;
}

function createThemeStore() {
  const initialMode = storedMode();
  const { subscribe, set } = writable({
    mode: initialMode,
    resolved: resolveTheme(initialMode)
  });

  function setMode(mode) {
    const next = modes.includes(mode) ? mode : 'auto';
    localStorage.setItem(storageKey, next);
    applyTheme(next);
    set({ mode: next, resolved: resolveTheme(next) });
  }

  if (browser) {
    applyTheme(initialMode);
    mediaQuery?.addEventListener('change', () => {
      const mode = storedMode();
      applyTheme(mode);
      set({ mode, resolved: resolveTheme(mode) });
    });
  }

  return {
    subscribe,
    setMode,
    cycle() {
      const current = storedMode();
      const next = modes[(modes.indexOf(current) + 1) % modes.length];
      setMode(next);
    }
  };
}

export const theme = createThemeStore();

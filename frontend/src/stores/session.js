import { writable } from 'svelte/store';
import { login as loginRequest, logoutRequest, me, onUnauthorized } from '../api/client.js';

const initialState = {
  loading: true,
  authenticated: false,
  user: null,
  permissions: [],
  locale: detectLocale()
};

export const session = writable(initialState);

onUnauthorized(clearSession);

export function clearSession() {
  session.update((state) => ({
    ...state,
    loading: false,
    authenticated: false,
    user: null,
    permissions: []
  }));
}

export async function loadSession() {
  session.update((state) => ({ ...state, loading: true }));
  try {
    const data = await me();
    const savedLocale = storedLocale();
    session.set({
      loading: false,
      authenticated: Boolean(data.authenticated),
      user: data.user || null,
      permissions: data.permissions || [],
      locale: savedLocale || data.user?.locale || detectLocale(data.default_locale)
    });
  } catch {
    clearSession();
  }
}

export async function login(username, password) {
  const data = await loginRequest(username, password);
  const savedLocale = storedLocale();
  session.set({
    loading: false,
    authenticated: true,
    user: data.user,
    permissions: data.permissions || [],
    locale: savedLocale || data.user?.locale || detectLocale(data.default_locale)
  });
}

export async function logout() {
  try {
    await logoutRequest();
  } finally {
    clearSession();
  }
}

export function setLocale(locale) {
  const next = locale === 'zh-CN' ? 'zh-CN' : 'en';
  localStorage.setItem('image_host_locale', next);
  session.update((state) => ({ ...state, locale: next }));
}

function detectLocale(defaultLocale = 'en') {
  const saved = storedLocale();
  if (saved) return saved;
  const language = navigator.language || 'en';
  if (language.toLowerCase().startsWith('zh')) return 'zh-CN';
  if (language.toLowerCase().startsWith('en')) return 'en';
  return defaultLocale === 'zh-CN' ? 'zh-CN' : 'en';
}

function storedLocale() {
  const saved = localStorage.getItem('image_host_locale');
  return saved === 'zh-CN' || saved === 'en' ? saved : '';
}

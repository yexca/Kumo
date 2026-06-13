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
    session.set({
      loading: false,
      authenticated: Boolean(data.authenticated),
      user: data.user || null,
      permissions: data.permissions || [],
      locale: data.user?.locale || detectLocale(data.default_locale)
    });
  } catch {
    clearSession();
  }
}

export async function login(username, password) {
  const data = await loginRequest(username, password);
  session.set({
    loading: false,
    authenticated: true,
    user: data.user,
    permissions: data.permissions || [],
    locale: data.user?.locale || detectLocale(data.default_locale)
  });
}

export async function logout() {
  try {
    await logoutRequest();
  } finally {
    clearSession();
  }
}

function detectLocale(defaultLocale = 'en') {
  const language = navigator.language || 'en';
  if (language.toLowerCase().startsWith('zh')) return 'zh-CN';
  if (language.toLowerCase().startsWith('en')) return 'en';
  return defaultLocale === 'zh-CN' ? 'zh-CN' : 'en';
}

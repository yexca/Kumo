export class APIError extends Error {
  constructor(code, message, requestId) {
    super(message);
    this.code = code;
    this.requestId = requestId;
  }
}

let unauthorizedHandler = () => {};

export function onUnauthorized(handler) {
  unauthorizedHandler = handler;
}

export async function api(path, options = {}) {
  const response = await fetch(path, {
    credentials: 'include',
    headers: {
      'content-type': 'application/json',
      ...(options.headers || {})
    },
    ...options
  });
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    if (response.status === 401) {
      unauthorizedHandler();
    }
    const error = payload.error || {};
    throw new APIError(error.code || 'request_failed', error.message || 'Request failed.', payload.request_id);
  }
  return payload.data;
}

export function login(username, password) {
  return api('/api/v1/auth/login', {
    method: 'POST',
    body: JSON.stringify({ username, password })
  });
}

export function logoutRequest() {
  return api('/api/v1/auth/logout', { method: 'POST' });
}

export function me() {
  return api('/api/v1/me');
}

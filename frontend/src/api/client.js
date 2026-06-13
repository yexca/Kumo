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
  const headers = { ...(options.headers || {}) };
  if (options.body && !(options.body instanceof FormData) && !headers['content-type']) {
    headers['content-type'] = 'application/json';
  }
  const response = await fetch(path, {
    credentials: 'include',
    headers,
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

export function uploadImage(file, relativePath = '') {
  const form = new FormData();
  form.append('file', file, file.name);
  if (relativePath) {
    form.append('relative_path', relativePath);
  }
  return api('/api/v1/upload', {
    method: 'POST',
    body: form
  });
}

export function uploadBatch(files) {
  const form = new FormData();
  for (const item of files) {
    form.append('files', item.file, item.file.name);
    form.append('relative_path', item.relativePath || '');
  }
  return api('/api/v1/upload/batch', {
    method: 'POST',
    body: form
  });
}

export function listImages() {
  return api('/api/v1/images');
}

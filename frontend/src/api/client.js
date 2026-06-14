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
  const method = (options.method || 'GET').toUpperCase();
  if (options.body && !(options.body instanceof FormData) && !headers['content-type']) {
    headers['content-type'] = 'application/json';
  }
  if (['POST', 'PUT', 'PATCH', 'DELETE'].includes(method) && !headers['X-CSRF-Token']) {
    const csrf = readCookie('image_host_csrf');
    if (csrf) headers['X-CSRF-Token'] = csrf;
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

function readCookie(name) {
  return document.cookie
    .split(';')
    .map((item) => item.trim())
    .find((item) => item.startsWith(`${name}=`))
    ?.slice(name.length + 1) || '';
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

export function uploadBatch(files, options = {}) {
  const form = new FormData();
  for (const item of files) {
    form.append('files', item.file, item.file.name);
    form.append('relative_path', item.relativePath || '');
  }
  if (options.uploadKind) {
    form.append('upload_kind', options.uploadKind);
  }
  if (options.sourceFolderName) {
    form.append('source_folder_name', options.sourceFolderName);
  }
  return api('/api/v1/upload/batch', {
    method: 'POST',
    body: form
  });
}

export function listImages(options = {}) {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(options)) {
    if (value !== undefined && value !== null && value !== '') params.set(key, value);
  }
  const query = params.toString();
  return api(`/api/v1/images${query ? `?${query}` : ''}`);
}

export function listLibrary(options = {}) {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(options)) {
    if (value !== undefined && value !== null && value !== '') params.set(key, value);
  }
  const query = params.toString();
  return api(`/api/v1/library${query ? `?${query}` : ''}`);
}

export function deleteImage(id) {
  return api(`/api/v1/images/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export function createSignedURL(id, minutes) {
  return api(`/api/v1/images/${encodeURIComponent(id)}/signed-url`, {
    method: 'POST',
    body: JSON.stringify({ minutes: Number(minutes) || 60 })
  });
}

export function listTokens() {
  return api('/api/v1/tokens');
}

export function createToken(name) {
  return api('/api/v1/tokens', {
    method: 'POST',
    body: JSON.stringify({ name })
  });
}

export function deleteToken(id) {
  return api(`/api/v1/tokens/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export function listAdminUsers() {
  return api('/api/v1/admin/users');
}

export function createAdminUser(user) {
  return api('/api/v1/admin/users', {
    method: 'POST',
    body: JSON.stringify(user)
  });
}

export function updateAdminUser(id, patch) {
  return api(`/api/v1/admin/users/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: JSON.stringify(patch)
  });
}

export function resetAdminPassword(id, password) {
  return api(`/api/v1/admin/users/${encodeURIComponent(id)}/reset-password`, {
    method: 'POST',
    body: JSON.stringify({ password })
  });
}

export function listAdminImages(filters = {}) {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(filters)) {
    if (value) params.set(key, value);
  }
  const query = params.toString();
  return api(`/api/v1/admin/images${query ? `?${query}` : ''}`);
}

export function deleteAdminImage(id) {
  return api(`/api/v1/admin/images/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export function getAdminSettings() {
  return api('/api/v1/admin/settings');
}

export function updateAdminSettings(settings) {
  return api('/api/v1/admin/settings', {
    method: 'PATCH',
    body: JSON.stringify(settings)
  });
}

export function listAllowedDomains() {
  return api('/api/v1/admin/allowed-domains');
}

export function createAllowedDomain(domain) {
  return api('/api/v1/admin/allowed-domains', {
    method: 'POST',
    body: JSON.stringify(domain)
  });
}

export function updateAllowedDomain(id, patch) {
  return api(`/api/v1/admin/allowed-domains/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: JSON.stringify(patch)
  });
}

export function deleteAllowedDomain(id) {
  return api(`/api/v1/admin/allowed-domains/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export function listBlockRules(filters = {}) {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(filters)) {
    if (value !== undefined && value !== null && value !== '') params.set(key, value);
  }
  const query = params.toString();
  return api(`/api/v1/admin/block-rules${query ? `?${query}` : ''}`);
}

export function createBlockRule(rule) {
  return api('/api/v1/admin/block-rules', {
    method: 'POST',
    body: JSON.stringify(rule)
  });
}

export function updateBlockRule(id, patch) {
  return api(`/api/v1/admin/block-rules/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: JSON.stringify(patch)
  });
}

export function deleteBlockRule(id) {
  return api(`/api/v1/admin/block-rules/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export function listAdminLogs(filters = {}) {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(filters)) {
    if (value !== undefined && value !== null && value !== '') params.set(key, value);
  }
  const query = params.toString();
  return api(`/api/v1/admin/logs${query ? `?${query}` : ''}`);
}

export function listAuditLogs(filters = {}) {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(filters)) {
    if (value) params.set(key, value);
  }
  const query = params.toString();
  return api(`/api/v1/admin/audit-logs${query ? `?${query}` : ''}`);
}

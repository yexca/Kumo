<script>
  import { onMount } from 'svelte';
  import {
    createAdminUser,
    deleteAdminImage,
    listAdminImages,
    listAdminUsers,
    listAuditLogs,
    resetAdminPassword,
    updateAdminUser
  } from '../api/client.js';
  import { t } from '../i18n/index.js';

  export let user;
  export let permissions = [];
  export let onLogout;
  export let onNavigate;

  const roles = ['super_admin', 'admin', 'uploader', 'readonly', 'disabled'];
  const statuses = ['active', 'disabled'];

  let tab = 'users';
  let users = [];
  let images = [];
  let auditLogs = [];
  let error = '';
  let notice = '';
  let loading = true;
  let imageFilters = { uploader: '', mime_type: '', from: '', to: '' };
  let auditFilters = { actor: '', action: '', limit: '100' };
  let newUser = {
    username: '',
    display_name: '',
    email: '',
    password: '',
    role: 'uploader',
    status: 'active',
    locale: ''
  };
  let resetPasswords = {};

  $: canManageSuperAdmin = permissions.includes('users.manage_super_admin');

  onMount(loadAll);

  async function loadAll() {
    loading = true;
    error = '';
    try {
      await Promise.all([refreshUsers(), refreshImages(), refreshAudit()]);
    } catch (err) {
      error = err.message || t('admin.error');
    } finally {
      loading = false;
    }
  }

  async function refreshUsers() {
    const data = await listAdminUsers();
    users = data.users || [];
  }

  async function refreshImages() {
    const data = await listAdminImages(imageFilters);
    images = data.images || [];
  }

  async function refreshAudit() {
    const data = await listAuditLogs(auditFilters);
    auditLogs = data.logs || [];
  }

  async function createUser() {
    error = '';
    notice = '';
    try {
      await createAdminUser(newUser);
      notice = t('admin.userCreated');
      newUser = { username: '', display_name: '', email: '', password: '', role: 'uploader', status: 'active', locale: '' };
      await refreshUsers();
    } catch (err) {
      error = err.message || t('admin.error');
    }
  }

  async function saveUser(item) {
    error = '';
    notice = '';
    try {
      await updateAdminUser(item.id, {
        display_name: item.display_name,
        email: item.email || '',
        role: item.role,
        status: item.status,
        locale: item.locale || ''
      });
      notice = t('admin.userSaved');
      await refreshUsers();
      await refreshAudit();
    } catch (err) {
      error = err.message || t('admin.error');
    }
  }

  async function resetPassword(item) {
    const password = resetPasswords[item.id];
    if (!password) return;
    error = '';
    notice = '';
    try {
      await resetAdminPassword(item.id, password);
      resetPasswords = { ...resetPasswords, [item.id]: '' };
      notice = t('admin.passwordReset');
      await refreshAudit();
    } catch (err) {
      error = err.message || t('admin.error');
    }
  }

  async function removeImage(id) {
    if (!confirm(t('images.deleteConfirm'))) return;
    await deleteAdminImage(id);
    await refreshImages();
    await refreshAudit();
  }

  async function copy(url) {
    await navigator.clipboard.writeText(url);
  }

  function canEdit(item) {
    return item.role !== 'super_admin' || canManageSuperAdmin;
  }

  function formatDate(value) {
    if (!value) return '';
    return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value));
  }

  function formatSize(bytes) {
    if (!Number.isFinite(bytes)) return '';
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  }
</script>

<main class="app-screen">
  <header class="topbar">
    <div>
      <h1>{t('admin.title')}</h1>
      <p>{user.display_name || user.username} · {t('images.role')}: {user.role}</p>
    </div>
    <nav class="topnav" aria-label={t('nav.label')}>
      <button class="secondary" type="button" on:click={() => onNavigate('images')}>{t('nav.images')}</button>
      <button class="secondary" type="button" on:click={() => onNavigate('tokens')}>{t('nav.tokens')}</button>
      <button class="secondary" type="button" on:click={() => onNavigate('admin')}>{t('nav.admin')}</button>
      <button class="secondary" on:click={onLogout}>{t('images.logout')}</button>
    </nav>
  </header>

  <section class="workspace-grid single-column">
    <div class="tabs" role="tablist">
      <button class:active={tab === 'users'} class="secondary" type="button" on:click={() => (tab = 'users')}>{t('admin.users')}</button>
      <button class:active={tab === 'images'} class="secondary" type="button" on:click={() => (tab = 'images')}>{t('admin.images')}</button>
      <button class:active={tab === 'audit'} class="secondary" type="button" on:click={() => (tab = 'audit')}>{t('admin.audit')}</button>
      <button class:active={tab === 'logs'} class="secondary" type="button" on:click={() => (tab = 'logs')}>{t('admin.logs')}</button>
    </div>

    {#if loading}
      <div class="inline-status"><span class="loader" aria-hidden="true"></span><span>{t('common.loading')}</span></div>
    {/if}
    {#if error}
      <p class="form-error" role="alert">{error}</p>
    {/if}
    {#if notice}
      <p class="success">{notice}</p>
    {/if}

    {#if tab === 'users'}
      <div class="tool-panel">
        <div class="section-heading"><h2>{t('admin.createUser')}</h2></div>
        <div class="admin-grid">
          <input bind:value={newUser.username} placeholder={t('admin.username')} />
          <input bind:value={newUser.display_name} placeholder={t('admin.displayName')} />
          <input bind:value={newUser.email} placeholder={t('admin.email')} />
          <input bind:value={newUser.password} type="password" placeholder={t('admin.password')} />
          <select bind:value={newUser.role}>
            {#each roles as role}
              <option value={role} disabled={role === 'super_admin' && !canManageSuperAdmin}>{role}</option>
            {/each}
          </select>
          <select bind:value={newUser.status}>
            {#each statuses as status}<option value={status}>{status}</option>{/each}
          </select>
          <input bind:value={newUser.locale} placeholder={t('admin.locale')} />
          <button type="button" on:click={createUser}>{t('admin.create')}</button>
        </div>
      </div>

      <div class="tool-panel">
        <div class="section-heading">
          <h2>{t('admin.users')}</h2>
          <button class="secondary" type="button" on:click={refreshUsers}>{t('images.refresh')}</button>
        </div>
        <table>
          <thead>
            <tr>
              <th>{t('admin.username')}</th>
              <th>{t('admin.displayName')}</th>
              <th>{t('admin.email')}</th>
              <th>{t('admin.role')}</th>
              <th>{t('admin.status')}</th>
              <th>{t('admin.resetPassword')}</th>
              <th>{t('admin.actions')}</th>
            </tr>
          </thead>
          <tbody>
            {#each users as item}
              <tr>
                <td>{item.username}</td>
                <td><input bind:value={item.display_name} disabled={!canEdit(item)} /></td>
                <td><input bind:value={item.email} disabled={!canEdit(item)} /></td>
                <td>
                  <select bind:value={item.role} disabled={!canEdit(item)}>
                    {#each roles as role}
                      <option value={role} disabled={role === 'super_admin' && !canManageSuperAdmin}>{role}</option>
                    {/each}
                  </select>
                </td>
                <td>
                  <select bind:value={item.status} disabled={!canEdit(item)}>
                    {#each statuses as status}<option value={status}>{status}</option>{/each}
                  </select>
                </td>
                <td>
                  <div class="inline-form tight">
                    <input bind:value={resetPasswords[item.id]} disabled={!canEdit(item)} type="password" placeholder={t('admin.password')} />
                    <button class="secondary compact" disabled={!canEdit(item)} type="button" on:click={() => resetPassword(item)}>{t('admin.reset')}</button>
                  </div>
                </td>
                <td>
                  <button class="secondary compact" disabled={!canEdit(item)} type="button" on:click={() => saveUser(item)}>{t('admin.save')}</button>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else if tab === 'images'}
      <div class="tool-panel">
        <div class="section-heading"><h2>{t('admin.imageFilters')}</h2></div>
        <div class="admin-grid">
          <input bind:value={imageFilters.uploader} placeholder={t('admin.uploader')} />
          <input bind:value={imageFilters.mime_type} placeholder={t('admin.mimeType')} />
          <input bind:value={imageFilters.from} placeholder={t('admin.fromDate')} />
          <input bind:value={imageFilters.to} placeholder={t('admin.toDate')} />
          <button type="button" on:click={refreshImages}>{t('admin.apply')}</button>
        </div>
      </div>
      <div class="image-grid">
        {#each images as image}
          <article class="image-card">
            <a href={image.url} target="_blank" rel="noreferrer"><img src={image.url} alt={image.original_filename} loading="lazy" /></a>
            <div class="image-meta">
              <strong>{image.original_filename}</strong>
              <small>{image.uploader_username} · {formatDate(image.created_at)} · {formatSize(image.file_size)} · {image.mime_type}</small>
            </div>
            <div class="image-actions">
              <button class="secondary compact" type="button" on:click={() => copy(image.url)}>{t('images.copy')}</button>
              <button class="secondary compact danger" type="button" on:click={() => removeImage(image.id)}>{t('images.delete')}</button>
            </div>
          </article>
        {/each}
      </div>
    {:else if tab === 'audit'}
      <div class="tool-panel">
        <div class="section-heading"><h2>{t('admin.auditFilters')}</h2></div>
        <div class="admin-grid">
          <input bind:value={auditFilters.actor} placeholder={t('admin.actor')} />
          <input bind:value={auditFilters.action} placeholder={t('admin.action')} />
          <input bind:value={auditFilters.limit} placeholder={t('admin.limit')} />
          <button type="button" on:click={refreshAudit}>{t('admin.apply')}</button>
        </div>
      </div>
      <div class="tool-panel">
        <table>
          <thead>
            <tr>
              <th>{t('admin.time')}</th>
              <th>{t('admin.actor')}</th>
              <th>{t('admin.action')}</th>
              <th>{t('admin.target')}</th>
              <th>{t('admin.metadata')}</th>
            </tr>
          </thead>
          <tbody>
            {#each auditLogs as item}
              <tr>
                <td>{formatDate(item.timestamp)}</td>
                <td>{item.actor_user_id || item.actor_ip || ''}</td>
                <td>{item.action}</td>
                <td>{item.target_type || ''} {item.target_id || ''}</td>
                <td><code>{item.metadata_json || ''}</code></td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else}
      <div class="tool-panel">
        <h2>{t('admin.logs')}</h2>
        <p class="muted">{t('admin.logsPlaceholder')}</p>
      </div>
    {/if}
  </section>
</main>

<script>
  import { onMount } from 'svelte';
  import { createToken, deleteToken, listTokens } from '../api/client.js';
  import { t } from '../i18n/index.js';
  import LanguageSwitch from '../components/LanguageSwitch.svelte';
  import ThemeSwitch from '../components/ThemeSwitch.svelte';

  export let user;
  export let permissions = [];
  export let onLogout;
  export let onNavigate;

  let tokens = [];
  let loading = true;
  let notice = '';
  let error = '';
  let name = '';
  let plainToken = '';

  $: canCreate = permissions.includes('tokens.manage_self');

  onMount(refresh);

  async function refresh() {
    loading = true;
    error = '';
    try {
      const data = await listTokens();
      tokens = data.tokens || [];
    } catch (err) {
      error = err.message || t('tokens.error');
    } finally {
      loading = false;
    }
  }

  async function submit() {
    if (!name.trim() || !canCreate) return;
    error = '';
    notice = '';
    plainToken = '';
    try {
      const data = await createToken(name.trim());
      plainToken = data.token;
      notice = t('tokens.created');
      name = '';
      await refresh();
    } catch (err) {
      error = err.message || t('tokens.error');
    }
  }

  async function remove(id) {
    if (!canCreate || !confirm(t('tokens.deleteConfirm'))) return;
    await deleteToken(id);
    await refresh();
  }

  async function copy(value) {
    await navigator.clipboard.writeText(value);
  }

  function formatDate(value) {
    if (!value) return '';
    return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value));
  }
</script>

<main class="app-screen">
  <header class="topbar">
    <div>
      <h1>{t('tokens.title')}</h1>
      <p>{user.display_name || user.username} · {t('images.role')}: {user.role}</p>
    </div>
    <nav class="topnav" aria-label={t('nav.label')}>
      <button class="secondary" type="button" on:click={() => onNavigate('upload')}>{t('nav.upload')}</button>
      <button class="secondary" type="button" on:click={() => onNavigate('library')}>{t('nav.library')}</button>
      <button class="secondary" type="button" on:click={() => onNavigate('tokens')}>{t('nav.tokens')}</button>
      {#if permissions.includes('users.update') || permissions.includes('audit.view')}
        <button class="secondary" type="button" on:click={() => onNavigate('admin')}>{t('nav.admin')}</button>
      {/if}
      <ThemeSwitch />
      <LanguageSwitch />
      <button class="secondary" on:click={onLogout}>{t('images.logout')}</button>
    </nav>
  </header>

  <section class="workspace-grid single-column">
    <div class="tool-panel">
      <div class="section-heading">
        <h2>{t('tokens.create')}</h2>
      </div>
      <div class="inline-form">
        <input bind:value={name} disabled={!canCreate} placeholder={t('tokens.name')} />
        <button type="button" disabled={!canCreate || !name.trim()} on:click={submit}>{t('tokens.create')}</button>
      </div>
      {#if !canCreate}
        <p class="muted">{t('tokens.readonly')}</p>
      {/if}
      {#if notice}
        <p class="success">{notice}</p>
      {/if}
      {#if plainToken}
        <div class="secret-box">
          <code>{plainToken}</code>
          <button class="secondary compact" type="button" on:click={() => copy(plainToken)}>{t('images.copy')}</button>
        </div>
        <p class="muted">{t('tokens.once')}</p>
      {/if}
      {#if error}
        <p class="form-error" role="alert">{error}</p>
      {/if}
    </div>

    <div class="tool-panel">
      <div class="section-heading">
        <h2>{t('tokens.list')}</h2>
        <button class="secondary" type="button" on:click={refresh}>{t('images.refresh')}</button>
      </div>
      {#if loading}
        <div class="inline-status"><span class="loader" aria-hidden="true"></span><span>{t('common.loading')}</span></div>
      {:else if tokens.length === 0}
        <p class="muted">{t('tokens.empty')}</p>
      {:else}
        <table>
          <thead>
            <tr>
              <th>{t('tokens.name')}</th>
              <th>{t('tokens.createdAt')}</th>
              <th>{t('tokens.lastUsedAt')}</th>
              <th>{t('admin.actions')}</th>
            </tr>
          </thead>
          <tbody>
            {#each tokens as token}
              <tr>
                <td>{token.name}</td>
                <td>{formatDate(token.created_at)}</td>
                <td>{formatDate(token.last_used_at)}</td>
                <td>
                  {#if canCreate}
                    <button class="secondary compact danger" type="button" on:click={() => remove(token.id)}>{t('tokens.delete')}</button>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      {/if}
    </div>
  </section>
</main>

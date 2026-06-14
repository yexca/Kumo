<script>
  import { onMount } from 'svelte';
  import { Copy, ExternalLink, Link, Trash2 } from '@lucide/svelte';
  import {
    createBlockRule,
    createAllowedDomain,
    createAdminUser,
    createSignedURL,
    deleteAdminImage,
    deleteAllowedDomain,
    deleteBlockRule,
    getAdminSettings,
    listAllowedDomains,
    listAdminImages,
    listAdminUsers,
    listAdminLogs,
    listAuditLogs,
    listBlockRules,
    resetAdminPassword,
    updateBlockRule,
    updateAdminSettings,
    updateAllowedDomain,
    updateAdminUser
  } from '../api/client.js';
  import { t } from '../i18n/index.js';
  import AppShell from '../components/AppShell.svelte';

  export let user;
  export let permissions = [];
  export let current = 'admin';
  export let onLogout;
  export let onNavigate;

  const roles = ['super_admin', 'admin', 'uploader', 'readonly', 'disabled'];
  const statuses = ['active', 'disabled'];
  const ruleTypes = ['domain', 'domain_suffix', 'ip', 'cidr', 'user_agent'];
  const ruleSources = ['', 'seed', 'config', 'admin'];
  const logTypes = ['blocked', 'app', 'audit', 'auth', 'upload', 'access'];

  let tab = 'users';
  let users = [];
  let images = [];
  let auditLogs = [];
  let domains = [];
  let blockRules = [];
  let logEntries = [];
  let logExists = true;
  let error = '';
  let notice = '';
  let loading = true;
  let imageFilters = { uploader: '', mime_type: '', from: '', to: '' };
  let auditFilters = { actor: '', action: '', limit: '100' };
  let blockFilters = { type: '', organization: '', enabled: '', source: '' };
  let logFilters = { type: 'blocked', date: today(), offset: 0, limit: '100' };
  let nextLogOffset = 0;
  let accessSettings = {
    public_base_url: 'http://localhost:7651',
    global_access_mode: 'public',
    registration_enabled: false,
    anonymous_rate_limit: 120,
    anonymous_rate_window: 60,
    rate_limit_exceeded_behavior: '429',
    no_referer_behavior: 'allow',
    block_response_mode: '404',
    block_redirect_url: '',
    image_processing: {
      enabled: false,
      generate_thumbnails: false,
      convert_webp: false,
      convert_avif: false,
      strip_exif: false,
      compress: false,
      resize: false,
      watermark: false
    },
    svg_upload_policy: 'disabled',
    access_log_enabled: false,
    default_locale: 'en'
  };
  let newDomain = { pattern: '', enabled: true };
  let newRule = { type: 'user_agent', value: '', organization: '', description: '', enabled: true };
  let signedMinutes = {};
  let signedLinks = {};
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
      await Promise.all([refreshUsers(), refreshImages(), refreshAudit(), refreshSettings(), refreshDomains(), refreshBlockRules(), refreshLogs()]);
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

  async function refreshSettings() {
    accessSettings = await getAdminSettings();
  }

  async function refreshDomains() {
    const data = await listAllowedDomains();
    domains = data.domains || [];
  }

  async function refreshBlockRules() {
    const data = await listBlockRules(blockFilters);
    blockRules = data.rules || [];
  }

  async function refreshLogs(offset = Number(logFilters.offset) || 0) {
    const data = await listAdminLogs({ ...logFilters, offset });
    logEntries = data.entries || [];
    logExists = data.exists !== false;
    nextLogOffset = data.next_offset || offset;
    logFilters = { ...logFilters, offset };
  }

  async function saveSettings() {
    error = '';
    notice = '';
    if (accessSettings.block_response_mode === '301' && !String(accessSettings.block_redirect_url || '').trim()) {
      error = t('admin.redirectRequired');
      return;
    }
    try {
      accessSettings = await updateAdminSettings({
        ...accessSettings,
        anonymous_rate_limit: Number(accessSettings.anonymous_rate_limit) || 0,
        anonymous_rate_window: Number(accessSettings.anonymous_rate_window) || 60,
        registration_enabled: Boolean(accessSettings.registration_enabled),
        image_processing: {
          ...accessSettings.image_processing,
          enabled: false
        },
        svg_upload_policy: 'disabled',
        access_log_enabled: Boolean(accessSettings.access_log_enabled)
      });
      notice = t('admin.settingsSaved');
      await refreshAudit();
    } catch (err) {
      error = err.message || t('admin.error');
    }
  }

  async function addDomain() {
    error = '';
    notice = '';
    try {
      await createAllowedDomain(newDomain);
      newDomain = { pattern: '', enabled: true };
      notice = t('admin.domainCreated');
      await refreshDomains();
      await refreshAudit();
    } catch (err) {
      error = err.message || t('admin.error');
    }
  }

  async function saveDomain(item) {
    error = '';
    notice = '';
    try {
      await updateAllowedDomain(item.id, { pattern: item.pattern, enabled: item.enabled });
      notice = t('admin.domainSaved');
      await refreshDomains();
      await refreshAudit();
    } catch (err) {
      error = err.message || t('admin.error');
    }
  }

  async function removeDomain(item) {
    if (!confirm(t('admin.deleteDomainConfirm'))) return;
    await deleteAllowedDomain(item.id);
    await refreshDomains();
    await refreshAudit();
  }

  async function addBlockRule() {
    error = '';
    notice = '';
    try {
      await createBlockRule({
        ...newRule,
        organization: newRule.organization || null,
        description: newRule.description || null
      });
      newRule = { type: 'user_agent', value: '', organization: '', description: '', enabled: true };
      notice = t('admin.blockRuleCreated');
      await refreshBlockRules();
      await refreshAudit();
    } catch (err) {
      error = err.message || t('admin.error');
    }
  }

  async function saveBlockRule(item) {
    error = '';
    notice = '';
    try {
      await updateBlockRule(item.id, {
        type: item.type,
        value: item.value,
        organization: item.organization || '',
        description: item.description || '',
        enabled: item.enabled,
        source: item.source
      });
      notice = t('admin.blockRuleSaved');
      await refreshBlockRules();
      await refreshAudit();
    } catch (err) {
      error = err.message || t('admin.error');
    }
  }

  async function removeBlockRule(item) {
    if (!confirm(t('admin.deleteBlockRuleConfirm'))) return;
    await deleteBlockRule(item.id);
    await refreshBlockRules();
    await refreshAudit();
  }

  async function changeLogPage(direction) {
    const current = Number(logFilters.offset) || 0;
    const limit = Number(logFilters.limit) || 100;
    const next = direction === 'next' ? nextLogOffset : Math.max(0, current - limit);
    await refreshLogs(next);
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

  async function createShareLink(image) {
    error = '';
    try {
      const result = await createSignedURL(image.id, signedMinutes[image.id] || 60);
      signedLinks = { ...signedLinks, [image.id]: result.url };
      await copy(result.url);
    } catch (err) {
      error = err.message || t('admin.error');
    }
  }

  function updateSignedMinutes(id, value) {
    signedMinutes = { ...signedMinutes, [id]: value };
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

  function today() {
    return new Date().toISOString().slice(0, 10);
  }

  function logPreview(entry) {
    if (entry.json) return JSON.stringify(entry.json);
    return entry.raw || '';
  }
</script>

<AppShell {user} {permissions} {current} title={t('admin.title')} subtitle={t('admin.subtitle')} {onLogout} {onNavigate}>
  <section class="workspace-grid single-column">
    <div class="tabs" role="tablist">
      <button class:active={tab === 'users'} class="secondary" type="button" on:click={() => (tab = 'users')}>{t('admin.users')}</button>
      <button class:active={tab === 'images'} class="secondary" type="button" on:click={() => (tab = 'images')}>{t('admin.images')}</button>
      <button class:active={tab === 'settings'} class="secondary" type="button" on:click={() => (tab = 'settings')}>{t('admin.settings')}</button>
      <button class:active={tab === 'domains'} class="secondary" type="button" on:click={() => (tab = 'domains')}>{t('admin.domains')}</button>
      <button class:active={tab === 'blockRules'} class="secondary" type="button" on:click={() => (tab = 'blockRules')}>{t('admin.blockRules')}</button>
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
              <button class="secondary compact icon-button" type="button" on:click={() => copy(image.url)} aria-label={t('images.copy')} title={t('images.copy')}>
                <Copy size={16} aria-hidden="true" />
              </button>
              <a class="button-link icon-button" href={image.url} target="_blank" rel="noreferrer" aria-label={t('images.open')} title={t('images.open')}>
                <ExternalLink size={16} aria-hidden="true" />
              </a>
              <input class="compact-input signed-minutes-input" min="1" max="10080" type="number" value={signedMinutes[image.id] || 60} on:input={(event) => updateSignedMinutes(image.id, event.currentTarget.value)} aria-label={t('images.signedMinutes')} title={t('images.signedMinutes')} />
              <button class="secondary compact icon-button" type="button" on:click={() => createShareLink(image)} aria-label={t('images.signedUrl')} title={t('images.signedUrl')}>
                <Link size={16} aria-hidden="true" />
              </button>
              <button class="secondary compact danger icon-button" type="button" on:click={() => removeImage(image.id)} aria-label={t('images.delete')} title={t('images.delete')}>
                <Trash2 size={16} aria-hidden="true" />
              </button>
            </div>
            {#if signedLinks[image.id]}
              <input class="signed-output" readonly value={signedLinks[image.id]} on:focus={(event) => event.currentTarget.select()} />
            {/if}
          </article>
        {/each}
      </div>
    {:else if tab === 'settings'}
      <div class="tool-panel">
        <div class="section-heading">
          <h2>{t('admin.systemSettings')}</h2>
          <button class="secondary" type="button" on:click={refreshSettings}>{t('images.refresh')}</button>
        </div>
        <div class="settings-sections">
          <section class="settings-section">
            <div class="section-heading"><h3>{t('admin.basicSettings')}</h3></div>
            <div class="admin-grid settings-grid">
              <label>
                <span>{t('admin.publicBaseUrl')}</span>
                <input bind:value={accessSettings.public_base_url} placeholder={t('admin.publicBaseUrlPlaceholder')} />
              </label>
              <label>
                <span>{t('admin.defaultLocale')}</span>
                <select bind:value={accessSettings.default_locale}>
                  <option value="en">{t('admin.english')}</option>
                  <option value="zh-CN">{t('admin.simplifiedChinese')}</option>
                </select>
              </label>
              <label class="checkbox-row"><input bind:checked={accessSettings.registration_enabled} type="checkbox" /> {t('admin.registrationEnabled')}</label>
            </div>
          </section>

          <section class="settings-section">
            <div class="section-heading"><h3>{t('admin.accessControls')}</h3></div>
            <div class="admin-grid settings-grid">
              <label>
                <span>{t('admin.accessMode')}</span>
                <select bind:value={accessSettings.global_access_mode}>
                  <option value="public">{t('admin.publicMode')}</option>
                  <option value="private">{t('admin.privateMode')}</option>
                </select>
              </label>
              <label>
                <span>{t('admin.rateLimit')}</span>
                <input bind:value={accessSettings.anonymous_rate_limit} min="0" type="number" />
              </label>
              <label>
                <span>{t('admin.rateWindow')}</span>
                <input bind:value={accessSettings.anonymous_rate_window} min="1" type="number" />
              </label>
              <label>
                <span>{t('admin.noReferer')}</span>
                <select bind:value={accessSettings.no_referer_behavior}>
                  <option value="allow">{t('admin.allow')}</option>
                  <option value="deny">{t('admin.deny')}</option>
                </select>
              </label>
            </div>
          </section>

          <section class="settings-section">
            <div class="section-heading"><h3>{t('admin.blockingSettings')}</h3></div>
            <div class="admin-grid settings-grid">
              <label>
                <span>{t('admin.blockResponse')}</span>
                <select bind:value={accessSettings.block_response_mode}>
                  <option value="404">404</option>
                  <option value="403">403</option>
                  <option value="301">301</option>
                </select>
              </label>
              <label>
                <span>{t('admin.redirectUrl')}</span>
                <input bind:value={accessSettings.block_redirect_url} required={accessSettings.block_response_mode === '301'} placeholder={t('admin.redirectUrlPlaceholder')} />
              </label>
              <label>
                <span>{t('admin.svgPolicy')}</span>
                <select bind:value={accessSettings.svg_upload_policy} disabled>
                  <option value="disabled">{t('admin.svgDisabledPolicy')}</option>
                </select>
              </label>
            </div>
          </section>

          <section class="settings-section">
            <div class="section-heading"><h3>{t('admin.processingAndLogs')}</h3></div>
            <div class="settings-stack">
              <div class="settings-card">
                <div class="section-heading">
                  <h4>{t('admin.imageProcessing')}</h4>
                  <span class="status-pill">{t('admin.disabled')}</span>
                </div>
                <p class="muted">{t('admin.imageProcessingDisabled')}</p>
                <div class="admin-grid disabled-grid" aria-disabled="true">
                  <label class="checkbox-row"><input checked={accessSettings.image_processing?.generate_thumbnails} disabled type="checkbox" /> {t('admin.generateThumbnails')}</label>
                  <label class="checkbox-row"><input checked={accessSettings.image_processing?.convert_webp} disabled type="checkbox" /> {t('admin.convertWebP')}</label>
                  <label class="checkbox-row"><input checked={accessSettings.image_processing?.convert_avif} disabled type="checkbox" /> {t('admin.convertAVIF')}</label>
                  <label class="checkbox-row"><input checked={accessSettings.image_processing?.strip_exif} disabled type="checkbox" /> {t('admin.stripEXIF')}</label>
                  <label class="checkbox-row"><input checked={accessSettings.image_processing?.compress} disabled type="checkbox" /> {t('admin.compressImages')}</label>
                  <label class="checkbox-row"><input checked={accessSettings.image_processing?.resize} disabled type="checkbox" /> {t('admin.resizeImages')}</label>
                  <label class="checkbox-row"><input checked={accessSettings.image_processing?.watermark} disabled type="checkbox" /> {t('admin.watermark')}</label>
                </div>
              </div>

              <div class="settings-card">
                <div class="section-heading"><h4>{t('admin.logs')}</h4></div>
                <div class="admin-grid settings-grid">
                  <label class="checkbox-row"><input bind:checked={accessSettings.access_log_enabled} type="checkbox" /> {t('admin.accessLogEnabled')}</label>
                </div>
              </div>
            </div>
          </section>
        </div>

        <div class="admin-grid settings-actions">
          <button type="button" on:click={saveSettings}>{t('admin.save')}</button>
        </div>
      </div>
    {:else if tab === 'domains'}
      <div class="tool-panel">
        <div class="section-heading"><h2>{t('admin.addDomain')}</h2></div>
        <div class="admin-grid">
          <input bind:value={newDomain.pattern} placeholder={t('admin.domainPattern')} />
          <label class="checkbox-row"><input bind:checked={newDomain.enabled} type="checkbox" /> {t('admin.enabled')}</label>
          <button type="button" on:click={addDomain}>{t('admin.create')}</button>
        </div>
      </div>
      <div class="tool-panel">
        <div class="section-heading">
          <h2>{t('admin.domains')}</h2>
          <button class="secondary" type="button" on:click={refreshDomains}>{t('images.refresh')}</button>
        </div>
        <table>
          <thead>
            <tr>
              <th>{t('admin.domainPattern')}</th>
              <th>{t('admin.enabled')}</th>
              <th>{t('admin.actions')}</th>
            </tr>
          </thead>
          <tbody>
            {#each domains as item}
              <tr>
                <td><input bind:value={item.pattern} /></td>
                <td><input bind:checked={item.enabled} type="checkbox" /></td>
                <td>
                  <button class="secondary compact" type="button" on:click={() => saveDomain(item)}>{t('admin.save')}</button>
                  <button class="secondary compact danger" type="button" on:click={() => removeDomain(item)}>{t('images.delete')}</button>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else if tab === 'blockRules'}
      <div class="tool-panel">
        <div class="section-heading"><h2>{t('admin.addBlockRule')}</h2></div>
        <div class="admin-grid">
          <select bind:value={newRule.type}>
            {#each ruleTypes as type}<option value={type}>{type}</option>{/each}
          </select>
          <input bind:value={newRule.value} placeholder={t('admin.ruleValue')} />
          <input bind:value={newRule.organization} placeholder={t('admin.organization')} />
          <input bind:value={newRule.description} placeholder={t('admin.description')} />
          <label class="checkbox-row"><input bind:checked={newRule.enabled} type="checkbox" /> {t('admin.enabled')}</label>
          <button type="button" on:click={addBlockRule}>{t('admin.create')}</button>
        </div>
      </div>
      <div class="tool-panel">
        <div class="section-heading">
          <h2>{t('admin.blockRules')}</h2>
          <button class="secondary" type="button" on:click={refreshBlockRules}>{t('images.refresh')}</button>
        </div>
        <div class="admin-grid">
          <select bind:value={blockFilters.type}>
            <option value="">{t('admin.anyType')}</option>
            {#each ruleTypes as type}<option value={type}>{type}</option>{/each}
          </select>
          <input bind:value={blockFilters.organization} placeholder={t('admin.organization')} />
          <select bind:value={blockFilters.enabled}>
            <option value="">{t('admin.anyStatus')}</option>
            <option value="true">{t('admin.enabled')}</option>
            <option value="false">{t('admin.disabled')}</option>
          </select>
          <select bind:value={blockFilters.source}>
            {#each ruleSources as source}<option value={source}>{source || t('admin.anySource')}</option>{/each}
          </select>
          <button type="button" on:click={refreshBlockRules}>{t('admin.apply')}</button>
        </div>
        <table>
          <thead>
            <tr>
              <th>{t('admin.type')}</th>
              <th>{t('admin.ruleValue')}</th>
              <th>{t('admin.organization')}</th>
              <th>{t('admin.description')}</th>
              <th>{t('admin.source')}</th>
              <th>{t('admin.enabled')}</th>
              <th>{t('admin.actions')}</th>
            </tr>
          </thead>
          <tbody>
            {#each blockRules as item}
              <tr>
                <td>
                  <select bind:value={item.type}>
                    {#each ruleTypes as type}<option value={type}>{type}</option>{/each}
                  </select>
                </td>
                <td><input bind:value={item.value} /></td>
                <td><input bind:value={item.organization} /></td>
                <td><input bind:value={item.description} /></td>
                <td>{item.source}</td>
                <td><input bind:checked={item.enabled} type="checkbox" /></td>
                <td>
                  <button class="secondary compact" type="button" on:click={() => saveBlockRule(item)}>{t('admin.save')}</button>
                  <button class="secondary compact danger" type="button" on:click={() => removeBlockRule(item)}>{t('images.delete')}</button>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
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
        <div class="section-heading">
          <h2>{t('admin.logs')}</h2>
          <button class="secondary" type="button" on:click={() => refreshLogs(Number(logFilters.offset) || 0)}>{t('images.refresh')}</button>
        </div>
        <div class="admin-grid">
          <select bind:value={logFilters.type}>
            {#each logTypes as type}<option value={type}>{type}</option>{/each}
          </select>
          <input bind:value={logFilters.date} type="date" />
          <input bind:value={logFilters.limit} min="1" max="500" type="number" placeholder={t('admin.limit')} />
          <button type="button" on:click={() => refreshLogs(0)}>{t('admin.apply')}</button>
        </div>
        {#if !logExists}
          <p class="muted">{t('admin.logMissing')}</p>
        {:else}
          <table>
            <thead>
              <tr>
                <th>{t('admin.line')}</th>
                <th>{t('admin.entry')}</th>
              </tr>
            </thead>
            <tbody>
              {#each logEntries as item}
                <tr>
                  <td>{item.line}</td>
                  <td><code>{logPreview(item)}</code></td>
                </tr>
              {/each}
            </tbody>
          </table>
          <div class="pager">
            <button class="secondary compact" disabled={(Number(logFilters.offset) || 0) === 0} type="button" on:click={() => changeLogPage('prev')}>{t('admin.previous')}</button>
            <span>{t('admin.offset')}: {Number(logFilters.offset) || 0}</span>
            <button class="secondary compact" disabled={logEntries.length === 0} type="button" on:click={() => changeLogPage('next')}>{t('admin.next')}</button>
          </div>
        {/if}
      </div>
    {/if}
  </section>
</AppShell>

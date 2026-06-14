<script>
  import { onMount } from 'svelte';
  import { createSignedURL, deleteImage, listLibrary } from '../api/client.js';
  import { t } from '../i18n/index.js';
  import LanguageSwitch from '../components/LanguageSwitch.svelte';
  import ThemeSwitch from '../components/ThemeSwitch.svelte';

  export let user;
  export let permissions = [];
  export let onLogout;
  export let onNavigate;

  let groups = [];
  let loading = true;
  let error = '';
  let imageSort = 'created_desc';
  let signedMinutes = {};
  let signedLinks = {};
  let previewImage = null;
  let previewZoomed = false;

  $: canDelete = permissions.includes('images.delete_own');
  $: canAdmin = permissions.includes('users.update') || permissions.includes('audit.view');

  onMount(refreshLibrary);

  async function refreshLibrary() {
    loading = true;
    error = '';
    try {
      const data = await listLibrary({ limit: 50, image_sort: imageSort });
      groups = data.groups || [];
    } catch (err) {
      error = err.message || t('images.libraryError');
    } finally {
      loading = false;
    }
  }

  async function changeSort(value) {
    imageSort = value;
    await refreshLibrary();
  }

  async function copy(url) {
    await navigator.clipboard.writeText(url);
  }

  async function removeImage(id) {
    if (!canDelete || !confirm(t('images.deleteConfirm'))) return;
    await deleteImage(id);
    await refreshLibrary();
  }

  async function createShareLink(image) {
    error = '';
    try {
      const result = await createSignedURL(image.id, signedMinutes[image.id] || 60);
      signedLinks = { ...signedLinks, [image.id]: result.url };
      await copy(result.url);
    } catch (err) {
      error = err.message || t('images.libraryError');
    }
  }

  function updateSignedMinutes(id, value) {
    signedMinutes = { ...signedMinutes, [id]: value };
  }

  function openPreview(image) {
    previewImage = image;
    previewZoomed = false;
  }

  function closePreview() {
    previewImage = null;
    previewZoomed = false;
  }

  function togglePreviewZoom() {
    previewZoomed = !previewZoomed;
  }

  function handlePreviewKeydown(event) {
    if (!previewImage) return;
    if (event.key === 'Escape') closePreview();
  }

  function formatSize(bytes) {
    if (!Number.isFinite(bytes)) return '';
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  }

  function formatDate(value) {
    return new Intl.DateTimeFormat(undefined, {
      dateStyle: 'medium',
      timeStyle: 'short'
    }).format(new Date(value));
  }
</script>

<svelte:window on:keydown={handlePreviewKeydown} />

<main class="app-screen">
  <header class="topbar">
    <div>
      <h1>{t('images.library')}</h1>
      <p>{user.display_name || user.username} · {t('images.role')}: {user.role}</p>
    </div>
    <nav class="topnav" aria-label={t('nav.label')}>
      <button class="secondary" type="button" on:click={() => onNavigate('upload')}>{t('nav.upload')}</button>
      <button class="secondary" type="button" on:click={() => onNavigate('library')}>{t('nav.library')}</button>
      <button class="secondary" type="button" on:click={() => onNavigate('tokens')}>{t('nav.tokens')}</button>
      {#if canAdmin}
        <button class="secondary" type="button" on:click={() => onNavigate('admin')}>{t('nav.admin')}</button>
      {/if}
      <ThemeSwitch />
      <LanguageSwitch />
      <button class="secondary" on:click={onLogout}>{t('images.logout')}</button>
    </nav>
  </header>

  <section class="workspace-grid single-column">
    <div class="section-heading">
      <h2>{t('images.library')}</h2>
      <div class="toolbar-actions">
        <select bind:value={imageSort} aria-label={t('images.groupSort')} on:change={(event) => changeSort(event.currentTarget.value)}>
          <option value="created_desc">{t('images.sortNewest')}</option>
          <option value="filename_asc">{t('images.sortFilename')}</option>
        </select>
        <button class="secondary" type="button" on:click={refreshLibrary}>{t('images.refresh')}</button>
      </div>
    </div>

    {#if loading}
      <div class="inline-status">
        <span class="loader" aria-hidden="true"></span>
        <span>{t('common.loading')}</span>
      </div>
    {:else if error}
      <p class="form-error" role="alert">{error}</p>
    {:else if groups.length === 0}
      <p class="muted">{t('images.emptyLibrary')}</p>
    {:else}
      <div class="library-groups">
        {#each groups as group}
          <section class="library-group">
            <div class="group-heading">
              <div>
                <h3>{group.display_name}</h3>
                <small>{formatDate(group.created_at)} · {group.images.length} {t('images.items')}</small>
              </div>
              <span class="status-pill">{group.sort === 'filename_asc' ? t('images.sortFilename') : t('images.sortNewest')}</span>
            </div>
            <div class="image-grid">
              {#each group.images as image}
                <article class="image-card">
                  <button class="image-preview-button" type="button" on:click={() => openPreview(image)} aria-label={`${t('images.preview')}: ${image.original_filename}`}>
                    <img src={image.url} alt={image.original_filename} loading="lazy" />
                  </button>
                  <div class="image-meta">
                    <strong>{image.original_filename}</strong>
                    <small>{formatDate(image.created_at)} · {formatSize(image.file_size)} · {image.mime_type}</small>
                  </div>
                  <div class="image-actions">
                    <button class="secondary compact" type="button" on:click={() => copy(image.url)}>{t('images.copy')}</button>
                    <a class="button-link" href={image.url} target="_blank" rel="noreferrer">{t('images.open')}</a>
                    <input class="compact-input" min="1" max="10080" type="number" value={signedMinutes[image.id] || 60} on:input={(event) => updateSignedMinutes(image.id, event.currentTarget.value)} aria-label={t('images.signedMinutes')} />
                    <button class="secondary compact" type="button" on:click={() => createShareLink(image)}>{t('images.signedUrl')}</button>
                    {#if canDelete}
                      <button class="secondary compact danger" type="button" on:click={() => removeImage(image.id)}>{t('images.delete')}</button>
                    {/if}
                  </div>
                  {#if signedLinks[image.id]}
                    <input class="signed-output" readonly value={signedLinks[image.id]} on:focus={(event) => event.currentTarget.select()} />
                  {/if}
                </article>
              {/each}
            </div>
          </section>
        {/each}
      </div>
    {/if}
  </section>
</main>

{#if previewImage}
  <div class="image-viewer" role="dialog" aria-modal="true" aria-label={t('images.preview')}>
    <div class="image-viewer-toolbar">
      <div>
        <strong>{previewImage.original_filename}</strong>
        <small>{previewZoomed ? t('images.originalSize') : t('images.fitToWindow')}</small>
      </div>
      <button class="secondary compact" type="button" on:click={closePreview}>{t('common.close')}</button>
    </div>
    <button
      class:zoomed={previewZoomed}
      class="image-stage"
      type="button"
      on:click={togglePreviewZoom}
      aria-label={previewZoomed ? t('images.fitToWindow') : t('images.originalSize')}
    >
      <img class:zoomed={previewZoomed} src={previewImage.url} alt={previewImage.original_filename} />
    </button>
  </div>
{/if}

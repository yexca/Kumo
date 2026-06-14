<script>
  import { onMount } from 'svelte';
  import { Copy, ExternalLink, Link, Trash2 } from '@lucide/svelte';
  import { createSignedURL, deleteImage, listLibrary } from '../api/client.js';
  import { t } from '../i18n/index.js';
  import AppShell from '../components/AppShell.svelte';

  export let user;
  export let permissions = [];
  export let current = 'library';
  export let onLogout;
  export let onNavigate;

  let buckets = [];
  let loading = true;
  let error = '';
  let groupScale = 'day';
  let globalFolderSort = '';
  let folderSorts = {};
  let expandedFolders = {};
  let signedMinutes = {};
  let signedLinks = {};
  let previewImage = null;
  let previewZoomed = false;

  $: canDelete = permissions.includes('images.delete_own');

  onMount(refreshLibrary);

  async function refreshLibrary() {
    loading = true;
    error = '';
    try {
      const data = await listLibrary({
        limit: 50,
        group_scale: groupScale,
        folder_image_sort: globalFolderSort
      });
      buckets = data.buckets || [];
    } catch (err) {
      error = err.message || t('images.libraryError');
    } finally {
      loading = false;
    }
  }

  async function changeScale(value) {
    groupScale = value;
    expandedFolders = {};
    folderSorts = {};
    await refreshLibrary();
  }

  async function changeGlobalFolderSort(value) {
    globalFolderSort = value;
    folderSorts = {};
    await refreshLibrary();
  }

  function toggleFolder(groupId) {
    expandedFolders = { ...expandedFolders, [groupId]: !expandedFolders[groupId] };
  }

  function changeFolderSort(groupId, value) {
    folderSorts = { ...folderSorts, [groupId]: value };
  }

  function folderSort(group) {
    return folderSorts[group.group_id] || group.sort || group.default_sort || 'filename_asc';
  }

  function sortedFolderImages(group) {
    const images = [...(group.images || [])];
    if (folderSort(group) === 'created_desc') {
      return images.sort((left, right) => new Date(right.created_at) - new Date(left.created_at));
    }
    return images.sort((left, right) => {
      const nameOrder = left.original_filename.localeCompare(right.original_filename, undefined, { sensitivity: 'base' });
      if (nameOrder !== 0) return nameOrder;
      return new Date(right.created_at) - new Date(left.created_at);
    });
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

  function sortLabel(value) {
    return value === 'created_desc' ? t('images.sortNewest') : t('images.sortFilename');
  }

  function bucketCount(bucket) {
    const folderCount = (bucket.folder_groups || []).reduce((total, group) => total + (group.image_count || group.images?.length || 0), 0);
    return folderCount + (bucket.loose_images || []).length;
  }

  function previewImages(group) {
    return sortedFolderImages(group).slice(0, 4);
  }
</script>

<svelte:window on:keydown={handlePreviewKeydown} />

<AppShell {user} {permissions} {current} title={t('images.library')} subtitle={t('images.subtitle')} {onLogout} {onNavigate}>
  <section class="workspace-grid single-column">
    <div class="section-heading">
      <h2>{t('images.browse')}</h2>
      <div class="toolbar-actions">
        <select bind:value={groupScale} aria-label={t('images.groupScale')} on:change={(event) => changeScale(event.currentTarget.value)}>
          <option value="day">{t('images.scaleDay')}</option>
          <option value="month">{t('images.scaleMonth')}</option>
        </select>
        <select bind:value={globalFolderSort} aria-label={t('images.folderSort')} on:change={(event) => changeGlobalFolderSort(event.currentTarget.value)}>
          <option value="">{t('images.sortFolderDefault')}</option>
          <option value="filename_asc">{t('images.sortFilename')}</option>
          <option value="created_desc">{t('images.sortNewest')}</option>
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
    {:else if buckets.length === 0}
      <p class="muted">{t('images.emptyLibrary')}</p>
    {:else}
      <div class="library-groups">
        {#each buckets as bucket}
          <section class="library-group">
            <div class="group-heading bucket-heading">
              <div>
                <h3>{bucket.display_name}</h3>
                <small>{bucketCount(bucket)} {t('images.items')}</small>
              </div>
              <span class="status-pill">{bucket.bucket_type === 'month' ? t('images.scaleMonth') : t('images.scaleDay')}</span>
            </div>

            {#if bucket.folder_groups?.length}
              <div class="folder-list">
                {#each bucket.folder_groups as group}
                  <section class="folder-row">
                    <div class="folder-summary-row">
                      <div class="folder-summary-main">
                        <button class="folder-toggle" type="button" on:click={() => toggleFolder(group.group_id)} aria-expanded={!!expandedFolders[group.group_id]}>
                          <span>{expandedFolders[group.group_id] ? '-' : '+'}</span>
                          <strong>{group.display_name}</strong>
                        </button>
                        <div class="folder-preview-strip" aria-label={`${group.display_name} ${t('images.preview')}`}>
                          {#each previewImages(group) as image}
                            <button class="folder-preview-thumb" type="button" on:click={() => openPreview(image)} aria-label={`${t('images.preview')}: ${image.original_filename}`}>
                              <img src={image.url} alt={image.original_filename} loading="lazy" />
                            </button>
                          {/each}
                        </div>
                        <small class="folder-count">{group.image_count || group.images.length} {t('images.items')}</small>
                      </div>
                      <div class="folder-controls">
                        <select value={folderSort(group)} aria-label={t('images.folderSort')} on:change={(event) => changeFolderSort(group.group_id, event.currentTarget.value)}>
                          <option value="filename_asc">{t('images.sortFilename')}</option>
                          <option value="created_desc">{t('images.sortNewest')}</option>
                        </select>
                        <span class="status-pill">{sortLabel(folderSort(group))}</span>
                      </div>
                    </div>

                    {#if expandedFolders[group.group_id]}
                      <div class="image-grid">
                        {#each sortedFolderImages(group) as image}
                          <article class="image-card">
                            <button class="image-preview-button" type="button" on:click={() => openPreview(image)} aria-label={`${t('images.preview')}: ${image.original_filename}`}>
                              <img src={image.url} alt={image.original_filename} loading="lazy" />
                            </button>
                            <div class="image-meta">
                              <strong>{image.original_filename}</strong>
                              <small>{formatDate(image.created_at)} · {formatSize(image.file_size)} · {image.mime_type}</small>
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
                              {#if canDelete}
                                <button class="secondary compact danger icon-button" type="button" on:click={() => removeImage(image.id)} aria-label={t('images.delete')} title={t('images.delete')}>
                                  <Trash2 size={16} aria-hidden="true" />
                                </button>
                              {/if}
                            </div>
                            {#if signedLinks[image.id]}
                              <input class="signed-output" readonly value={signedLinks[image.id]} on:focus={(event) => event.currentTarget.select()} />
                            {/if}
                          </article>
                        {/each}
                      </div>
                    {/if}
                  </section>
                {/each}
              </div>
            {/if}

            {#if bucket.loose_images?.length}
              <div class="loose-section">
                <div class="subsection-heading">
                  <h4>{t('images.looseImages')}</h4>
                  <small>{bucket.loose_images.length} {t('images.items')}</small>
                </div>
                <div class="image-grid">
                  {#each bucket.loose_images as image}
                    <article class="image-card">
                      <button class="image-preview-button" type="button" on:click={() => openPreview(image)} aria-label={`${t('images.preview')}: ${image.original_filename}`}>
                        <img src={image.url} alt={image.original_filename} loading="lazy" />
                      </button>
                      <div class="image-meta">
                        <strong>{image.original_filename}</strong>
                        <small>{formatDate(image.created_at)} · {formatSize(image.file_size)} · {image.mime_type}</small>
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
                        {#if canDelete}
                          <button class="secondary compact danger icon-button" type="button" on:click={() => removeImage(image.id)} aria-label={t('images.delete')} title={t('images.delete')}>
                            <Trash2 size={16} aria-hidden="true" />
                          </button>
                        {/if}
                      </div>
                      {#if signedLinks[image.id]}
                        <input class="signed-output" readonly value={signedLinks[image.id]} on:focus={(event) => event.currentTarget.select()} />
                      {/if}
                    </article>
                  {/each}
                </div>
              </div>
            {/if}
          </section>
        {/each}
      </div>
    {/if}
  </section>
</AppShell>

{#if previewImage}
  <div class="image-viewer" role="dialog" aria-modal="true" aria-label={t('images.preview')}>
    <div class="image-viewer-toolbar">
      <div>
        <strong>{previewImage.original_filename}</strong>
        <small>{previewZoomed ? t('images.originalSize') : t('images.fitToWindow')}</small>
      </div>
      <button class="secondary compact" type="button" on:click={closePreview}>{t('common.close')}</button>
    </div>
    <div class:zoomed={previewZoomed} class="image-stage" role="presentation" on:click={closePreview}>
      <button
        class:zoomed={previewZoomed}
        class="image-fit-toggle"
        type="button"
        on:click|stopPropagation={togglePreviewZoom}
        aria-label={previewZoomed ? t('images.fitToWindow') : t('images.originalSize')}
      >
        <img class:zoomed={previewZoomed} src={previewImage.url} alt={previewImage.original_filename} />
      </button>
    </div>
  </div>
{/if}

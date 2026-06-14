<script>
  import { onMount } from 'svelte';
  import { createSignedURL, deleteImage, listImages, uploadBatch, uploadImage } from '../api/client.js';
  import { t } from '../i18n/index.js';
  import LanguageSwitch from '../components/LanguageSwitch.svelte';
  import ThemeSwitch from '../components/ThemeSwitch.svelte';

  export let user;
  export let permissions = [];
  export let onLogout;
  export let onNavigate;

  let fileInput;
  let folderInput;
  let selectedFiles = [];
  let results = [];
  let images = [];
  let loadingImages = true;
  let uploading = false;
  let dragActive = false;
  let notice = '';
  let libraryError = '';
  let signedMinutes = {};
  let signedLinks = {};
  let previewImage = null;
  let previewZoomed = false;

  $: canUpload = permissions.includes('images.upload');
  $: canDelete = permissions.includes('images.delete_own');
  $: canAdmin = permissions.includes('users.update') || permissions.includes('audit.view');

  onMount(() => {
    refreshImages();
  });

  function chooseFiles(event) {
    setSelected(event.currentTarget.files);
    event.currentTarget.value = '';
  }

  function setSelected(fileList) {
    selectedFiles = filesToSelection(fileList);
    notice = '';
  }

  function filesToSelection(fileList) {
    return Array.from(fileList || []).map((file) => ({
      file,
      relativePath: file.webkitRelativePath || ''
    }));
  }

  async function dropFiles(event) {
    event.preventDefault();
    dragActive = false;
    if (!canUpload) return;
    const files = await filesFromDrop(event.dataTransfer);
    selectedFiles = files.length ? files : filesToSelection(event.dataTransfer.files);
    notice = '';
  }

  async function filesFromDrop(dataTransfer) {
    const items = Array.from(dataTransfer?.items || []);
    if (!items.length || typeof items[0].webkitGetAsEntry !== 'function') {
      return [];
    }
    const collected = [];
    for (const item of items) {
      if (item.kind !== 'file') continue;
      const entry = item.webkitGetAsEntry();
      if (entry) {
        collected.push(...(await filesFromEntry(entry, '')));
      }
    }
    return collected;
  }

  async function filesFromEntry(entry, parentPath) {
    if (entry.isFile) {
      const file = await fileFromEntry(entry);
      return [
        {
          file,
          relativePath: parentPath ? `${parentPath}/${file.name}` : file.name
        }
      ];
    }
    if (!entry.isDirectory) return [];
    const directoryPath = parentPath ? `${parentPath}/${entry.name}` : entry.name;
    const entries = await readDirectoryEntries(entry);
    const files = await Promise.all(entries.map((child) => filesFromEntry(child, directoryPath)));
    return files.flat();
  }

  function fileFromEntry(entry) {
    return new Promise((resolve, reject) => {
      entry.file(resolve, reject);
    });
  }

  function readDirectoryEntries(entry) {
    const reader = entry.createReader();
    const entries = [];
    return new Promise((resolve, reject) => {
      function readBatch() {
        reader.readEntries((batch) => {
          if (!batch.length) {
            resolve(entries);
            return;
          }
          entries.push(...batch);
          readBatch();
        }, reject);
      }
      readBatch();
    });
  }

  function activateDropzone(event) {
    if ((event.key === 'Enter' || event.key === ' ') && canUpload) {
      event.preventDefault();
      fileInput.click();
    }
  }

  async function submitUpload() {
    if (!selectedFiles.length || uploading || !canUpload) return;
    uploading = true;
    notice = '';
    try {
      if (selectedFiles.length === 1) {
        const item = selectedFiles[0];
        const image = await uploadImage(item.file, item.relativePath);
        results = [
          {
            original_filename: item.file.name,
            relative_path: item.relativePath,
            status: 'success',
            image
          },
          ...results
        ];
      } else {
        const batch = await uploadBatch(selectedFiles);
        results = [...batch.items, ...results];
      }
      selectedFiles = [];
      await refreshImages();
    } catch (err) {
      notice = errorText(err.code, err.message);
    } finally {
      uploading = false;
    }
  }

  async function refreshImages() {
    loadingImages = true;
    libraryError = '';
    try {
      const data = await listImages();
      images = data.images || [];
    } catch (err) {
      libraryError = errorText(err.code, err.message);
    } finally {
      loadingImages = false;
    }
  }

  async function copy(url) {
    await navigator.clipboard.writeText(url);
  }

  async function removeImage(id) {
    if (!canDelete || !confirm(t('images.deleteConfirm'))) return;
    await deleteImage(id);
    await refreshImages();
  }

  async function createShareLink(image) {
    libraryError = '';
    try {
      const result = await createSignedURL(image.id, signedMinutes[image.id] || 60);
      signedLinks = { ...signedLinks, [image.id]: result.url };
      await copy(result.url);
    } catch (err) {
      libraryError = errorText(err.code, err.message);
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

  function errorText(code, fallback) {
    const labels = {
      missing_file: t('upload.errors.missingFile'),
      invalid_filename: t('upload.errors.invalidFilename'),
      invalid_relative_path: t('upload.errors.invalidRelativePath'),
      invalid_upload_type: t('upload.errors.invalidUploadType'),
      executable_rejected: t('upload.errors.executableRejected'),
      svg_disabled: t('upload.errors.svgDisabled'),
      file_too_large: t('upload.errors.fileTooLarge'),
      too_many_files: t('upload.errors.tooManyFiles'),
      forbidden: t('upload.errors.forbidden')
    };
    return labels[code] || fallback || t('upload.errors.failed');
  }

  function fileLabel(item) {
    return item.relativePath || item.relative_path || item.file?.name || item.original_filename;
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
      <h1>{t('images.title')}</h1>
      <p>{user.display_name || user.username} · {t('images.role')}: {user.role}</p>
    </div>
    <nav class="topnav" aria-label={t('nav.label')}>
      <button class="secondary" type="button" on:click={() => onNavigate('images')}>{t('nav.images')}</button>
      <button class="secondary" type="button" on:click={() => onNavigate('tokens')}>{t('nav.tokens')}</button>
      {#if canAdmin}
        <button class="secondary" type="button" on:click={() => onNavigate('admin')}>{t('nav.admin')}</button>
      {/if}
      <ThemeSwitch />
      <LanguageSwitch />
      <button class="secondary" on:click={onLogout}>{t('images.logout')}</button>
    </nav>
  </header>

  <section class="workspace-grid">
    <div class="upload-panel">
      <div class="section-heading">
        <h2>{t('upload.title')}</h2>
        <div class="upload-actions">
          <button class="secondary" type="button" disabled={!canUpload} on:click={() => fileInput.click()}>
            {t('upload.pickFiles')}
          </button>
          <button class="secondary" type="button" disabled={!canUpload} on:click={() => folderInput.click()}>
            {t('upload.pickFolder')}
          </button>
        </div>
      </div>

      <input
        bind:this={fileInput}
        hidden
        type="file"
        accept="image/jpeg,image/png,image/gif,image/webp,image/avif"
        multiple
        on:change={chooseFiles}
      />
      <input
        bind:this={folderInput}
        hidden
        type="file"
        accept="image/jpeg,image/png,image/gif,image/webp,image/avif"
        multiple
        webkitdirectory
        directory
        on:change={chooseFiles}
      />

      <div
        class:drag-active={dragActive}
        class="dropzone"
        role="button"
        tabindex="0"
        on:click={() => canUpload && fileInput.click()}
        on:keydown={activateDropzone}
        on:dragenter|preventDefault={() => (dragActive = true)}
        on:dragover|preventDefault={() => (dragActive = true)}
        on:dragleave|preventDefault={() => (dragActive = false)}
        on:drop={dropFiles}
      >
        <strong>{canUpload ? t('upload.dropTitle') : t('upload.readonlyTitle')}</strong>
        <span>{canUpload ? t('upload.dropMeta') : t('upload.readonlyMeta')}</span>
      </div>

      {#if selectedFiles.length}
        <div class="selected-bar">
          <span>{selectedFiles.length} {t('upload.selected')}</span>
          <button type="button" disabled={uploading} on:click={submitUpload}>
            {uploading ? t('upload.uploading') : t('upload.submit')}
          </button>
        </div>
        <ul class="selected-list" aria-label={t('upload.selectedFiles')}>
          {#each selectedFiles as item}
            <li>
              <span>{fileLabel(item)}</span>
              <small>{formatSize(item.file.size)}</small>
            </li>
          {/each}
        </ul>
      {/if}

      {#if notice}
        <p class="form-error" role="alert">{notice}</p>
      {/if}

      {#if results.length}
        <div class="results">
          <h3>{t('upload.results')}</h3>
          <ul>
            {#each results as item}
              <li class:failed={item.status !== 'success'}>
                <div>
                  <strong>{item.relative_path || item.original_filename}</strong>
                  {#if item.status === 'success'}
                    <small>{formatSize(item.image.file_size)} · {item.image.mime_type}</small>
                  {:else}
                    <small>{errorText(item.error_code, item.error_message)}</small>
                  {/if}
                </div>
                {#if item.status === 'success'}
                  <button class="secondary compact" type="button" on:click={() => copy(item.image.url)}>
                    {t('images.copy')}
                  </button>
                {/if}
              </li>
            {/each}
          </ul>
        </div>
      {/if}
    </div>

    <div class="library-panel">
      <div class="section-heading">
        <h2>{t('images.library')}</h2>
        <button class="secondary" type="button" on:click={refreshImages}>{t('images.refresh')}</button>
      </div>

      {#if loadingImages}
        <div class="inline-status">
          <span class="loader" aria-hidden="true"></span>
          <span>{t('common.loading')}</span>
        </div>
      {:else if libraryError}
        <p class="form-error" role="alert">{libraryError}</p>
      {:else if images.length === 0}
        <p class="muted">{t('images.emptyLibrary')}</p>
      {:else}
        <div class="image-grid">
          {#each images as image}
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
      {/if}
    </div>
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

<script>
  import { onDestroy, onMount } from 'svelte';
  import { Copy, ExternalLink, Link, Trash2 } from '@lucide/svelte';
  import { createSignedURL, deleteImage, listImages, uploadBatch, uploadImage } from '../api/client.js';
  import { t } from '../i18n/index.js';
  import AppShell from '../components/AppShell.svelte';

  export let user;
  export let permissions = [];
  export let current = 'upload';
  export let onLogout;
  export let onNavigate;

  let fileInput;
  let folderInput;
  let selectedFiles = [];
  let results = [];
  let recentImages = [];
  let loadingRecent = true;
  let uploading = false;
  let dragActive = false;
  let notice = '';
  let libraryError = '';
  let signedMinutes = {};
  let signedLinks = {};
  let previewImage = null;
  let previewZoomed = false;
  let selectionCount = 0;

  $: canUpload = permissions.includes('images.upload');
  $: canDelete = permissions.includes('images.delete_own');
  $: markedCount = selectedFiles.filter((item) => item.marked).length;
  $: allMarked = selectedFiles.length > 0 && markedCount === selectedFiles.length;

  onMount(() => {
    refreshRecent();
  });

  onDestroy(() => {
    revokePreviews(selectedFiles);
  });

  function chooseFiles(event) {
    appendSelected(event.currentTarget.files);
    event.currentTarget.value = '';
  }

  function appendSelected(fileList) {
    const items = filesToSelection(fileList);
    if (!items.length) return;
    selectedFiles = [...selectedFiles, ...items];
    notice = '';
  }

  function filesToSelection(fileList) {
    return Array.from(fileList || []).map((file) => ({
      id: `selection-${selectionCount++}`,
      file,
      relativePath: file.webkitRelativePath || '',
      previewUrl: file.type.startsWith('image/') ? URL.createObjectURL(file) : '',
      marked: false
    }));
  }

  async function dropFiles(event) {
    event.preventDefault();
    dragActive = false;
    if (!canUpload) return;
    const files = await filesFromDrop(event.dataTransfer);
    const items = files.length ? hydrateSelections(files) : filesToSelection(event.dataTransfer.files);
    if (items.length) {
      selectedFiles = [...selectedFiles, ...items];
    }
    notice = '';
  }

  function hydrateSelections(items) {
    return items.map((item) => ({
      id: `selection-${selectionCount++}`,
      file: item.file,
      relativePath: item.relativePath || '',
      previewUrl: item.file.type.startsWith('image/') ? URL.createObjectURL(item.file) : '',
      marked: false
    }));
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
      let uploadedImages = [];
      if (selectedFiles.length === 1) {
        const item = selectedFiles[0];
        const image = await uploadImage(item.file, item.relativePath);
        uploadedImages = [image];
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
        const batch = await uploadBatch(selectedFiles, uploadMetadata(selectedFiles));
        uploadedImages = batch.items
          .filter((item) => item.status === 'success' && item.image)
          .map((item) => item.image);
        results = [...batch.items, ...results];
      }
      recentImages = mergeRecentUploads(uploadedImages, recentImages);
      void refreshRecent();
      clearSelectedFiles();
    } catch (err) {
      notice = errorText(err.code, err.message);
    } finally {
      uploading = false;
    }
  }

  async function refreshRecent() {
    loadingRecent = true;
    libraryError = '';
    try {
      const data = await listImages({ limit: 24 });
      recentImages = data.images || [];
    } catch (err) {
      libraryError = errorText(err.code, err.message);
    } finally {
      loadingRecent = false;
    }
  }

  async function copy(url) {
    await navigator.clipboard.writeText(url);
  }

  async function removeImage(id) {
    if (!canDelete || !confirm(t('images.deleteConfirm'))) return;
    await deleteImage(id);
    await refreshRecent();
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

  function toggleMarked(id) {
    selectedFiles = selectedFiles.map((item) => (item.id === id ? { ...item, marked: !item.marked } : item));
  }

  function toggleAllMarked(event) {
    const next = event.currentTarget.checked;
    selectedFiles = selectedFiles.map((item) => ({ ...item, marked: next }));
  }

  function removeSelectedFile(id) {
    const removed = selectedFiles.find((item) => item.id === id);
    if (removed) revokePreviews([removed]);
    selectedFiles = selectedFiles.filter((item) => item.id !== id);
  }

  function removeMarkedFiles() {
    const removed = selectedFiles.filter((item) => item.marked);
    revokePreviews(removed);
    selectedFiles = selectedFiles.filter((item) => !item.marked);
  }

  function clearSelectedFiles() {
    revokePreviews(selectedFiles);
    selectedFiles = [];
  }

  function revokePreviews(items) {
    for (const item of items) {
      if (item.previewUrl) URL.revokeObjectURL(item.previewUrl);
    }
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

  function uploadMetadata(items) {
    const folderName = sharedRootFolder(items);
    if (folderName) {
      return { uploadKind: 'folder', sourceFolderName: folderName };
    }
    return { uploadKind: items.length === 1 ? 'single' : 'multi' };
  }

  function sharedRootFolder(items) {
    const roots = items
      .map((item) => item.relativePath || '')
      .filter((path) => path.includes('/'))
      .map((path) => path.split('/')[0])
      .filter(Boolean);
    if (!roots.length) return '';
    return roots.every((root) => root === roots[0]) ? roots[0] : '';
  }

  function mergeRecentUploads(uploaded, existing) {
    const seen = new Set();
    const merged = [];
    for (const item of [...uploaded, ...existing]) {
      const key = item?.image_id || item?.id || item?.url;
      if (!key || seen.has(key)) continue;
      seen.add(key);
      merged.push(item);
    }
    return merged.slice(0, 24);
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

<AppShell {user} {permissions} {current} title={t('images.title')} subtitle={t('images.subtitle')} {onLogout} {onNavigate}>
  <section class="workspace-grid">
    <div class="upload-panel upload-panel-sticky">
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
          <div class="queue-summary">
            <span>{selectedFiles.length} {t('upload.selected')}</span>
            <label class="queue-select-all">
              <input type="checkbox" checked={allMarked} on:change={toggleAllMarked} />
              <span>{allMarked ? t('upload.deselectAll') : t('upload.selectAll')}</span>
            </label>
          </div>
          <div class="queue-actions">
            <button class="secondary compact danger" type="button" disabled={!markedCount || uploading} on:click={removeMarkedFiles}>
              {t('upload.removeSelected')}
            </button>
            <button class="secondary compact" type="button" disabled={uploading} on:click={clearSelectedFiles}>
              {t('upload.clearQueue')}
            </button>
            <button type="button" disabled={uploading} on:click={submitUpload}>
              {uploading ? t('upload.uploading') : t('upload.submit')}
            </button>
          </div>
        </div>
        <div class="selected-queue-wrap">
          <ul class="selected-queue" aria-label={t('upload.selectedFiles')}>
          {#each selectedFiles as item (item.id)}
            <li class:marked={item.marked}>
              <label class="queue-check">
                <input type="checkbox" checked={item.marked} on:change={() => toggleMarked(item.id)} />
                <span class="visually-hidden">{fileLabel(item)}</span>
              </label>
              <div class="queue-preview">
                {#if item.previewUrl}
                  <img src={item.previewUrl} alt={item.file.name} />
                {/if}
              </div>
              <div class="queue-meta">
                <strong>{fileLabel(item)}</strong>
                <small>{formatSize(item.file.size)}{#if item.file.type} &middot; {item.file.type}{/if}</small>
              </div>
              <button
                class="secondary compact danger icon-button"
                type="button"
                aria-label={t('upload.removeFile')}
                title={t('upload.removeFile')}
                disabled={uploading}
                on:click={() => removeSelectedFile(item.id)}
              >
                <Trash2 size={16} aria-hidden="true" />
              </button>
            </li>
          {/each}
          </ul>
        </div>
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
                  <button class="secondary compact icon-button" type="button" on:click={() => copy(item.image.url)} aria-label={t('images.copy')} title={t('images.copy')}>
                    <Copy size={16} aria-hidden="true" />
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
        <h2>{t('images.recentUploads')}</h2>
        <button class="secondary" type="button" on:click={refreshRecent}>{t('images.refresh')}</button>
      </div>

      {#if loadingRecent}
        <div class="inline-status">
          <span class="loader" aria-hidden="true"></span>
          <span>{t('common.loading')}</span>
        </div>
      {:else if libraryError}
        <p class="form-error" role="alert">{libraryError}</p>
      {:else if recentImages.length === 0}
        <p class="muted">{t('images.emptyRecent')}</p>
      {:else}
        <div class="image-grid">
          {#each recentImages as image}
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
    </div>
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

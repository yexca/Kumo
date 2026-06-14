<script>
  import { ChevronDown, LogOut, PanelLeftClose, PanelLeftOpen, Images, KeyRound, Shield, Upload, UserRound } from '@lucide/svelte';
  import { onMount } from 'svelte';
  import { t } from '../i18n/index.js';
  import LanguageSwitch from './LanguageSwitch.svelte';
  import ThemeSwitch from './ThemeSwitch.svelte';

  export let user;
  export let permissions = [];
  export let title;
  export let subtitle = '';
  export let current = 'upload';
  export let onLogout;
  export let onNavigate;

  const sidebarStorageKey = 'kumo.sidebarCollapsed';

  let sidebarCollapsed = false;
  let profileOpen = false;

  $: canAdmin = permissions.includes('users.update') || permissions.includes('audit.view');
  $: profileName = user.display_name || user.username;
  $: sidebarLabel = sidebarCollapsed ? t('nav.expandSidebar') : t('nav.collapseSidebar');

  onMount(() => {
    sidebarCollapsed = localStorage.getItem(sidebarStorageKey) === 'true';
  });

  function navClass(view) {
    return current === view ? 'active' : '';
  }

  function toggleSidebar() {
    sidebarCollapsed = !sidebarCollapsed;
    localStorage.setItem(sidebarStorageKey, String(sidebarCollapsed));
  }

  function toggleProfile() {
    profileOpen = !profileOpen;
  }

  function closeProfile() {
    profileOpen = false;
  }

  function handleProfileKeydown(event) {
    if (event.key === 'Escape') closeProfile();
  }
</script>

<svelte:window on:keydown={handleProfileKeydown} />

<main class:sidebar-collapsed={sidebarCollapsed} class="app-shell">
  <aside class="app-sidebar">
    <div class="brand-block">
      <h1>{t('app.title')}</h1>
      <button class="sidebar-toggle secondary icon-button" type="button" on:click={toggleSidebar} aria-label={sidebarLabel} title={sidebarLabel}>
        {#if sidebarCollapsed}
          <PanelLeftOpen size={18} aria-hidden="true" />
        {:else}
          <PanelLeftClose size={18} aria-hidden="true" />
        {/if}
      </button>
    </div>

    <nav class="side-nav" aria-label={t('nav.label')}>
      <button class:active={navClass('upload')} class="nav-item" type="button" on:click={() => onNavigate('upload')}>
        <span class="nav-icon"><Upload size={17} aria-hidden="true" /></span>
        <span class="nav-label">{t('nav.upload')}</span>
      </button>
      <button class:active={navClass('library')} class="nav-item" type="button" on:click={() => onNavigate('library')}>
        <span class="nav-icon"><Images size={17} aria-hidden="true" /></span>
        <span class="nav-label">{t('nav.library')}</span>
      </button>
      <button class:active={navClass('tokens')} class="nav-item" type="button" on:click={() => onNavigate('tokens')}>
        <span class="nav-icon"><KeyRound size={17} aria-hidden="true" /></span>
        <span class="nav-label">{t('nav.tokens')}</span>
      </button>
      {#if canAdmin}
        <button class:active={navClass('admin')} class="nav-item" type="button" on:click={() => onNavigate('admin')}>
          <span class="nav-icon"><Shield size={17} aria-hidden="true" /></span>
          <span class="nav-label">{t('nav.admin')}</span>
        </button>
      {/if}
    </nav>
  </aside>

  <section class="app-main">
    <header class="page-header">
      <div>
        <p class="eyebrow">{subtitle}</p>
        <h2>{title}</h2>
      </div>
      <div class="header-tools">
        <div class="profile-menu">
          <button class="profile-trigger secondary" type="button" on:click={toggleProfile} aria-expanded={profileOpen} aria-haspopup="menu">
            <UserRound size={17} aria-hidden="true" />
            <span>{profileName}</span>
            <ChevronDown size={16} aria-hidden="true" />
          </button>
          {#if profileOpen}
            <button class="menu-scrim" type="button" aria-label={t('common.close')} on:click={closeProfile}></button>
            <div class="floating-menu profile-dropdown" role="menu">
              <div class="profile-card compact-profile">
                <strong>{profileName}</strong>
                <small>@{user.username}</small>
                <small>{t('images.role')}: {user.role}</small>
              </div>
              <button class="secondary signout-menu-item" type="button" role="menuitem" on:click={onLogout}>
                <LogOut size={16} aria-hidden="true" />
                <span>{t('images.logout')}</span>
              </button>
            </div>
          {/if}
        </div>
        <ThemeSwitch />
        <LanguageSwitch />
      </div>
    </header>

    <div class="page-body">
      <slot />
    </div>
  </section>
</main>

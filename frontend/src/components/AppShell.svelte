<script>
  import { Images, KeyRound, Shield, Upload } from '@lucide/svelte';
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

  $: canAdmin = permissions.includes('users.update') || permissions.includes('audit.view');

  function navClass(view) {
    return current === view ? 'active' : '';
  }
</script>

<main class="app-shell">
  <aside class="app-sidebar">
    <div class="brand-block">
      <p class="eyebrow">{t('app.brand')}</p>
      <h1>{t('app.title')}</h1>
      <p class="muted">{t('app.subtitle')}</p>
    </div>

    <nav class="side-nav" aria-label={t('nav.label')}>
      <button class:active={navClass('upload')} class="nav-item" type="button" on:click={() => onNavigate('upload')}>
        <Upload size={17} aria-hidden="true" />
        <span>{t('nav.upload')}</span>
      </button>
      <button class:active={navClass('library')} class="nav-item" type="button" on:click={() => onNavigate('library')}>
        <Images size={17} aria-hidden="true" />
        <span>{t('nav.library')}</span>
      </button>
      <button class:active={navClass('tokens')} class="nav-item" type="button" on:click={() => onNavigate('tokens')}>
        <KeyRound size={17} aria-hidden="true" />
        <span>{t('nav.tokens')}</span>
      </button>
      {#if canAdmin}
        <button class:active={navClass('admin')} class="nav-item" type="button" on:click={() => onNavigate('admin')}>
          <Shield size={17} aria-hidden="true" />
          <span>{t('nav.admin')}</span>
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
        <div class="profile-card compact-profile">
          <strong>{user.display_name || user.username}</strong>
          <small>{t('images.role')}: {user.role}</small>
        </div>
        <ThemeSwitch />
        <LanguageSwitch />
        <button class="secondary signout-button" type="button" on:click={onLogout}>{t('images.logout')}</button>
      </div>
    </header>

    <div class="page-body">
      <slot />
    </div>
  </section>
</main>

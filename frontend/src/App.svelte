<script>
  import { onMount } from 'svelte';
  import Admin from './routes/Admin.svelte';
  import Login from './routes/Login.svelte';
  import ImagesHome from './routes/ImagesHome.svelte';
  import Library from './routes/Library.svelte';
  import Tokens from './routes/Tokens.svelte';
  import { session, loadSession, logout } from './stores/session.js';
  import './stores/theme.js';
  import { t } from './i18n/index.js';

  let view = 'upload';

  onMount(() => {
    loadSession();
    const hash = window.location.hash.replace('#', '');
    if (['upload', 'library', 'images', 'tokens', 'admin'].includes(hash)) view = hash === 'images' ? 'upload' : hash;
  });

  function navigate(next) {
    view = next;
    window.location.hash = next;
  }

  $: canAdmin = $session.permissions.includes('users.update') || $session.permissions.includes('audit.view');
  $: if (view === 'admin' && !canAdmin) view = 'upload';
</script>

{#if $session.loading}
  <main class="shell">
    <section class="status-panel">
      <span class="loader" aria-hidden="true"></span>
      <p>{t('common.loading')}</p>
    </section>
  </main>
{:else if $session.authenticated}
  {#key $session.locale}
    {#if view === 'tokens'}
      <Tokens user={$session.user} permissions={$session.permissions} current={view} onLogout={logout} onNavigate={navigate} />
    {:else if view === 'library'}
      <Library user={$session.user} permissions={$session.permissions} current={view} onLogout={logout} onNavigate={navigate} />
    {:else if view === 'admin' && canAdmin}
      <Admin user={$session.user} permissions={$session.permissions} current={view} onLogout={logout} onNavigate={navigate} />
    {:else}
      <ImagesHome user={$session.user} permissions={$session.permissions} current={view} onLogout={logout} onNavigate={navigate} />
    {/if}
  {/key}
{:else}
  {#key $session.locale}
    <Login />
  {/key}
{/if}

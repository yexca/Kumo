<script>
  import { onMount } from 'svelte';
  import Login from './routes/Login.svelte';
  import ImagesHome from './routes/ImagesHome.svelte';
  import { session, loadSession, logout } from './stores/session.js';
  import { t } from './i18n/index.js';

  onMount(() => {
    loadSession();
  });
</script>

{#if $session.loading}
  <main class="shell">
    <section class="status-panel">
      <span class="loader" aria-hidden="true"></span>
      <p>{t('common.loading')}</p>
    </section>
  </main>
{:else if $session.authenticated}
  <ImagesHome user={$session.user} permissions={$session.permissions} onLogout={logout} />
{:else}
  <Login />
{/if}

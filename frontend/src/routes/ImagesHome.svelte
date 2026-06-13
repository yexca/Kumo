<script>
  import { t } from '../i18n/index.js';

  export let user;
  export let permissions = [];
  export let onLogout;
</script>

<main class="app-screen">
  <header class="topbar">
    <div>
      <h1>{t('images.title')}</h1>
      <p>{user.display_name || user.username} · {t('images.role')}: {user.role}</p>
    </div>
    <button class="secondary" on:click={onLogout}>{t('images.logout')}</button>
  </header>

  <section class="workspace-empty">
    <div>
      <h2>{t('images.emptyTitle')}</h2>
      <p>{t('images.emptyBody')}</p>
    </div>
    <ul aria-label="Permissions">
      {#each permissions as permission}
        <li>{permission}</li>
      {/each}
    </ul>
  </section>
</main>

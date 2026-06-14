<script>
  import { login } from '../stores/session.js';
  import { t } from '../i18n/index.js';
  import LanguageSwitch from '../components/LanguageSwitch.svelte';
  import ThemeSwitch from '../components/ThemeSwitch.svelte';

  let username = '';
  let password = '';
  let busy = false;
  let error = '';

  async function submit() {
    busy = true;
    error = '';
    try {
      await login(username, password);
    } catch (err) {
      error = err.message || t('login.failed');
    } finally {
      busy = false;
    }
  }
</script>

<main class="login-screen">
  <section class="login-panel" aria-labelledby="login-title">
    <div class="login-tools">
      <ThemeSwitch />
      <LanguageSwitch />
    </div>
    <div>
      <h1 id="login-title">{t('login.title')}</h1>
      <p>{t('login.subtitle')}</p>
    </div>

    <form on:submit|preventDefault={submit}>
      <label>
        <span>{t('login.username')}</span>
        <input bind:value={username} autocomplete="username" required />
      </label>
      <label>
        <span>{t('login.password')}</span>
        <input bind:value={password} type="password" autocomplete="current-password" required />
      </label>
      {#if error}
        <p class="form-error" role="alert">{error}</p>
      {/if}
      <button type="submit" disabled={busy}>
        {busy ? t('common.loading') : t('login.submit')}
      </button>
    </form>
  </section>
</main>

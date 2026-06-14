<script>
  import { Check, Languages } from '@lucide/svelte';
  import { session, setLocale } from '../stores/session.js';
  import { t } from '../i18n/index.js';

  const locales = [
    { value: 'en', label: 'common.english' },
    { value: 'zh-CN', label: 'common.simplifiedChinese' }
  ];

  let open = false;

  function toggleMenu() {
    open = !open;
  }

  function closeMenu() {
    open = false;
  }

  function chooseLocale(locale) {
    setLocale(locale);
    closeMenu();
  }

  function handleKeydown(event) {
    if (event.key === 'Escape') closeMenu();
  }
</script>

<svelte:window on:keydown={handleKeydown} />

<div class="language-menu">
  <button
    class="secondary icon-button"
    type="button"
    aria-label={t('common.language')}
    aria-expanded={open}
    aria-haspopup="menu"
    title={t('common.language')}
    on:click={toggleMenu}
  >
    <span class="visually-hidden">{t('common.language')}</span>
    <Languages size={17} aria-hidden="true" />
  </button>

  {#if open}
    <button class="menu-scrim" type="button" aria-label={t('common.close')} on:click={closeMenu}></button>
    <div class="floating-menu language-dropdown" role="menu" aria-label={t('common.language')}>
      {#each locales as locale}
        <button
          class:active={$session.locale === locale.value}
          class="secondary menu-option"
          type="button"
          role="menuitemradio"
          aria-checked={$session.locale === locale.value}
          on:click={() => chooseLocale(locale.value)}
        >
          <span>{t(locale.label)}</span>
          {#if $session.locale === locale.value}
            <Check size={16} aria-hidden="true" />
          {/if}
        </button>
      {/each}
    </div>
  {/if}
</div>

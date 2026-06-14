<script>
  import { MonitorCog, Moon, Sun } from '@lucide/svelte';
  import { theme } from '../stores/theme.js';
  import { t } from '../i18n/index.js';

  $: icon = $theme.mode === 'dark' ? 'moon' : $theme.mode === 'light' ? 'sun' : 'auto';
  $: label = t(`theme.${$theme.mode}`);
  $: actionLabel = `${t('theme.toggle')}: ${label}`;
</script>

<button class="theme-switch secondary" type="button" aria-label={actionLabel} title={actionLabel} on:click={() => theme.cycle()}>
  {#if icon === 'sun'}
    <Sun aria-hidden="true" size={18} />
  {:else if icon === 'moon'}
    <Moon aria-hidden="true" size={18} />
  {:else}
    <MonitorCog aria-hidden="true" size={18} />
  {/if}
</button>

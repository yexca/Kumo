<script>
  import { session, setLocale } from '../stores/session.js';
  import { t } from '../i18n/index.js';
</script>

<label class="language-switch">
  <span class="visually-hidden">{t('common.language')}</span>
  <select aria-label={t('common.language')} value={$session.locale} on:change={(event) => setLocale(event.currentTarget.value)}>
    <option value="en">{t('common.english')}</option>
    <option value="zh-CN">{t('common.simplifiedChinese')}</option>
  </select>
</label>

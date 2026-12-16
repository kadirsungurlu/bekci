<script lang="ts">
  // Telegram hesabı bağlama (ÜRÜN-24): bildirimdeki Onayla / 1 sa ertele
  // düğmelerine basan Telegram hesabı bu kullanıcı olarak işlem yapar.
  import { onMount } from 'svelte';
  import { api, errorMessage } from '../lib/api';
  import { t } from '../lib/i18n';
  import { fmtDate } from '../lib/format';
  import Icon from './Icon.svelte';
  import CopyButton from './CopyButton.svelte';

  type Link = { tg_user_id: number; tg_username: string; created_at: number };
  let link = $state<Link | null>(null);
  let loaded = $state(false);
  let code = $state('');
  let busy = $state(false);
  let error = $state('');

  async function load() {
    try {
      const r = await api.telegramLink();
      link = r.linked && r.link ? r.link : null;
      if (link) code = '';
    } catch (e) {
      error = errorMessage(e);
    }
    loaded = true;
  }

  async function newCode() {
    busy = true;
    error = '';
    try {
      code = (await api.telegramLinkCode()).code;
    } catch (e) {
      error = errorMessage(e);
    }
    busy = false;
  }

  async function unlink() {
    busy = true;
    error = '';
    try {
      await api.telegramUnlink();
      link = null;
    } catch (e) {
      error = errorMessage(e);
    }
    busy = false;
  }

  onMount(load);
</script>

<div class="card stack">
  <h2 class="card-title"><Icon name="send" size={17} /> {t('account.telegram.title')}</h2>
  <p class="help nomargin">{t('account.telegram.intro')}</p>
  {#if loaded}
    {#if link}
      <div class="row">
        <span class="badge up"><Icon name="check" size={12} /> {link.tg_username ? '@' + link.tg_username : t('account.telegram.linkedId', { id: String(link.tg_user_id) })}</span>
        <span class="muted small">{t('account.telegram.since', { when: fmtDate(link.created_at) })}</span>
        <button type="button" class="btn sm" onclick={unlink} disabled={busy}>{t('account.telegram.unlink')}</button>
      </div>
    {:else if code}
      <ol class="steps">
        <li>{t('account.telegram.step1')}</li>
        <li class="row">
          <code class="cmd">/start {code}</code>
          <CopyButton text={'/start ' + code} />
        </li>
        <li>{t('account.telegram.step3')}</li>
      </ol>
      <div class="row">
        <button type="button" class="btn sm" onclick={load} disabled={busy}>{t('account.telegram.check')}</button>
        <span class="muted small">{t('account.telegram.expires')}</span>
      </div>
    {:else}
      <div class="row">
        <button type="button" class="btn sm primary" onclick={newCode} disabled={busy}>
          {#if busy}<span class="spinner"></span>{:else}<Icon name="link" size={14} />{/if}
          {t('account.telegram.link')}
        </button>
      </div>
    {/if}
  {/if}
  {#if error}<div class="alert error small" role="alert">{error}</div>{/if}
</div>

<style>
  .card-title {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }
  .steps {
    margin: 0;
    padding-left: 20px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .cmd {
    font-size: 0.95rem;
    padding: 4px 8px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--input);
  }
  .badge :global(svg) {
    margin-right: 3px;
  }
</style>

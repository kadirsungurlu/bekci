<script lang="ts">
  // Durum sayfası webhook / Slack aboneleri (ÜRÜN-27): liste, ekleme, silme.
  // Düzenleyici formunun içinde durduğu için iç <form> yok; Enter ekler.
  import { onMount } from 'svelte';
  import { api, errorMessage, type PageWebhook } from '../lib/api';
  import { fmtDate } from '../lib/format';
  import { confirmDialog, toast } from '../lib/ui.svelte';
  import Icon from './Icon.svelte';
  import CopyButton from './CopyButton.svelte';
  import { t } from '../lib/i18n';

  let { pageId }: { pageId: number } = $props();

  let list = $state.raw<PageWebhook[]>([]);
  let loading = $state(true);
  let loadError = $state('');
  let kind = $state<'webhook' | 'slack'>('webhook');
  let url = $state('');
  let busy = $state(false);
  let secret = $state('');

  async function load() {
    try {
      list = await api.pageWebhooks(pageId);
      loadError = '';
    } catch (e) {
      loadError = errorMessage(e);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  /** Slack adresi sır taşır: yalnız ana makine + son 4 karakter. */
  function shown(h: PageWebhook): string {
    try {
      const u = new URL(h.url);
      if (h.kind === 'slack') return `${u.host}/...${h.url.slice(-4)}`;
      return u.host + (u.pathname === '/' ? '' : u.pathname);
    } catch {
      return h.url;
    }
  }

  async function add() {
    if (busy || !url.trim()) return;
    busy = true;
    try {
      const h = await api.addPageWebhook(pageId, kind, url.trim());
      secret = h.secret ?? '';
      url = '';
      toast.success(t('pages.hooks.added'));
      await load();
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      busy = false;
    }
  }

  async function remove(h: PageWebhook) {
    const ok = await confirmDialog({
      title: t('pages.hooks.deleteTitle'),
      message: t('pages.hooks.deleteMsg', { url: shown(h) }),
      confirmText: t('common.delete'),
      danger: true,
    });
    if (!ok) return;
    try {
      await api.deletePageWebhook(pageId, h.id);
      toast.success(t('pages.hooks.deleted'));
      await load();
    } catch (e) {
      toast.error(errorMessage(e));
    }
  }
</script>

<section class="hooks" data-testid="hooks-section">
  <h2 class="card-title">{t('pages.hooks.title')}</h2>
  <p class="help">{t('pages.hooks.help')}</p>

  {#if loading}
    <div class="skeleton" style="height:40px"></div>
  {:else if loadError}
    <div class="alert error">{loadError}</div>
  {:else}
    {#if list.length === 0}
      <div class="muted small none">{t('pages.hooks.empty')}</div>
    {:else}
      <ul class="rows">
        {#each list as h (h.id)}
          <li data-testid="hooks-row">
            <span class="badge">{h.kind === 'slack' ? 'Slack' : 'Webhook'}</span>
            <div class="main">
              <span class="u">{shown(h)}</span>
              <small class={h.last_error ? 'err' : 'muted'}>
                {#if !h.last_at}{t('pages.hooks.never')}
                {:else if h.last_error}{t('pages.hooks.failed', { error: h.last_error })}
                {:else}{t('pages.hooks.ok', { date: fmtDate(h.last_at) })}{/if}
              </small>
            </div>
            <button
              type="button"
              class="btn sm icon danger"
              title={t('common.delete')}
              aria-label={t('pages.hooks.deleteLabel', { url: shown(h) })}
              onclick={() => remove(h)}
            >
              <Icon name="trash" size={14} />
            </button>
          </li>
        {/each}
      </ul>
    {/if}

    {#if secret}
      <div class="secret" data-testid="hooks-secret">
        <span class="small">{t('pages.hooks.secret')}</span>
        <div class="copybox"><code>{secret}</code><CopyButton text={secret} /></div>
      </div>
    {/if}

    <div class="add">
      <label class="sr" for="hook-kind">{t('pages.hooks.kind')}</label>
      <select id="hook-kind" class="input kind" bind:value={kind}>
        <option value="webhook">Webhook</option>
        <option value="slack">Slack</option>
      </select>
      <label class="sr" for="hook-url">{t('pages.hooks.url')}</label>
      <input
        id="hook-url"
        class="input url"
        type="url"
        bind:value={url}
        placeholder={kind === 'slack' ? t('pages.hooks.slackPh') : t('pages.hooks.urlPh')}
        onkeydown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault();
            add();
          }
        }}
      />
      <button type="button" class="btn" disabled={busy || !url.trim()} onclick={add} data-testid="hooks-add">
        <Icon name="plus" size={14} />
        {t('pages.hooks.add')}
      </button>
    </div>
  {/if}
</section>

<style>
  .hooks {
    margin: 4px 0 18px 28px;
    padding: 12px 14px;
    border: 1px solid var(--border);
    border-radius: 10px;
  }
  .hooks .card-title {
    font-size: 0.95rem;
    margin-bottom: 2px;
  }
  .help {
    margin: 0 0 10px;
  }
  .none {
    padding: 4px 0 10px;
  }
  .rows {
    list-style: none;
    margin: 0 0 12px;
    padding: 0;
  }
  .rows li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 0;
    border-bottom: 1px solid var(--border);
  }
  .main {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .u {
    overflow-wrap: anywhere;
  }
  .err {
    color: var(--down);
  }
  .add {
    display: flex;
    gap: 8px;
    align-items: center;
  }
  .kind {
    width: 130px;
    flex: none;
  }
  .url {
    flex: 1;
    min-width: 0;
  }
  .secret {
    margin: 0 0 12px;
  }
  .copybox {
    display: flex;
    gap: 8px;
    align-items: center;
    margin-top: 4px;
  }
  .copybox code {
    overflow-wrap: anywhere;
  }
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
    white-space: nowrap;
  }
  @media (max-width: 640px) {
    .hooks {
      margin-left: 0;
    }
    .add {
      flex-wrap: wrap;
    }
    .url {
      flex-basis: 100%;
      order: -1;
    }
    .kind {
      flex: 1;
    }
    .add :global(.btn),
    .rows :global(.btn),
    .add .input {
      min-height: 44px;
    }
    .rows :global(.btn) {
      min-width: 44px;
    }
  }
</style>

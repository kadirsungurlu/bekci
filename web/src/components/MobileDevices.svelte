<script lang="ts">
  // Hesabım › Mobil cihazlar: uygulamayla bağlanan cihazlar; sahibi ve yönetici iptal eder.
  import { onMount } from 'svelte';
  import { api, errorMessage, type MobileDevice } from '../lib/api';
  import { fmtRelative } from '../lib/format';
  import { clock, confirmDialog, toast } from '../lib/ui.svelte';
  import { session } from '../lib/session.svelte';
  import { t } from '../lib/i18n';
  import Icon from './Icon.svelte';
  import EmptyState from './EmptyState.svelte';

  let list = $state.raw<MobileDevice[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let busy = $state(false);

  async function load() {
    try {
      list = await api.mobileDevices(session.isAdmin);
      loaded = true;
      error = '';
    } catch (e) {
      error = errorMessage(e);
    }
  }
  onMount(load);

  const LIMIT = 5;
  let showAll = $state(false);
  const shown = $derived(showAll ? list : list.slice(0, LIMIT));
  const mineId = $derived(session.user?.id);

  async function manageOff(d: MobileDevice) {
    const ok = await confirmDialog({
      title: t('account.mobile.manageOffTitle'),
      message: t('account.mobile.manageOffText', { name: d.name }),
      confirmText: t('account.mobile.manageOff'),
    });
    if (!ok) return;
    busy = true;
    try {
      const nd = await api.setMobileManage(d.id, false);
      list = list.map((x) => (x.id === d.id ? { ...nd, current: x.current } : x));
      toast.success(t('account.mobile.manageOffDone'));
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      busy = false;
    }
  }

  async function revoke(d: MobileDevice) {
    const ok = await confirmDialog({
      title: t('account.mobile.revokeTitle'),
      message: t('account.mobile.revokeText', { name: d.name }),
      confirmText: t('account.mobile.revoke'),
      danger: true,
    });
    if (!ok) return;
    busy = true;
    try {
      await api.revokeMobileDevice(d.id);
      list = list.filter((x) => x.id !== d.id);
      toast.success(t('account.mobile.revoked'));
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      busy = false;
    }
  }
</script>

<div class="card stack">
  <h2 class="card-title"><Icon name="smartphone" size={17} /> {t('account.mobile.title')}</h2>
  <p class="help nomargin">{t('account.mobile.intro') + (session.isAdmin ? ' ' + t('account.mobile.introAdmin') : '')}</p>
  {#if error}
    <div class="alert error small"><span>{error}</span> <button type="button" class="btn sm" onclick={load}>{t('common.retry')}</button></div>
  {:else if !loaded}
    <div class="skeleton" style="height:60px"></div>
  {:else if list.length === 0}
    <EmptyState icon="smartphone" title={t('account.mobile.emptyTitle')} text={t('account.mobile.emptyText')} />
  {:else}
    <ul class="list">
      {#each shown as d (d.id)}
        <li class={{ cur: d.current }}>
          <Icon name="smartphone" size={16} />
          <div class="info">
            <div class="row1">
              <span class="dev">{d.name}</span>
              {#if d.current}<span class="badge up">{t('account.mobile.current')}</span>{/if}
              <span class={["badge", { accent: d.access === 'manage' }]} title={t('account.mobile.accessLabel')} data-testid="mobile-access">{t(`account.mobile.access.${d.access ?? (d.role === 'viewer' ? 'watch' : 'respond')}`)}</span>
              {#if d.manage && d.access !== 'manage'}<span class="muted small" role="img" title={t('account.mobile.managePanelOff')} aria-label={t('account.mobile.managePanelOff')}><Icon name="info" size={13} /></span>{/if}
              {#if d.push}<span class="badge">{t('account.mobile.push')}</span>{/if}
            </div>
            <div class="row2 muted small">
              {#if d.user_id !== mineId}<span>{t('account.mobile.owner', { user: d.username })}</span>{/if}
              <span>{d.platform}{d.app_version ? ' ' + d.app_version : ''}</span>
              <span>{d.last_used_at ? t('account.mobile.lastUsed', { when: fmtRelative(d.last_used_at, clock.now) }) : t('account.mobile.never')}</span>
              <span>{t('account.mobile.connected', { when: fmtRelative(d.created_at, clock.now) })}</span>
            </div>
          </div>
          {#if d.manage}
            <button type="button" class="btn sm manage-off" onclick={() => manageOff(d)} disabled={busy} data-testid="mobile-manage-off">{t('account.mobile.manageOff')}</button>
          {/if}
          {#if !d.current}
            <button type="button" class="btn ghost icon sm" aria-label={t('account.mobile.revoke')} title={t('account.mobile.revoke')} onclick={() => revoke(d)} disabled={busy}>
              <Icon name="logout" size={15} />
            </button>
          {/if}
        </li>
      {/each}
    </ul>
    {#if list.length > LIMIT}
      <button type="button" class="more" onclick={() => (showAll = !showAll)}>
        {showAll ? t('account.mobile.showLess') : t('account.mobile.showAll', { n: list.length })}
      </button>
    {/if}
  {/if}
</div>

<style>
  .card-title {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .list li {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 8px 10px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--input);
  }
  .list li.cur {
    border-color: var(--accent-border);
  }
  .info {
    flex: 1;
    min-width: 0;
  }
  .row1 {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .dev {
    font-weight: 600;
    font-size: 0.92rem;
    overflow-wrap: anywhere;
  }
  .row2 {
    display: flex;
    flex-wrap: wrap;
    column-gap: 12px;
    margin-top: 2px;
  }
  .row2 > span {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .list li > :global(svg) {
    flex: none;
  }
  .list li > :global(.btn.icon) {
    flex: none;
    width: 44px;
    height: 44px;
    margin: -8px -6px -8px 0;
  }
  .list li > .manage-off {
    flex: none;
  }
  @media (max-width: 640px) {
    .list li {
      flex-wrap: wrap;
    }
    .info {
      flex-basis: calc(100% - 100px);
    }
    .list li > .manage-off {
      order: 3;
      margin-left: 28px;
    }
  }
  .more {
    align-self: flex-start;
    background: none;
    border: 0;
    padding: 6px 2px;
    min-height: 32px;
    font: inherit;
    font-size: 0.88rem;
    font-weight: 600;
    color: var(--accent);
    text-decoration: underline;
    text-underline-offset: 3px;
    cursor: pointer;
  }
</style>

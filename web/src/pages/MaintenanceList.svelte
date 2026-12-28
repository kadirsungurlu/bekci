<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { api, errorMessage, type Maintenance } from '../lib/api';
  import { live } from '../lib/live.svelte';
  import { session } from '../lib/session.svelte';
  import { confirmDialog, toast } from '../lib/ui.svelte';
  import { collator } from '../lib/format';
  import { MAINT_STATUS, STRATEGY_LABELS, maintRank, nextText, scheduleText } from '../lib/maintenance';
  import RowMenu, { type MenuItem } from '../components/RowMenu.svelte';
  import Icon from '../components/Icon.svelte';
  import Pager from '../components/Pager.svelte';
  import { navigate } from '../lib/router.svelte';
  import { t, tParts } from '../lib/i18n';

  let list = $state.raw<Maintenance[]>([]);

  // Biten pencereler birikir: liste istemcide sayfalanır; sayfa adreste
  // (#/maintenance?sayfa=2&adet=50) durur, geri tuşu çalışır.
  const SIZES = [25, 50, 100];
  function readUrl() {
    const q = new URLSearchParams(location.hash.split('?')[1] ?? '');
    const per = Number(q.get('adet'));
    return { page: Math.max(1, Math.floor(Number(q.get('sayfa'))) || 1), perPage: SIZES.includes(per) ? per : 25 };
  }
  let page = $state(readUrl().page);
  let perPage = $state(readUrl().perPage);
  function setPage(p: number) {
    page = Math.max(1, p);
    const q = new URLSearchParams();
    if (page > 1) q.set('sayfa', String(page));
    if (perPage !== 25) q.set('adet', String(perPage));
    navigate('/maintenance' + (q.toString() ? '?' + q : ''));
    window.scrollTo(0, 0);
  }
  function onHashChange() {
    if (!location.hash.startsWith('#/maintenance') || location.hash.startsWith('#/maintenance/')) return;
    ({ page, perPage } = readUrl());
  }
  let loading = $state(true);
  let error = $state('');

  async function load() {
    try {
      list = await api.maintenance();
      error = '';
    } catch (e) {
      error = errorMessage(e);
    } finally {
      loading = false;
    }
  }

  let timer: ReturnType<typeof setInterval> | undefined;
  let unsub: (() => void) | undefined;
  onMount(() => {
    load();
    window.addEventListener('hashchange', onHashChange);
    // Durumlar zamanla değişir (planlandı → bakımda → bitti); dakikada bir yenile.
    timer = setInterval(load, 60_000);
    unsub = live.onMaintenance(() => load());
  });
  onDestroy(() => {
    window.removeEventListener('hashchange', onHashChange);
    clearInterval(timer);
    unsub?.();
  });

  const sorted = $derived(
    list.slice().sort((a, b) => maintRank(a) - maintRank(b) || (a.next_start || 0) - (b.next_start || 0) || collator.compare(a.title, b.title)),
  );
  const activeCount = $derived(list.filter((m) => m.status === 'active').length);
  const pages = $derived(Math.max(1, Math.ceil(sorted.length / perPage)));
  const shown = $derived(sorted.slice((Math.min(page, pages) - 1) * perPage, Math.min(page, pages) * perPage));

  function monitorsText(m: Maintenance): string {
    const parts: string[] = [];
    if (m.all_monitors) parts.push(t('maintenance.list.allMonitors'));
    else {
      // Elle seçilenler + etiketten şu an çözülenler (ÜRÜN-56).
      const ids = [...new Set([...m.monitor_ids, ...(m.tag_monitor_ids ?? [])])];
      if (ids.length) {
        const names = ids.map((id) => live.byId(id)?.name).filter(Boolean) as string[];
        if (names.length === 0) parts.push(t('maintenance.list.monitorCount', { count: ids.length }));
        else if (names.length <= 3) parts.push(names.join(', '));
        else parts.push(t('maintenance.list.moreMonitors', { names: names.slice(0, 3).join(', '), count: ids.length - 3 }));
      }
      if (m.tag_ids?.length) parts.push(t('maintenance.list.tagCount', { count: m.tag_ids.length }));
    }
    // Sunucular (bakım penceresi ajanları da kapsayabilir).
    if (m.all_servers) parts.push(t('maintenance.list.allServers'));
    else if (m.server_ids?.length) parts.push(t('maintenance.list.serverCount', { count: m.server_ids.length }));
    return parts.length ? parts.join(' · ') : t('maintenance.list.noMonitors');
  }

  async function toggle(m: Maintenance) {
    try {
      const res = m.active ? await api.pauseMaintenance(m.id) : await api.resumeMaintenance(m.id);
      list = list.map((x) => (x.id === m.id ? res : x));
      toast.success(t(res.active ? 'maintenance.list.started' : 'maintenance.list.stopped', { name: res.title }));
    } catch (e) {
      toast.error(errorMessage(e));
    }
  }

  async function remove(m: Maintenance) {
    const ok = await confirmDialog({
      title: t('maintenance.list.deleteTitle'),
      message: t('maintenance.list.deleteMsg', { name: m.title }) + (m.status === 'active' ? t('maintenance.list.deleteActive') : ''),
      confirmText: t('common.delete'),
      danger: true,
    });
    if (!ok) return;
    try {
      await api.deleteMaintenance(m.id);
      list = list.filter((x) => x.id !== m.id);
      toast.success(t('maintenance.list.deleted', { name: m.title }));
    } catch (e) {
      toast.error(errorMessage(e));
    }
  }

  // Süren (elle olmayan) bakımı hemen bitir; zamanlama ve sonraki tekrarlar kalır.
  const canEndNow = (m: Maintenance) => m.status === 'active' && m.strategy !== 'manual';
  async function endNow(m: Maintenance) {
    try {
      const res = await api.endMaintenance(m.id);
      list = list.map((x) => (x.id === m.id ? res : x));
      toast.success(t('maintenance.list.endedNow', { name: m.title }));
    } catch (e) {
      toast.error(errorMessage(e));
    }
  }

  function menu(m: Maintenance): MenuItem[] {
    return [
      { label: t('common.edit'), icon: 'edit', href: `#/maintenance/${m.id}` },
      ...(canEndNow(m) ? [{ label: t('maintenance.list.endNow'), icon: 'check' as const, onclick: () => endNow(m) }] : []),
      { label: m.active ? t('maintenance.list.stop') : t('maintenance.list.start'), icon: m.active ? 'pause' : 'play', onclick: () => toggle(m) },
      { label: t('common.delete'), icon: 'trash', danger: true, onclick: () => remove(m) },
    ];
  }
</script>

<div class="page-head">
  <h1>{t('maintenance.list.title')}<span class="dot">.</span></h1>
  {#if session.canEdit}
    <a class="btn primary" href="#/maintenance/new"><Icon name="plus" size={16} /> {t('maintenance.list.add')}</a>
  {/if}
</div>

<p class="intro text-2">
  {#each tParts('maintenance.list.intro') as p, i (i)}
    {#if p.slot === 'badge'}<span class="badge maint">{t('status.maintenance')}</span>{:else}{p.text}{/if}
  {/each}
</p>

{#if loading}
  <div class="skeleton" style="height:160px"></div>
{:else if error && list.length === 0}
  <div class="card empty">
    <h3>{t('maintenance.list.loadFailed')}</h3>
    <p>{error}</p>
    <button class="btn primary" onclick={load}>{t('common.retry')}</button>
  </div>
{:else if list.length === 0}
  <div class="card empty">
    <div class="big-ic"><Icon name="wrench" size={30} /></div>
    <h3>{t('maintenance.list.emptyTitle')}</h3>
    {#if session.canEdit}
      <p>{t('maintenance.list.emptyEditor')}</p>
    {:else}
      <p>{t('maintenance.list.emptyViewer')}</p>
    {/if}
    {#if session.canEdit}
      <a class="btn primary" href="#/maintenance/new"><Icon name="plus" size={16} /> {t('maintenance.list.add')}</a>
    {/if}
  </div>
{:else}
  {#if activeCount > 0}
    <div class="alert maint now">
      <Icon name="wrench" size={16} />
      {t('maintenance.list.activeNow', { count: activeCount })}
    </div>
  {/if}
  <div class="card list">
    {#each shown as m (m.id)}
      {const st = $derived(MAINT_STATUS[m.status])}
      <div class={["item", { dim: m.status === 'ended' || m.status === 'inactive' }]}>
        <span class="ic {m.status}"><Icon name="wrench" size={18} /></span>
        <div class="info">
          <div class="title">
            {#if session.canEdit}
              <a href="#/maintenance/{m.id}">{m.title}</a>
            {:else}
              <span>{m.title}</span>
            {/if}
            <span class="badge {st.c}">{st.l}</span>
          </div>
          <div class="meta">
            <span class="strat">{STRATEGY_LABELS[m.strategy]}</span>
            <span>{scheduleText(m)}</span>
          </div>
          <div class="meta">
            <Icon name="activity" size={13} />
            <span class="mons">{monitorsText(m)}</span>
          </div>
          {#if nextText(m)}
            <div class="next {m.status === 'active' ? 'c-maint' : ''}"><Icon name="clock" size={13} /> {nextText(m)}</div>
          {/if}
          {#if m.description}<p class="desc">{m.description}</p>{/if}
        </div>
        {#if session.canEdit}
          <div class="acts">
            {#if canEndNow(m)}
              <button class="btn sm tgl" onclick={() => endNow(m)} title={t('maintenance.list.endNowTitle')}>
                <Icon name="check" size={14} />
                {t('maintenance.list.endNow')}
              </button>
            {/if}
            {#if m.status !== 'ended'}
              <button
                class="btn sm tgl"
                onclick={() => toggle(m)}
                title={m.active ? t('maintenance.list.stopTitle') : t('maintenance.list.startTitle')}
              >
                <Icon name={m.active ? 'pause' : 'play'} size={14} />
                {m.active ? t('maintenance.list.stop') : t('maintenance.list.start')}
              </button>
            {/if}
            <RowMenu items={menu(m)} label={t('maintenance.list.actionsFor', { name: m.title })} />
          </div>
        {/if}
      </div>
    {/each}
  </div>
  {#if sorted.length > 25}
    <Pager total={sorted.length} page={Math.min(page, pages)} {perPage} onpage={setPage} onperpage={(n) => ((perPage = n), setPage(1))} />
  {/if}
{/if}

<style>
  .intro {
    margin: -8px 0 18px;
    font-size: 0.9rem;
  }
  .big-ic {
    display: flex;
    justify-content: center;
    color: var(--maint);
  }
  .now {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 14px;
  }
  .list {
    padding: 0;
  }
  .item {
    display: flex;
    align-items: flex-start;
    gap: 14px;
    padding: 16px 14px 16px 18px;
    border-bottom: 1px solid var(--border);
  }
  .item:last-child {
    border-bottom: none;
  }
  .ic {
    width: 38px;
    height: 38px;
    border-radius: 10px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    background: var(--card-2);
    color: var(--muted);
    flex-shrink: 0;
  }
  .ic.active {
    background: var(--maint);
    color: var(--on-maint);
  }
  .ic.scheduled {
    background: var(--maint-soft);
    color: var(--maint);
  }
  .dim .info {
    opacity: 0.65;
  }
  .info {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 3px;
  }
  .title {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
    font-weight: 700;
    font-size: 0.98rem;
  }
  .title a {
    color: var(--text);
  }
  .meta {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
    font-size: 0.85rem;
    color: var(--text-2);
    min-width: 0;
  }
  .meta :global(svg) {
    color: var(--muted);
    flex-shrink: 0;
  }
  .strat {
    font-weight: 600;
    padding: 1px 8px;
    border-radius: 999px;
    background: var(--input);
    border: 1px solid var(--border);
    white-space: nowrap;
  }
  .mons {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .next {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 0.83rem;
    color: var(--muted);
  }
  .desc {
    margin: 4px 0 0;
    font-size: 0.85rem;
    color: var(--text-2);
    white-space: pre-line;
  }
  .acts {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  @media (max-width: 640px) {
    .item {
      padding: 14px 8px 14px 14px;
      gap: 12px;
    }
    .ic {
      width: 32px;
      height: 32px;
    }
    .tgl {
      display: none;
    }
  }
</style>

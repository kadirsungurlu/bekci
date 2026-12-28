<script lang="ts">
  // TV / duvar ekranı kipi (ÜRÜN-109): kenar çubuğusuz, canlı akışla kendini güncelleyen
  // büyük durum ekranı. Sorunlu izleyiciler üstte büyük kartlarda, geri kalanı sıkı ızgarada.
  // Adres: #/tv, isteğe bağlı ?tag=<etiket kimliği> ile tek etikete daraltılır.
  // Sayfa ekrana sığmıyorsa 12 sn'de bir bir ekran aşağı çevrilir, sonda başa döner
  // (dokunma/kaydırma 60 sn duraklatır); ?scroll=0 kapatır.
  import { onMount } from 'svelte';
  import { live } from '../lib/live.svelte';
  import { servers } from '../lib/servers.svelte';
  import { router } from '../lib/router.svelte';
  import { session } from '../lib/session.svelte';
  import { fmtDurationShort, fmtMs, fmtPct, monitorKind, type StatusKind } from '../lib/format';
  import { t } from '../lib/i18n';
  import { APP_NAME } from '../lib/brand';
  import Icon from '../components/Icon.svelte';
  import StatusIcon from '../components/StatusIcon.svelte';
  import type { MonitorView } from '../lib/api';

  const ORDER: StatusKind[] = ['down', 'pending', 'maintenance', 'up', 'paused'];

  let now = $state(Date.now());

  const tagId = $derived.by(() => {
    const q = router.path.split('?')[1] ?? '';
    const v = Number(new URLSearchParams(q).get('tag'));
    return Number.isInteger(v) && v > 0 ? v : 0;
  });

  const autoScroll = $derived(new URLSearchParams(router.path.split('?')[1] ?? '').get('scroll') !== '0');

  const shown = $derived(
    tagId ? live.monitors.filter((m) => m.tags?.some((tg) => tg.id === tagId)) : live.monitors,
  );
  const tagName = $derived(
    tagId ? (shown[0]?.tags?.find((tg) => tg.id === tagId)?.name ?? `#${tagId}`) : '',
  );

  const byKind = $derived.by(() => {
    const g: Record<StatusKind, MonitorView[]> = { down: [], pending: [], maintenance: [], up: [], paused: [] };
    for (const m of shown) g[monitorKind(m)].push(m);
    for (const k of ORDER) g[k].sort((a, b) => (k === 'down' ? b.last_change_at - a.last_change_at : a.name.localeCompare(b.name)));
    return g;
  });
  const problems = $derived([...byKind.down, ...byKind.pending]);
  const rest = $derived([...byKind.maintenance, ...byKind.up, ...byKind.paused]);

  const headline = $derived(
    byKind.down.length
      ? t('tv.nDown', { n: byKind.down.length })
      : byKind.pending.length
        ? t('tv.nPending', { n: byKind.pending.length })
        : t('tv.allOk'),
  );
  const tone = $derived(byKind.down.length ? 'down' : byKind.pending.length ? 'pending' : 'up');

  const clock = $derived(new Date(now).toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' }));

  function since(m: MonitorView): string {
    if (!m.last_change_at) return '';
    return t('tv.since', { d: fmtDurationShort(now / 1000 - m.last_change_at) });
  }

  function toggleFullscreen() {
    if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
    else document.documentElement.requestFullscreen?.().catch(() => {});
  }

  onMount(() => {
    if (session.canSeeServers) servers.ensure();
    const tick = setInterval(() => (now = Date.now()), 15_000);
    // Ekran kararmasın: Wake Lock destekleniyorsa iste, sekme geri gelince yenile.
    type WL = { release(): Promise<void> };
    let lock: WL | null = null;
    const wl = (navigator as unknown as { wakeLock?: { request(t: 'screen'): Promise<WL> } }).wakeLock;
    const ask = () => {
      if (!wl || document.visibilityState !== 'visible') return;
      wl.request('screen').then((l) => (lock = l)).catch(() => {});
    };
    ask();
    document.addEventListener('visibilitychange', ask);
    const prevTitle = document.title;
    // Otomatik sayfa çevirme: kullanıcı etkileşimi son 60 sn içindeyse atla.
    let touchedAt = 0;
    const touched = () => (touchedAt = Date.now());
    const evs = ['wheel', 'touchstart', 'keydown', 'mousedown'] as const;
    for (const e of evs) window.addEventListener(e, touched, { passive: true });
    const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    const flip = setInterval(() => {
      if (!autoScroll || Date.now() - touchedAt < 60_000) return;
      const el = document.scrollingElement ?? document.documentElement;
      const max = el.scrollHeight - window.innerHeight;
      if (max <= 8) return;
      const top = el.scrollTop >= max - 4 ? 0 : Math.min(max, el.scrollTop + window.innerHeight * 0.85);
      window.scrollTo({ top, behavior: reduce ? 'auto' : 'smooth' });
    }, 12_000);
    return () => {
      clearInterval(tick);
      clearInterval(flip);
      for (const e of evs) window.removeEventListener(e, touched);
      document.removeEventListener('visibilitychange', ask);
      lock?.release().catch(() => {});
      document.title = prevTitle;
    };
  });

  $effect(() => {
    document.title = `${byKind.down.length ? `(${byKind.down.length}) ` : ''}${t('tv.open')} - ${APP_NAME}`;
  });
</script>

<div class="tv">
  <header class="top">
    <div class="state {tone}">
      <StatusIcon kind={tone === 'pending' ? 'pending' : tone} size={44} pulse={tone === 'down'} />
      <div class="hl">
        <h1>{headline}</h1>
        <p class="sub">
          {APP_NAME}{#if tagName}<span class="sep" aria-hidden="true"></span>{t('tv.tagFilter', { name: tagName })}{/if}
          {#if session.canSeeServers && servers.problems > 0}<span class="sep" aria-hidden="true"></span><span class="srv">{t('tv.servers', { n: servers.problems })}</span>{/if}
        </p>
      </div>
    </div>
    <div class="right">
      <time class="clock">{clock}</time>
      <button type="button" class="btn ghost icon" onclick={toggleFullscreen} title={t('tv.fullscreen')} aria-label={t('tv.fullscreen')}>
        <Icon name="maximize" size={18} />
      </button>
      <a class="btn ghost icon" href="#/" title={t('tv.exit')} aria-label={t('tv.exit')}><Icon name="x" size={18} /></a>
    </div>
  </header>

  <ul class="counts">
    {#each ORDER as k (k)}
      <li class={[`c ${k}`, { zero: byKind[k].length === 0 }]}>
        <span class="n">{byKind[k].length}</span><span class="l">{t(`tv.counts.${k}`)}</span>
      </li>
    {/each}
  </ul>

  {#if live.loaded && !live.connected}
    <p class="offline" role="status"><Icon name="alert" size={16} /> {t('tv.offline')}</p>
  {/if}

  {#if live.loaded && shown.length === 0}
    <div class="empty"><Icon name="monitor" size={40} /><p>{t('tv.empty')}</p></div>
  {/if}

  {#if problems.length}
    <section class={["problems", { many: problems.length > 8 }]} aria-label={headline}>
      {#each problems as m (m.id)}
        {const k = $derived(monitorKind(m))}
        <a class="pcard {k}" href="#/monitors/{m.id}">
          <div class="ph">
            <StatusIcon kind={k} size={30} />
            <span class="pname">{m.name}</span>
            <span class="psince">{since(m)}</span>
          </div>
          {#if m.last_message}<p class="pmsg">{m.last_message}</p>{/if}
          {#if m.target && problems.length <= 8}<p class="ptarget">{m.target}</p>{/if}
        </a>
      {/each}
    </section>
  {/if}

  {#if rest.length}
    <section class="grid">
      {#each rest as m (m.id)}
        {const k = $derived(monitorKind(m))}
        <a class="tile {k}" href="#/monitors/{m.id}" title={m.target || m.name}>
          <span class="dot" aria-hidden="true"></span>
          <span class="tname">{m.name}</span>
          <span class="tmeta">
            {#if k === 'up' && m.last_ping_ms > 0}{fmtMs(m.last_ping_ms)}{:else}{t(`tv.counts.${k}`)}{/if}
            {#if m.uptime_24h != null}<span class="u">{fmtPct(m.uptime_24h)}</span>{/if}
          </span>
        </a>
      {/each}
    </section>
  {/if}
</div>

<style>
  .tv {
    min-height: 100vh;
    min-height: 100dvh;
    box-sizing: border-box;
    padding: clamp(16px, 2.2vw, 40px);
    display: flex;
    flex-direction: column;
    gap: clamp(14px, 1.6vw, 28px);
    background: var(--bg);
    color: var(--text);
  }
  .top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
  }
  .state {
    display: flex;
    align-items: center;
    gap: clamp(12px, 1.2vw, 20px);
    min-width: 0;
  }
  .hl {
    min-width: 0;
  }
  h1 {
    margin: 0;
    font-size: clamp(22px, 2.6vw, 52px);
    line-height: 1.1;
    font-weight: 700;
    letter-spacing: -0.01em;
  }
  .state.down h1 {
    color: var(--down-text);
  }
  .state.pending h1 {
    color: var(--pending-text);
  }
  .sub {
    margin: 6px 0 0;
    color: var(--muted);
    font-size: clamp(13px, 0.95vw, 18px);
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
  }
  .sep {
    width: 4px;
    height: 4px;
    border-radius: 50%;
    background: var(--border-strong);
  }
  .srv {
    color: var(--warn-text);
  }
  .right {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-shrink: 0;
  }
  .clock {
    font-variant-numeric: tabular-nums;
    font-size: clamp(22px, 2.2vw, 44px);
    font-weight: 600;
    margin-right: 8px;
  }
  .right .btn {
    min-width: 44px;
    min-height: 44px;
  }
  .counts {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: clamp(8px, 1vw, 16px);
  }
  .c {
    background: var(--card);
    border: 1px solid var(--border);
    border-radius: 14px;
    padding: clamp(10px, 1vw, 18px) clamp(12px, 1.2vw, 22px);
    display: flex;
    align-items: baseline;
    gap: 10px;
    min-width: 0;
  }
  .c .n {
    font-size: clamp(24px, 2.4vw, 48px);
    font-weight: 700;
    font-variant-numeric: tabular-nums;
    line-height: 1;
  }
  .c .l {
    color: var(--text-2);
    font-size: clamp(12px, 0.9vw, 17px);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .c.down:not(.zero) {
    background: var(--down-soft);
    border-color: var(--down-border);
  }
  .c.down:not(.zero) .n {
    color: var(--down-text);
  }
  .c.pending:not(.zero) .n {
    color: var(--pending-text);
  }
  .c.up .n {
    color: var(--up);
  }
  .c.maintenance:not(.zero) .n {
    color: var(--maint);
  }
  .c.zero .n {
    color: var(--muted);
  }
  .offline {
    margin: 0;
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--warn-text);
    font-size: clamp(13px, 0.95vw, 18px);
  }
  .empty {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 12px;
    color: var(--muted);
  }
  .problems {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 420px), 1fr));
    gap: clamp(10px, 1vw, 18px);
  }
  .problems.many {
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 320px), 1fr));
  }
  .problems.many .pcard {
    padding: clamp(10px, 0.8vw, 16px) clamp(12px, 1vw, 18px);
    border-radius: 12px;
  }
  .problems.many .pname {
    font-size: clamp(15px, 1.1vw, 21px);
  }
  .problems.many .pmsg {
    margin-top: 6px;
    font-size: clamp(12px, 0.85vw, 16px);
    color: var(--text-2);
  }
  .pcard {
    display: block;
    text-decoration: none;
    color: inherit;
    border-radius: 16px;
    padding: clamp(14px, 1.3vw, 24px);
    background: var(--down-soft);
    border: 1px solid var(--down-border);
    min-width: 0;
  }
  .pcard.pending {
    background: var(--pending-soft);
    border-color: var(--pending-border);
  }
  .ph {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .pname {
    flex: 1;
    min-width: 0;
    font-size: clamp(18px, 1.6vw, 32px);
    font-weight: 700;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .psince {
    flex-shrink: 0;
    font-variant-numeric: tabular-nums;
    font-size: clamp(14px, 1.1vw, 22px);
    color: var(--down-text);
  }
  .pcard.pending .psince {
    color: var(--pending-text);
  }
  .pmsg,
  .ptarget {
    margin: 10px 0 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .pmsg {
    font-size: clamp(14px, 1.05vw, 20px);
    color: var(--text);
  }
  .ptarget {
    margin-top: 4px;
    font-size: clamp(12px, 0.85vw, 16px);
    color: var(--muted);
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 230px), 1fr));
    gap: clamp(6px, 0.6vw, 12px);
    align-content: start;
  }
  .tile {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    grid-template-rows: auto auto;
    column-gap: 10px;
    row-gap: 2px;
    align-items: center;
    text-decoration: none;
    color: inherit;
    background: var(--card);
    border: 1px solid var(--border);
    border-radius: 12px;
    padding: clamp(10px, 0.8vw, 16px) clamp(12px, 0.9vw, 18px);
    min-height: 44px;
  }
  .tile:hover {
    border-color: var(--border-hover);
  }
  .dot {
    grid-row: 1 / span 2;
    width: 12px;
    height: 12px;
    border-radius: 50%;
    background: var(--up);
  }
  .tile.maintenance .dot {
    background: var(--maint);
  }
  .tile.paused .dot {
    background: var(--paused);
  }
  .tile.paused {
    opacity: 0.6;
  }
  .tname {
    font-weight: 600;
    font-size: clamp(14px, 1vw, 19px);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .tmeta {
    display: flex;
    gap: 10px;
    color: var(--muted);
    font-size: clamp(12px, 0.8vw, 15px);
    font-variant-numeric: tabular-nums;
  }
  .tmeta .u {
    margin-left: auto;
  }
  @media (max-width: 640px) {
    .top {
      align-items: flex-start;
    }
    .clock {
      display: none;
    }
    .counts {
      display: flex;
      flex-wrap: wrap;
    }
    .c {
      flex: 1 1 28%;
    }
    .c {
      flex-direction: column;
      gap: 4px;
    }
  }
</style>

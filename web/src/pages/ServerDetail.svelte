<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import {
    api,
    ApiError,
    errorMessage,
    type AlertLevel,
    type AlertRule,
    type NotificationBinding,
    type NotificationChannel,
    type ServerDetail,
    type ServerEvent,
    type ServerView,
    type StatsPoint,
    type StatsRange,
    type StatsSeries,
  } from '../lib/api';
  import ServerInventory from '../components/ServerInventory.svelte';
  import ServerSecurity from '../components/ServerSecurity.svelte';
  import ServerChecks from '../components/ServerChecks.svelte';
  import ServerTraffic from '../components/ServerTraffic.svelte';
  import ServerTimeline from '../components/ServerTimeline.svelte';
  import { live } from '../lib/live.svelte';
  import { session } from '../lib/session.svelte';
  import { clock, toast } from '../lib/ui.svelte';
  import {
    collator,
    fmtBytes,
    fmtDate,
    fmtDec,
    fmtDuration,
    fmtPctInt,
    fmtPct,
    fmtRate,
    fmtRelative,
    fmtTemp,
    fmtUptime,
    nowSec,
    fmtNum,
  } from '../lib/format';
  import { t, tParts, intlLocale } from '../lib/i18n';
  import { guardUnsaved } from '../lib/forms';
  import { fromAction } from 'svelte/attachments';
  import { tabscroll } from '../lib/tabscroll';
  import {
    STATE_LABELS,
    diskPct,
    fmtMetric,
    fmtPct1,
    inactiveReason,
    memPct,
    metricLabel,
    pointFromStats,
    serverTone,
    servers,
    swapPct,
    thresholdless,
    usageLevel,
    fmtDays,
  } from '../lib/servers.svelte';
  import { NOTIFY_LABELS } from '../lib/notifyTypes';
  import LineChart, { type ChartSeries } from '../components/LineChart.svelte';
  import UsageBar from '../components/UsageBar.svelte';
  import ContainerTable from '../components/ContainerTable.svelte';
  import ProcTable from '../components/ProcTable.svelte';
  import AlertRulesEditor from '../components/AlertRulesEditor.svelte';
  import ServerSetupModal from '../components/ServerSetupModal.svelte';
  import ServerSettingsModal from '../components/ServerSettingsModal.svelte';
  import UplinkBadge from '../components/UplinkBadge.svelte';
  import Icon from '../components/Icon.svelte';
  import AgentVersion from '../components/AgentVersion.svelte';
  import IncidentTable from '../components/IncidentTable.svelte';
  import type { Incident } from '../lib/api';

  let { id }: { id: number } = $props();

  let detail = $state.raw<ServerDetail | null>(null);
  let notFound = $state(false);
  let loadError = $state('');
  let events = $state.raw<ServerEvent[]>([]);
  let incidents = $state.raw<Incident[] | null>(null);
  // Olay kaydı tutulmadan (migration 18) önceki uyarılar (karşılığı olan olay yok)
  // ve olay açmayan anlık kayıtlar (yeniden başlatma).
  const legacyEvents = $derived(
    incidents ? events.filter((ev) => ev.metric === 'reboot' || !incidents!.some((i) => i.started_at === ev.started_at)) : [],
  );
  let channels = $state.raw<NotificationChannel[] | null>(null);

  const RANGES: { key: StatsRange; sec: number }[] = [
    { key: '1h', sec: 3600 },
    { key: '24h', sec: 86400 },
    { key: '7d', sec: 7 * 86400 },
    { key: '30d', sec: 30 * 86400 },
    { key: '1y', sec: 365 * 86400 },
  ];
  let range = $state<StatsRange>('24h');
  let stats = $state.raw<StatsSeries | null>(null);
  let statsLoading = $state(false);
  let statsError = $state('');

  // Liste biçimindeki canlı güncelleme detayın üstüne yazılır (containers/temps
  // listede boş geldiği için latest yalnızca tam yüklemede değişir).
  const view = $derived.by<ServerView | null>(() => {
    const d = detail;
    const l = servers.byId(id);
    if (!d) return l ?? null;
    if (!l || l.last_seen_at < d.last_seen_at) return d;
    return { ...d, ...l, latest: d.latest, host: l.host ?? d.host };
  });
  const tone = $derived(view ? serverTone(view) : 'muted');
  const st = $derived(view?.latest ?? null);
  const host = $derived(view?.host ?? null);
  const isWindows = $derived(/windows/i.test(`${host?.os ?? ''} ${host?.platform ?? ''}`));
  const now = $derived(clock.now);

  async function loadDetail() {
    try {
      const d = await api.getServer(id);
      detail = d;
      loadError = '';
      appendLive(d);
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) notFound = true;
      else if (!detail) loadError = errorMessage(e);
    }
  }

  async function loadEvents() {
    const [ev, inc] = await Promise.allSettled([api.getServerEvents(id), api.serverIncidents(id)]);
    // Geçmiş zorunlu değil: hata sessizce geçilir.
    if (ev.status === 'fulfilled') events = ev.value;
    if (inc.status === 'fulfilled') incidents = inc.value;
  }

  async function loadChannels() {
    try {
      channels = (await api.notifications()).slice().sort((a, b) => collator.compare(a.name, b.name));
    } catch {
      channels = [];
    }
  }

  let statsReq = 0;
  async function loadStats(r: StatsRange) {
    const req = ++statsReq;
    statsLoading = true;
    try {
      const s = await api.getServerStats(id, r);
      if (req !== statsReq) return;
      stats = s;
      statsError = '';
    } catch (e) {
      if (req === statsReq) statsError = errorMessage(e);
    } finally {
      if (req === statsReq) statsLoading = false;
    }
  }

  $effect(() => {
    loadStats(range);
  });

  /** 1 sa / 24 sa grafiğine yeni örneği ekler (sayfayı yenilemeden akar). */
  function appendLive(d: ServerDetail) {
    const s = stats;
    if (!s || !d.latest || !d.metrics_at || (s.range !== '1h' && s.range !== '24h')) return;
    const pts = s.points ?? [];
    const last = pts.length ? pts[pts.length - 1].t : 0;
    if (d.metrics_at <= last) return;
    // Arada boşluk varsa (bağlantı koptu, uygulama arka plandaydı) tek nokta eklemek
    // boşluğu düz çizgiyle kapatır: grafiği baştan yükle.
    const step = pts.length >= 2 ? pts[pts.length - 1].t - pts[pts.length - 2].t : 60;
    if (last && d.metrics_at - last > Math.max(180, step * 3)) {
      loadStats(s.range);
      return;
    }
    const sec = RANGES.find((r) => r.key === s.range)!.sec;
    const to = Math.max(s.to, d.metrics_at);
    const next = [...pts.filter((p) => p.t >= to - sec), pointFromStats(d.metrics_at, d.latest, d.temp_max)];
    stats = { ...s, points: next, to, from: to - sec };
  }

  let reloadTimer: ReturnType<typeof setTimeout> | undefined;
  let refreshTimer: ReturnType<typeof setInterval> | undefined;
  let unsub: (() => void) | undefined;
  let lastFiring = '';
  let unsubResume: (() => void) | undefined;

  onMount(() => {
    servers.ensure();
    loadDetail();
    loadEvents();
    if (session.canEdit) loadChannels();
    // Yeni örnek canlı akıştan duyurulur; tam veri (konteynerler, sıcaklıklar) kısa gecikmeyle çekilir.
    unsub = live.onServer((v) => {
      if (v.id !== id) return;
      clearTimeout(reloadTimer);
      reloadTimer = setTimeout(loadDetail, 800);
      const f = (v.firing ?? []).join(',');
      if (f !== lastFiring) {
        lastFiring = f;
        loadEvents();
      }
    });
    refreshTimer = setInterval(() => {
      loadDetail();
      loadEvents();
    }, 60_000);
    // Bağlantı yeniden kuruldu / uygulamaya geri dönüldü: arada kaçan örnekler için
    // grafik tek nokta eklenerek değil, baştan yüklenir.
    unsubResume = live.onResume(() => {
      loadStats(range);
      loadDetail();
      loadEvents();
    });
  });

  onDestroy(() => {
    unsub?.();
    unsubResume?.();
    clearTimeout(reloadTimer);
    clearInterval(refreshTimer);
  });

  // Grafik verisi -------------------------------------------------------------------------

  const pts = $derived<StatsPoint[]>(stats?.points ?? []);
  const times = $derived(pts.map((p) => p.t));
  const selRange = $derived(RANGES.find((r) => r.key === (stats?.range ?? range))!);
  const chartTo = $derived(stats?.to || nowSec());
  const chartFrom = $derived(stats?.from || chartTo - selRange.sec);
  const chartInterval = $derived(stats?.interval || (stats?.res ?? 1) * 60);
  const col = <K extends keyof StatsPoint>(k: K) => pts.map((p) => (p[k] ?? null) as number | null);

  const pctFmt = fmtPct1;
  const cpuBand = $derived(
    pts.some((p) => p.cpu_max != null)
      ? { label: t('servers.detail.charts.peak'), color: 'var(--chart-1)', lo: col('cpu'), hi: pts.map((p) => p.cpu_max ?? p.cpu) }
      : null,
  );
  const cpuSeries = $derived<ChartSeries[]>([
    { label: cpuBand ? t('status.chart.avg') : metricLabel('cpu'), color: 'var(--chart-1)', values: col('cpu'), fill: true },
    // ÜRÜN-103b: ajan iowait/steal gönderiyorsa aynı grafikte kesik çizgi.
    ...(pts.some((p) => p.iowait != null)
      ? [
          { label: metricLabel('iowait'), color: 'var(--chart-2)', values: col('iowait'), dashed: true },
          { label: metricLabel('steal'), color: 'var(--chart-4)', values: col('steal'), dashed: true },
        ]
      : []),
  ]);
  const memTop = $derived(Math.max(0, ...pts.map((p) => p.mem_total)) || undefined);
  const hasSwap = $derived(pts.some((p) => p.swap_total > 0));
  const memSeries = $derived<ChartSeries[]>([
    { label: t('servers.detail.charts.used'), color: 'var(--chart-1)', values: col('mem_used'), stack: true },
    { label: t('servers.detail.charts.cache'), color: 'var(--chart-3)', values: col('mem_cache'), stack: true },
    ...(hasSwap ? [{ label: 'Swap', color: 'var(--chart-2)', values: col('swap_used'), dashed: true }] : []),
  ]);
  const hasTemp = $derived(pts.some((p) => p.temp != null));

  // En çok CPU kullanan 5 konteyner (aralık ortalamasına göre).
  const topContainers = $derived.by<ChartSeries[]>(() => {
    const sum = new Map<string, number>();
    for (const p of pts) for (const c of p.containers ?? []) sum.set(c.name, (sum.get(c.name) ?? 0) + c.cpu);
    const top = [...sum.entries()]
      .sort((a, b) => b[1] - a[1])
      .slice(0, 5)
      .map(([n]) => n);
    const colors = ['var(--chart-1)', 'var(--chart-2)', 'var(--chart-3)', 'var(--chart-4)', 'var(--chart-5)'];
    return top.map((name, i) => ({
      label: name,
      color: colors[i],
      values: pts.map((p) => (p.containers ? (p.containers.find((c) => c.name === name)?.cpu ?? 0) : null)),
    }));
  });

  // Disk doluluğu: birden fazla bölüm varsa (ör. / ve /home) her biri ayrı
  // çizgi; en dolu 5 bölüm gösterilir. Eski kayıtlarda yalnızca en dolu bölüm var.
  const diskSeries = $derived.by<ChartSeries[]>(() => {
    const peak = new Map<string, number>();
    for (const p of pts) for (const d of p.disks ?? []) peak.set(d.mount, Math.max(peak.get(d.mount) ?? 0, d.pct));
    if (peak.size <= 1) return [{ label: t('servers.detail.charts.usage'), color: 'var(--chart-3)', values: col('disk_pct'), fill: true }];
    const colors = ['var(--chart-1)', 'var(--chart-2)', 'var(--chart-3)', 'var(--chart-4)', 'var(--chart-5)'];
    return [...peak.entries()]
      .sort((a, b) => b[1] - a[1])
      .slice(0, 5)
      .map(([mount], i) => ({
        label: mount,
        color: colors[i],
        values: pts.map((p) => (p.disks ? (p.disks.find((d) => d.mount === mount)?.pct ?? null) : null)),
      }));
  });

  // Anlık değerler ------------------------------------------------------------------------

  const threads = $derived(host?.threads || host?.cores || 0);
  const worstDisk = $derived.by(() => {
    if (!st?.disks?.length) return null;
    return st.disks.reduce((a, b) => (b.total && b.used / b.total > (a.total ? a.used / a.total : -1) ? b : a));
  });
  const temps = $derived((st?.temps ?? []).slice().sort((a, b) => b.c - a.c));
  const tempMax = $derived(view?.temp_max ?? (temps.length ? temps[0].c : null));
  const disks = $derived((st?.disks ?? []).slice().sort((a, b) => collator.compare(a.mount, b.mount)));
  const containers = $derived(st?.containers ?? []);
  const procs = $derived(st?.procs ?? []);
  const firingRules = $derived((detail?.alerts ?? []).filter((r) => r.firing));

  function onAlertsSaved(rules: AlertRule[]) {
    if (detail) detail = { ...detail, alerts: rules };
  }

  // Bildirim kanalları (kanal + seviye) --------------------------------------------------
  let selected = $state<number[]>([]);
  let levels = $state<Record<number, AlertLevel | ''>>({});
  let chSaving = $state(false);
  let chSynced = -1;
  const bindingsOf = (d: ServerDetail): NotificationBinding[] =>
    d.notification_bindings ?? (d.notification_ids ?? []).map((nid) => ({ notification_id: nid, level: '' as const }));
  $effect(() => {
    // Detay ilk geldiğinde (ve kayıttan sonra) seçimi sunucudakiyle eşitle.
    if (detail && chSynced !== detail.id) {
      chSynced = detail.id;
      const b = bindingsOf(detail);
      selected = b.map((x) => x.notification_id);
      levels = Object.fromEntries(b.map((x) => [x.notification_id, x.level]));
    }
  });
  const sig = (b: NotificationBinding[]) =>
    b
      .slice()
      .sort((a, c) => a.notification_id - c.notification_id)
      .map((x) => `${x.notification_id}:${x.level}`)
      .join(',');
  const current = $derived<NotificationBinding[]>(selected.map((nid) => ({ notification_id: nid, level: levels[nid] ?? '' })));
  const chDirty = $derived(!!detail && sig(current) !== sig(bindingsOf(detail)));
  // Kaydedilmemiş kanal seçimi varken sayfadan ayrılırken sorulur.
  onMount(() => guardUnsaved(() => session.canEdit && !chSaving && chDirty));
  function toggleCh(cid: number, on: boolean) {
    selected = on ? [...selected, cid] : selected.filter((x) => x !== cid);
  }
  async function saveChannels() {
    if (!detail) return;
    chSaving = true;
    try {
      await api.putServerNotifications(id, selected, current);
      detail = { ...detail, notification_ids: selected.slice(), notification_bindings: current.slice() };
      toast.success(t('servers.detail.channels.saved'));
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      chSaving = false;
    }
  }

  let renewOpen = $state(false);
  let settingsOpen = $state(false);

  /** Doluluk değerinin rengi: ≥90 kırmızı, ≥80 turuncu. */
  const lvl = (v: number | null) => ({ ok: '', warn: 'c-pending', danger: 'c-down' })[usageLevel(v)];

  const TONE_ICON = { up: 'server', warn: 'alert', down: 'server', muted: 'server' } as const;
  type PageTab = 'overview' | 'inventory' | 'security' | 'checks' | 'timeline';
  // Açılış sekmesi adresten: #/servers/<id>?tab=checks (ör. Pro denetim listesinden gelen bağlantı).
  const TABS: readonly PageTab[] = ['overview', 'inventory', 'security', 'checks', 'timeline'];
  const tabFromHash = new URLSearchParams(location.hash.split('?')[1] ?? '').get('tab') as PageTab | null;
  let pageTab = $state<PageTab>(tabFromHash && TABS.includes(tabFromHash) ? tabFromHash : 'overview');
  const fullText = (d: number) => (d < 1 ? t('servers.detail.disks.fullSoon') : t('servers.detail.disks.fullIn', { d: fmtDays(d) }));
  const smartList = $derived(st?.smart ?? []);
  const upsList = $derived(st?.ups ?? []);
  const upsBad = $derived(upsList.filter((u) => u.on_battery || u.low_battery));
  const smartBad = $derived(smartList.filter((d) => d.state !== 'ok'));
  const raidList = $derived(st?.raid ?? []);
  const thinList = $derived(st?.lvm_thin ?? []);
  const wgList = $derived([...(st?.wireguard ?? [])].sort((a, b) => b.age - a.age));
  const ipmiRank = { nr: 0, cr: 1, nc: 2, ok: 3 } as const;
  const ipmiList = $derived([...(st?.ipmi ?? [])].sort((a, b) => ipmiRank[a.status] - ipmiRank[b.status] || a.name.localeCompare(b.name)));
  const ipmiBad = $derived(ipmiList.filter((s) => s.status !== 'ok'));
  const ipmiCr = $derived(ipmiBad.filter((s) => s.status === 'cr' || s.status === 'nr').length);
  const ipmiVal = (s: { value?: number; unit?: string }) =>
    s.value == null ? '' : `${fmtNum(Math.round(s.value * 100) / 100)}${s.unit ? ' ' + s.unit.replace(/^degrees C$/i, '°C') : ''}`;
  const raidBad = $derived(raidList.filter((a) => a.state === 'degraded' || a.state === 'recovering' || a.state === 'failed'));
  const hasInodes = $derived(disks.some((d) => !!d.inodes));
  const forecastOf = (mount: string) => view?.disk_forecast?.find((f) => f.mount === mount) ?? null;
  const PILL = { up: 'up', warn: 'pending', down: 'down', muted: 'paused' } as const;
</script>

{#if notFound}
  <div class="card empty">
    <h3>{t('servers.detail.notFoundTitle')}</h3>
    <p>{t('servers.detail.notFoundText')}</p>
    <a class="btn primary" href="#/servers">{t('servers.detail.backToList')}</a>
  </div>
{:else if !view}
  {#if loadError}
    <div class="card empty">
      <h3>{t('servers.detail.loadFailed')}</h3>
      <p>{loadError}</p>
      <button class="btn primary" onclick={loadDetail}>{t('common.retry')}</button>
    </div>
  {:else}
    <div class="skeleton" style="height:90px;margin-bottom:20px"></div>
    <div class="skeleton" style="height:300px"></div>
  {/if}
{:else}
  <a class="back" href="#/servers"><Icon name="chevron-left" size={16} /> {t('servers.list.title')}</a>

  <div class="head">
    <div class="title">
      <span class="sicon {tone}" aria-hidden="true"><Icon name={TONE_ICON[tone]} size={22} /></span>
      <div class="tt">
        <h1>{view.name}</h1>
        <div class="hsub">
          <span class="pill {PILL[tone]}">{view.state === 'online' && view.firing?.length ? t('servers.detail.alerting') : STATE_LABELS[view.state]}</span>
          {#if view.in_maintenance}
            <span class="pill maintenance maint-pill" title={t('servers.inMaintenanceHint')}><Icon name="wrench" size={12} /> {t('servers.inMaintenance')}</span>
          {/if}
          {#if view.security?.reboot_required}
            <button class="pill pending maint-pill rb-pill" title={t('servers.security.badgeRebootTitle')} onclick={() => (pageTab = 'security')}><Icon name="rotate-ccw" size={12} /> {t('servers.security.badgeRebootTitle')}</button>
          {/if}
          {#if st?.clock_unsync}
            <span class="pill down maint-pill rb-pill" title={t('servers.detail.clockUnsyncTitle', { ms: Math.round(st.clock_err_ms ?? 0) })}><Icon name="alert-circle" size={12} /> {t('servers.detail.clockUnsync')}</span>
          {/if}
          {#if upsBad.length}
            <button class="pill down maint-pill rb-pill" title={t('servers.detail.upsBadTitle', { list: upsBad.map((u) => u.name).join(', ') })} onclick={() => document.getElementById('ups-card')?.scrollIntoView({ behavior: 'smooth' })}><Icon name="alert-circle" size={12} /> {t('servers.detail.upsBad', { n: upsBad.length })}</button>
          {/if}
          {#if smartBad.length}
            <button class="pill down maint-pill rb-pill" title={t('servers.detail.smartBadTitle', { list: smartBad.map((d) => d.name).join(', ') })} onclick={() => document.getElementById('smart-card')?.scrollIntoView({ behavior: 'smooth' })}><Icon name="alert-circle" size={12} /> {t('servers.detail.smartBad', { n: smartBad.length })}</button>
          {/if}
          {#if raidBad.length}
            <button class="pill down maint-pill rb-pill" title={t('servers.detail.raidBadTitle', { list: raidBad.map((a) => a.name).join(', ') })} onclick={() => document.getElementById('raid-card')?.scrollIntoView({ behavior: 'smooth' })}><Icon name="alert-circle" size={12} /> {t('servers.detail.raidBad', { n: raidBad.length })}</button>
          {/if}
          {#if st?.failed_units?.length}
            <button class="pill down maint-pill rb-pill" title={t('servers.detail.failedUnitsTitle', { list: st.failed_units.join(', ') })} onclick={() => (pageTab = 'timeline')}><Icon name="alert-circle" size={12} /> {t('servers.detail.failedUnits', { n: st.failed_units.length })}</button>
          {/if}
          <UplinkBadge name={view.uplink_name} ip={view.oob_ip} uplink={view.uplink} since={view.uplink_since} ifaceMissing={view.oob_iface_missing} large />
          {#if view.metrics_at}
            <span class="muted small" title={fmtDate(view.metrics_at)}>{t('servers.detail.lastMetric', { ago: fmtRelative(view.metrics_at, now) })}</span>
          {/if}
        </div>
        {#if host}
          <div class="hostline">{[host.hostname, host.platform, host.arch].filter(Boolean).join(' · ')}</div>
        {/if}
      </div>
    </div>
    {#if session.isAdmin}
      <div class="actions">
        <button class="btn" onclick={() => (renewOpen = true)}><Icon name="terminal" size={15} /> {t('servers.detail.installCmd')}</button>
        <button class="btn" onclick={() => (settingsOpen = true)}><Icon name="settings" size={15} /> {t('servers.detail.settings')}</button>
      </div>
    {/if}
  </div>

  {#if view.state === 'offline'}
    <div class="alert error note">
      <Icon name="wifi-off" size={16} />
      <span>
        {view.metrics_at ? t('servers.detail.offlineFor', { d: fmtDuration(now - view.metrics_at) }) : t('servers.detail.offlineLong')}
        {t('servers.detail.offlineHint')}
      </span>
    </div>
  {:else if view.state !== 'online'}
    <div class="alert warning note">
      <Icon name="info" size={16} />
      <span>{inactiveReason(view)}{#if session.isAdmin && view.state !== 'disabled'}{' '}<button class="linkbtn inl" onclick={() => (renewOpen = true)}>{t('servers.list.showCommand')}</button>{/if}</span>
    </div>
  {/if}

  {#if firingRules.length}
    <div class="alert warning note">
      <Icon name="alert" size={16} />
      <span>
        {#each firingRules as r, i (r.id)}
          {#if i > 0}<br />{/if}
          {const parts =
            $derived(thresholdless(r.metric)
              ? tParts('servers.detail.firingOffline')
              : tParts('servers.detail.firingOver', {
                  threshold: fmtMetric(r.metric, r.threshold),
                  avg: r.metric === 'disk_forecast' || r.metric === 'sec_updates_age' ? '' : r.metric === 'disk_fast' ? t('servers.detail.firingWindow', { n: r.minutes }) : r.minutes ? t('servers.detail.firingAvg', { n: r.minutes }) : '',
                }))}
          {#each parts as p, j (j)}{#if p.slot === 'metric'}<b>{metricLabel(r.metric)}{r.mount ? ` (${r.mount})` : ''}</b>{:else}{p.text}{/if}{/each}
          {#if r.fired_at}<span class="muted"> · {fmtRelative(r.fired_at, now)}</span>{/if}
        {/each}
      </span>
    </div>
  {/if}

  <div class="ptabs" {@attach fromAction(tabscroll)} role="tablist" aria-label={t('servers.inventory.pageTabs')}>
    <button role="tab" aria-selected={pageTab === 'overview'} class={{ active: pageTab === 'overview' }} onclick={() => (pageTab = 'overview')}>{t('servers.inventory.tabOverview')}</button>
    <button role="tab" aria-selected={pageTab === 'inventory'} class={{ active: pageTab === 'inventory' }} onclick={() => (pageTab = 'inventory')}>{t('servers.inventory.title')}</button>
    <button role="tab" aria-selected={pageTab === 'security'} class={{ active: pageTab === 'security' }} onclick={() => (pageTab = 'security')}>{t('servers.security.tab')}</button>
    <button role="tab" aria-selected={pageTab === 'checks'} class={{ active: pageTab === 'checks' }} onclick={() => (pageTab = 'checks')}>{t('servers.checks.tab')}</button>
    <button role="tab" aria-selected={pageTab === 'timeline'} class={{ active: pageTab === 'timeline' }} onclick={() => (pageTab = 'timeline')}>{t('servers.timeline.title')}</button>
  </div>

  {#if pageTab === 'inventory'}
    <ServerInventory {id} disks={st?.disks ?? []} />
  {:else if pageTab === 'security'}
    <ServerSecurity {id} />
  {:else if pageTab === 'checks'}
    <ServerChecks {id} />
  {:else if pageTab === 'timeline'}
    <ServerTimeline {id} />
  {:else}
  {#if st}
    <div class={["tiles", { dimmed: view.state === 'offline' }]}>
      <div class={["card tile", { fire: view.firing?.some((m) => m === 'cpu' || m === 'iowait' || m === 'steal' || m === 'psi_io') }]}>
        <div class="label"><Icon name="cpu" size={13} /> {metricLabel('cpu')}</div>
        <div class="value {lvl(st.cpu)}">{fmtPctInt(st.cpu)}</div>
        <UsageBar value={st.cpu} bare />
        <div class="sub">{threads ? t('servers.detail.threads', { count: threads }) : ' '}</div>
        {#if st.iowait_pct != null && st.steal_pct != null}<div class="sub">{t('servers.detail.cpuSplit', { io: fmtPctInt(st.iowait_pct), steal: fmtPctInt(st.steal_pct) })}</div>{/if}
        {#if st.psi_cpu != null || st.psi_io != null}<div class="sub" title={t('servers.detail.psiTitle')}>{t('servers.detail.psiCpuIo', { cpu: st.psi_cpu != null ? fmtPctInt(st.psi_cpu) : '-', io: st.psi_io != null ? fmtPctInt(st.psi_io) : '-' })}</div>{/if}
      </div>
      <div class={["card tile", { fire: view.firing?.some((m) => m === 'mem' || m === 'psi_mem' || m === 'swap_io') }]}>
        <div class="label"><Icon name="memory" size={13} /> {metricLabel('mem')}</div>
        <div class="value {lvl(memPct(st))}">{fmtPctInt(memPct(st))}</div>
        <UsageBar value={memPct(st)} bare />
        <div class="sub">{fmtBytes(st.mem_used)} / {fmtBytes(st.mem_total)}{st.swap_total ? t('servers.detail.swapPart', { pct: fmtPctInt(swapPct(st)) }) : ''}</div>
        {#if st.psi_mem != null}<div class="sub" title={t('servers.detail.psiTitle')}>{t('servers.detail.psiMem', { v: fmtPctInt(st.psi_mem) })}</div>{/if}
        {#if (st.swap_in_ps ?? 0) >= 1 || (st.swap_out_ps ?? 0) >= 1}<div class="sub c-pending" title={t('servers.detail.swapIOTitle')}>{t('servers.detail.swapIO', { i: Math.round(st.swap_in_ps ?? 0).toLocaleString(intlLocale()), o: Math.round(st.swap_out_ps ?? 0).toLocaleString(intlLocale()) })}</div>{/if}
      </div>
      <div class={["card tile", { fire: view.firing?.some((m) => m === 'disk' || m === 'disk_busy' || m === 'disk_await') }]}>
        <div class="label"><Icon name="database" size={13} /> {metricLabel('disk')}</div>
        <div class="value {lvl(diskPct(st))}">{fmtPctInt(diskPct(st))}</div>
        <UsageBar value={diskPct(st)} bare />
        <div class="sub">{worstDisk ? t('servers.detail.diskFree', { mount: worstDisk.mount, free: fmtBytes(worstDisk.total - worstDisk.used) }) : '—'}</div>
        {#if st.disk_busy_pct != null}<div class={["sub", { "c-pending": st.disk_busy_pct >= 50 || (st.disk_await_ms ?? 0) >= 50 }]} title={t('servers.detail.diskBusyTitle')}>{t('servers.detail.diskBusy', { v: fmtPctInt(st.disk_busy_pct), dev: st.disk_busy_dev ?? '', ms: fmtDec(st.disk_await_ms ?? 0, 1) })}</div>{/if}
      </div>
      <div class={["card tile", { fire: view.firing?.some((m) => m === 'load' || m === 'fd') }]}>
        <div class="label"><Icon name="activity" size={13} /> {metricLabel('load')}</div>
        <div class="value">{fmtDec(st.load1, 2)}</div>
        <div class="sub">{t('servers.detail.load515', { a: fmtDec(st.load5, 2), b: fmtDec(st.load15, 2) })}</div>
        <div class="sub">{threads ? t('servers.detail.perCore', { v: fmtDec(st.load1 / threads, 2) }) : ''}</div>
        {#if st.fd_pct != null}<div class="sub" title={t('servers.detail.fdTitle', { n: (st.fd_used ?? 0).toLocaleString(intlLocale()) })}>{t('servers.detail.fd', { v: fmtPctInt(st.fd_pct) })}</div>{/if}
      </div>
      <div class={["card tile", { fire: view.firing?.some((m) => m === 'net' || m === 'conntrack' || m === 'tcp_retrans' || m === 'tcp_estab' || m === 'tcp_timewait' || m === 'net_err' || m === 'net_drop') }]}>
        <div class="label"><Icon name="arrows-lr" size={13} /> {metricLabel('net')}</div>
        <div class="value net"><span><Icon name="arrow-down" size={14} />{fmtRate(st.net_rx_bps)}</span></div>
        <div class="sub"><Icon name="arrow-up" size={12} /> {t('servers.detail.netOut', { rate: fmtRate(st.net_tx_bps) })}</div>
        {#if st.conntrack_pct != null || st.tcp_retrans_pct != null}
          <div class="sub" title={st.conntrack != null ? t('servers.detail.conntrackTitle', { n: fmtNum(st.conntrack) }) : undefined}>
            {[st.conntrack_pct != null ? t('servers.detail.conntrack', { v: fmtPctInt(st.conntrack_pct) }) : '', st.tcp_retrans_pct != null ? t('servers.detail.retrans', { v: fmtPct(st.tcp_retrans_pct) }) : ''].filter(Boolean).join(', ')}
          </div>
        {/if}
        {#if st.tcp_estab != null && st.tcp_timewait != null}
          <div class="sub">{t('servers.detail.tcpStates', { e: fmtNum(st.tcp_estab), w: fmtNum(st.tcp_timewait) })}</div>
        {/if}
        {#if (st.net_err_ps ?? 0) > 0 || (st.net_drop_ps ?? 0) > 0}
          <div class="sub c-pending">{t('servers.detail.netErr', { e: fmtDec(st.net_err_ps ?? 0, 1), d: fmtDec(st.net_drop_ps ?? 0, 1) })}</div>
        {/if}
      </div>
      {#if tempMax !== null}
        <div class={["card tile", { fire: view.firing?.includes('temp') }]}>
          <div class="label"><Icon name="zap" size={13} /> {metricLabel('temp')}</div>
          <div class={["value", { "c-pending": tempMax >= 80, "c-down": tempMax >= 90 }]}>{fmtTemp(tempMax)}</div>
          <div class="sub">{temps.length ? t('servers.detail.hottest', { name: temps[0].name }) : t('servers.detail.hottestSensor')}</div>
          {#if temps.length > 1}<div class="sub">{t('servers.detail.sensors', { count: temps.length })}</div>{/if}
        </div>
      {/if}
    </div>
  {/if}

  {#if host}
    <section class="card facts-card">
      <dl class="facts">
        {#if host.hostname}<div><dt>{t('servers.detail.facts.hostname')}</dt><dd class="mono">{host.hostname}</dd></div>{/if}
        {#if host.platform || host.os}<div><dt>{t('servers.detail.facts.os')}</dt><dd>{host.platform || host.os}</dd></div>{/if}
        {#if host.kernel}<div><dt>{t('servers.detail.facts.kernel')}</dt><dd class="mono">{host.kernel}</dd></div>{/if}
        {#if host.arch}<div><dt>{t('servers.detail.facts.arch')}</dt><dd>{host.arch}</dd></div>{/if}
        {#if host.cpu_model}<div><dt>{t('servers.detail.facts.cpu')}</dt><dd>{host.cpu_model}</dd></div>{/if}
        {#if host.cores || host.threads}<div><dt>{t('servers.detail.facts.coresThreads')}</dt><dd>{host.cores || '—'} / {host.threads || '—'}</dd></div>{/if}
        {#if host.mem_total}<div><dt>{metricLabel('mem')}</dt><dd>{fmtBytes(host.mem_total)}</dd></div>{/if}
        <div><dt>{t('servers.detail.facts.uptime')}</dt><dd>{fmtUptime(st?.uptime ?? (host.boot_time ? now - host.boot_time : 0))}</dd></div>
        {#if view.version}<div><dt>{t('servers.detail.facts.agentVersion')}</dt><dd><AgentVersion id={view.id} version={view.version} update={view.update} onchange={loadDetail} /></dd></div>{/if}
        <div><dt>{t('servers.detail.facts.lastMetric')}</dt><dd title={view.metrics_at ? fmtDate(view.metrics_at) : ''}>{fmtRelative(view.metrics_at, now)}{view.interval ? t('servers.detail.facts.every', { n: view.interval }) : ''}</dd></div>
      </dl>
    </section>
  {/if}

  <!-- Grafikler -->
  <div class="chart-head">
    <h2 class="sect-title">{t('servers.detail.history')}</h2>
    <div class="tabs" role="tablist" aria-label={t('servers.detail.rangeLabel')}>
      {#each RANGES as r (r.key)}
        <button role="tab" aria-selected={range === r.key} class={{ active: range === r.key }} onclick={() => (range = r.key)}>{t(`servers.detail.ranges.${r.key}`)}</button>
      {/each}
    </div>
  </div>

  {#if statsError && !stats}
    <div class="alert error block">{statsError} <button class="linkbtn" onclick={() => loadStats(range)}>{t('common.retry')}</button></div>
  {:else if !stats}
    <div class="charts">
      {#each Array(4) as _, i (i)}<div class="skeleton" style="height:250px"></div>{/each}
    </div>
  {:else if pts.length === 0}
    <div class={["card nopts", { loading: statsLoading }]}>
      <Icon name="activity" size={22} />
      <span>{view.metrics_at ? t('servers.detail.noPtsRange') : t('servers.detail.noPtsYet')}</span>
    </div>
  {:else}
    <div class={["charts", { loading: statsLoading }]}>
      <section class="card ch">
        <div class="ch-h"><h3>{metricLabel('cpu')}</h3><span class="ch-u">%</span></div>
        <LineChart
          label={t('servers.detail.charts.cpuUsage')}
          {times}
          from={chartFrom}
          to={chartTo}
          interval={chartInterval}
          series={cpuSeries}
          band={cpuBand}
          max={100}
          format={pctFmt}
          axisFormat={fmtPctInt}
        />
      </section>
      <section class="card ch">
        <div class="ch-h"><h3>{t('servers.detail.charts.mem')}</h3><span class="ch-u">{memTop ? t('servers.detail.charts.memTotal', { v: fmtBytes(memTop) }) : ''}</span></div>
        <LineChart label={t('servers.detail.charts.memUsage')} {times} from={chartFrom} to={chartTo} interval={chartInterval} series={memSeries} max={memTop} bytes format={fmtBytes} />
      </section>
      <section class="card ch">
        <div class="ch-h"><h3>{metricLabel('net')}</h3><span class="ch-u">{t('servers.detail.charts.bytesPerSec')}</span></div>
        <LineChart
          label={t('servers.detail.charts.netTraffic')}
          {times}
          from={chartFrom}
          to={chartTo}
          interval={chartInterval}
          series={[
            { label: t('servers.list.netIn'), color: 'var(--chart-1)', values: col('net_rx_bps'), fill: true },
            { label: t('servers.list.netOut'), color: 'var(--chart-3)', values: col('net_tx_bps') },
          ]}
          bytes
          format={fmtRate}
          axisFormat={fmtBytes}
        />
      </section>
      <section class="card ch">
        <div class="ch-h"><h3>{t('servers.detail.charts.diskIo')}</h3><span class="ch-u">{t('servers.detail.charts.bytesPerSec')}</span></div>
        <LineChart
          label={t('servers.detail.charts.diskIoLabel')}
          {times}
          from={chartFrom}
          to={chartTo}
          interval={chartInterval}
          series={[
            { label: t('servers.detail.charts.read'), color: 'var(--chart-1)', values: col('disk_read_bps'), fill: true },
            { label: t('servers.detail.charts.write'), color: 'var(--chart-2)', values: col('disk_write_bps') },
          ]}
          bytes
          format={fmtRate}
          axisFormat={fmtBytes}
        />
      </section>
      <section class="card ch">
        <div class="ch-h"><h3>{metricLabel('load')}</h3><span class="ch-u">{threads ? t('servers.detail.threads', { count: threads }) : ''}</span></div>
        <LineChart
          label={t('servers.detail.charts.systemLoad')}
          {times}
          from={chartFrom}
          to={chartTo}
          interval={chartInterval}
          series={[
            { label: t('servers.detail.charts.load1'), color: 'var(--chart-1)', values: col('load1') },
            { label: t('servers.detail.charts.load5'), color: 'var(--chart-3)', values: col('load5') },
            { label: t('servers.detail.charts.load15'), color: 'var(--chart-4)', values: col('load15') },
          ]}
          minTop={1}
          format={(v) => fmtDec(v, 2)}
          axisFormat={(v) => fmtDec(v, v % 1 === 0 ? 0 : 1)}
        />
      </section>
      <section class="card ch">
        <div class="ch-h">
          <h3>{t('servers.detail.charts.diskUsage')}</h3>
          <span class="ch-u">{diskSeries.length > 1 ? t('servers.detail.charts.perMount') : t('servers.detail.charts.fullestMount')}</span>
        </div>
        <LineChart
          label={t('servers.detail.charts.diskUsage')}
          {times}
          from={chartFrom}
          to={chartTo}
          interval={chartInterval}
          series={diskSeries}
          max={100}
          format={pctFmt}
          axisFormat={fmtPctInt}
        />
      </section>
      {#if hasTemp}
        <section class="card ch">
          <div class="ch-h"><h3>{metricLabel('temp')}</h3><span class="ch-u">{t('servers.detail.charts.hottestSensor')}</span></div>
          <LineChart
            label={metricLabel('temp')}
            {times}
            from={chartFrom}
            to={chartTo}
            interval={chartInterval}
            series={[{ label: metricLabel('temp'), color: 'var(--chart-2)', values: col('temp') }]}
            minTop={50}
            format={fmtTemp}
            axisFormat={(v) => `${v}°`}
          />
        </section>
      {/if}
    </div>
  {/if}

  <ServerTraffic {id} />

  {#if disks.length}
    <section class="card block">
      <h2 class="card-title">{t('servers.detail.disks.title')}</h2>
      <table class="table responsive disks">
        <thead>
          <tr>
            <th>{t('servers.detail.disks.mount')}</th>
            <th>{t('servers.detail.disks.device')}</th>
            <th class="w-bar">{t('servers.detail.disks.usage')}</th>
            <th>{t('servers.detail.disks.free')}</th>
            {#if hasInodes}<th>{t('servers.detail.disks.inode')}</th>{/if}
            <th>{t('servers.detail.disks.forecast')}</th>
          </tr>
        </thead>
        <tbody>
          {#each disks as d (d.mount)}
            <tr>
              <td data-label={t('servers.detail.disks.mount')} class="mono strong">{d.mount}{#if d.ro}<span class="pill down ro-pill" title={t('servers.detail.disks.readOnlyTitle')}>{t('servers.detail.disks.readOnly')}</span>{/if}</td>
              <td data-label={t('servers.detail.disks.device')} class="muted small">{d.device}{d.fs ? ` · ${d.fs}` : ''}</td>
              <td data-label={t('servers.detail.disks.usage')} class="w-bar">
                <UsageBar value={d.total ? (100 * d.used) / d.total : null} detail="{fmtBytes(d.used)} / {fmtBytes(d.total)}" />
              </td>
              <td data-label={t('servers.detail.disks.free')} class="nowrap">{fmtBytes(d.total - d.used)}</td>
              {#if hasInodes}
                <td data-label={t('servers.detail.disks.inode')} class="nowrap">
                  {#if d.inodes}
                    {const ip = $derived((100 * (d.inodes_used ?? 0)) / d.inodes)}
                    <span class={{ "c-down": ip >= 90, "c-pending": ip >= 80 && ip < 90 }} title={t('servers.detail.disks.inodeTitle', { u: fmtNum(d.inodes_used ?? 0), t: fmtNum(d.inodes) })}>{fmtPctInt(ip)}</span>
                  {:else}
                    <span class="muted">-</span>
                  {/if}
                </td>
              {/if}
              <td data-label={t('servers.detail.disks.forecast')} class="fc">
                {#if forecastOf(d.mount)?.status === 'growing' && forecastOf(d.mount)?.days != null}
                  {const fc = $derived(forecastOf(d.mount)!)}
                  <span class={["nowrap", { "c-down": fc.days! <= 7, "c-pending": fc.days! > 7 && fc.days! <= 30 }]}>{fullText(fc.days!)}</span>
                  <span class="muted small nowrap">{t('servers.detail.disks.perDay', { v: fmtBytes(fc.per_day) })}</span>
                {:else}
                  <span class="muted small">{forecastOf(d.mount)?.status === 'flat' ? t('servers.detail.disks.stable') : t('servers.detail.disks.learning')}</span>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </section>
  {/if}

  {#if upsList.length}
    <section class="card block" id="ups-card">
      <h2 class="card-title">{t('servers.detail.ups.title')}</h2>
      <table class="table responsive">
        <thead>
          <tr>
            <th>{t('servers.detail.ups.name')}</th>
            <th>{t('servers.detail.ups.model')}</th>
            <th>{t('servers.detail.ups.state')}</th>
            <th class="num">{t('servers.detail.ups.charge')}</th>
            <th class="num">{t('servers.detail.ups.runtime')}</th>
            <th class="num">{t('servers.detail.ups.load')}</th>
          </tr>
        </thead>
        <tbody>
          {#each upsList as u (u.source + u.name)}
            <tr>
              <td data-label={t('servers.detail.ups.name')} class="mono strong">{u.name}</td>
              <td data-label={t('servers.detail.ups.model')} class="muted small">{u.model || ''}</td>
              <td data-label={t('servers.detail.ups.state')} class={["nowrap", { "c-down": u.low_battery, "c-pending": u.on_battery && !u.low_battery }]} title={u.status || ''}>{t(`servers.detail.ups.states.${u.low_battery ? 'low' : u.on_battery ? 'battery' : 'online'}`)}</td>
              <td data-label={t('servers.detail.ups.charge')} class="num nowrap">{u.charge != null ? fmtPctInt(u.charge) : ''}</td>
              <td data-label={t('servers.detail.ups.runtime')} class="num nowrap">{u.runtime_min != null ? t('servers.detail.ups.min', { n: Math.round(u.runtime_min) }) : ''}</td>
              <td data-label={t('servers.detail.ups.load')} class="num nowrap">{u.load != null ? fmtPctInt(u.load) : ''}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </section>
  {/if}

  {#if smartList.length}
    <section class="card block" id="smart-card">
      <h2 class="card-title">{t('servers.detail.smart.title')}</h2>
      <table class="table responsive">
        <thead>
          <tr>
            <th>{t('servers.detail.smart.name')}</th>
            <th>{t('servers.detail.smart.model')}</th>
            <th>{t('servers.detail.smart.state')}</th>
            <th class="num">{t('servers.detail.smart.temp')}</th>
            <th>{t('servers.detail.smart.detail')}</th>
          </tr>
        </thead>
        <tbody>
          {#each smartList as d (d.name)}
            <tr>
              <td data-label={t('servers.detail.smart.name')} class="mono strong">{d.name}</td>
              <td data-label={t('servers.detail.smart.model')} class="muted small">{d.model || ''}</td>
              <td data-label={t('servers.detail.smart.state')} class={["nowrap", { "c-down": d.state === 'failed', "c-pending": d.state === 'warning' }]}>{t(`servers.detail.smart.states.${d.state}`)}</td>
              <td data-label={t('servers.detail.smart.temp')} class="num nowrap">{d.temp_c != null ? `${Math.round(d.temp_c)} °C` : ''}</td>
              <td data-label={t('servers.detail.smart.detail')} class="mono small">{d.detail || ''}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </section>
  {/if}

  {#if raidList.length}
    <section class="card block" id="raid-card">
      <h2 class="card-title">{t('servers.detail.raid.title')}</h2>
      <table class="table responsive">
        <thead>
          <tr>
            <th>{t('servers.detail.raid.name')}</th>
            <th>{t('servers.detail.raid.kind')}</th>
            <th>{t('servers.detail.raid.state')}</th>
            <th>{t('servers.detail.raid.detail')}</th>
          </tr>
        </thead>
        <tbody>
          {#each raidList as a (a.kind + '/' + a.name)}
            <tr>
              <td data-label={t('servers.detail.raid.name')} class="mono strong">{a.name}</td>
              <td data-label={t('servers.detail.raid.kind')} class="muted small">{a.kind === 'zfs' ? 'ZFS' : 'md'}</td>
              <td data-label={t('servers.detail.raid.state')} class={["nowrap", { "c-down": a.state === 'degraded' || a.state === 'recovering' || a.state === 'failed', "c-pending": a.state === 'resync' }]}>{t(`servers.detail.raid.states.${a.state}`)}</td>
              <td data-label={t('servers.detail.raid.detail')} class="mono small">{a.detail || ''}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </section>
  {/if}

  {#snippet ipmiTable(list: typeof ipmiList)}
    <table class="table responsive">
      <thead>
        <tr>
          <th>{t('servers.detail.ipmi.name')}</th>
          <th>{t('servers.detail.ipmi.value')}</th>
          <th>{t('servers.detail.ipmi.status')}</th>
        </tr>
      </thead>
      <tbody>
        {#each list as s (s.name)}
          <tr>
            <td data-label={t('servers.detail.ipmi.name')} class="mono strong">{s.name}</td>
            <td data-label={t('servers.detail.ipmi.value')} class="nowrap">{ipmiVal(s)}</td>
            <td data-label={t('servers.detail.ipmi.status')} class={["nowrap", { "c-down": s.status === 'cr' || s.status === 'nr', "c-pending": s.status === 'nc' }]}>{t(`servers.detail.ipmi.st.${s.status}`)}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/snippet}
  {#if ipmiList.length}
    <section class="card block" id="ipmi-card">
      <h2 class="card-title">{t('servers.detail.ipmi.title')}</h2>
      {#if ipmiBad.length}
        <p class="muted">{t('servers.detail.ipmi.summary', { n: ipmiList.length, cr: ipmiCr, nc: ipmiBad.length - ipmiCr })}</p>
        {@render ipmiTable(ipmiBad)}
      {:else}
        <p class="muted">{t('servers.detail.ipmi.allOk', { n: ipmiList.length })}</p>
      {/if}
      <details class="acc ipmi-all">
        <summary>{t('servers.detail.ipmi.all')}</summary>
        {@render ipmiTable(ipmiList)}
      </details>
    </section>
  {/if}

  {#if wgList.length}
    <section class="card block" id="wg-card">
      <h2 class="card-title">{t('servers.detail.wg.title')}</h2>
      <table class="table responsive">
        <thead>
          <tr>
            <th>{t('servers.detail.wg.peer')}</th>
            <th>{t('servers.detail.wg.allowed')}</th>
            <th>{t('servers.detail.wg.handshake')}</th>
            <th>{t('servers.detail.wg.traffic')}</th>
          </tr>
        </thead>
        <tbody>
          {#each wgList as p (p.iface + '/' + p.peer)}
            <tr>
              <td data-label={t('servers.detail.wg.peer')} class="mono strong">{p.iface}/{p.peer}</td>
              <td data-label={t('servers.detail.wg.allowed')} class="mono small">{p.allowed ?? ''}</td>
              <td data-label={t('servers.detail.wg.handshake')} class={["nowrap", { "c-pending": !p.never && p.age >= 600 }]}>{p.never ? t('servers.detail.wg.never') : t('servers.detail.wg.ago', { d: fmtDuration(p.age) })}</td>
              <td data-label={t('servers.detail.wg.traffic')} class="nowrap">{fmtBytes(p.rx ?? 0)} / {fmtBytes(p.tx ?? 0)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </section>
  {/if}

  {#if thinList.length}
    <section class="card block" id="thin-card">
      <h2 class="card-title">{t('servers.detail.thin.title')}</h2>
      <table class="table responsive">
        <thead>
          <tr>
            <th>{t('servers.detail.thin.name')}</th>
            <th>{t('servers.detail.thin.size')}</th>
            <th>{t('servers.detail.thin.data')}</th>
            <th>{t('servers.detail.thin.meta')}</th>
          </tr>
        </thead>
        <tbody>
          {#each thinList as p (p.name)}
            <tr>
              <td data-label={t('servers.detail.thin.name')} class="mono strong">{p.name}</td>
              <td data-label={t('servers.detail.thin.size')} class="nowrap">{p.size ? fmtBytes(p.size) : ''}</td>
              <td data-label={t('servers.detail.thin.data')} class={["nowrap", { "c-down": p.data >= 90, "c-pending": p.data >= 80 && p.data < 90 }]}>{fmtPctInt(p.data)}</td>
              <td data-label={t('servers.detail.thin.meta')} class={["nowrap", { "c-down": p.meta >= 90, "c-pending": p.meta >= 80 && p.meta < 90 }]}>{fmtPctInt(p.meta)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </section>
  {/if}

  {#if containers.length || view.container_count}
    <section class="card block">
      <div class="sec-h">
        <h2 class="card-title">{t('servers.detail.containers.title')}</h2>
        <span class="muted small">{t('servers.detail.containers.running', { count: containers.length || view.container_count })}</span>
      </div>
      {#if topContainers.length}
        <div class="top5">
          <div class="ch-h"><h3>{t('servers.detail.containers.top5')}</h3><span class="ch-u">%</span></div>
          <LineChart
            label={t('servers.detail.containers.top5Label')}
            {times}
            from={chartFrom}
            to={chartTo}
            interval={chartInterval}
            series={topContainers}
            minTop={5}
            format={pctFmt}
            axisFormat={fmtPctInt}
            height={180}
          />
        </div>
      {/if}
      {#if containers.length}
        <ContainerTable {containers} />
      {/if}
    </section>
  {:else if host && !host.docker && view.state === 'online'}
    <p class="help block">{t('servers.detail.containers.noDocker')}</p>
  {/if}

  {#if procs.length}
    <section class="card block">
      <div class="sec-h">
        <h2 class="card-title">{t('servers.detail.procs.title')}</h2>
        <span class="muted small">{t('servers.detail.procs.hint')}</span>
      </div>
      <ProcTable {procs} />
    </section>
  {/if}

  <div class="two">
    <section class="card block">
      <h2 class="card-title">{t('servers.detail.alertRules')}</h2>
      {#if detail}
        <AlertRulesEditor
          serverId={id}
          rules={(detail.alerts ?? []).filter((r) => !(isWindows && (r.metric === 'iowait' || r.metric === 'steal' || r.metric === 'inode' || r.metric === 'zombies' || r.metric === 'raid' || r.metric === 'smart' || r.metric === 'lvm_thin' || r.metric === 'ipmi' || r.metric === 'wg_peer' || r.metric === 'conntrack' || r.metric === 'tcp_retrans' || r.metric === 'tcp_estab' || r.metric === 'tcp_timewait' || r.metric === 'psi_mem' || r.metric === 'psi_io' || r.metric === 'fd' || r.metric === 'swap_io' || r.metric === 'disk_busy' || r.metric === 'disk_await')))}
          windows={isWindows}
          canEdit={session.canEdit}
          mounts={(detail.latest?.disks ?? []).map((d) => d.mount)}
          containers={(detail.latest?.containers ?? []).map((c) => c.name)}
          onsaved={onAlertsSaved}
        />
      {:else}
        <div class="skeleton" style="height:120px"></div>
      {/if}
    </section>

    {#if session.canEdit}
      <section class="card block">
        <h2 class="card-title">{t('servers.detail.channels.title')}</h2>
        <p class="help intro">{t('servers.detail.channels.intro')}</p>
        {#if channels === null}
          <div class="skeleton" style="height:80px"></div>
        {:else if channels.length === 0}
          <p class="muted small nomargin">
            {#each tParts('servers.detail.channels.none') as p, i (i)}{#if p.slot === 'link'}<a href="#/notifications">{t('servers.detail.channels.addLink')}</a>{:else}{p.text}{/if}{/each}
          </p>
        {:else}
          <div class="chs">
            {#each channels as c (c.id)}
              <div class="ch-row">
                <label class="check ch-item">
                  <input type="checkbox" checked={selected.includes(c.id)} onchange={(e) => toggleCh(c.id, (e.currentTarget as HTMLInputElement).checked)} />
                  <span>
                    {c.name}
                    <small>{NOTIFY_LABELS[c.type] ?? c.type}{c.active ? '' : t('servers.detail.channels.off')}</small>
                  </span>
                </label>
                {#if selected.includes(c.id)}
                  <select class="input lvl" aria-label={t('servers.detail.channels.levelAria', { name: c.name })} bind:value={levels[c.id]}>
                    <option value="">{t('servers.levels.all')}</option>
                    <option value="warning">{t('servers.levels.warning')}</option>
                    <option value="critical">{t('servers.levels.critical')}</option>
                  </select>
                {/if}
              </div>
            {/each}
          </div>
          <p class="help lvl-help">{t('servers.detail.channels.levelHelp')}</p>
          <div class="bar">
            <a class="small" href="#/notifications">{t('servers.detail.channels.manage')}</a>
            <div class="spacer"></div>
            <button type="button" class="btn sm primary" onclick={saveChannels} disabled={!chDirty || chSaving}>
              {#if chSaving}<span class="spinner"></span>{/if} {t('common.save')}
            </button>
          </div>
        {/if}
      </section>
    {/if}
  </div>

  {#if incidents}
    <section class="card block">
      <h2 class="card-title">{t('incidents.serverCard.title')}</h2>
      <IncidentTable {incidents} {now} serverBadge={false} emptyText={t('incidents.serverCard.empty')} />
    </section>
  {/if}

  {#if !incidents || legacyEvents.length > 0}
  <section class="card block">
    <h2 class="card-title">{incidents ? t('incidents.serverCard.legacy') : t('servers.detail.events.title')}</h2>
    {#if incidents}<p class="muted small legacy">{t('incidents.serverCard.legacyHint')}</p>{/if}
    {#if (incidents ? legacyEvents : events).length === 0}
      <p class="muted nomargin">{t('servers.detail.events.none')}</p>
    {:else}
      <ul class="evs">
        {#each incidents ? legacyEvents : events as ev (ev.id)}
          <li class={{ open: !ev.ended_at }}>
            <span class="edot" aria-hidden="true"></span>
            <span class="e1">
              <b>{metricLabel(ev.metric)}{ev.mount ? ` (${ev.mount})` : ''}</b>
              {#if ev.metric === 'offline'}
                <span class="text-2">{t('servers.detail.events.noData')}</span>
              {:else if ev.metric === 'reboot'}
                <span class="text-2">{t('servers.detail.events.rebooted')}{ev.value ? ` · ${t('servers.detail.events.bootAt', { time: fmtDate(ev.value) })}` : ''}</span>
              {:else if ev.metric === 'container'}
                <span class="text-2">{t('servers.detail.events.containerDown')}</span>
              {:else}
                {fmtMetric(ev.metric, ev.value)} <span class="muted">{t('servers.detail.events.threshold', { v: fmtMetric(ev.metric, ev.threshold) })}</span>
              {/if}
            </span>
            <span class="e2">
              <span title={t('servers.detail.events.started')}>{fmtDate(ev.started_at)}</span>
              {#if ev.metric === 'reboot'}
                <!-- anlık kayıt: süre yok -->
              {:else if ev.ended_at}
                <span class="muted">{t('servers.detail.events.lasted', { d: fmtDuration(ev.ended_at - ev.started_at) })}</span>
              {:else}
                <span class="c-pending">{t('servers.detail.events.ongoing', { d: fmtDuration(now - ev.started_at) })}</span>
              {/if}
            </span>
          </li>
        {/each}
      </ul>
    {/if}
  </section>
  {/if}
  {/if}

  {#if session.isAdmin}
    <ServerSetupModal bind:open={renewOpen} renew={view} />
    <ServerSettingsModal bind:open={settingsOpen} server={view} onsaved={loadDetail} />
  {/if}
{/if}

<style>
  .fc span {
    display: block;
  }
  .ptabs {
    display: flex;
    gap: 2px;
    overflow-x: auto; /* dar ekranda sekmeler kendi içinde kayar, sayfa taşmaz */
    scrollbar-width: none;
    margin-bottom: 18px;
    border-bottom: 1px solid var(--border);
  }
  .ptabs::-webkit-scrollbar {
    display: none;
  }
  .ptabs button {
    flex: none;
    white-space: nowrap;
    min-height: 44px;
    padding: 0 14px;
    margin-bottom: -1px;
    background: none;
    border: none;
    border-bottom: 2px solid transparent;
    color: var(--text-2);
    font: inherit;
    font-size: 0.9rem;
    font-weight: 600;
    cursor: pointer;
  }
  .ptabs button:hover {
    color: var(--text);
  }
  .ptabs button.active {
    color: var(--text);
    border-bottom-color: var(--accent);
  }
  .legacy {
    margin: -6px 0 10px;
  }
  .head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 16px;
    flex-wrap: wrap;
    margin-bottom: 18px;
  }
  .title {
    display: flex;
    align-items: center;
    gap: 14px;
    min-width: 0;
    flex: 1 1 360px;
  }
  .tt {
    min-width: 0;
  }
  h1 {
    word-break: break-word;
  }
  .hsub {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
    margin-top: 6px;
  }
  .hsub .pill {
    height: 24px;
    font-size: 0.8rem;
  }
  .hostline {
    margin-top: 4px;
    font-size: 0.85rem;
    color: var(--text-2);
    word-break: break-word;
  }
  .sicon {
    width: 46px;
    height: 46px;
    border-radius: 13px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    background: var(--paused-soft);
    color: var(--paused-text);
  }
  .sicon.up {
    background: var(--up-soft);
    color: var(--up);
  }
  .sicon.warn {
    background: var(--pending-soft);
    color: var(--pending);
  }
  .sicon.down {
    background: var(--down-soft);
    color: var(--down-text-2);
  }
  .actions {
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
  }
  .note {
    display: flex;
    align-items: flex-start;
    gap: 9px;
    margin-bottom: 16px;
  }
  .note :global(svg) {
    flex-shrink: 0;
    margin-top: 2px;
  }
  .inl {
    color: inherit;
    text-decoration: underline;
    font-weight: 600;
  }

  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
    gap: 14px;
    margin-bottom: 26px;
  }
  .tiles.dimmed .tile {
    opacity: 0.6;
  }
  .tile {
    display: flex;
    flex-direction: column;
    gap: 6px;
    min-width: 0;
    padding: 16px;
  }
  .tile.fire {
    border-color: var(--pending-border);
    box-shadow: inset 0 0 0 1px var(--pending-border);
  }
  .label {
    display: flex;
    align-items: center;
    gap: 5px;
    font-size: 0.75rem;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--muted);
  }
  .value {
    font-size: 1.45rem;
    font-weight: 700;
    line-height: 1.2;
    font-variant-numeric: tabular-nums;
  }
  .value.net {
    font-size: 1.15rem;
    padding: 3px 0 1px;
  }
  .value.net span {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
  .value.net :global(svg) {
    color: var(--muted);
  }
  .sub {
    font-size: 0.8rem;
    color: var(--text-2);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    min-height: 1.2em;
  }
  .sub :global(svg) {
    vertical-align: -1px;
    color: var(--muted);
  }

  .chart-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
    margin-bottom: 12px;
  }
  .sect-title {
    font-size: 1.15rem;
  }
  .tabs {
    display: inline-flex;
    background: var(--input);
    border: 1px solid var(--border);
    border-radius: 9px;
    padding: 3px;
  }
  .tabs button {
    background: none;
    border: none;
    color: var(--text-2);
    font: inherit;
    font-size: 0.83rem;
    font-weight: 600;
    padding: 5px 14px;
    border-radius: 6px;
    cursor: pointer;
    white-space: nowrap;
  }
  .tabs button.active {
    background: var(--card-2);
    color: var(--text);
  }
  .tabs button:focus-visible {
    outline-offset: -2px;
  }
  .charts {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 14px;
    margin-bottom: 16px;
    transition: opacity 0.15s;
  }
  .charts.loading {
    opacity: 0.55;
  }
  .nopts {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 10px;
    padding: 36px 20px;
    margin-bottom: 16px;
    color: var(--muted);
    text-align: center;
  }
  .nopts.loading {
    opacity: 0.55;
  }
  .ch {
    padding: 16px 16px 12px;
    min-width: 0;
  }
  .ch-h {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
    margin-bottom: 8px;
  }
  .ch-h h3 {
    font-size: 0.95rem;
  }
  .ch-u {
    font-size: 0.76rem;
    color: var(--muted);
    white-space: nowrap;
  }
  .block {
    margin-bottom: 16px;
  }
  .sec-h {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 10px;
    margin-bottom: 12px;
  }
  .sec-h .card-title {
    margin: 0;
  }
  .top5 {
    padding: 12px 14px 10px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    margin-bottom: 16px;
  }
  .disks td {
    vertical-align: middle;
  }
  .w-bar {
    width: 38%;
  }
  .strong {
    font-weight: 600;
  }
  .two {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0;
  }
  .two > .block {
    min-width: 0;
  }
  .intro {
    margin: -8px 0 10px;
  }
  .nomargin {
    margin: 0;
  }
  .chs {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .ch-row {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .ch-row .ch-item {
    flex: 1;
    min-width: 0;
  }
  .lvl {
    width: auto;
    min-width: 150px;
    height: 32px;
    padding: 0 34px 0 10px;
    font-size: 0.85rem;
  }
  @media (max-width: 640px) {
    .bar .btn.primary {
      flex: 1 1 55%;
    }
    .ch-row {
      flex-wrap: wrap;
    }
    .ch-row .lvl {
      flex: 1 1 100%;
      height: 44px;
    }
  }
  .lvl-help {
    margin: 8px 0 0;
  }
  .ch-item span {
    min-width: 0;
    word-break: break-word;
  }
  .maint-pill {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
  .ro-pill {
    margin-left: 8px;
    font-family: var(--font);
    vertical-align: middle;
  }
  .rb-pill {
    border: none;
    font: inherit;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
  }
  .bar {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: 14px;
  }
  .spacer {
    flex: 1;
  }
  .evs {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .evs li {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 4px 12px;
    padding: 10px 0;
    border-bottom: 1px solid var(--border);
    font-size: 0.9rem;
  }
  .evs li:last-child {
    border-bottom: none;
  }
  .evs li:first-child {
    padding-top: 0;
  }
  .e1 b {
    margin-right: 6px;
  }
  .e2 {
    color: var(--text-2);
    font-size: 0.85rem;
    white-space: nowrap;
  }
  .edot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--paused);
  }
  .evs li.open .edot {
    background: var(--pending);
    box-shadow: 0 0 0 3px var(--pending-soft);
  }
  .facts-card {
    padding: 14px 18px;
    margin: -12px 0 26px;
  }
  .facts {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: 12px 22px;
    margin: 0;
    font-size: 0.88rem;
  }
  .facts div {
    min-width: 0;
  }
  .facts dt {
    font-size: 0.7rem;
    font-weight: 600;
    color: var(--muted);
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }
  .facts dd {
    margin: 2px 0 0;
    word-break: break-word;
  }
  @media (max-width: 900px) {
    .charts {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (max-width: 640px) {
    .sicon {
      width: 40px;
      height: 40px;
    }
    .actions {
      width: 100%;
    }
    .actions > :global(*) {
      flex: 1;
    }
    .tiles {
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 10px;
    }
    /* Tek sayıda kartta sonuncusu (Ağ) alt satırda yalnız kalmasın: tam genişlik. */
    .tiles > :global(.tile:last-child:nth-child(odd)) {
      grid-column: 1 / -1;
    }
    .tile {
      padding: 12px;
    }
    .value {
      font-size: 1.2rem;
    }
    .value.net {
      font-size: 1rem;
    }
    .tabs {
      width: 100%;
    }
    .tabs button {
      flex: 1;
      padding: 5px 4px;
    }
    .ch {
      padding: 14px 12px 10px;
    }
    .top5 {
      padding: 10px 8px 8px;
    }
    .facts {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .w-bar {
      width: auto;
    }
    .disks :global(.ub) {
      flex: 1;
    }
    .evs li {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .e2 {
      grid-column: 2;
      white-space: normal;
    }
  }
</style>

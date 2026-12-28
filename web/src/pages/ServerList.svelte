<script lang="ts">
  import { onMount } from 'svelte';
  import { api, errorMessage, type DiskInfo, type ServerView } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { clock, confirmDialog, toast } from '../lib/ui.svelte';
  import { fmtDec, fmtPctInt, fmtRate, fmtRelative, fmtTemp, fmtUptime } from '../lib/format';
  import { t } from '../lib/i18n';
  import { navigate } from '../lib/router.svelte';
  import {
    STATE_LABELS,
    diskPct,
    diskSummary,
    fullestMount,
    hostLine,
    inactiveReason,
    isInactive,
    memPct,
    metricLabel,
    serverTone,
    servers,
    swapPct,
    usageLevel,
    fmtDays,
  } from '../lib/servers.svelte';
  import UsageBar from '../components/UsageBar.svelte';
  import Sparkline from '../components/Sparkline.svelte';
  import ServerSetupModal from '../components/ServerSetupModal.svelte';
  import Icon, { type IconName } from '../components/Icon.svelte';
  import UplinkBadge from '../components/UplinkBadge.svelte';

  onMount(() => servers.ensure());

  // Filo güvenlik şeridi (736): sayılar liste özetinden (görünür sunucular),
  // tıklanınca liste o sunuculara süzülür. Aynı veri GET /api/security/summary'de.
  type SecFilter = 'updates' | 'reboot' | 'firewall' | 'av';
  const secMatch: Record<SecFilter, (s: ServerView) => boolean> = {
    updates: (s) => (s.security?.upd_security ?? 0) > 0,
    reboot: (s) => !!s.security?.reboot_required,
    firewall: (s) => s.security?.fw_active === 0,
    av: (s) => s.security?.av_ok === 0 || (s.security?.av_sig_age_h ?? -1) > 72,
  };
  const SEC_ICON: Record<SecFilter, IconName> = { updates: 'shield', reboot: 'rotate-ccw', firewall: 'alert', av: 'alert' };
  let secFilter = $state<SecFilter | null>(null);
  const secCounts = $derived(
    (Object.keys(secMatch) as SecFilter[])
      .map((k) => ({ k, n: servers.list.filter(secMatch[k]).length }))
      .filter((x) => x.n > 0 || x.k === secFilter),
  );
  // Rol / bölge / sağlayıcı süzgeci ve gruplama (ÜRÜN-102). Süzgeç adreste
  // (#/servers?region=Istanbul), gruplama tarayıcıda hatırlanır.
  type LabelKey = 'role' | 'region' | 'provider';
  const LABEL_KEYS: readonly LabelKey[] = ['role', 'region', 'provider'];
  const GROUP_KEY = 'uptime.servers.group';
  const labelOf = (s: ServerView, k: LabelKey) => (s[k] ?? '').trim();
  const qp = new URLSearchParams(location.hash.split('?')[1] ?? '');
  let lf = $state<Record<LabelKey, string>>({ role: qp.get('role') ?? '', region: qp.get('region') ?? '', provider: qp.get('provider') ?? '' });
  const readGroup = (): '' | LabelKey => {
    try {
      const v = localStorage.getItem(GROUP_KEY) ?? '';
      return (LABEL_KEYS as readonly string[]).includes(v) ? (v as LabelKey) : '';
    } catch {
      return '';
    }
  };
  let groupBy = $state<'' | LabelKey>(readGroup());
  $effect(() => {
    try {
      if (groupBy) localStorage.setItem(GROUP_KEY, groupBy);
      else localStorage.removeItem(GROUP_KEY);
    } catch {
      /* özel kipte yazılamaz */
    }
  });
  $effect(() => {
    const q = new URLSearchParams();
    for (const k of LABEL_KEYS) if (lf[k]) q.set(k, lf[k]);
    const path = '/servers' + (q.size ? `?${q}` : '');
    if (location.hash !== '#' + path) navigate(path, true);
  });
  const labelOpts = $derived(
    Object.fromEntries(
      LABEL_KEYS.map((k) => [k, [...new Set(servers.list.map((s) => labelOf(s, k)).filter(Boolean))].sort((a, b) => a.localeCompare(b))]),
    ) as Record<LabelKey, string[]>,
  );
  const labelKeysShown = $derived(LABEL_KEYS.filter((k) => labelOpts[k].length > 0 || !!lf[k]));
  const labelActive = $derived(LABEL_KEYS.some((k) => !!lf[k]));
  const labelMatch = (s: ServerView) => LABEL_KEYS.every((k) => !lf[k] || labelOf(s, k) === lf[k]);
  const clearLabels = () => (lf = { role: '', region: '', provider: '' });
  const shown = $derived(servers.sorted.filter((s) => (!secFilter || secMatch[secFilter](s)) && labelMatch(s)));
  const active = $derived(shown.filter((s) => !isInactive(s)));
  const inactive = $derived(shown.filter(isInactive));
  const groups = $derived.by(() => {
    if (!groupBy) return [{ key: '', label: '', items: active }];
    const m = new Map<string, ServerView[]>();
    for (const s of active) {
      const v = labelOf(s, groupBy);
      m.set(v, [...(m.get(v) ?? []), s]);
    }
    return [...m.keys()]
      .sort((a, b) => (!a ? 1 : !b ? -1 : a.localeCompare(b)))
      .map((k) => ({ key: k || '\u0000', label: k || t('servers.list.labels.none'), items: m.get(k)! }));
  });
  const counts = $derived.by(() => {
    let online = 0,
      offline = 0,
      warn = 0;
    for (const s of servers.list) {
      if (s.state === 'offline') offline++;
      else if (s.state === 'online') {
        if (s.firing?.length) warn++;
        else online++;
      }
    }
    return { online, offline, warn };
  });

  // Ajan güncellemesi: panelin sürümüne geçebilecek ajanlar ve dikkat isteyen durumlar.
  const updatable = $derived(servers.list.filter((s) => s.update?.state === 'outdated' && !s.update.requested).length);
  const VER_WARN = new Set(['outdated', 'unsupported', 'failed', 'updating']);
  function verTitle(s: ServerView): string | undefined {
    const u = s.update;
    if (!u || !VER_WARN.has(u.state)) return undefined;
    const vars = { v: s.version || '—', panel: u.panel || '—', note: u.note || '' };
    switch (u.state) {
      case 'outdated':
        return `${t('probes.update.outdated')}: ${u.auto_effective || u.requested ? t('probes.update.outdatedAuto', vars) : t('probes.update.outdatedManual', vars)}`;
      case 'unsupported':
        return `${t('probes.update.unsupported')}: ${t('probes.update.unsupportedTitle', vars)}`;
      case 'failed':
        return `${t('probes.update.failed')}: ${t('probes.update.failedTitle', vars)}`;
      default:
        return t('probes.update.updatingTitle', vars);
    }
  }
  // Sürüm satırındaki kısa durum etiketi (güncel ve bilinmeyen durumda yok).
  function verTag(s: ServerView): string | undefined {
    switch (s.update?.state) {
      case 'outdated':
        return t('probes.update.outdated');
      case 'unsupported':
        return t('probes.update.unsupported');
      case 'failed':
        return t('probes.update.failed');
      case 'updating':
        return t('probes.update.updating');
      case 'unversioned':
        return t('probes.update.unversioned');
      case 'readonly':
        return t('probes.update.readonly');
      case 'unsigned':
        return t('probes.update.unsigned');
      case 'off':
        return t('probes.update.off');
      default:
        return undefined;
    }
  }
  let allBusy = $state(false);
  async function updateAll() {
    allBusy = true;
    try {
      const r = await api.updateAllAgents('server');
      toast.success(t('probes.update.allToast', { n: r.requested }));
      servers.load();
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      allBusy = false;
    }
  }

  let addOpen = $state(false);
  let renewFor = $state<ServerView | null>(null);
  let renewOpen = $state(false);

  function openAdd() {
    renewFor = null;
    addOpen = true;
  }
  async function removeServer(s: ServerView) {
    const ok = await confirmDialog({
      title: t('servers.settings.deleteTitle'),
      message: t('servers.settings.deleteMessage', { name: s.name }),
      confirmText: t('common.delete'),
      danger: true,
    });
    if (!ok) return;
    try {
      await api.deleteProbe(s.id);
      servers.remove(s.id);
      toast.success(t('servers.settings.deleted'));
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  function openRenew(s: ServerView) {
    renewFor = s;
    renewOpen = true;
  }

  // Disk bölüm başına ayrı kural olabildiği için aynı metrik birden fazla gelebilir ("disk", "disk"): rozet bir kez.
  const firingLabels = (s: ServerView) => [...new Set((s.firing ?? []).filter((m) => m !== 'offline'))].map(metricLabel);

  // Geniş ekran sütunları ---------------------------------------------------------------
  const dpct = (d: DiskInfo) => (d.total > 0 ? (100 * d.used) / d.total : 0);
  /** Birden çok bölümlü sunucuda bölümler (en dolu önce), en çok 3'ü gösterilir. */
  const MAX_DISKS = 3;
  // 30 günden kısa sürede dolacak en yakın bölüm.
  const nearFull = (s: ServerView) =>
    (s.disk_forecast ?? [])
      .filter((f) => f.status === 'growing' && f.days !== null && f.days <= 30)
      .sort((a, b) => (a.days ?? 0) - (b.days ?? 0))[0] ?? null;
  /** Satır rozetleri tek listede: en çok 2 görünür, kalanı "+N" (ipucunda adları). */
  type RowBadge = { key: string; cls: string; icon: IconName; text: string; title: string };
  function badgeList(s: ServerView, fl: string[]): RowBadge[] {
    const out: RowBadge[] = fl.map((l) => ({ key: 'f:' + l, cls: 'pending', icon: 'alert', text: l, title: t('servers.list.firingTitle', { metric: l }) }));
    if (s.in_maintenance) out.push({ key: 'm', cls: 'maintenance', icon: 'wrench', text: t('servers.inMaintenance'), title: t('servers.inMaintenanceHint') });
    if ((s.security?.upd_security ?? 0) > 0) out.push({ key: 'sec', cls: 'pending', icon: 'shield', text: t('servers.security.badgeSec', { n: s.security!.upd_security }), title: t('servers.security.badgeSecTitle', { n: s.security!.upd_security }) });
    if (s.security?.reboot_required) out.push({ key: 'rb', cls: 'pending', icon: 'rotate-ccw', text: t('servers.security.badgeReboot'), title: t('servers.security.badgeRebootTitle') });
    if (s.security?.fw_active === 0) out.push({ key: 'fw', cls: 'pending', icon: 'alert', text: t('servers.security.badgeFw'), title: t('servers.security.badgeFwTitle') });
    if (secMatch.av(s)) out.push({ key: 'av', cls: 'pending', icon: 'shield', text: t('servers.security.badgeAv'), title: t('servers.security.badgeAvTitle') });
    return out;
  }
  const sortedDisks = (s: ServerView) => (s.latest?.disks ?? []).slice().sort((a, b) => dpct(b) - dpct(a));
  /** CPU grafiğinin ölçeği: 0'dan en yüksek değerin biraz üstüne (en az %25, en çok %100). */
  function cpuScale(h: number[]): { max: number; peak: number } {
    const peak = h.length ? Math.max(...h) : 0;
    return { peak, max: Math.min(100, Math.max(25, Math.ceil((peak * 1.15) / 5) * 5)) };
  }
  const tempLevel = (c: number | null) => (c === null ? 'ok' : c >= 90 ? 'danger' : c >= 80 ? 'warn' : 'ok');
</script>

<div class="page-head">
  <div class="ph">
    <h1>{t('servers.list.title')}<span class="dot">.</span></h1>
    {#if servers.loaded && servers.list.length}
      <div class="sum">
        <span><i class="sd up"></i>{t('servers.list.online', { count: counts.online })}</span>
        {#if counts.warn}<span class="c-pending"><i class="sd warn"></i>{t('servers.list.warn', { count: counts.warn })}</span>{/if}
        {#if counts.offline}<span class="c-down"><i class="sd down"></i>{t('servers.list.offline', { count: counts.offline })}</span>{/if}
      </div>
    {/if}
  </div>
  {#if session.isAdmin && servers.list.length > 0}
    <div class="head-actions">
      {#if updatable > 0}
        <button class="btn" onclick={updateAll} disabled={allBusy} title={t('probes.update.allTitle', { n: updatable, panel: session.version })}>
          {#if allBusy}<span class="spinner"></span>{:else}<Icon name="refresh" size={16} />{/if}
          {t('probes.update.all')} ({updatable})
        </button>
      {/if}
      <button class="btn primary" onclick={openAdd}><Icon name="plus" size={16} /> {t('servers.list.add')}</button>
    </div>
  {/if}
</div>

{#if !servers.loaded}
  {#if servers.loadError}
    <div class="card empty">
      <h3>{t('servers.list.loadFailed')}</h3>
      <p>{servers.loadError}</p>
      <button class="btn primary" onclick={() => servers.load()}>{t('common.retry')}</button>
    </div>
  {:else}
    <div class="card list">
      {#each Array(4) as _, i (i)}
        <div class="sk-row"><div class="skeleton" style="width:10px;height:10px;border-radius:50%"></div><div class="skeleton" style="flex:1;height:34px"></div></div>
      {/each}
    </div>
  {/if}
{:else if servers.list.length === 0}
  <div class="card empty first">
    <div class="hero-ic"><Icon name="server" size={30} /></div>
    <h3>{t('servers.list.emptyTitle')}</h3>
    <p>{t('servers.list.emptyText')}</p>
    {#if session.isAdmin}
      <button class="btn primary" onclick={openAdd}><Icon name="plus" size={16} /> {t('servers.list.add')}</button>
      <p class="help hint">{t('servers.list.emptyHintAdmin')}</p>
    {:else}
      <p class="help hint">{t('servers.list.emptyHintViewer')}</p>
    {/if}
  </div>
{:else}
  {#if secCounts.length}
    <div class="fleet" role="group" aria-label={t('servers.security.fleet.label')}>
      <span class="fl-lbl"><Icon name="shield" size={14} /> {t('servers.security.fleet.label')}</span>
      {#each secCounts as c (c.k)}
        <button
          class={["fl-item", { on: secFilter === c.k }]}
          aria-pressed={secFilter === c.k}
          title={t('servers.security.fleet.filterTitle')}
          onclick={() => (secFilter = secFilter === c.k ? null : c.k)}
        >
          <Icon name={SEC_ICON[c.k]} size={13} />{t(`servers.security.fleet.${c.k}`, { count: c.n })}
        </button>
      {/each}
      {#if secFilter}<button class="fl-clear" onclick={() => (secFilter = null)}><Icon name="x" size={12} /> {t('servers.security.fleet.clear')}</button>{/if}
    </div>
  {/if}
  {#if labelKeysShown.length}
    <div class="lbar" role="group" aria-label={t('servers.list.labels.label')}>
      {#each labelKeysShown as k (k)}
        <select class={["input sel", { on: !!lf[k] }]} bind:value={lf[k]} aria-label={t(`servers.list.labels.${k}`)}>
          <option value="">{t(`servers.list.labels.all_${k}`)}</option>
          {#each labelOpts[k] as v (v)}<option value={v}>{v}</option>{/each}
          {#if lf[k] && !labelOpts[k].includes(lf[k])}<option value={lf[k]}>{lf[k]}</option>{/if}
        </select>
      {/each}
      <select class={["input sel", { on: !!groupBy }]} bind:value={groupBy} aria-label={t('servers.list.labels.group')}>
        <option value="">{t('servers.list.labels.groupNone')}</option>
        {#each LABEL_KEYS as k (k)}{#if labelOpts[k].length}<option value={k}>{t(`servers.list.labels.group_${k}`)}</option>{/if}{/each}
      </select>
      {#if labelActive}<button class="fl-clear" onclick={clearLabels}><Icon name="x" size={12} /> {t('servers.security.fleet.clear')}</button>{/if}
    </div>
  {/if}
  {#if (secFilter || labelActive) && !shown.length}
    <div class="card empty"><p>{t('servers.security.fleet.empty')}</p></div>
  {/if}
  {#each groups as g (g.key)}
  {#if g.items.length}
    {#if groupBy}<h2 class="grp">{g.label} <span class="grp-n">{g.items.length}</span></h2>{/if}
    <div class="card list">
      <div class="lhead" aria-hidden="true">
        <span class="a-nm">{t('servers.list.cols.server')}</span>
        <span class="a-cpu">{metricLabel('cpu')}</span>
        <span class="a-trend">{t('overview.servers.cols.trend')}</span>
        <span class="a-mem">{metricLabel('mem')}</span>
        <span class="a-swap r">{metricLabel('swap')}</span>
        <span class="a-disk">{metricLabel('disk')}</span>
        <span class="a-temp r" title={metricLabel('temp')}>{t('overview.servers.cols.temp')}</span>
        <span class="a-dock r">{t('overview.servers.cols.docker')}</span>
        <span class="a-net">{metricLabel('net')}</span>
        <span class="a-load">{metricLabel('load')}</span>
        <span class="a-up">{t('servers.list.cols.uptime')}</span>
        <span class="a-agent">{t('overview.servers.cols.agent')}</span>
      </div>
      {#each g.items as s (s.id)}
        {const tone = $derived(serverTone(s))}
        {const st = $derived(s.latest)}
        {const bl = $derived(badgeList(s, firingLabels(s)))}
        {const hl = $derived(hostLine(s))}
        <a class="srow {tone}" href="#/servers/{s.id}">
          <div class="nm a-nm">
            <span class="sdot {tone}" title={STATE_LABELS[s.state]} aria-hidden="true"></span>
            <div class="nmt">
              <div class="n1">
                <span class="name">{s.name}</span>
                {#each bl.slice(0, 2) as b (b.key)}<span class="badge {b.cls} fire" title={b.title}><Icon name={b.icon} size={11} /> {b.text}</span>{/each}
                {#if bl.length > 2}<span class="badge paused fire" title={bl.slice(2).map((b) => b.text).join(', ')}>+{bl.length - 2}</span>{/if}
                <UplinkBadge name={s.uplink_name} ip={s.oob_ip} uplink={s.uplink} since={s.uplink_since} ifaceMissing={s.oob_iface_missing} focus={false} />
              </div>
              {#if s.state === 'offline'}
                <div class="sub c-down">{t('servers.list.offlineSince', { ago: fmtRelative(s.metrics_at, clock.now) })}</div>
              {:else}
                <div class="sub" title={hl.full !== hl.short ? hl.full : undefined}>
                  {hl.short || '—'}{#if s.ip}<span class="ip" title={t('overview.servers.ipTitle')}><span class="sep" aria-hidden="true">·</span>{s.ip}</span>{/if}
                </div>
              {/if}
              {#if s.version}
                {const vt = $derived(verTitle(s))}
                {const tag = $derived(verTag(s))}
                <div class="sv" title={vt}>
                  <span class={["ver", { old: !!vt, bad: s.update?.state === 'failed' }]}>{s.version}</span>{#if tag}<span class={["vtag", { old: !!vt, bad: s.update?.state === 'failed' }]}>{tag}</span>{/if}
                </div>
              {/if}
            </div>
          </div>
          {#if st}
            {const hist = $derived(s.cpu_hist ?? [])}
            {const sc = $derived(cpuScale(hist))}
            {const disks = $derived(sortedDisks(s))}
            {const sw = $derived(st.swap_total > 0 ? swapPct(st) : null)}
            <div class="m cpu a-cpu"><span class="ml" aria-hidden="true">{metricLabel('cpu')}</span><UsageBar value={st.cpu} label="{s.name}: {metricLabel('cpu')}" inline /></div>
            <div class="trend a-trend" title={hist.length > 1 ? t('overview.servers.trendTitle', { max: fmtPctInt(sc.peak) }) : t('overview.servers.trendNone')}>
              <Sparkline values={hist} min={0} max={sc.max} w={104} h={26} tone={s.state === 'offline' ? 'muted' : st.cpu >= 90 ? 'down' : st.cpu >= 80 ? 'warn' : 'accent'} />
            </div>
            <div class="m mem a-mem"><span class="ml" aria-hidden="true">{metricLabel('mem')}</span><UsageBar value={memPct(st)} label="{s.name}: {metricLabel('mem')}" inline /></div>
            <div class="val a-swap {usageLevel(sw)}" title={sw === null ? t('overview.servers.swapNone') : metricLabel('swap')}>{sw === null ? '—' : fmtPctInt(sw)}</div>
            {const fm = $derived(fullestMount(st))}
            <div class={["m disk a-disk", { multi: disks.length > 1 }]} title={diskSummary(st) || undefined}>
              <span class="ml" aria-hidden="true">{metricLabel('disk')}</span>
              <div class="d1">
                <UsageBar value={diskPct(st)} label="{s.name}: {metricLabel('disk')}{fm ? ` ${fm}` : ''}" inline />
                <!-- Tek bölümlü sunucuda telefonda yalnızca "/" yazan satır gösterilmez. -->
                {#if fm}<span class={["dm", { root: fm === '/' }]} aria-hidden="true">{fm}</span>{/if}
              </div>
              {#if nearFull(s)}
                {const fc = $derived(nearFull(s)!)}
                <span class={["dfc", { crit: fc.days! <= 7 }]} title={t('servers.list.fullInTitle', { mount: fc.mount, d: fmtDays(fc.days!) })}>{fc.days! < 1 ? t('servers.list.fullSoon') : t('servers.list.fullIn', { d: fmtDays(fc.days!) })}</span>
              {/if}
              {#if disks.length > 1}
                <div class="dlist">
                  {#each disks.slice(0, disks.length > MAX_DISKS ? MAX_DISKS - 1 : MAX_DISKS) as d (d.mount)}
                    {const v = $derived(dpct(d))}
                    <span class="dmnt">{d.mount}</span><span class="dtrack {usageLevel(v)}"><i style="width:{Math.min(100, v)}%"></i></span><span class="dpct {usageLevel(v)}">{fmtPctInt(v)}</span>
                  {/each}
                  {#if disks.length > MAX_DISKS}
                    <span
                      class="dmore"
                      title={t('overview.servers.disksMoreTitle', {
                        list: disks
                          .slice(MAX_DISKS - 1)
                          .map((d) => `${d.mount} ${fmtPctInt(dpct(d))}`)
                          .join(' · '),
                      })}>{t('overview.servers.disksMore', { n: disks.length - MAX_DISKS + 1 })}</span
                    >
                  {/if}
                </div>
              {/if}
            </div>
            <div class="val a-temp {tempLevel(s.temp_max)}" title={s.temp_max === null ? t('overview.servers.noTemp') : t('overview.servers.tempTitle')}>
              {s.temp_max === null ? '—' : fmtTemp(s.temp_max)}
            </div>
            <div
              class="val a-dock"
              title={s.host?.docker || s.container_count ? t('overview.servers.containersTitle', { n: s.container_count, count: s.container_count }) : t('overview.servers.noDocker')}
            >
              {#if s.host?.docker || s.container_count}<Icon name="box" size={13} />{s.container_count}{:else}—{/if}
            </div>
            <div class="net a-net">
              <span title={t('servers.list.netIn')}><Icon name="arrow-down" size={12} />{fmtRate(st.net_rx_bps)}</span>
              <span title={t('servers.list.netOut')}><Icon name="arrow-up" size={12} />{fmtRate(st.net_tx_bps)}</span>
            </div>
            <div class="load a-load" title={t('servers.list.loadTitle', { a: fmtDec(st.load1, 2), b: fmtDec(st.load5, 2), c: fmtDec(st.load15, 2) })}>
              {fmtDec(st.load1, 2)}
            </div>
            <div class="up-t a-up">{fmtUptime(st.uptime)}</div>
            <div class="agent a-agent">
              {#if s.version}
                {const vt = $derived(verTitle(s))}
                <span class={["ver", { old: !!vt, bad: s.update?.state === 'failed' }]} title={vt}>{#if vt}<Icon name="arrow-up" size={11} />{/if}{s.version}</span>
                {#if verTag(s)}<span class={["vtag", { old: !!vt, bad: s.update?.state === 'failed' }]}>{verTag(s)}</span>{/if}
              {/if}
              <span class={["ago", { "c-down": s.state === 'offline' }]}>{fmtRelative(s.metrics_at, clock.now)}</span>
            </div>
            <!-- Mobil kartın alt satırı: ağ, yük ve çalışma süresi tek satırda. -->
            <div class="foot">
              <span><Icon name="arrow-down" size={12} />{fmtRate(st.net_rx_bps)}</span>
              <span><Icon name="arrow-up" size={12} />{fmtRate(st.net_tx_bps)}</span>
              <span>{metricLabel('load')} <b>{fmtDec(st.load1, 2)}</b></span>
              <span><Icon name="clock" size={12} />{fmtUptime(st.uptime)}</span>
            </div>
          {:else}
            <div class="nodata">{t('servers.list.noData')}</div>
          {/if}
        </a>
      {/each}
    </div>
  {/if}
  {/each}

  {#if inactive.length}
    <h2 class="sect">{t('servers.list.inactiveTitle')}</h2>
    <div class="card list dimlist">
      {#each inactive as s (s.id)}
        <div class="irow">
          <span class="sdot muted" aria-hidden="true"></span>
          <div class="it">
            <div class="n1">
              <a class="name" href="#/servers/{s.id}">{s.name}</a>
              <span class="badge paused">{STATE_LABELS[s.state]}</span>
              <UplinkBadge name={s.uplink_name} ip={s.oob_ip} uplink={s.uplink} since={s.uplink_since} ifaceMissing={s.oob_iface_missing} />
            </div>
            <div class="sub">{inactiveReason(s)}</div>
          </div>
          {#if session.isAdmin}
            <div class="iacts">
              {#if s.state === 'disabled'}
                <a class="btn sm" href="#/servers/{s.id}">{t('servers.list.openSettings')}</a>
              {:else}
                <button type="button" class="btn sm" onclick={() => openRenew(s)}><Icon name="terminal" size={14} /> {t('servers.list.showCommand')}</button>
              {/if}
              <button type="button" class="btn sm danger" onclick={() => removeServer(s)}><Icon name="trash" size={14} /> {t('common.delete')}</button>
            </div>
          {/if}
        </div>
      {/each}
    </div>
  {/if}
{/if}

{#if session.isAdmin}
  <ServerSetupModal bind:open={addOpen} />
  <ServerSetupModal bind:open={renewOpen} renew={renewFor} />
{/if}

<style>
  .dfc {
    display: block;
    margin-top: 2px;
    color: var(--pending, var(--warn));
    font-size: 0.72rem;
    font-weight: 600;
    white-space: nowrap;
  }
  .dfc.crit {
    color: var(--down);
  }
  .ph {
    display: flex;
    align-items: baseline;
    gap: 6px 18px;
    flex-wrap: wrap;
    min-width: 0;
  }
  .fleet {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
    margin: 0 0 14px;
    padding: 8px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--card);
    font-size: 0.86rem;
  }
  .lbar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin: 0 0 14px;
  }
  .lbar .sel {
    width: auto;
    flex: 0 1 auto;
    min-width: 0;
    max-width: 240px;
  }
  .lbar .sel.on {
    border-color: var(--accent-border);
  }
  @media (max-width: 640px) {
    .lbar .sel {
      flex: 1 1 calc(50% - 4px);
      max-width: none;
    }
  }
  .grp {
    display: flex;
    align-items: baseline;
    gap: 8px;
    font-size: 0.95rem;
    font-weight: 650;
    margin: 22px 0 8px 2px;
  }
  .lbar + .grp,
  .fleet + .grp {
    margin-top: 0;
  }
  .grp-n {
    font-size: 0.82rem;
    font-weight: 500;
    color: var(--muted);
  }
  .fl-lbl {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: var(--text-2);
    font-weight: 600;
    margin-right: 4px;
  }
  .fl-item,
  .fl-clear {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 4px 10px;
    min-height: 32px;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: transparent;
    color: var(--text);
    font: inherit;
    cursor: pointer;
  }
  .fl-item :global(svg) {
    color: var(--pending);
  }
  .fl-item:hover,
  .fl-clear:hover {
    border-color: var(--text-2);
  }
  @media (max-width: 640px), (pointer: coarse) {
    .fl-item,
    .fl-clear {
      min-height: 44px;
    }
  }
  .fl-item.on {
    border-color: var(--pending);
    background: var(--pending-soft);
  }
  .fl-clear {
    color: var(--text-2);
    border-style: dashed;
  }
  .sum {
    display: flex;
    gap: 14px;
    flex-wrap: wrap;
    font-size: 0.88rem;
    color: var(--text-2);
  }
  .sum span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .sd {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--paused);
  }
  .sd.up {
    background: var(--up);
  }
  .sd.warn {
    background: var(--pending);
  }
  .sd.down {
    background: var(--down);
  }

  .list {
    padding: 0;
    overflow: hidden;
    /* Sütunlar listenin genişliğine göre açılır (aşağıdaki @container slist). */
    container: slist / inline-size;
  }
  .sk-row {
    display: flex;
    gap: 16px;
    align-items: center;
    padding: 18px;
    border-bottom: 1px solid var(--border);
  }

  /* Masaüstü: sütunlu satırlar. Temel düzen dar liste içindir; liste
     genişledikçe CPU grafiği, sıcaklık, Docker, bölümler, swap, çalışma süresi
     ve ajan sütunları eklenir. Izgaraya girmeyen hücre gizlidir. */
  .lhead,
  .srow {
    display: grid;
    grid-template-columns: minmax(180px, 1.6fr) repeat(3, minmax(80px, 1fr)) minmax(112px, 0.9fr) 50px;
    grid-template-areas: 'nm cpu mem disk net load';
    align-items: center;
    column-gap: 16px;
    padding: 12px 20px;
  }
  .a-nm {
    grid-area: nm;
  }
  .a-cpu {
    grid-area: cpu;
  }
  .a-trend {
    grid-area: trend;
  }
  .a-mem {
    grid-area: mem;
  }
  .a-swap {
    grid-area: swap;
  }
  .a-disk {
    grid-area: disk;
  }
  .a-temp {
    grid-area: temp;
  }
  .a-dock {
    grid-area: dock;
  }
  .a-net {
    grid-area: net;
  }
  .a-load {
    grid-area: load;
  }
  .a-up {
    grid-area: up;
  }
  .a-agent {
    grid-area: agent;
  }
  .a-trend,
  .a-swap,
  .a-temp,
  .a-dock,
  .a-up,
  .a-agent,
  .ip,
  .dlist {
    display: none;
  }
  @container slist (min-width: 1000px) {
    .lhead,
    .srow {
      grid-template-columns: minmax(190px, 1.5fr) minmax(84px, 1fr) 104px minmax(84px, 1fr) minmax(100px, 1fr) 118px 52px;
      grid-template-areas: 'nm cpu trend mem disk net load';
      column-gap: 18px;
    }
    .a-trend {
      display: block;
    }
  }
  @container slist (min-width: 1100px) {
    .lhead,
    .srow {
      grid-template-columns: minmax(200px, 1.5fr) minmax(80px, 0.9fr) 104px minmax(80px, 0.9fr) minmax(150px, 1.5fr) 58px 52px 118px 52px;
      grid-template-areas: 'nm cpu trend mem disk temp dock net load';
    }
    .a-temp,
    .a-dock {
      display: flex;
    }
    /* Birden çok bölüm: her biri ayrı küçük çubuk (en çok 3). */
    .disk.multi .d1 {
      display: none;
    }
    .disk.multi .dlist {
      display: grid;
    }
  }
  @container slist (min-width: 1300px) {
    .lhead,
    .srow {
      grid-template-columns:
        minmax(210px, 1.5fr) minmax(84px, 1fr) 104px minmax(84px, 1fr) 50px minmax(160px, 1.4fr) 58px 52px 118px 52px
        96px;
      grid-template-areas: 'nm cpu trend mem swap disk temp dock net load up';
    }
    .a-swap {
      display: block;
    }
    .a-up {
      display: block;
    }
  }
  @container slist (min-width: 1500px) {
    .lhead,
    .srow {
      grid-template-columns:
        minmax(300px, 2.2fr) minmax(84px, 1fr) 110px minmax(84px, 1fr) 50px minmax(170px, 1.4fr) 64px 52px 118px 52px
        96px 100px;
      grid-template-areas: 'nm cpu trend mem swap disk temp dock net load up agent';
      column-gap: 20px;
    }
    .a-agent {
      display: flex;
    }
    .sv {
      display: none;
    }
    .ip {
      display: inline;
    }
  }
  .lhead .r {
    text-align: right;
  }
  .lhead > span {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .lhead {
    padding-top: 10px;
    padding-bottom: 10px;
    border-bottom: 1px solid var(--border);
    font-size: 0.72rem;
    font-weight: 700;
    letter-spacing: 0.05em;
    text-transform: uppercase;
    color: var(--muted);
  }
  .srow {
    border-bottom: 1px solid var(--border);
    color: var(--text);
    text-decoration: none;
    transition: background 0.12s;
    min-height: 64px;
  }
  .srow:last-child {
    border-bottom: none;
  }
  .srow:focus-visible {
    outline-offset: -2px;
  }
  @media (hover: hover) {
    .srow:hover {
      background: var(--card-hover);
      text-decoration: none;
    }
    .srow:hover .name {
      color: var(--accent-text);
    }
  }
  .nm {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .sdot {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    flex-shrink: 0;
    background: var(--paused);
  }
  .sdot.up {
    background: var(--up);
    box-shadow: 0 0 0 3px var(--up-ring);
  }
  .sdot.warn {
    background: var(--pending);
    box-shadow: 0 0 0 3px var(--pending-soft);
  }
  .sdot.down {
    background: var(--down);
    box-shadow: 0 0 0 3px var(--down-soft);
  }
  .nmt,
  .it {
    min-width: 0;
    flex: 1;
  }
  .n1 {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    flex-wrap: wrap;
  }
  .name {
    font-weight: 700;
    font-size: 0.97rem;
    color: var(--text);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    min-width: 0;
    max-width: 100%;
  }
  .fire {
    gap: 3px;
    letter-spacing: 0.02em;
  }
  .sub {
    font-size: 0.8rem;
    color: var(--muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    margin-top: 1px;
  }
  .m {
    min-width: 0;
  }
  .disk {
    min-width: 0;
    position: relative;
  }
  .d1 {
    position: relative;
  }
  /* Bölüm listesi: "/data ▬▬▬ %82" satırları */
  .dlist {
    grid-template-columns: minmax(0, 0.9fr) minmax(40px, 1fr) 32px;
    column-gap: 6px;
    row-gap: 2px;
    align-items: center;
    font-size: 0.72rem;
    line-height: 1.3;
  }
  .dmnt {
    font-family: var(--mono);
    color: var(--muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 110px;
  }
  .dtrack {
    height: 5px;
    border-radius: 3px;
    background: var(--meter-track);
    overflow: hidden;
  }
  .dtrack i {
    display: block;
    height: 100%;
    border-radius: 3px;
    background: var(--accent);
  }
  .dtrack.warn i {
    background: var(--pending);
  }
  .dtrack.danger i {
    background: var(--down);
  }
  .dpct {
    text-align: right;
    font-weight: 700;
    color: var(--text);
    font-variant-numeric: tabular-nums;
  }
  .dpct.warn {
    color: var(--pending);
  }
  .dpct.danger {
    color: var(--down-text-2);
  }
  .dmore {
    grid-column: 1 / -1;
    color: var(--muted);
    font-weight: 600;
  }
  .trend {
    min-width: 0;
  }
  /* Tek değerli sütunlar (swap, sıcaklık, Docker) */
  .val {
    justify-content: flex-end;
    align-items: center;
    gap: 4px;
    text-align: right;
    font-size: 0.86rem;
    font-weight: 600;
    color: var(--text-2);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .val :global(svg) {
    color: var(--muted);
  }
  .val.warn {
    color: var(--pending);
  }
  .val.danger {
    color: var(--down-text-2);
  }
  .agent {
    flex-direction: column;
    min-width: 0;
    line-height: 1.35;
  }
  .ver {
    font-family: var(--mono);
    font-size: 0.76rem;
    color: var(--text-2);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sv {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    margin-top: 1px;
  }
  .sv .ver {
    flex: 0 1 auto;
    min-width: 0;
  }
  .vtag {
    flex: 0 1 auto;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 0.7rem;
    line-height: 1.5;
    padding: 0 6px;
    border-radius: 999px;
    background: var(--surface-2, rgba(128, 128, 128, 0.14));
    color: var(--text-2);
  }
  .agent .vtag {
    align-self: flex-start;
  }
  .vtag.old {
    background: var(--pending-soft);
    color: var(--pending);
  }
  .vtag.bad {
    color: var(--down-text);
  }
  .ver.old {
    color: var(--pending);
  }
  .ver.bad {
    color: var(--down-text);
  }
  .head-actions {
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
  }
  .ago {
    font-size: 0.76rem;
    color: var(--muted);
    white-space: nowrap;
  }
  .sep {
    margin: 0 6px;
  }
  /* Gösterilen bölüm ("/", "C:", "/var/lib/pgsql") her satırda çubuğun altında:
     masaüstünde çubuklar aynı hizada kalsın diye akış dışında. */
  .dm {
    position: absolute;
    left: 0;
    right: 0;
    top: 100%;
    display: block;
    margin-top: 1px;
    font-family: var(--mono);
    font-size: 0.7rem;
    color: var(--muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .ml {
    display: none;
  }
  .net {
    display: flex;
    flex-direction: column;
    font-size: 0.8rem;
    color: var(--text-2);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
    line-height: 1.45;
  }
  .net span {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
  .net :global(svg) {
    color: var(--muted);
  }
  .load {
    font-size: 0.88rem;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .up-t {
    font-size: 0.84rem;
    color: var(--text-2);
    white-space: nowrap;
  }
  .foot {
    display: none;
  }
  .nodata {
    grid-column: 2 / -1;
    color: var(--muted);
    font-size: 0.85rem;
  }
  /* Çevrimdışı: son değerler soluk (eski veri). */
  .srow.down .m,
  .srow.down .net,
  .srow.down .load,
  .srow.down .up-t,
  .srow.down .trend,
  .srow.down .val {
    opacity: 0.45;
  }

  .sect {
    font-size: 0.8rem;
    font-weight: 700;
    letter-spacing: 0.05em;
    text-transform: uppercase;
    color: var(--muted);
    margin: 26px 0 10px 4px;
  }
  .dimlist {
    background: transparent;
    border-style: dashed;
  }
  .irow {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 16px 12px 20px;
    border-bottom: 1px dashed var(--border);
  }
  .irow:last-child {
    border-bottom: none;
  }
  .irow .name {
    color: var(--text-2);
  }
  .irow .sub {
    white-space: normal;
  }
  .iacts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  .first {
    padding: 56px 20px;
  }
  .hero-ic {
    width: 60px;
    height: 60px;
    margin: 0 auto;
    border-radius: 16px;
    display: flex;
    align-items: center;
    justify-content: center;
    background: var(--accent-soft);
    color: var(--accent-text);
  }
  .first p {
    max-width: 520px;
  }
  .hint {
    margin: 14px auto 0 !important;
  }

  /* Mobil: kart görünümü */
  @media (max-width: 720px) {
    .lhead {
      display: none;
    }
    .srow {
      grid-template-columns: repeat(3, minmax(0, 1fr));
      grid-template-areas:
        'nm nm nm'
        'cpu mem disk'
        'foot foot foot';
      row-gap: 10px;
      column-gap: 14px;
      padding: 14px 16px;
    }
    .ml {
      display: block;
      font-size: 0.72rem;
      font-weight: 600;
      color: var(--muted);
      margin-bottom: 2px;
    }
    .m :global(.inline .v) {
      min-width: 30px;
    }
    /* Mobil: CPU / RAM / Disk başlıkları ve çubukları aynı hizada; bölüm adı altta. */
    .m {
      align-self: start;
    }
    .dm {
      position: static;
      margin-top: 2px;
    }
    .dm.root {
      display: none;
    }
    .net,
    .load,
    .up-t {
      display: none;
    }
    .foot {
      grid-area: foot;
      display: flex;
      flex-wrap: wrap;
      gap: 2px 14px;
      font-size: 0.79rem;
      color: var(--text-2);
      font-variant-numeric: tabular-nums;
    }
    .foot span {
      display: inline-flex;
      align-items: center;
      gap: 4px;
      white-space: nowrap;
    }
    .foot :global(svg) {
      color: var(--muted);
    }
    .foot b {
      font-weight: 600;
      color: var(--text);
    }
    .srow.down .foot {
      opacity: 0.45;
    }
    .nodata {
      grid-column: 1 / -1;
    }
    .irow {
      flex-wrap: wrap;
      padding: 12px 16px;
    }
    .irow {
      align-items: flex-start;
    }
    .irow .sdot {
      margin-top: 6px;
    }
    .irow .it {
      flex: 1 1 calc(100% - 30px);
    }
    .iacts {
      margin-left: 22px;
    }
    .iacts .btn {
      min-height: 44px;
    }
  }
</style>

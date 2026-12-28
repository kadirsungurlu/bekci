<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { api, type SecPackage, type ServerSecurity } from '../lib/api';
  import { fmtDate, fmtRelative, fmtTime, nowSec } from '../lib/format';
  import { t, tOr } from '../lib/i18n';
  import { fmtDays } from '../lib/servers.svelte';
  import Icon from './Icon.svelte';

  let { id }: { id: number } = $props();

  // Paket dizini bundan eskiyse sonuç bayat olabilir (gün).
  const INDEX_STALE_DAYS = 7;
  const DAY = 86400;

  let data = $state<ServerSecurity | null>(null);
  let loadError = $state('');
  let onlySec = $state(false);
  let q = $state('');

  async function load() {
    try {
      data = await api.getServerSecurity(id);
      loadError = '';
    } catch (e) {
      if (!data) loadError = (e as Error).message;
    }
  }

  let timer: ReturnType<typeof setInterval>;
  onMount(() => {
    load();
    timer = setInterval(() => {
      if (!document.hidden) load();
    }, 60000);
  });
  onDestroy(() => clearInterval(timer));

  const now = $derived(data?.now || nowSec());
  const upd = $derived(data?.report?.updates ?? null);
  const reboot = $derived(data?.report?.reboot ?? null);
  const notes = $derived(data?.notes ?? {});
  const pkgs = $derived(data?.packages ?? []);
  const secCount = $derived(pkgs.filter((p) => p.security).length);

  const waitDays = (p: SecPackage) => Math.max(0, (now - p.first_seen) / DAY);
  const oldestSec = $derived.by(() => {
    let min = 0;
    for (const p of pkgs) if (p.security && p.first_seen && (!min || p.first_seen < min)) min = p.first_seen;
    return min;
  });
  const oldestDays = $derived(oldestSec ? (now - oldestSec) / DAY : 0);
  const oldestOver = $derived(!!data?.age_threshold && oldestSec > 0 && oldestDays >= data.age_threshold);
  const indexAge = $derived(upd?.index_time ? (now - upd.index_time) / DAY : 0);
  const rebootDays = $derived(data?.reboot_since ? Math.floor((now - data.reboot_since) / DAY) : -1);

  const shown = $derived(
    pkgs.filter((p) => {
      if (onlySec && !p.security) return false;
      const s = q.trim().toLocaleLowerCase();
      return !s || p.name.toLocaleLowerCase().includes(s) || (isWU && p.new.toLocaleLowerCase().includes(s));
    }),
  );

  const noteText = (code: string | undefined) => (code ? tOr(`servers.security.notes.${code}`, code) : '');
  const sevLabel = (s: string) => tOr(`servers.security.pkgs.severity.${s.toLowerCase()}`, s);
  const sevClass = (s: string) => {
    const v = s.toLowerCase();
    return v === 'critical' ? 'down' : v === 'important' ? 'pending' : 'paused';
  };
  const waitText = (p: SecPackage) => (waitDays(p) < 1 ? t('servers.security.pkgs.today') : fmtDays(waitDays(p)));
  // SSH girişleri: son 24 saatin saat kovaları (boş saatler 0).
  const auth = $derived(data?.auth ?? null);
  const hours24 = $derived.by(() => {
    const cur = now - (now % 3600);
    const m = new Map((auth?.hours ?? []).map((h) => [h.hour, h]));
    return Array.from({ length: 24 }, (_, i) => {
      const hour = cur - (23 - i) * 3600;
      return { hour, failed: m.get(hour)?.failed ?? 0, accepted: m.get(hour)?.accepted ?? 0 };
    });
  });
  const maxFailed = $derived(Math.max(1, ...hours24.map((h) => h.failed)));
  let ipRange = $state<'24' | '7d'>('24');
  const ips = $derived((ipRange === '24' ? auth?.top_ips_24h : auth?.top_ips_7d) ?? []);
  const sessions = $derived(data?.report?.sessions ?? null);
  const fw = $derived(data?.report?.firewall ?? null);
  const av = $derived(data?.report?.av ?? null);
  const avOK = $derived(!!av && av.service && av.enabled && av.realtime);
  const sigHours = $derived(av?.sig_updated ? Math.max(0, Math.floor((now - av.sig_updated) / 3600)) : -1);
  const sigText = (h: number) => (h < 48 ? t('servers.security.av.hours', { n: h }) : fmtDays(h / 24));
  const scanText = (d: number) =>
    d < 0 ? t('servers.security.av.never') : d === 0 ? t('servers.security.av.today') : t('servers.security.av.daysAgo', { n: d });
  const onOff = (b: boolean) => t(b ? 'servers.security.av.on' : 'servers.security.av.off');
  const authSource = $derived(data?.report?.auth?.source ?? '');
  // Windows Update (734): paket adı KB numarası, "yeni" sütunu güncelleme başlığı.
  const isWU = $derived(upd?.manager === 'wu');
  const wu = $derived(data?.report?.wu ?? null);
  const wuFailed = $derived((wu?.failed ?? []).slice(0, 5));
  // Windows: giriş kaynağı Security günlüğü (4625); başarılı giriş sayılmaz.
  const isWin = $derived(authSource === 'eventlog' || isWU || !!av || !!fw?.profiles?.length);
  const noteClass = (c: string | undefined) => (c === 'failed' ? 'warning' : 'info');

  const colName = $derived(isWU ? t('servers.security.pkgs.colKB') : t('servers.security.pkgs.colName'));
  const colNew = $derived(isWU ? t('servers.security.pkgs.colTitle') : t('servers.security.pkgs.colNew'));

  const pkgOver = (p: SecPackage) => p.security && !!data?.age_threshold && waitDays(p) >= data.age_threshold;
</script>

{#if loadError}
  <div class="card empty">
    <h3>{t('servers.security.load')}</h3>
    <p>{loadError}</p>
    <button class="btn primary" onclick={load}>{t('common.retry')}</button>
  </div>
{:else if !data}
  <div class="skeleton" style="height:320px"></div>
{:else if !data.received_at}
  <div class="card empty">
    <div class="eicon"><Icon name="shield" size={26} /></div>
    {#if data.interval === 0}
      <p>{t('servers.security.disabled')}</p>
    {:else}
      <h3>{t('servers.security.noReportTitle')}</h3>
      <p>{t('servers.security.noReportHint')}</p>
      <button class="btn" onclick={load}><Icon name="refresh" size={15} /> {t('servers.inventory.refresh')}</button>
    {/if}
  </div>
{:else}
  {#if data.interval === 0}
    <div class="alert info note"><Icon name="info" size={16} /><span>{t('servers.security.disabled')}</span></div>
  {/if}
  <div class="cards">
    <section class="card sc">
      <div class="sh">
        <h2 class="card-title"><Icon name="box" size={16} /> {t('servers.security.updates.title')}</h2>
        <span class="muted small" title={fmtDate(data.received_at)}>{t('servers.security.collected', { ago: fmtRelative(data.received_at, now) })}</span>
      </div>
      {#if notes.updates}
        <div class="alert {notes.updates === 'failed' || notes.updates === 'locked' ? 'warning' : 'info'} note"><Icon name="info" size={16} /><span>{noteText(notes.updates)}</span></div>
      {/if}
      {#if upd}
        <div class="nums">
          <div class="nb">
            <span class="nv">{upd.total}</span>
            <span class="nl">{t('servers.security.updates.total')}</span>
          </div>
          <div class="nb">
            <span class={["nv", { "c-pending": upd.security > 0 && !oldestOver, "c-down": upd.security > 0 && oldestOver }]}>{upd.security < 0 ? '—' : upd.security}</span>
            <span class="nl">{t('servers.security.updates.security')}</span>
          </div>
        </div>
        {#if upd.security < 0}
          <p class="muted small line">{t('servers.security.updates.noSecInfo')}</p>
        {:else if oldestSec}
          <p class={["line", { "c-down": oldestOver }]}>
            {#if oldestOver}<Icon name="alert" size={14} />{/if}
            <span>{t('servers.security.updates.oldest', { d: oldestDays < 1 ? t('servers.security.pkgs.today') : fmtDays(oldestDays) })}</span>
          </p>
          {#if data.age_threshold}<p class="muted small sub">{t('servers.security.updates.oldestOver', { d: fmtDays(data.age_threshold) })}</p>{/if}
        {:else if upd.total === 0}
          <p class="line ok"><Icon name="check-circle" size={14} /> {t('servers.security.updates.none')}</p>
        {/if}
        <dl class="meta">
          <dt>{isWU ? t('servers.security.updates.source') : t('servers.security.updates.manager')}</dt>
          <dd>{isWU ? 'Windows Update' : upd.manager || '—'}</dd>
          {#if !isWU}
            <dt>{t('servers.security.updates.index')}</dt>
            <dd>{upd.index_time ? fmtRelative(upd.index_time, now) : t('servers.security.updates.unknown')}</dd>
          {/if}
          <dt>{t('servers.security.updates.checked')}</dt>
          <dd>{upd.checked_at ? fmtRelative(Math.floor(upd.checked_at / 1000), now) : t('servers.security.updates.unknown')}</dd>
        </dl>
        {#if !isWU && indexAge > INDEX_STALE_DAYS}
          <p class="muted small line">{t('servers.security.updates.indexOld', { d: fmtDays(indexAge) })}</p>
        {/if}
      {/if}
      {#if notes.wu}
        <div class="alert {noteClass(notes.wu)} note"><Icon name="info" size={16} /><span>{noteText(notes.wu)}</span></div>
      {/if}
      {#if wu && wu.failed_30d > 0}
        <p class="line c-pending"><Icon name="alert" size={14} /> {t('servers.security.wu.failed30', { n: wu.failed_30d })}</p>
        {#if wuFailed.length}
          <ul class="wuf" aria-label={t('servers.security.wu.failedList')}>
            {#each wuFailed as f, i (i)}
              <li>
                {#if f.kb}<span class="mono-name">{f.kb}</span>{/if}
                <span class="wt" title={f.title}>{f.title}</span>
                <span class="muted small" title={fmtDate(f.time)}>{fmtRelative(f.time, now)}{f.code === 5 ? ` · ${t('servers.security.wu.aborted')}` : ''}</span>
              </li>
            {/each}
          </ul>
        {/if}
      {/if}
    </section>

    <section class="card sc">
      <div class="sh">
        <h2 class="card-title"><Icon name="rotate-ccw" size={16} /> {t('servers.security.reboot.title')}</h2>
      </div>
      {#if notes.reboot}
        <div class="alert {notes.reboot === 'failed' ? 'warning' : 'info'} note"><Icon name="info" size={16} /><span>{noteText(notes.reboot)}</span></div>
      {/if}
      {#if reboot}
        {#if reboot.required}
          <div class="rb">
            <span class="pill pending">{t('servers.security.reboot.required')}</span>
            {#if rebootDays >= 0}
              <span class={["small", { "c-pending": rebootDays > 0 }]} title={fmtDate(data.reboot_since ?? 0)}>
                {rebootDays > 0 ? t('servers.security.reboot.since', { d: rebootDays }) : t('servers.security.reboot.sinceToday')}
              </span>
            {/if}
          </div>
          <p class="text-2 small line">{reboot.reason ? tOr(`servers.security.reboot.reasons.${reboot.reason}`, reboot.reason) : t('servers.security.reboot.unknownReason')}</p>
          {#if reboot.packages?.length}
            <div class="muted small">{t('servers.security.reboot.packages')}</div>
            <ul class="rpk">
              {#each reboot.packages as p (p)}<li>{p}</li>{/each}
            </ul>
          {/if}
        {:else}
          <div class="rb"><span class="pill up">{t('servers.security.reboot.notRequired')}</span></div>
          <p class="muted small line">{t('servers.security.reboot.notRequiredHint')}</p>
        {/if}
      {/if}
    </section>

    {#if notes.auth !== 'unsupported'}
    <section class="card sc">
      <div class="sh">
        <h2 class="card-title"><Icon name="key" size={16} /> {isWin ? t('servers.security.auth.titleWin') : t('servers.security.auth.title')}</h2>
      </div>
      {#if notes.auth}
        <div class="alert {noteClass(notes.auth)} note"><Icon name="info" size={16} /><span>{noteText(notes.auth)}</span></div>
      {/if}
      {#if auth}
        <div class="nums">
          <div class="nb">
            <span class={["nv", { "c-pending": auth.failed_24h > 0 }]}>{auth.failed_24h}</span>
            <span class="nl">{t('servers.security.auth.failed24')}</span>
          </div>
          {#if !isWin}
            <div class="nb">
              <span class="nv">{auth.accepted_24h}</span>
              <span class="nl">{t('servers.security.auth.accepted24')}</span>
            </div>
          {/if}
        </div>
        <svg class="bars" viewBox="0 0 240 48" preserveAspectRatio="none" role="img" aria-label={t('servers.security.auth.chart')}>
          {#each hours24 as h, i (h.hour)}
            {const bh = $derived(h.failed ? Math.max(2, (h.failed / maxFailed) * 46) : 1)}
            <rect x={i * 10 + 1} y={48 - bh} width="8" height={bh} class={{ on: h.failed > 0 }}>
              <title>{isWin ? t('servers.security.auth.hourTipWin', { h: fmtTime(h.hour), f: h.failed }) : t('servers.security.auth.hourTip', { h: fmtTime(h.hour), f: h.failed, a: h.accepted })}</title>
            </rect>
          {/each}
        </svg>
        <div class="axis muted small"><span>{fmtTime(hours24[0].hour)}</span><span>{fmtTime(hours24[23].hour)}</span></div>
        {#if auth.failed_24h === 0}
          <p class="line ok"><Icon name="check-circle" size={14} /> {t('servers.security.auth.none')}</p>
        {/if}
        <dl class="meta">
          <dt>{t('servers.security.auth.source')}</dt>
          <dd>{authSource ? tOr(`servers.security.auth.sources.${authSource}`, authSource) : t('servers.security.updates.unknown')}</dd>
        </dl>
        {#if auth.failed_7d > auth.failed_24h}<p class="muted small line">{t('servers.security.auth.failed7d', { n: auth.failed_7d })}</p>{/if}
      {/if}
    </section>
    {/if}

    <section class="card sc">
      <div class="sh">
        <h2 class="card-title"><Icon name="shield" size={16} /> {t('servers.security.fw.title')}</h2>
      </div>
      {#if notes.firewall}
        <div class="alert {noteClass(notes.firewall)} note"><Icon name="info" size={16} /><span>{noteText(notes.firewall)}</span></div>
      {/if}
      {#if fw}
        <div class="rb">
          {#if fw.active}<span class="pill up">{t('servers.security.fw.active')}</span>{:else}<span class="pill pending">{t('servers.security.fw.inactive')}</span>{/if}
        </div>
        {#if fw.profiles?.length}
          {#if !fw.active}<p class="muted small line">{t('servers.security.fw.inactiveHintWin')}</p>{/if}
          <ul class="prof" aria-label={t('servers.security.fw.profilesTitle')}>
            {#each fw.profiles as p (p.name)}
              <li>
                <span class="pn">{tOr(`servers.security.fw.profiles.${p.name}`, p.name)}</span>
                {#if p.connected}<span class="muted small">{t('servers.security.fw.connected')}</span>{/if}
                <span class="pill {p.enabled && p.inbound !== 'allow' ? 'up' : 'pending'}">
                  {p.enabled ? (p.inbound === 'allow' ? t('servers.security.fw.inboundAllow') : t('servers.security.fw.profileOn')) : t('servers.security.fw.profileOff')}
                </span>
              </li>
            {/each}
          </ul>
        {:else}
          {#if !fw.active}<p class="muted small line">{t('servers.security.fw.inactiveHint')}</p>{/if}
          <dl class="meta">
            <dt>{t('servers.security.fw.backend')}</dt>
            <dd>{fw.backend || '—'}</dd>
            {#if notes.firewall !== 'no_net_admin' && notes.firewall !== 'no_chroot'}
              <dt>{t('servers.security.fw.rules')}</dt>
              <dd>{fw.rules}</dd>
            {/if}
            {#if fw.policy}
              <dt>{t('servers.security.fw.policy')}</dt>
              <dd>{tOr(`servers.security.fw.policies.${fw.policy}`, fw.policy)}</dd>
            {/if}
          </dl>
        {/if}
      {/if}
    </section>

    {#if av || notes.av}
      <section class="card sc">
        <div class="sh">
          <h2 class="card-title"><Icon name="shield" size={16} /> {t('servers.security.av.title')}</h2>
          {#if av}<span class="muted small">{tOr(`servers.security.av.products.${av.product}`, av.product)}</span>{/if}
        </div>
        {#if notes.av}
          <div class="alert {noteClass(notes.av)} note"><Icon name="info" size={16} /><span>{noteText(notes.av)}</span></div>
        {/if}
        {#if av}
          <div class="rb">
            {#if avOK}<span class="pill up">{t('servers.security.av.ok')}</span>{:else}<span class="pill down">{t('servers.security.av.problem')}</span>{/if}
            {#if av.active_threats > 0}<span class="pill down">{t('servers.security.av.activeThreats')}: {av.active_threats}</span>{/if}
          </div>
          {#if !avOK}<p class="muted small line">{t('servers.security.av.problemHint')}</p>{/if}
          <dl class="meta">
            <dt>{t('servers.security.av.realtime')}</dt>
            <dd class={{ "c-pending": !av.realtime }}>{onOff(av.realtime)}</dd>
            <dt>{t('servers.security.av.service')}</dt>
            <dd class={{ "c-pending": !av.service || !av.enabled }}>{onOff(av.service && av.enabled)}</dd>
            <dt>{t('servers.security.av.sigAge')}</dt>
            <dd class={{ "c-pending": sigHours >= 72 }} title={av.sig_updated ? fmtDate(av.sig_updated) : ''}>{sigHours < 0 ? t('servers.security.updates.unknown') : sigText(sigHours)}</dd>
            {#if av.sig_version}
              <dt>{t('servers.security.av.sigVersion')}</dt>
              <dd class="mono-name">{av.sig_version}</dd>
            {/if}
            <dt>{t('servers.security.av.quickScan')}</dt>
            <dd>{scanText(av.quick_age_d)}</dd>
            <dt>{t('servers.security.av.fullScan')}</dt>
            <dd>{scanText(av.full_age_d)}</dd>
            <dt>{t('servers.security.av.threats30')}</dt>
            <dd class={{ "c-pending": av.threats_30d > 0 }}>{av.threats_30d}</dd>
            <dt>{t('servers.security.av.tamper')}</dt>
            <dd>{onOff(av.tamper)}</dd>
          </dl>
        {/if}
      </section>
    {/if}
  </div>

  <div class="two">
    <section class="card block">
      <div class="tools">
        <h2 class="card-title ttl">{t('servers.security.auth.ipsTitle')}</h2>
        <div class="seg" role="group" aria-label={t('servers.security.auth.ipsTitle')}>
          <button aria-pressed={ipRange === '24'} class={{ active: ipRange === '24' }} onclick={() => (ipRange = '24')}>{t('servers.security.auth.range24')}</button>
          <button aria-pressed={ipRange === '7d'} class={{ active: ipRange === '7d' }} onclick={() => (ipRange = '7d')}>{t('servers.security.auth.range7d')}</button>
        </div>
      </div>
      {#if ips.length === 0}
        <p class="muted small">{t('servers.security.auth.noIPs')}</p>
      {:else}
        <table class="table">
          <thead><tr><th>{t('servers.security.auth.colIP')}</th><th class="num">{t('servers.security.auth.colCount')}</th></tr></thead>
          <tbody>
            {#each ips as x (x.ip)}
              <tr><td class="mono-name">{x.ip}</td><td class="num">{x.count}</td></tr>
            {/each}
          </tbody>
        </table>
      {/if}
    </section>

    <section class="card block">
      <div class="tools"><h2 class="card-title ttl">{t('servers.security.sessions.title')}</h2></div>
      {#if notes.sessions}
        <div class="alert {noteClass(notes.sessions)} note"><Icon name="info" size={16} /><span>{noteText(notes.sessions)}</span></div>
      {/if}
      {#if sessions && sessions.length === 0}
        <p class="muted small">{t('servers.security.sessions.none')}</p>
      {:else if sessions}
        <table class="table responsive">
          <thead>
            <tr>
              <th>{t('servers.security.sessions.colUser')}</th>
              <th>{t('servers.security.sessions.colTTY')}</th>
              <th>{t('servers.security.sessions.colFrom')}</th>
              <th>{t('servers.security.sessions.colSince')}</th>
            </tr>
          </thead>
          <tbody>
            {#each sessions as x, i (i)}
              <tr>
                <td data-label={t('servers.security.sessions.colUser')}><span class="mono-name">{x.user}</span> <span class="muted small">{tOr(`servers.security.sessions.kinds.${x.kind}`, x.kind)}</span>{#if x.state && x.state !== 'Active'} <span class="pill pending">{tOr(`servers.security.sessions.states.${x.state}`, x.state)}</span>{/if}</td>
                <td data-label={t('servers.security.sessions.colTTY')}>{x.tty || '—'}</td>
                <td data-label={t('servers.security.sessions.colFrom')}>{x.from || t('servers.security.sessions.local')}</td>
                <td data-label={t('servers.security.sessions.colSince')} title={x.since ? fmtDate(x.since) : ''}>{x.since ? fmtRelative(x.since, now) : '—'}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      {/if}
    </section>
  </div>

  {#if pkgs.length}
    <section class="card block">
      <div class="tools">
        <h2 class="card-title ttl">{isWU ? t('servers.security.pkgs.titleWU') : t('servers.security.pkgs.title')}</h2>
        <div class="search">
          <Icon name="search" size={15} />
          <input class="input" type="search" bind:value={q} placeholder={isWU ? t('servers.security.pkgs.searchWU') : t('servers.security.pkgs.search')} aria-label={isWU ? t('servers.security.pkgs.searchWU') : t('servers.security.pkgs.search')} />
        </div>
        <div class="seg" role="group" aria-label={t('servers.security.pkgs.title')}>
          <button aria-pressed={!onlySec} class={{ active: !onlySec }} onclick={() => (onlySec = false)}>{t('servers.security.pkgs.all')} <span class="cnt">{pkgs.length}</span></button>
          <button aria-pressed={onlySec} class={{ active: onlySec }} onclick={() => (onlySec = true)}>{t('servers.security.pkgs.onlySec')} <span class="cnt">{secCount}</span></button>
        </div>
      </div>
      {#if upd?.truncated}
        <div class="alert info note"><Icon name="info" size={16} /><span>{t('servers.security.pkgs.truncated')}</span></div>
      {/if}
      {#if shown.length === 0}
        <div class="none">
          <Icon name="search" size={24} />
          <h3>{t('servers.security.pkgs.noMatch')}</h3>
          <button class="btn" onclick={() => { q = ''; onlySec = false; }}>{t('servers.security.pkgs.clear')}</button>
        </div>
      {:else}
        <table class="table responsive">
          <thead>
            <tr>
              <th>{colName}</th>
              {#if !isWU}<th>{t('servers.security.pkgs.colCurrent')}</th>{/if}
              <th>{colNew}</th>
              <th>{t('servers.security.pkgs.colKind')}</th>
              <th class="num">{t('servers.security.pkgs.colWait')}</th>
            </tr>
          </thead>
          <tbody>
            {#each shown as p (p.name)}
              <tr>
                <td data-label={colName}><span class="mono-name">{p.name}</span></td>
                {#if !isWU}<td data-label={t('servers.security.pkgs.colCurrent')} class="ver">{p.current || '—'}</td>{/if}
                <td data-label={colNew} class={{ ver: !isWU }}>{p.new}</td>
                <td data-label={t('servers.security.pkgs.colKind')}>
                  <span class="tags">
                    {#if p.security}<span class="pill pending sm">{t('servers.security.pkgs.sec')}</span>{:else}<span class="muted small">{t('servers.security.pkgs.regular')}</span>{/if}
                    {#if p.severity}<span class="pill {sevClass(p.severity)} sm">{sevLabel(p.severity)}</span>{/if}
                    {#if p.esm}<span class="pill maintenance sm">{t('servers.security.pkgs.esm')}</span>{/if}
                  </span>
                </td>
                <td data-label={t('servers.security.pkgs.colWait')} class={["num", { hot: pkgOver(p) }]} title={fmtDate(p.first_seen)}>{waitText(p)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      {/if}
    </section>
  {/if}
{/if}

<style>
  .cards {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
    gap: 14px;
    margin-bottom: 14px;
  }
  .sc {
    min-width: 0;
  }
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(320px, 1fr));
    gap: 14px;
    margin-bottom: 14px;
  }
  .two .block {
    min-width: 0;
  }
  .bars {
    display: block;
    width: 100%;
    height: 56px;
    margin-top: 6px;
  }
  .bars rect {
    fill: var(--border);
  }
  .bars rect.on {
    fill: var(--chart-2);
  }
  .axis {
    display: flex;
    justify-content: space-between;
    margin-top: 2px;
  }
  .sh {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
  }
  .card-title {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  .note {
    margin-bottom: 12px;
  }
  .nums {
    display: flex;
    gap: 28px;
    margin-bottom: 8px;
  }
  .nb {
    display: flex;
    flex-direction: column;
  }
  .nv {
    font-size: 1.8rem;
    font-weight: 700;
    line-height: 1.1;
    font-variant-numeric: tabular-nums;
  }
  .nl {
    color: var(--muted);
    font-size: 0.8rem;
  }
  /* İkon + tek metin: metin sarınca ikon ilk satırda kalır (öksüz parça yok). */
  .line {
    display: flex;
    align-items: flex-start;
    gap: 6px;
    margin: 6px 0;
  }
  .line > :global(svg) {
    flex: none;
    margin-top: 0.2em;
  }
  .sub {
    margin: -2px 0 6px;
  }
  .ok {
    color: var(--up);
  }
  .meta {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 4px 14px;
    margin: 12px 0 0;
    font-size: 0.85rem;
  }
  .meta dt {
    color: var(--muted);
  }
  .meta dd {
    margin: 0;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .prof {
    list-style: none;
    margin: 10px 0 0;
    padding: 0;
    display: grid;
    gap: 6px;
  }
  .prof li {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 0.85rem;
  }
  .prof .pn {
    min-width: 80px;
  }
  .prof .pill {
    margin-left: auto;
  }
  .rb {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 10px;
    margin-bottom: 4px;
  }
  .rpk {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    list-style: none;
    margin: 6px 0 0;
    padding: 0;
  }
  .rpk li {
    padding: 2px 8px;
    border-radius: 6px;
    background: var(--input);
    font-size: 0.8rem;
    overflow-wrap: anywhere;
  }
  .wuf {
    list-style: none;
    margin: 6px 0 0;
    padding: 0;
    display: grid;
    gap: 6px;
  }
  .wuf li {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 8px;
    font-size: 0.82rem;
    min-width: 0;
  }
  .wuf .wt {
    flex: 1 1 160px;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .tools {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    margin-bottom: 14px;
  }
  .ttl {
    margin: 0 auto 0 0;
  }
  .search {
    position: relative;
    flex: 0 1 260px;
    min-width: 0;
  }
  .search :global(svg) {
    position: absolute;
    left: 11px;
    top: 50%;
    transform: translateY(-50%);
    color: var(--muted);
    pointer-events: none;
  }
  .search input {
    width: 100%;
    padding-left: 33px;
  }
  .cnt {
    margin-left: 4px;
    opacity: 0.75;
    font-variant-numeric: tabular-nums;
  }
  .none {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 10px;
    padding: 34px 12px;
    color: var(--muted);
    text-align: center;
  }
  .none h3 {
    margin: 0;
    font-size: 0.95rem;
    font-weight: 600;
    color: var(--text-2);
  }
  .eicon {
    color: var(--muted);
    margin-bottom: 6px;
  }
  .mono-name {
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .ver {
    font-size: 0.82rem;
    overflow-wrap: anywhere;
  }
  .tags {
    display: inline-flex;
    flex-wrap: wrap;
    gap: 5px;
  }
  .pill.sm {
    height: 22px;
    font-size: 0.74rem;
  }
  .num {
    text-align: right;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .hot {
    color: var(--down-text-2);
    font-weight: 700;
  }
  @media (max-width: 720px) {
    .ttl {
      flex: 1 1 100%;
    }
    .search,
    .seg {
      flex: 1 1 100%;
    }
    .seg button {
      flex: 1;
    }
    .num {
      text-align: left;
    }
  }
</style>

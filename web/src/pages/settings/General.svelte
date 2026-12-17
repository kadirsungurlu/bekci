<script lang="ts">
  import { onMount } from 'svelte';
  import { api, errorMessage, type AppSettings } from '../../lib/api';
  import { session } from '../../lib/session.svelte';
  import { toast } from '../../lib/ui.svelte';
  import { guardUnsaved, snapshot } from '../../lib/forms';
  import CopyButton from '../../components/CopyButton.svelte';
  import PushKeyCard from '../../components/PushKeyCard.svelte';
  import { LOCALES, i18n, t, tParts, type Locale } from '../../lib/i18n';

  let loaded = $state(false);
  let loadError = $state('');
  let rawDays = $state<number | null>(14);
  let hourlyDays = $state<number | null>(365);
  let certDays = $state('21, 14, 7, 3, 1');
  let domainDays = $state('30, 14, 7, 1');
  let serverCertDays = $state('14, 7, 1');
  let backupKeep = $state<number | null>(7);
  let notifyLang = $state<Locale>('tr');
  let userAgent = $state('');
  let localName = $state('');
  let defaultUA = $state('');
  let agentAuto = $state(true);
  let updateCheck = $state(true);
  let mobileManage = $state(true);
  let monthly = $state(false);
  let weekly = $state(false);
  let require2fa = $state<'' | 'admins' | 'all'>('');
  let idleMin = $state(0);
  let allowNets = $state('');
  let clientIp = $state('');
  let monthlyBusy = $state(false);
  let weeklyBusy = $state(false);
  // Saklama (gün; 0 = süresiz).
  let incidentDays = $state<number | null>(365);
  let captureDays = $state<number | null>(90);
  let auditDays = $state<number | null>(365);
  let stError = $state('');

  // Boşta zaman aşımı seçenekleri (dakika); listede olmayan kayıtlı değer de gösterilir.
  const IDLE = [0, 15, 30, 60, 120, 240, 480, 1440, 10080];
  function idleChoices(cur: number): number[] {
    return IDLE.includes(cur) ? IDLE : [...IDLE, cur].sort((a, b) => a - b);
  }
  function idleLabel(m: number): string {
    if (m === 0) return t('settings.general.idleOff');
    if (m === 1440) return t('settings.general.idleDay');
    if (m === 60) return t('settings.general.idleHour');
    if (m % 1440 === 0) return t('settings.general.idleDays', { n: m / 1440 });
    if (m % 60 === 0) return t('settings.general.idleHours', { n: m / 60 });
    return t('settings.general.idleMinutes', { n: m });
  }

  async function sendMonthlyTest() {
    monthlyBusy = true;
    try {
      const r = await api.monthlySummaryTest();
      toast.success(t('settings.general.monthlySent', { to: r.to }));
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      monthlyBusy = false;
    }
  }

  async function sendWeeklyTest() {
    weeklyBusy = true;
    try {
      const r = await api.monthlySummaryTest('week');
      toast.success(t('settings.general.weeklySent', { to: r.to }));
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      weeklyBusy = false;
    }
  }
  let stBusy = $state(false);

  // Önerilen veritabanı değilse uyarı (tasarım §5.1). timescale: şerit yok.
  let dbMode = $state('');
  const dbWarn = $derived.by(() => {
    switch (dbMode) {
      case 'sqlite':
        return t('settings.general.dbSqlite');
      case 'postgres':
      case 'timescale-apache':
        return t('settings.general.dbPlain');
      default:
        return '';
    }
  });
  const dbDocs = $derived(i18n.locale === 'en' ? 'https://bekci.app/en/docs/database/' : 'https://bekci.app/docs/veritabani/');

  function apply(s: AppSettings) {
    rawDays = s.retention_raw_days;
    hourlyDays = s.retention_hourly_days;
    certDays = (s.cert_days ?? []).join(', ');
    domainDays = (s.domain_days ?? [30, 14, 7, 1]).join(', ');
    serverCertDays = (s.server_cert_days ?? [14, 7, 1]).join(', ');
    backupKeep = s.backup_keep;
    notifyLang = s.notify_lang ?? 'tr';
    userAgent = s.check_user_agent ?? '';
    localName = s.local_location_name ?? '';
    agentAuto = s.agent_auto_update ?? true;
    updateCheck = s.update_check ?? true;
    mobileManage = s.mobile_manage ?? true;
    monthly = s.monthly_summary ?? false;
    weekly = s.weekly_summary ?? false;
    require2fa = s.require_2fa ?? '';
    idleMin = s.session_idle_min ?? 0;
    allowNets = (s.login_allow_nets ?? []).join('\n');
    clientIp = s.client_ip ?? '';
    incidentDays = s.retention_incident_days ?? 365;
    captureDays = s.retention_capture_days ?? 90;
    auditDays = s.retention_audit_days ?? 365;
    if (s.default_user_agent) defaultUA = s.default_user_agent;
    baseline = current();
  }

  // Kaydedilmemiş değişiklik koruması (sayfadan ayrılırken sorulur).
  let baseline = '';
  const current = () =>
    snapshot({
      rawDays,
      hourlyDays,
      certDays: certDays.trim(),
      domainDays: domainDays.trim(),
      serverCertDays: serverCertDays.trim(),
      backupKeep,
      notifyLang,
      userAgent: userAgent.trim(),
      localName: localName.trim(),
      agentAuto,
      updateCheck,
      mobileManage,
      monthly,
      weekly,
      require2fa,
      idleMin,
      allowNets: allowNets.trim(),
      incidentDays,
      captureDays,
      auditDays,
    });
  onMount(() => {
    fetch('/healthz?detail')
      .then((r) => (r.ok ? r.json() : null))
      .then((d) => {
        if (d) dbMode = d.db_mode ?? '';
      })
      .catch(() => {});
  });

  onMount(() => guardUnsaved(() => loaded && !stBusy && !!baseline && current() !== baseline));

  async function load() {
    try {
      apply(await api.settings());
      loaded = true;
      loadError = '';
    } catch (e) {
      loadError = errorMessage(e);
    }
  }
  onMount(load);

  const isInt = (v: number | null, lo: number, hi: number) => v !== null && Number.isInteger(v) && v >= lo && v <= hi;

  async function saveSettings(e: SubmitEvent) {
    e.preventDefault();
    stError = '';
    if (!isInt(rawDays, 1, 90)) return (stError = t('settings.general.errRaw'));
    if (!isInt(hourlyDays, 90, 3650)) return (stError = t('settings.general.errHourly'));
    if (hourlyDays! < rawDays!) return (stError = t('settings.general.errHourlyShort'));
    const parts = certDays
      .split(/[,\s]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    const days = parts.map(Number);
    if (days.some((d) => !Number.isInteger(d) || d < 0 || d > 90))
      return (stError = t('settings.general.errCertDays'));
    if (days.length > 10) return (stError = t('settings.general.errCertCount'));
    const sdays = serverCertDays
      .split(/[,\s]+/)
      .filter(Boolean)
      .map(Number);
    if (sdays.length > 5 || sdays.some((d) => !Number.isInteger(d) || d < 1 || d > 365))
      return (stError = t('settings.general.errServerCertDays'));
    const dparts = domainDays
      .split(/[,\s]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    const ddays = dparts.map(Number);
    if (ddays.some((d) => !Number.isInteger(d) || d < 0 || d > 365)) return (stError = t('settings.general.errDomainDays'));
    if (ddays.length > 10) return (stError = t('settings.general.errDomainCount'));
    if (!isInt(backupKeep, 0, 60)) return (stError = t('settings.general.errBackup'));
    // Saklama: 0 (süresiz) ya da aralık.
    const keepOk = (v: number | null, lo: number) => v === 0 || isInt(v, lo, 3650);
    if (!keepOk(incidentDays, 7)) return (stError = t('settings.general.errIncidentDays'));
    if (!keepOk(captureDays, 1)) return (stError = t('settings.general.errCaptureDays'));
    if (!keepOk(auditDays, 7)) return (stError = t('settings.general.errAuditDays'));
    const ua = userAgent.trim();
    if (ua.length > 300 || /[^\x20-\x7e]/.test(ua)) return (stError = t('settings.general.errUserAgent'));
    const ln = localName.trim();
    if ([...ln].length > 60 || /[\x00-\x1f\x7f]/.test(ln)) return (stError = t('settings.general.errLocalName'));
    stBusy = true;
    try {
      const res = await api.saveSettings({
        retention_raw_days: rawDays!,
        retention_hourly_days: hourlyDays!,
        cert_days: days,
        domain_days: ddays,
        server_cert_days: sdays,
        backup_keep: backupKeep!,
        notify_lang: notifyLang,
        check_user_agent: ua,
        local_location_name: ln,
        agent_auto_update: agentAuto,
        update_check: updateCheck,
        mobile_manage: mobileManage,
        monthly_summary: monthly,
        weekly_summary: weekly,
        require_2fa: require2fa,
        session_idle_min: idleMin,
        login_allow_nets: allowNets.split(/[\s,]+/).filter(Boolean),
        retention_incident_days: incidentDays!,
        retention_capture_days: captureDays!,
        retention_audit_days: auditDays!,
      });
      apply(res);
      session.localName = res.local_location_name ?? '';
      session.idleMin = res.session_idle_min ?? 0;
      toast.success(t('settings.general.saved'));
    } catch (err) {
      stError = errorMessage(err);
    } finally {
      stBusy = false;
    }
  }

  const metricsUrl = `${location.origin}/metrics`;
  const promYaml = `scrape_configs:
  - job_name: uptime
    scheme: ${location.protocol.replace(':', '')}
    metrics_path: /metrics
    static_configs:
      - targets: ['${location.host}']
    basic_auth:
      username: metrics
      password: upk_…`;

</script>

{#if dbWarn}
  <div class="db-warn" role="status">
    <span>{dbWarn}</span>
    <a href={dbDocs} target="_blank" rel="noopener noreferrer">{t('settings.general.dbDocs')}</a>
  </div>
{/if}

<div class="cols">
  <form class="card stack" onsubmit={saveSettings} novalidate>
    <h2 class="card-title">{t('settings.general.retentionTitle')}</h2>
    {#if !loaded}
      {#if loadError}
        <div class="alert error load-err"><span>{loadError}</span> <button type="button" class="btn sm" onclick={load}>{t('common.retry')}</button></div>
      {:else}
        <div class="skeleton" style="height:200px"></div>
      {/if}
    {:else}
      <div class="grid-2">
        <div class="field">
          <label for="raw">{t('settings.general.rawDays')}</label>
          <input id="raw" class="input" type="number" min="1" max="90" bind:value={rawDays} />
          <span class="help">{t('settings.general.rawDaysHelp')}</span>
        </div>
        <div class="field">
          <label for="hourly">{t('settings.general.hourlyDays')}</label>
          <input id="hourly" class="input" type="number" min="90" max="3650" bind:value={hourlyDays} />
          <span class="help">{t('settings.general.hourlyDaysHelp')}</span>
        </div>
      </div>
      <div class="grid-3">
        <div class="field">
          <label for="inc-keep">{t('settings.general.incidentDays')}</label>
          <input id="inc-keep" class="input" type="number" min="0" max="3650" bind:value={incidentDays} />
          <span class="help">{t('settings.general.incidentDaysHelp')}</span>
        </div>
        <div class="field">
          <label for="cap-keep">{t('settings.general.captureDays')}</label>
          <input id="cap-keep" class="input" type="number" min="0" max="3650" bind:value={captureDays} />
          <span class="help">{t('settings.general.captureDaysHelp')}</span>
        </div>
        <div class="field">
          <label for="aud-keep">{t('settings.general.auditDays')}</label>
          <input id="aud-keep" class="input" type="number" min="0" max="3650" bind:value={auditDays} />
          <span class="help">{t('settings.general.auditDaysHelp')}</span>
        </div>
      </div>
      <p class="help nomargin">{t('settings.general.foreverHint')}</p>
      <div class="grid-2">
        <div class="field">
          <label for="cert">{t('settings.general.certDays')}</label>
          <input id="cert" class="input" bind:value={certDays} placeholder={t('settings.general.certDaysPlaceholder')} />
          <span class="help">{t('settings.general.certDaysHelp')}</span>
        </div>
        <div class="field">
          <label for="domd">{t('settings.general.domainDays')}</label>
          <input id="domd" class="input" bind:value={domainDays} placeholder={t('settings.general.domainDaysPlaceholder')} />
          <span class="help">{t('settings.general.domainDaysHelp')}</span>
        </div>
        <div class="field">
          <label for="scert">{t('settings.general.serverCertDays')}</label>
          <input id="scert" class="input" bind:value={serverCertDays} placeholder={t('settings.general.serverCertDaysPlaceholder')} />
          <span class="help">{t('settings.general.serverCertDaysHelp')}</span>
        </div>
      </div>
      <div class="grid-2">
        <div class="field">
          <label for="bk">{t('settings.general.backupKeep')}</label>
          <input id="bk" class="input" type="number" min="0" max="60" bind:value={backupKeep} />
          <span class="help">{t('settings.general.backupKeepHelp')}</span>
        </div>
        <div class="field">
          <label for="nlang">{t('settings.general.notifyLang')}</label>
          <select id="nlang" class="input" bind:value={notifyLang}>
            {#each LOCALES as l (l)}
              <option value={l} lang={l}>{t(`common.languages.${l}`)}</option>
            {/each}
          </select>
          <span class="help">{t('settings.general.notifyLangHelp')}</span>
        </div>
      </div>
      <div class="field">
        <label for="lname">{t('settings.general.localName')}</label>
        <input id="lname" class="input" bind:value={localName} placeholder={t('settings.general.localNameDefault')} maxlength="60" autocomplete="off" />
        <span class="help">{t('settings.general.localNameHelp')}</span>
      </div>
      <div class="field">
        <label for="ua">{t('settings.general.userAgent')}</label>
        <input id="ua" class="input mono" bind:value={userAgent} placeholder={defaultUA} maxlength="300" spellcheck="false" autocomplete="off" />
        <span class="help">{t('settings.general.userAgentHelp')}</span>
      </div>
      <label class="check">
        <input type="checkbox" bind:checked={agentAuto} />
        <span>
          {t('settings.general.agentAutoUpdate')}
          <small>{t('settings.general.agentAutoUpdateHelp')}</small>
        </span>
      </label>
      <label class="check">
        <input type="checkbox" bind:checked={updateCheck} data-testid="update-check" />
        <span>
          {t('settings.general.updateCheck')}
          <small>{t('settings.general.updateCheckHelp')}</small>
        </span>
      </label>
      <label class="check">
        <input type="checkbox" bind:checked={mobileManage} data-testid="mobile-manage" />
        <span>
          {t('settings.general.mobileManage')}
          <small>{t('settings.general.mobileManageHelp')}</small>
        </span>
      </label>
      <div class="check-row">
        <label class="check">
          <input type="checkbox" bind:checked={monthly} data-testid="monthly-summary" />
          <span>
            {t('settings.general.monthly')}
            <small>{t('settings.general.monthlyHelp')}</small>
          </span>
        </label>
        <button class="btn" type="button" disabled={monthlyBusy} onclick={sendMonthlyTest}>
          {#if monthlyBusy}<span class="spinner"></span>{/if}
          {t('settings.general.monthlyTest')}
        </button>
      </div>
      <div class="check-row">
        <label class="check">
          <input type="checkbox" bind:checked={weekly} data-testid="weekly-summary" />
          <span>
            {t('settings.general.weekly')}
            <small>{t('settings.general.weeklyHelp')}</small>
          </span>
        </label>
        <button class="btn" type="button" disabled={weeklyBusy} onclick={sendWeeklyTest}>
          {#if weeklyBusy}<span class="spinner"></span>{/if}
          {t('settings.general.monthlyTest')}
        </button>
      </div>
      <div class="field">
        <label for="req2fa">{t('settings.general.require2fa')}</label>
        <select id="req2fa" class="input" bind:value={require2fa} data-testid="require-2fa">
          <option value="">{t('settings.general.require2faOff')}</option>
          <option value="admins">{t('settings.general.require2faAdmins')}</option>
          <option value="all">{t('settings.general.require2faAll')}</option>
        </select>
        <span class="help">{t('settings.general.require2faHelp')}</span>
      </div>
      <div class="field">
        <label for="idle-min">{t('settings.general.idleMin')}</label>
        <select id="idle-min" class="input" bind:value={idleMin} data-testid="session-idle">
          {#each idleChoices(idleMin) as m (m)}
            <option value={m}>{idleLabel(m)}</option>
          {/each}
        </select>
        <span class="help">{t('settings.general.idleMinHelp')}</span>
      </div>
      <div class="field">
        <label for="allow-nets">{t('settings.general.allowNets')}</label>
        <textarea id="allow-nets" class="input mono" rows="3" bind:value={allowNets} placeholder="203.0.113.0/24&#10;198.51.100.7" spellcheck="false" data-testid="login-allow-nets"></textarea>
        <span class="help">{t('settings.general.allowNetsHelp')}{#if clientIp}{' '}{t('settings.general.allowNetsYou', { ip: clientIp })}{/if}</span>
      </div>
      {#if stError}<div class="alert error" role="alert">{stError}</div>{/if}
      <div class="actions">
        <button class="btn primary" type="submit" disabled={stBusy}>
          {#if stBusy}<span class="spinner"></span>{/if}
          {t('common.save')}
        </button>
      </div>
    {/if}
  </form>

  <div class="stack">
    <div class="card stack prom">
      <h2 class="card-title">Prometheus</h2>
      <p class="text-2 small nomargin">
        {#each tParts('settings.general.promText') as p, i (i)}
          {#if p.slot === 'url'}<code>{metricsUrl}</code>{:else if p.slot === 'link'}<a href="#/settings"
              >{t('settings.general.promLink')}</a
            >{:else}{p.text}{/if}
        {/each}
      </p>
      <div class="copybox"><code>{metricsUrl}</code><CopyButton text={metricsUrl} /></div>
      <div>
        <div class="label">prometheus.yml</div>
        <pre class="yaml">{promYaml}</pre>
        <p class="help nomargin">
          {#each tParts('settings.general.promAlt') as p, i (i)}
            {#if p.slot === 'a'}<code>basic_auth</code>{:else if p.slot === 'b'}<code
                >authorization: {'{'}credentials: upk_…{'}'}</code
              >{:else}{p.text}{/if}
          {/each}
        </p>
      </div>
    </div>
    <PushKeyCard />
    <div class="card">
      <h2 class="card-title">{t('settings.general.about')}</h2>
      <dl>
        <dt>{t('common.version')}</dt>
        <dd class="mono">{session.version || '—'}</dd>
      </dl>
    </div>
  </div>
</div>

<style>
  .check-row {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    flex-wrap: wrap;
  }
  .check-row .check {
    flex: 1 1 320px;
  }
  .check-row .btn {
    flex-shrink: 0;
  }
  .db-warn {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 12px;
    align-items: baseline;
    margin-bottom: 16px;
    padding: 10px 14px;
    border: 1px solid var(--warn, #b7791f);
    border-radius: 8px;
    font-size: 14px;
  }
  .cols {
    display: grid;
    grid-template-columns: minmax(0, 1.3fr) minmax(0, 1fr);
    gap: 16px;
    align-items: start;
  }
  .card-title {
    margin-bottom: 0;
  }
  .actions {
    display: flex;
    justify-content: flex-end;
  }
  .load-err {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
  }
  .nomargin {
    margin: 0;
  }
  .grid-3 {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 12px;
  }
  @media (max-width: 640px) {
    .grid-3 {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  .prom code {
    color: var(--text-2);
    word-break: break-all;
  }
  .prom .copybox code {
    color: var(--text);
  }
  .label {
    font-size: 0.8rem;
    font-weight: 600;
    color: var(--muted);
    margin-bottom: 6px;
  }
  .yaml {
    margin: 0 0 8px;
    padding: 10px 12px;
    background: var(--input);
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    color: var(--text-2);
    overflow-x: auto;
  }
  dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 8px 16px;
    margin: 14px 0 0;
    font-size: 0.92rem;
  }
  dt {
    color: var(--muted);
  }
  dd {
    margin: 0;
    word-break: break-all;
  }
  @media (max-width: 1000px) {
    .cols {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (max-width: 640px) {
    .actions .btn {
      flex: 1;
    }
  }
</style>

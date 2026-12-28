<script lang="ts">
  import { onDestroy, onMount, tick, untrack } from 'svelte';
  import {
    api,
    ApiError,
    errorMessage,
    MASK,
    type ServerSuggestion,
    type ServerView,
    type DownWhen,
    type LocationSetup,
    type MonitorInput,
    type MonitorType,
    type MonitorView,
    type NotificationChannel,
    type Probe,
    type Tag,
    type TryResult,
  } from '../lib/api';
  import { live } from '../lib/live.svelte';
  import { navigate, router } from '../lib/router.svelte';
  import { confirmDialog, toast } from '../lib/ui.svelte';
  import CopyButton from '../components/CopyButton.svelte';
  import { collator, fmtInterval } from '../lib/format';
  import { session } from '../lib/session.svelte';
  import { NOTIFY_LABELS } from '../lib/notifyTypes';
  import { changedDestinations, destinationPhrase, guardUnsaved, markInvalid, snapshot } from '../lib/forms';
  import {
    CATEGORY_LABELS,
    CATEGORY_ORDER,
    GROUP_MODES,
    type GroupMode,
    HTTP_EXTRA_FIELDS,
    JSON_OPS,
    PROM_OPS,
    MONITOR_TYPES,
    hasTimeout,
    hasUpsideDown,
    isRemoteCapable,
    typeDef,
    type MonitorTypeDef,
  } from '../lib/monitorTypes';
  import Icon from '../components/Icon.svelte';
  import HttpStepsEditor from '../components/HttpStepsEditor.svelte';
  import StepResults from '../components/StepResults.svelte';
  import { stepsError, stepsFromConfig, stepsToConfig, type StepsModel } from '../lib/httpSteps';
  import IncomingRoutesEditor, { routesError, routesFromConfig, routesToConfig, type RouteRow } from '../components/IncomingRoutesEditor.svelte';
  import MonitorPicker from '../components/MonitorPicker.svelte';
  import MonitorTemplateBar from '../components/MonitorTemplateBar.svelte';
  import type { MonitorTemplate, MonitorTemplateSettings } from '../lib/api';
  import TagChip from '../components/TagChip.svelte';
  import TagDialog from '../components/TagDialog.svelte';
  import ConfigFields, { fieldConfig, fieldDefaults, fieldError, fieldValues } from '../components/ConfigFields.svelte';
  import { locale, t, tParts, type TKey } from '../lib/i18n';
  import { loadRecent, popularTypes, pushRecent, searchTypes } from '../lib/typePicker';

  let { id }: { id?: number } = $props();
  // svelte-ignore state_referenced_locally
  const isEdit = id !== undefined;
  // Listedeki "Kopyala": kopya durdurulmuş oluşturulur, bu formda kaydedilince başlar.
  const fromClone = isEdit && /[?&]kopya=1\b/.test(router.path);

  // Tip seçici: kategorilere ayrılmış, aranabilir kartlar. Düzenlemede (ve dar
  // ekranda seçim yapıldıktan sonra) yalnızca seçili tip gösterilir.
  let typeQuery = $state('');
  // svelte-ignore state_referenced_locally
  let pickerOpen = $state(!isEdit);
  // Deneysel türler (gerçek serviste denenmemiş; tek kaynak sunucu check.Experimental).
  let experimental = $state(new Set<string>());
  onMount(() => {
    api
      .monitorTypes()
      .then((r) => (experimental = new Set(r.experimental ?? [])))
      .catch(() => {});
  });
  // Son kullanılanlar (bu tarayıcı) ve sık kullanılanlar (bu paneldeki monitörler).
  let recentTypes = $state<string[]>(loadRecent());
  const recentDefs = $derived(recentTypes.map((k) => typeDef(k)).filter((d): d is MonitorTypeDef => !!d));
  const popularDefs = $derived(popularTypes(live.monitors, 6, recentTypes));
  // Gruplar kapalı başlar (300'den çok tip); seçili tipin grubu açık.
  let openGroups = $state(new Set<string>());
  const searching = $derived(typeQuery.trim() !== '');
  const searchResults = $derived(searching ? searchTypes(typeQuery, experimental, t('monitors.form.experimental')) : []);
  const typeGroups = $derived(
    CATEGORY_ORDER.map((c) => ({ key: c, label: CATEGORY_LABELS[c], types: MONITOR_TYPES.filter((d) => d.category === c) })),
  );
  function toggleGroup(c: string) {
    const n = new Set(openGroups);
    if (!n.delete(c)) n.add(c);
    openGroups = n;
  }
  // Seçili tipin grubu açık gelsin (düzenlemede tip sonradan yüklenir).
  $effect(() => {
    const c = typeDef(type)?.category;
    if (c) untrack(() => !openGroups.has(c) && (openGroups = new Set([...openGroups, c])));
  });
  const isGroupOpen = (c: string) => openGroups.has(c);
  /** Klavyeyle gezilen düz sıra: arama sonuçları ya da son + sık + açık gruplar. */
  const kbdList = $derived<MonitorTypeDef[]>(
    searching ? searchResults : [...recentDefs, ...popularDefs, ...typeGroups.filter((g) => isGroupOpen(g.key)).flatMap((g) => g.types)],
  );
  let kbdIdx = $state(-1);
  $effect(() => {
    void typeQuery;
    kbdIdx = searching ? 0 : -1;
  });
  function chooseType(k: MonitorType) {
    recentTypes = pushRecent(k);
    pickType(k);
  }
  function typeSearchKey(e: KeyboardEvent) {
    const n = kbdList.length;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      if (!n) return;
      e.preventDefault();
      kbdIdx = e.key === 'ArrowDown' ? (kbdIdx + 1) % n : (kbdIdx - 1 + n) % n;
      tick().then(() => document.querySelector('.type.kbd')?.scrollIntoView({ block: 'nearest' }));
    } else if (e.key === 'Enter') {
      // Formu göndermesin; vurgulu (aramada ilk) tipi seçsin.
      e.preventDefault();
      const d = kbdList[kbdIdx] ?? (searching ? kbdList[0] : undefined);
      if (d) chooseType(d.key);
    } else if (e.key === 'Escape' && typeQuery) {
      e.preventDefault();
      typeQuery = '';
    }
  }

  const PRESETS = [5, 10, 15, 20, 30, 60, 120, 300, 600, 900, 1800, 3600, 86400];
  /** Kontrol / tekrar deneme aralığı alt sınırı (sn); sunucu: store.MinIntervalSec. */
  const MIN_INTERVAL = 5;
  const METHODS = ['GET', 'HEAD', 'POST', 'PUT', 'PATCH', 'DELETE', 'OPTIONS'];
  const RECORD_TYPES = ['A', 'AAAA', 'CNAME', 'MX', 'NS', 'TXT', 'SOA', 'SRV', 'CAA', 'PTR'];

  let loading = $state(isEdit);
  let loadError = $state('');
  let saving = $state(false);
  let error = $state('');
  let errorEl: HTMLDivElement | undefined = $state();
  /** İlk hatadan sonraki diğer hatalar (hepsi birlikte listelenir). */
  let moreErrors = $state<string[]>([]);
  let showAdvanced = $state(false);

  // Genel
  let type = $state<MonitorType>('http');
  let name = $state('');
  let description = $state('');
  let runbook = $state('');
  let intervalPreset = $state('60');
  let customInterval = $state<number | null>(60);
  // Push: beklenen aralığın üstüne eklenen tolerans (sn); 0 = yok.
  let pushGrace = $state<number | null>(0);
  let pushMaxRuntime = $state<number | null>(0);
  let pushKwDown = $state('');
  let pushKwUp = $state('');
  // Push zamanlaması: aralık (son sinyalden itibaren) ya da cron (beklenen zamanlar).
  let pushMode = $state<'interval' | 'cron'>('interval');
  let pushCron = $state('');
  let pushTz = $state('Europe/Istanbul');
  let cronPreview = $state<string[]>([]);
  let cronPreviewErr = $state('');
  const timezones: string[] = (() => {
    try {
      return typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : [];
    } catch {
      return [];
    }
  })();
  // Önizleme: ifade değişince 400 ms sonra sunucudan sonraki üç zaman alınır.
  $effect(() => {
    const expr = pushCron.trim();
    const tz = pushTz.trim() || 'Europe/Istanbul';
    if (type !== 'push' || pushMode !== 'cron' || !expr) {
      cronPreview = [];
      cronPreviewErr = '';
      return;
    }
    let stale = false;
    const h = setTimeout(async () => {
      try {
        const r = await api.pushCronPreview(expr, tz);
        if (stale) return;
        cronPreview = r.next.map((v) =>
          new Date(v).toLocaleString(locale(), { timeZone: r.tz, weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }),
        );
        cronPreviewErr = '';
      } catch (e) {
        if (stale) return;
        cronPreview = [];
        cronPreviewErr = e instanceof Error ? e.message : String(e);
      }
    }, 400);
    return () => {
      stale = true;
      clearTimeout(h);
    };
  });
  let retryInterval = $state<number | null>(null);
  // Yeni monitör varsayılanları: 1 tekrar deneme (tek anlık hata alarm
  // üretmesin) ve aralığın yarısını geçmeyen zaman aşımı (kullanıcı elle
  // değiştirmediği sürece aralıkla birlikte güncellenir).
  let maxRetries = $state<number | null>(1);
  let recoveryRetries = $state<number | null>(0);
  let flapChanges = $state<number | null>(0);
  let flapWindow = $state<number | null>(30);
  let timeout = $state<number | null>(30);
  let timeoutAuto = $state(true);
  let resendEvery = $state<number | null>(0);
  // Yavaş yanıt eşiği (ms; 0 = kapalı) ve ortalama penceresi (kontrol sayısı).
  let slowMs = $state<number | null>(0);
  let slowChecks = $state<number | null>(3);
  let slowFactor = $state<number | null>(0);
  let slowMinMs = $state<number | null>(0);
  let upsideDown = $state(false);

  // Bildirimler
  let channels = $state.raw<NotificationChannel[]>([]);
  let notifIds = $state<number[]>([]);
  // Çalıştığı sunucu: hedef bir sunucuyla eşleşirse öneri gelir; yeni monitörde seçim
  // doldurulur, kaydetmek yine kullanıcının işidir. Elle seçim öneriyle ezilmez.
  let serverId = $state(0);
  let dependsOn = $state(0);
  // Üst monitör adayları: kendisi ve zinciri kendisine dönen (alt) monitörler hariç.
  const parentOptions = $derived.by(() => {
    const byId = new Map(live.monitors.map((m) => [m.id, m]));
    const reachesSelf = (mid: number) => {
      for (let cur: number | undefined = mid, n = 0; cur && n < 25; n++) {
        if (cur === id) return true;
        cur = byId.get(cur)?.depends_on;
      }
      return false;
    };
    return live.monitors
      .filter((m) => !isEdit || !reachesSelf(m.id))
      .slice()
      .sort((a, b) => a.name.localeCompare(b.name));
  });
  let serverTouched = $state(false);
  let servers = $state.raw<ServerView[]>([]);
  let suggestion = $state.raw<ServerSuggestion['matches'][number] | null>(null);
  // Etiket kuralıyla bağlı kanallar (yalnızca gösterim; kanalın kurallarından yönetilir).
  let tagNotifIds = $state<number[]>([]);
  let channelsLoaded = $state(false);
  let channelsOk = false;

  // HTTP
  let url = $state('');
  let method = $state('GET');
  let headers = $state('');
  let body = $state('');
  // GraphQL (ÜRÜN-91): sorgu doluysa istek POST {query, variables} olarak gider.
  let bodyMode = $state<'raw' | 'graphql'>('raw');
  let gqlQuery = $state('');
  let gqlVars = $state('');
  let basicUser = $state('');
  let basicPass = $state('');
  let authMethod = $state<'' | 'ntlm'>('');
  let acceptedCodes = $state('200-399');
  let maxRedirects = $state<number | null>(10);
  let ignoreTls = $state(false);
  let cacheBust = $state(false);
  let certExpiry = $state(true);
  // ÜRÜN-133: '' kapalı | 'unexpected' | 'any'
  let certChange = $state('');
  // Alan adı bitiş uyarısı (RDAP; monitör düzeyinde, http/dns/tlscert).
  let domainExpiry = $state(true);
  const hasDomainExpiry = (ty: string) => ty === 'http' || ty === 'dns' || ty === 'tlscert';
  let contentMode = $state<'none' | 'keyword' | 'json' | 'prom'>('none');
  let keyword = $state('');
  let keywordInvert = $state(false);
  let keywordCase = $state(false);
  // ÜRÜN-26: sayfa içeriği değişince bildir (gövde ya da ifadenin ilk grubu).
  let contentChange = $state(false);
  let contentRegex = $state('');
  let jsonPath = $state('');
  let jsonOp = $state('==');
  let jsonExpected = $state('');
  // ÜRÜN-100: Prometheus/OpenMetrics metrik eşiği.
  let promMetric = $state('');
  let promOp = $state('==');
  let promValue = $state('');
  // ÜRÜN-5: yanıt başlığı doğrulamaları + yanıt süresi sınırı (http).
  type HdrAssert = { name: string; op: 'exists' | 'equals' | 'contains' | 'regex'; value: string };
  let hdrAsserts = $state<HdrAssert[]>([]);
  let stepsModel = $state<StepsModel>(stepsFromConfig({}));
  let incRoutes = $state<RouteRow[]>([]);
  let maxMs = $state<number | null>(0);
  const HDR_OPS = ['exists', 'equals', 'contains', 'regex'] as const;

  // TCP / Ping / DNS
  let host = $state('');
  let port = $state<number | null>(null);
  let pingCount = $state<number | null>(3);
  let pingMaxLoss = $state<number | null>(0);
  let pingMaxMs = $state<number | null>(0);
  // IP sürümü zorlama (ÜRÜN-10): '' = otomatik, '4' | '6'.
  const IP_FAMILY_TYPES = ['http', 'http_steps', 'tcp', 'ping', 'tlscert'];
  let ipFamily = $state<'' | '4' | '6'>('');
  let dnsServer = $state('1.1.1.1');
  let dnsPort = $state<number | null>(53);
  let recordType = $state('A');
  let dnsExpected = $state('');
  let dnsSec = $state(false);
  let dnsAllNS = $state(false);
  let dnsResolvers = $state('');
  let dnsChange = $state(false);

  // Grup
  let groupIds = $state<number[]>([]);
  let groupMode = $state<GroupMode>('any_down');
  let groupPercent = $state<number | null>(50);

  // Kayıt defterinde alanlarıyla tanımlı (özel bölümü olmayan) tipler
  let extra = $state<Record<string, string>>({});
  const def = $derived(typeDef(type));
  const genericFields = $derived(def?.fields ?? []);
  const hasAdvancedFields = $derived(genericFields.some((f) => f.advanced));

  // HTTP ekleri: proxy, mTLS, OAuth2
  let httpExtra = $state<Record<string, string>>(fieldDefaults(HTTP_EXTRA_FIELDS));

  // Düzenlenen monitörün kayıtlı tipi ve ayarı: tip değiştirilip geri dönülürse değerler (maskeli şifreler dahil) geri gelir.
  let origType: MonitorType | null = null;
  let origConfig: Record<string, unknown> = {};

  // Etiketler
  let allTags = $state.raw<Tag[]>([]);
  let tagsLoaded = $state(false);
  let mtags = $state<{ id: number; value: string }[]>([]);
  let origTags: { id: number; value: string }[] = [];
  let tagPick = $state('');
  let tagDialogOpen = $state(false);
  let tagDialogKey = $state(0);
  const tagById = $derived(new Map(allTags.map((t) => [t.id, t])));
  const addableTags = $derived(allTags.filter((t) => !mtags.some((m) => m.id === t.id)).sort((a, b) => collator.compare(a.name, b.name)));

  // Konumlar (kontrol noktaları)
  let probes = $state.raw<Probe[]>([]);
  let probesLoaded = $state(false);
  let locLocal = $state(true);
  let locProbeIds = $state<number[]>([]);
  let locDownWhen = $state<DownWhen>('any');
  let locNotify = $state(false);
  let origLoc: LocationSetup = { include_local: true, probe_ids: [], down_when: 'any', notify_partial: false };
  const remoteOk = $derived(isRemoteCapable(type));
  const DOWN_WHEN: { v: DownWhen; l: TKey }[] = [
    { v: 'any', l: 'monitors.form.dwAny' },
    { v: 'majority', l: 'monitors.form.dwMajority' },
    { v: 'all', l: 'monitors.form.dwAll' },
  ];

  const interval = $derived(intervalPreset === 'custom' ? (customInterval ?? 0) : Number(intervalPreset));
  /** Zaman aşımı kontrol aralığını aşamaz (tekrar deneme aralığından uzun olabilir: kontroller sırayla). */
  const timeoutLimit = $derived(interval || 0);
  const timeoutTooLong = $derived(hasTimeout(type) && timeout !== null && timeoutLimit >= MIN_INTERVAL && timeout > timeoutLimit);
  /** Aralık seçimi elle girilmiş zaman aşımının altına inerse zaman aşımı kırpılır (aralığın yarısı) ve bildirilir. */
  let timeoutClipped = $state<number | null>(null);
  function clipTimeout() {
    if (timeoutAuto || !hasTimeout(type) || timeout === null || interval < MIN_INTERVAL || timeout <= interval) return;
    timeout = Math.max(1, Math.floor(interval / 2));
    timeoutClipped = timeout;
  }
  $effect(() => {
    if (timeoutAuto && hasTimeout(type) && interval >= MIN_INTERVAL) timeout = Math.min(30, Math.max(1, Math.floor(interval / 2)));
  });

  const str = (c: Record<string, unknown>, k: string, d = '') => (typeof c[k] === 'string' ? (c[k] as string) : d);
  const num = (c: Record<string, unknown>, k: string, d: number) => (typeof c[k] === 'number' ? (c[k] as number) : d);
  const bool = (c: Record<string, unknown>, k: string, d: boolean) => (typeof c[k] === 'boolean' ? (c[k] as boolean) : d);

  // Push adresi (yalnızca düzenlemede; kaydedildikten sonra görünür).
  let pushToken = $state('');
  const pushUrl = $derived(pushToken ? `${location.origin}/api/push/${pushToken}` : '');
  const pushRunCmd = $derived(
    pushUrl ? `curl -fsS -m 10 "${pushUrl}/start"\n./job.sh; curl -fsS -m 10 "${pushUrl}/$?"` : '',
  );
  let regenerating = $state(false);
  async function regeneratePush() {
    if (!isEdit) return;
    const ok = await confirmDialog({
      title: t('monitors.form.pushRegenerate'),
      message: t('monitors.form.pushRegenerateMsg'),
      confirmText: t('monitors.form.pushRegenerate'),
      danger: true,
    });
    if (!ok) return;
    regenerating = true;
    try {
      const res = await api.regeneratePushToken(id!);
      pushToken = res.push_token ?? '';
      live.upsert(res);
      toast.success(t('monitors.form.pushRegenerated'));
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      regenerating = false;
    }
  }

  function fill(m: MonitorView) {
    serverId = m.server_id ?? 0;
    dependsOn = m.depends_on ?? 0;
    pushToken = m.push_token ?? '';
    type = m.type;
    name = m.name;
    description = m.description;
    runbook = m.runbook_url ?? '';
    if (PRESETS.includes(m.interval)) intervalPreset = String(m.interval);
    else {
      intervalPreset = 'custom';
      customInterval = m.interval;
    }
    retryInterval = m.retry_interval === m.interval ? null : m.retry_interval;
    maxRetries = m.max_retries;
    recoveryRetries = m.recovery_retries ?? 0;
    flapChanges = m.flap_changes ?? 0;
    flapWindow = m.flap_window_min || 30;
    timeout = m.timeout;
    timeoutAuto = false;
    resendEvery = m.resend_every;
    slowMs = m.slow_ms ?? 0;
    slowChecks = m.slow_checks || 3;
    slowFactor = m.slow_factor ?? 0;
    slowMinMs = m.slow_min_ms ?? 0;
    domainExpiry = m.domain_expiry ?? true;
    upsideDown = m.upside_down;
    notifIds = [...m.notification_ids];
    tagNotifIds = [...(m.tag_notification_ids ?? [])];
    mtags = (m.tags ?? []).map((t) => ({ id: t.id, value: t.value }));
    origTags = mtags.map((t) => ({ ...t }));
    if (m.locations) {
      origLoc = {
        include_local: m.locations.include_local,
        probe_ids: [...(m.locations.probe_ids ?? [])],
        down_when: m.locations.down_when || 'any',
        notify_partial: !!m.locations.notify_partial,
      };
      locLocal = origLoc.include_local;
      locProbeIds = [...origLoc.probe_ids];
      locDownWhen = origLoc.down_when;
      locNotify = !!origLoc.notify_partial;
    }

    const c = m.config ?? {};
    origType = m.type;
    origConfig = c;
    pushGrace = num(c, 'grace_sec', 0);
    pushMaxRuntime = num(c, 'max_runtime_sec', 0);
    pushKwDown = str(c, 'body_keyword_down');
    pushKwUp = str(c, 'body_keyword_up');
    ipFamily = c.ip_family === '4' || c.ip_family === '6' ? c.ip_family : '';
    pushCron = str(c, 'cron');
    pushTz = str(c, 'tz', 'Europe/Istanbul') || 'Europe/Istanbul';
    pushMode = pushCron ? 'cron' : 'interval';
    switch (m.type) {
      case 'http': {
        url = str(c, 'url');
        method = str(c, 'method', 'GET') || 'GET';
        headers = str(c, 'headers');
        body = str(c, 'body');
        gqlQuery = str(c, 'graphql_query');
        gqlVars = str(c, 'graphql_variables');
        bodyMode = gqlQuery ? 'graphql' : 'raw';
        basicUser = str(c, 'basic_user');
        basicPass = str(c, 'basic_pass');
        authMethod = str(c, 'auth_method') === 'ntlm' ? 'ntlm' : '';
        const codes = Array.isArray(c.accepted_codes) ? (c.accepted_codes as string[]) : ['200-399'];
        acceptedCodes = codes.join(', ');
        maxRedirects = num(c, 'max_redirects', 10);
        ignoreTls = bool(c, 'ignore_tls', false);
        cacheBust = bool(c, 'cache_bust', false);
        certExpiry = bool(c, 'cert_expiry', true);
        certChange = str(c, 'cert_change');
        keyword = str(c, 'keyword');
        keywordInvert = bool(c, 'keyword_invert', false);
        keywordCase = bool(c, 'keyword_case', false);
        contentChange = bool(c, 'content_change', false);
        contentRegex = str(c, 'content_regex');
        jsonPath = str(c, 'json_path');
        jsonOp = str(c, 'json_op', '==') || '==';
        jsonExpected = str(c, 'json_expected');
        promMetric = str(c, 'prom_metric');
        promOp = str(c, 'prom_op', '==') || '==';
        promValue = str(c, 'prom_value');
        hdrAsserts = Array.isArray(c.header_asserts)
          ? (c.header_asserts as HdrAssert[]).map((a) => ({ name: a.name ?? '', op: a.op ?? 'exists', value: a.value ?? '' }))
          : [];
        maxMs = num(c, 'max_ms', 0);
        contentMode = promMetric ? 'prom' : jsonPath ? 'json' : keyword ? 'keyword' : 'none';
        httpExtra = fieldValues(HTTP_EXTRA_FIELDS, c);
        break;
      }
      case 'tcp':
        host = str(c, 'host');
        port = num(c, 'port', 0) || null;
        break;
      case 'ping':
        host = str(c, 'host');
        pingCount = num(c, 'count', 3);
        pingMaxLoss = num(c, 'max_loss_pct', 0);
        pingMaxMs = num(c, 'max_ms', 0);
        break;
      case 'dns':
        host = str(c, 'host');
        dnsServer = str(c, 'server', '1.1.1.1');
        dnsPort = num(c, 'port', 53);
        recordType = str(c, 'record_type', 'A') || 'A';
        dnsExpected = str(c, 'expected');
        dnsSec = c.dnssec === true;
        dnsAllNS = c.all_ns === true;
        dnsResolvers = Array.isArray(c.resolvers) ? (c.resolvers as string[]).join(', ') : '';
        dnsChange = c.change_alert === true;
        break;
      case 'http_steps':
        stepsModel = stepsFromConfig(c);
        break;
      case 'incoming':
        incRoutes = routesFromConfig(c);
        break;
      case 'group':
        groupIds = Array.isArray(c.monitor_ids) ? (c.monitor_ids as number[]).slice() : [];
        groupMode = c.mode === 'all_down' || c.mode === 'percent_down' ? c.mode : 'any_down';
        groupPercent = typeof c.percent === 'number' ? c.percent : 50;
        break;
      default: {
        const f = typeDef(m.type)?.fields;
        if (f) extra = fieldValues(f, c);
      }
    }
  }

  function pickType(nt: MonitorType) {
    const pristine = !isEdit && !isDirty();
    if (nt !== type) {
      clearedSecrets = [];
      const prevHost = ['tcp', 'ping', 'dns'].includes(type) ? host.trim() : '';
      type = nt;
      // RBL listeleri sık sorguyu engeller; sunucu en az 1 saat ister.
      if ((nt === 'rbl' || nt === 'mailauth' || nt === 'snds' || nt === 'ct') && interval < 3600) intervalPreset = '3600';
      // Her tur bir ileti gönderir: sunucu en az 5 dk ister.
      if ((nt === 'mailrt' || nt === 'statuspage' || nt === 's3') && interval < 300) intervalPreset = '300';
      // Her turda N istek: sunucu en az 60 sn ister.
      if (nt === 'http_steps') {
        if (interval < 60) intervalPreset = '60';
        stepsModel = stepsFromConfig(nt === origType ? origConfig : {});
      }
      if (nt === 'incoming') incRoutes = routesFromConfig(nt === origType ? origConfig : {});
      const f = typeDef(nt)?.fields;
      if (f) {
        if (nt === origType) extra = fieldValues(f, origConfig);
        else {
          extra = fieldDefaults(f);
          // Önceki tipte girilen adres/sunucu yeni tipe taşınır.
          if (prevHost && f.some((x) => x.key === 'host')) extra.host = prevHost;
        }
      }
    }
    // Yeni monitörde yalnızca tip seçmek "kaydedilmemiş değişiklik" sayılmasın.
    if (pristine) tick().then(resetBaseline);
    // Dar ekranda uzun listeyi kapatıp forma geç.
    if (!isEdit && matchMedia('(max-width: 640px)').matches) {
      pickerOpen = false;
      tick().then(() => document.getElementById('name')?.focus());
    }
  }

  /** Ad boşsa girilen adres/sunucudan bir ad önerir. */
  function suggestName(v: string) {
    if (name.trim()) return;
    try {
      const u = new URL(v);
      if (u.hostname) {
        name = u.hostname;
        return;
      }
    } catch {
      /* adres değil */
    }
    name = v.length > 60 ? v.slice(0, 60) : v;
  }

  let unsubProbe: (() => void) | undefined;
  // Hedef değişince sunucu önerisi (yazarken her tuşta değil).
  let suggestTimer: ReturnType<typeof setTimeout> | undefined;
  let suggestSeq = 0;
  $effect(() => {
    const ready = servers.length > 0 && !loading;
    const cfg = ready ? JSON.stringify(buildConfig()) : '';
    clearTimeout(suggestTimer);
    if (!ready) return;
    const kind = type;
    suggestTimer = setTimeout(async () => {
      const seq = ++suggestSeq;
      try {
        const r = await api.monitorServerSuggestion(kind, JSON.parse(cfg));
        if (seq !== suggestSeq) return;
        suggestion = r.matches.length === 1 ? r.matches[0] : null;
        if (suggestion && !isEdit && !serverTouched) serverId = suggestion.server_id;
      } catch {
        suggestion = null; // öneri isteğe bağlı: hata formu etkilemez
      }
    }, 700);
  });

  onDestroy(() => unsubProbe?.());

  onMount(async () => {
    api
      .tags()
      .then((list) => (allTags = list))
      .catch(() => (allTags = []))
      .finally(() => (tagsLoaded = true));
    api
      .probes()
      .then((list) => (probes = list))
      .catch(() => (probes = []))
      .finally(() => (probesLoaded = true));
    unsubProbe = live.onProbe((ev) => {
      // Hat geçişi yükünde online yoktur: yalnız gelen alanlar birleştirilir.
      if (ev.online === undefined) return;
      const online = ev.online;
      probes = probes.map((p) => (p.id === ev.probe_id ? { ...p, online, last_seen_at: ev.last_seen_at || p.last_seen_at } : p));
    });
    api
      .listServers()
      .then((list) => (servers = list.slice().sort((a, b) => a.name.localeCompare(b.name))))
      .catch(() => {}); // seçici isteğe bağlı: alınamazsa gizli kalır
    const chP = api
      .notifications()
      .then((list) => {
        channels = list;
        channelsOk = true;
        if (!isEdit) notifIds = list.filter((n) => n.is_default).map((n) => n.id);
      })
      .catch(() => {
        channels = [];
      })
      .finally(() => (channelsLoaded = true));
    if (isEdit) {
      try {
        const d = await api.monitor(id!);
        fill(d.monitor);
      } catch (e) {
        loadError = e instanceof ApiError && e.status === 404 ? t('monitors.form.notFound') : errorMessage(e);
      } finally {
        loading = false;
      }
    }
    await chP;
    await tick();
    resetBaseline();
  });

  onMount(() => guardUnsaved(isDirty));

  // Yardımcı davranışlar ------------------------------------------------------------
  function urlBlur() {
    const u = url.trim();
    if (u && !/^[a-z][a-z0-9+.-]*:\/\//i.test(u)) url = 'https://' + u;
    if (!name.trim()) {
      try {
        name = new URL(url).hostname;
      } catch {
        /* geçersiz adres */
      }
    }
  }
  function hostBlur() {
    if (!name.trim() && host.trim()) name = host.trim();
  }

  /** Kabul edilen durum kodu: 100-599 arası kod, küçükten büyüğe aralık veya 2xx gibi sınıf. */
  function validCode(c: string): boolean {
    if (/^[1-5]xx$/i.test(c)) return true;
    const m = c.match(/^(\d{3})(?:-(\d{3}))?$/);
    if (!m) return false;
    const lo = Number(m[1]);
    const hi = m[2] ? Number(m[2]) : lo;
    return lo >= 100 && hi <= 599 && lo <= hi;
  }

  function parseCodes(): string[] {
    return acceptedCodes
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean);
  }

  const inRange = (v: number | null, lo: number, hi: number) =>
    v !== null && Number.isInteger(v) && v >= lo && v <= hi;

  /** Hata metni, hatanın gelişmiş ayarlarda olup olmadığı ve hatalı alanın kimliği. */
  type Invalid = { msg: string; advanced?: boolean; field?: string };

  /**
   * Formdaki tüm hatalar (ilk hata ilk sırada): kullanıcı hataları tek tek
   * düzeltmek zorunda kalmasın. Her alan grubu kendi ilk hatasını verir.
   */
  function validateAll(): Invalid[] {
    const checks: (() => Invalid | null)[] = [
      () =>
        !name.trim()
          ? { msg: t('monitors.form.v.nameRequired'), field: 'name' }
          : name.trim().length > 100
            ? { msg: t('monitors.form.v.nameTooLong'), field: 'name' }
            : null,
      () =>
        !inRange(interval, MIN_INTERVAL, 86400)
          ? { msg: t('monitors.form.v.intervalRange'), field: intervalPreset === 'custom' ? 'cint' : 'int' }
          : null,
      () => (type === 'push' && !inRange(pushGrace ?? 0, 0, 86400) ? { msg: t('monitors.form.v.pushGraceRange'), field: 'pgrace' } : null),
      () => (type === 'push' && !inRange(pushMaxRuntime ?? 0, 0, 86400) ? { msg: t('monitors.form.v.pushMaxRuntimeRange'), field: 'pmaxrun' } : null),
      () => (type === 'push' && pushMode === 'cron' && !pushCron.trim() ? { msg: t('monitors.form.v.pushCronRequired'), field: 'pcron' } : null),
      validateType,
      () => (showLocations && !locLocal && locProbeIds.length === 0 ? { msg: t('monitors.form.v.locEmpty') } : null),
      () =>
        retryInterval !== null && !inRange(retryInterval, MIN_INTERVAL, 86400)
          ? { msg: t('monitors.form.v.retryIntervalRange'), advanced: true, field: 'ri' }
          : null,
      () => (!inRange(maxRetries, 0, 20) ? { msg: t('monitors.form.v.retriesRange'), advanced: true, field: 'mr' } : null),
      () =>
        type !== 'manual' && !inRange(recoveryRetries, 0, 10)
          ? { msg: t('monitors.form.v.recoveryRange'), advanced: true, field: 'rr' }
          : null,
      () =>
        type !== 'manual' && flapChanges !== 0 && !inRange(flapChanges, 3, 20)
          ? { msg: t('monitors.form.v.flapRange'), advanced: true, field: 'fc' }
          : null,
      () =>
        type !== 'manual' && !!flapChanges && !inRange(flapWindow, 5, 1440)
          ? { msg: t('monitors.form.v.flapWindowRange'), advanced: true, field: 'fw' }
          : null,
      () =>
        hasTimeout(type) && !inRange(timeout, 1, 300)
          ? { msg: t('monitors.form.v.timeoutRange'), advanced: true, field: 'to' }
          : timeoutTooLong
            ? { msg: t('monitors.form.v.timeoutInterval'), advanced: true, field: 'to' }
            : null,
      () => (!inRange(resendEvery, 0, 10000) ? { msg: t('monitors.form.v.resendRange'), advanced: true, field: 're' } : null),
      () => (!inRange(slowMs ?? 0, 0, 600000) ? { msg: t('monitors.form.v.slowMsRange'), advanced: true, field: 'sm' } : null),
      () => (((slowMs ?? 0) > 0 || (slowFactor ?? 0) > 0) && !inRange(slowChecks ?? 0, 1, 100) ? { msg: t('monitors.form.v.slowChecksRange'), advanced: true, field: 'sc' } : null),
      () => ((slowFactor ?? 0) !== 0 && !inRange(slowFactor ?? 0, 1.2, 20) ? { msg: t('monitors.form.v.slowFactorRange'), advanced: true, field: 'sf' } : null),
      () => (!inRange(slowMinMs ?? 0, 0, 600000) ? { msg: t('monitors.form.v.slowMinMsRange'), advanced: true, field: 'smm' } : null),
      () =>
        description.trim().length > 500 ? { msg: t('monitors.form.v.descTooLong'), advanced: true, field: 'desc' } : null,
      () =>
        runbook.trim() !== '' && (runbook.trim().length > 500 || !/^https?:\/\/[^\s/]+\S*$/i.test(runbook.trim()))
          ? { msg: t('monitors.form.v.runbookInvalid'), advanced: true, field: 'runbook' }
          : null,
    ];
    return checks.map((c) => c()).filter((v): v is Invalid => v !== null);
  }

  /** Türe özgü alanların ilk hatası. */
  function validateType(): Invalid | null {
    switch (type) {
      case 'http': {
        if (!/^https?:\/\/[^\s/]+/i.test(url.trim())) return { msg: t('monitors.form.v.urlInvalid'), field: 'url' };
        const codes = parseCodes();
        const bad = codes.find((c) => !validCode(c));
        if (bad)
          return {
            msg: t('monitors.form.v.badCode', { code: bad }),
            advanced: true,
            field: 'codes',
          };
        if (!inRange(maxRedirects, 0, 30)) return { msg: t('monitors.form.v.redirectsRange'), advanced: true, field: 'rd' };
        if (contentMode === 'keyword' && !keyword) return { msg: t('monitors.form.v.keywordRequired'), advanced: true, field: 'kw' };
        if (!inRange(maxMs ?? 0, 0, 300000)) return { msg: t('monitors.form.v.maxMsRange'), advanced: true, field: 'mxms' };
        for (const [i, a] of hdrAsserts.entries()) {
          if (!a.name.trim() && !a.value.trim()) continue;
          if (!/^[!#$%&'*+\-.^_`|~0-9A-Za-z]+$/.test(a.name.trim())) return { msg: t('monitors.form.v.hdrName'), advanced: true, field: `ha-n${i}` };
          if (a.op !== 'exists' && !a.value) return { msg: t('monitors.form.v.hdrValue'), advanced: true, field: `ha-v${i}` };
        }
        if (contentMode === 'json' && !jsonPath.trim()) return { msg: t('monitors.form.v.jsonPathRequired'), advanced: true, field: 'jp' };
        if (contentMode === 'prom') {
          if (!/^[A-Za-z_:][A-Za-z0-9_:]*\s*(\{.*\})?$/.test(promMetric.trim())) return { msg: t('monitors.form.v.promMetric'), advanced: true, field: 'pm' };
          if (!/^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$|^([+-]?Inf|NaN)$/.test(promValue.trim()))
            return { msg: t('monitors.form.v.promValue'), advanced: true, field: 'pv' };
        }
        if (bodyMode === 'graphql') {
          if (!gqlQuery.trim()) return { msg: t('monitors.form.v.gqlQueryRequired'), advanced: true, field: 'gqlq' };
          if (gqlVars.trim()) {
            let v: unknown = null;
            try {
              v = JSON.parse(gqlVars);
            } catch {
              /* aşağıda */
            }
            if (!v || typeof v !== 'object' || Array.isArray(v)) return { msg: t('monitors.form.v.gqlVarsObject'), advanced: true, field: 'gqlv' };
          }
        }
        if (method === 'HEAD' && contentMode !== 'none' && bodyMode !== 'graphql')
          return { msg: t('monitors.form.v.headNoBody'), advanced: true, field: 'method' };
        const xe = fieldError(HTTP_EXTRA_FIELDS, httpExtra);
        if (xe) return { msg: xe.msg, advanced: true, field: `hx-${xe.key}` };
        const x = httpExtra;
        if (x.proxy_url.trim() && x.proxy_pass && !x.proxy_user.trim())
          return { msg: t('monitors.form.v.proxyUserRequired'), advanced: true, field: 'hx-proxy_user' };
        // Sertifika silindiyse kayıtlı (maskeli) anahtar da kaldırılacak: dolu sayılmaz.
        const keySet = !!x.tls_key.trim() && !(x.tls_key === MASK && !x.tls_cert.trim());
        if (!!x.tls_cert.trim() !== keySet)
          return {
            msg: t('monitors.form.v.certKeyPair'),
            advanced: true,
            field: x.tls_cert.trim() ? 'hx-tls_key' : 'hx-tls_cert',
          };
        if (x.oauth_token_url.trim()) {
          if (!x.oauth_client_id.trim() || !x.oauth_client_secret)
            return {
              msg: t('monitors.form.v.oauthRequired'),
              advanced: true,
              field: x.oauth_client_id.trim() ? 'hx-oauth_client_secret' : 'hx-oauth_client_id',
            };
          if (basicUser || basicPass) return { msg: t('monitors.form.v.oauthBasic'), advanced: true, field: 'bu' };
        }
        break;
      }
      case 'tcp':
        if (!host.trim()) return { msg: t('monitors.form.v.hostRequired'), field: 'host' };
        if (!inRange(port, 1, 65535)) return { msg: t('monitorTypes.f.portRange'), field: 'port' };
        break;
      case 'ping':
        if (!host.trim()) return { msg: t('monitors.form.v.hostRequired'), field: 'host' };
        if (!inRange(pingCount, 1, 10)) return { msg: t('monitors.form.v.pingCount'), field: 'count' };
        if (!inRange(pingMaxLoss ?? 0, 0, 99)) return { msg: t('monitors.form.v.pingMaxLoss'), field: 'pmaxloss' };
        if (!inRange(pingMaxMs ?? 0, 0, 60000)) return { msg: t('monitors.form.v.pingMaxMs'), field: 'pmaxms' };
        break;
      case 'dns':
        if (!host.trim()) return { msg: t('monitors.form.v.domainRequired'), field: 'host' };
        if (!inRange(dnsPort, 1, 65535)) return { msg: t('monitors.form.v.dnsPortRange'), field: 'dport' };
        break;
      case 'http_steps': {
        if (interval < 60) return { msg: t('monitors.steps.v.interval'), field: intervalPreset === 'custom' ? 'cint' : 'int' };
        const se = stepsError(stepsModel);
        if (se) return se;
        break;
      }
      case 'group':
        if (groupIds.length === 0) return { msg: t('monitors.form.v.groupEmpty') };
        if (isEdit && groupIds.includes(id!)) return { msg: t('monitors.form.v.groupSelf') };
        if (groupMode === 'percent_down' && !inRange(groupPercent, 0, 99)) return { msg: t('monitors.form.v.groupPercent'), field: 'grp-pct' };
        break;
      case 'incoming': {
        const re = routesError(incRoutes);
        if (re) return { msg: re, advanced: true };
        const fe = fieldError(genericFields, extra);
        if (fe) return { ...fe, field: `${fe.advanced ? 'mta' : 'mt'}-${fe.key}` };
        break;
      }
      default:
        if (genericFields.length) {
          const fe = fieldError(genericFields, extra);
          if (fe) return { ...fe, field: `${fe.advanced ? 'mta' : 'mt'}-${fe.key}` };
        }
    }
    return null;
  }

  function buildConfig(): Record<string, unknown> {
    const cfg = buildTypeConfig();
    if (ipFamily && IP_FAMILY_TYPES.includes(type)) cfg.ip_family = ipFamily;
    return cfg;
  }

  function buildTypeConfig(): Record<string, unknown> {
    switch (type) {
      case 'http': {
        const x = fieldConfig(HTTP_EXTRA_FIELDS, httpExtra) as Record<string, string>;
        // Sertifika kaldırıldıysa kayıtlı (maskeli) anahtar da kaldırılır.
        if (!x.tls_cert.trim() && x.tls_key === MASK) x.tls_key = '';
        return {
          url: url.trim(),
          method: bodyMode === 'graphql' ? 'POST' : method,
          headers,
          body: bodyMode === 'graphql' ? '' : body,
          graphql_query: bodyMode === 'graphql' ? gqlQuery.trim() : '',
          graphql_variables: bodyMode === 'graphql' ? gqlVars.trim() : '',
          basic_user: basicUser,
          basic_pass: basicPass,
          auth_method: authMethod,
          accepted_codes: parseCodes().length ? parseCodes() : ['200-399'],
          max_redirects: maxRedirects ?? 10,
          ignore_tls: ignoreTls,
          cache_bust: cacheBust,
          cert_expiry: certExpiry,
          cert_change: certChange,
          keyword: contentMode === 'keyword' ? keyword : '',
          keyword_invert: contentMode === 'keyword' ? keywordInvert : false,
          keyword_case: contentMode === 'keyword' ? keywordCase : false,
          json_path: contentMode === 'json' ? jsonPath.trim() : '',
          json_op: contentMode === 'json' ? jsonOp : '',
          json_expected: contentMode === 'json' && jsonOp !== 'exists' ? jsonExpected : '',
          prom_metric: contentMode === 'prom' ? promMetric.trim() : '',
          prom_op: contentMode === 'prom' ? promOp : '',
          prom_value: contentMode === 'prom' ? promValue.trim() : '',
          content_change: contentChange,
          content_regex: contentChange ? contentRegex.trim() : '',
          header_asserts: hdrAsserts
            .filter((a) => a.name.trim() || a.value.trim())
            .map((a) => ({ name: a.name.trim(), op: a.op, value: a.op === 'exists' ? '' : a.value })),
          max_ms: maxMs ?? 0,
          ...x,
        };
      }
      case 'tcp':
        return { host: host.trim(), port: port ?? 0 };
      case 'ping':
        return { host: host.trim(), count: pingCount ?? 3, max_loss_pct: pingMaxLoss ?? 0, max_ms: pingMaxMs ?? 0 };
      case 'dns':
        return {
          host: host.trim(),
          server: dnsServer.trim() || '1.1.1.1',
          port: dnsPort ?? 53,
          record_type: recordType,
          expected: dnsExpected.trim(),
          dnssec: dnsSec,
          all_ns: dnsAllNS,
          resolvers: dnsResolvers.split(/[\s,]+/).map((x) => x.trim()).filter(Boolean),
          change_alert: dnsChange,
        };
      case 'http_steps':
        return stepsToConfig(stepsModel);
      case 'group':
        return groupMode === 'percent_down'
          ? { monitor_ids: groupIds, mode: groupMode, percent: groupPercent ?? 50 }
          : { monitor_ids: groupIds, mode: groupMode };
      case 'push':
        return {
          ...(pushGrace ? { grace_sec: pushGrace } : {}),
          ...(pushMaxRuntime ? { max_runtime_sec: pushMaxRuntime } : {}),
          ...(pushKwDown.trim() ? { body_keyword_down: pushKwDown.trim() } : {}),
          ...(pushKwUp.trim() ? { body_keyword_up: pushKwUp.trim() } : {}),
          ...(pushMode === 'cron' ? { cron: pushCron.trim(), tz: pushTz.trim() || 'Europe/Istanbul' } : {}),
        };
      case 'incoming': {
        // Liste alanları virgül/satır ayrımlı metin olarak düzenlenir (kayıtta dizi döner, String() virgülle birleştirir).
        const c = fieldConfig(genericFields, extra) as Record<string, unknown>;
        const list = (v: unknown) => String(v ?? '').split(/[\s,]+/).filter(Boolean);
        const routes = routesToConfig(incRoutes);
        return {
          ...c,
          down_severities: list(c.down_severities),
          allow_ips: list(c.allow_ips),
          map_resolved: list(c.map_resolved),
          ...(routes.length ? { routes } : {}),
        };
      }
      default:
        return genericFields.length ? fieldConfig(genericFields, extra) : {};
    }
  }

  async function showError(msg: string, advanced = false, field?: string, more: string[] = []) {
    error = msg;
    moreErrors = more;
    if (advanced) showAdvanced = true;
    await tick();
    // Adım düzenleyicisinde hatalı alan kapalı bir bölümde olabilir.
    const det = field ? document.getElementById(field)?.closest('details') : null;
    if (det && !det.open) det.open = true;
    markInvalid(field, 'mf-error');
    errorEl?.scrollIntoView({ behavior: 'smooth', block: 'center' });
  }

  function buildInput(): MonitorInput {
    return {
      name: name.trim(),
      type,
      description: description.trim(),
      runbook_url: runbook.trim(),
      interval,
      retry_interval: retryInterval ?? interval,
      max_retries: maxRetries ?? 0,
      recovery_retries: type === 'manual' ? 0 : (recoveryRetries ?? 0),
      flap_changes: type === 'manual' ? 0 : (flapChanges ?? 0),
      flap_window_min: type === 'manual' || !flapChanges ? 0 : (flapWindow ?? 30),
      timeout: timeout ?? 30,
      resend_every: resendEvery ?? 0,
      upside_down: hasUpsideDown(type) ? upsideDown : false,
      slow_ms: slowMs ?? 0,
      slow_checks: slowChecks ?? 3,
      slow_factor: slowFactor ?? 0,
      slow_min_ms: (slowFactor ?? 0) > 0 ? (slowMinMs ?? 0) : 0,
      domain_expiry: hasDomainExpiry(type) ? domainExpiry : true,
      config: buildConfig(),
      server_id: serverId,
      depends_on: dependsOn,
      // Kanal listesi alınamadıysa null: yeni monitörde varsayılanlar, düzenlemede mevcut bağlantılar korunur.
      notification_ids: channelsOk ? notifIds.filter((nid) => channels.some((c) => c.id === nid)) : null,
    };
  }

  // "Şimdi dene" (ÜRÜN-15e): formdaki çok adımlı denetimi kaydetmeden çalıştırır.
  let trying = $state(false);
  let tryRes = $state<TryResult | null>(null);
  let tryErr = $state('');
  async function tryNow() {
    tryErr = '';
    tryRes = null;
    const se = stepsError(stepsModel);
    if (se) {
      tryErr = se.msg;
      return;
    }
    trying = true;
    try {
      tryRes = await api.tryMonitor({ ...buildInput(), id: isEdit ? id! : undefined });
    } catch (err) {
      tryErr = errorMessage(err);
    } finally {
      trying = false;
    }
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    moreErrors = [];
    markInvalid(null, 'mf-error');
    const errs = validateAll();
    if (errs.length) {
      const v = errs[0];
      showError(
        v.msg,
        errs.some((x) => x.advanced),
        v.field,
        errs.slice(1).map((x) => x.msg),
      );
      return;
    }
    const input = buildInput();
    saving = true;
    let res: MonitorView;
    try {
      res = isEdit ? await api.updateMonitor(id!, input) : await api.createMonitor(input);
    } catch (err) {
      showError(errorMessage(err));
      saving = false;
      return;
    }
    // Etiketler ve konumlar monitör kaydedildikten sonra ayrı isteklerle yazılır.
    const problems: string[] = [];
    if (tagsLoaded && tagsChanged()) {
      try {
        const tags = await api.setMonitorTags(
          res.id,
          mtags.map((t) => ({ tag_id: t.id, value: t.value.trim() })),
        );
        res = { ...res, tags };
      } catch (err) {
        problems.push(t('monitors.form.tagsFailed', { err: errorMessage(err) }));
      }
    }
    const loc = locationTarget();
    if (loc) {
      try {
        const l = await api.setMonitorLocations(res.id, loc);
        res = { ...res, locations: { include_local: l.include_local, probe_ids: l.probe_ids, down_when: l.down_when, notify_partial: l.notify_partial } };
      } catch (err) {
        problems.push(t('monitors.form.locFailed', { err: errorMessage(err) }));
      }
    }
    if (fromClone && !res.active) {
      try {
        res = await api.resumeMonitor(res.id);
      } catch (err) {
        problems.push(t('monitors.form.resumeFailed', { err: errorMessage(err) }));
      }
    }
    live.upsert(res);
    saving = false;
    saved = true;
    if (problems.length) {
      toast.error(t('monitors.form.savedBut', { problems: problems.join(' ') }));
      // Yeni monitör artık var: tekrar göndermek kopya oluşturmasın diye düzenleme sayfasına geç.
      navigate(`/monitors/${res.id}/edit`, true);
      return;
    }
    toast.success(isEdit ? t('monitors.form.changesSaved') : t('monitors.form.added', { name: res.name }));
    navigate(`/monitors/${res.id}`);
  }

  // Kaydedilmemiş değişiklikler --------------------------------------------------------
  let baseline = '';
  let saved = false;
  function formState() {
    return {
      name: name.trim(),
      type,
      description: description.trim(),
      runbook: runbook.trim(),
      interval,
      retryInterval,
      maxRetries,
      recoveryRetries,
      flapChanges,
      flapWindow,
      timeout,
      resendEvery,
      upsideDown,
      cfg: buildConfig(),
      notif: [...notifIds].sort((a, b) => a - b),
      tags: tagKey(mtags),
      loc: [locLocal, [...locProbeIds].sort((a, b) => a - b), locDownWhen, locNotify],
    };
  }
  const isDirty = () => !saved && !!baseline && !loading && !loadError && snapshot(formState()) !== baseline;
  const resetBaseline = () => (baseline = snapshot(formState()));

  // Hedef değişince kayıtlı gizli alanlar ----------------------------------------------
  // Sunucu, adres/sunucu/port değiştiğinde maskeli (kayıtlı) gizli değeri yeni hedefe
  // taşımaz. Bu durumda maskeli alanlar boşaltılır, gelişmiş ayarlar açılır ve ne
  // yapılması gerektiği yazılır; hedef eski hâline dönerse kayıtlı değerler geri gelir.
  const HTTP_SECRETS: Record<string, TKey> = {
    basic_pass: 'monitors.form.basicPass',
    headers: 'monitors.form.secret.headers',
    proxy_pass: 'monitorTypes.f.http.proxyPass',
    tls_key: 'monitors.form.secret.tlsKey',
    oauth_client_secret: 'monitors.form.secret.clientSecret',
  };
  const secretKeys = $derived(
    type === 'http' ? Object.keys(HTTP_SECRETS) : genericFields.filter((f) => f.kind === 'secret' || f.secret).map((f) => f.key),
  );
  function getSecret(k: string): string {
    if (type === 'http') return k === 'basic_pass' ? basicPass : k === 'headers' ? headers : (httpExtra[k] ?? '');
    return extra[k] ?? '';
  }
  function setSecret(k: string, v: string) {
    if (type === 'http') {
      if (k === 'basic_pass') basicPass = v;
      else if (k === 'headers') headers = v;
      else httpExtra[k] = v;
    } else extra[k] = v;
  }
  const secretLabel = (k: string) =>
    (type === 'http' ? (HTTP_SECRETS[k] ? t(HTTP_SECRETS[k]) : undefined) : genericFields.find((f) => f.key === k)?.label) ?? k;

  const destChanged = $derived.by(() => {
    if (!isEdit || loading || origType !== type) return [] as string[];
    return changedDestinations(buildConfig(), origConfig);
  });
  let clearedSecrets = $state<string[]>([]);

  $effect(() => {
    const changed = destChanged.length > 0;
    untrack(() => {
      if (changed) {
        const keys = secretKeys.filter((k) => getSecret(k) === MASK);
        if (!keys.length) return;
        for (const k of keys) setSecret(k, '');
        clearedSecrets = [...new Set([...clearedSecrets, ...keys])];
        const advancedKeys = type === 'http' ? keys : keys.filter((k) => genericFields.find((f) => f.key === k)?.advanced);
        if (advancedKeys.length) showAdvanced = true;
      } else if (clearedSecrets.length) {
        for (const k of clearedSecrets) if (getSecret(k) === '') setSecret(k, MASK);
        clearedSecrets = [];
      }
    });
  });
  const rebindMsg = $derived(
    clearedSecrets.length && destChanged.length
      ? t(clearedSecrets.length > 1 ? 'monitors.form.rebindMany' : 'monitors.form.rebindOne', {
          dest: destinationPhrase(destChanged),
          secrets: clearedSecrets.map(secretLabel).join(', '),
          adv: type === 'http' ? t('monitors.form.rebindAdv') : '',
        })
      : '',
  );

  // Etiketler --------------------------------------------------------------------------
  const tagKey = (l: { id: number; value: string }[]) =>
    l
      .map((t) => `${t.id}=${t.value.trim()}`)
      .sort()
      .join('|');
  const tagsChanged = () => tagKey(mtags) !== tagKey(origTags);

  function addTag(idStr: string) {
    const tid = Number(idStr);
    tagPick = '';
    if (!tid || mtags.some((t) => t.id === tid)) return;
    mtags = [...mtags, { id: tid, value: '' }];
    tick().then(() => document.getElementById(`tv-${tid}`)?.focus());
  }

  function tagCreated(tag: Tag) {
    allTags = [...allTags, tag];
    addTag(String(tag.id));
  }

  // Konumlar ----------------------------------------------------------------------------
  const showLocations = $derived(remoteOk && probesLoaded && probes.length > 0);

  /** Kaydedilecek konum ayarı; değişiklik yoksa null (gereksiz istek ve işlem kaydı olmasın). */
  function locationTarget(): LocationSetup | null {
    if (!probesLoaded) return null;
    const target: LocationSetup =
      remoteOk && probes.length > 0
        ? {
            include_local: locLocal,
            probe_ids: locProbeIds.filter((pid) => probes.some((p) => p.id === pid)).sort((a, b) => a - b),
            down_when: locDownWhen,
            notify_partial: locNotify,
          }
        : { include_local: true, probe_ids: [], down_when: 'any', notify_partial: false };
    const same =
      target.include_local === origLoc.include_local &&
      target.down_when === origLoc.down_when &&
      !!target.notify_partial === !!origLoc.notify_partial &&
      target.probe_ids.join(',') === [...origLoc.probe_ids].sort((a, b) => a - b).join(',');
    return same ? null : target;
  }
  const locCount = $derived((locLocal ? 1 : 0) + locProbeIds.length);
  // Yeni monitörde ikinci konum seçilince bir kez: kural "Kısmi erişim ayrımı"
  // (all) + kısmi erişim bildirimi. Düzenlemede mevcut ayar korunur.
  let locDefaulted = false;
  $effect(() => {
    if (isEdit || locDefaulted || locCount < 2) return;
    locDefaulted = true;
    locDownWhen = 'all';
    locNotify = true;
  });

  // İzleyici şablonları (ÜRÜN-70) ------------------------------------------------------
  function templateSettings(): MonitorTemplateSettings {
    const st: MonitorTemplateSettings = {
      type,
      interval,
      max_retries: maxRetries ?? 0,
      resend_every: resendEvery ?? 0,
      notification_ids: [...notifIds],
    };
    if (retryInterval !== null) st.retry_interval = retryInterval;
    if (hasTimeout(type) && timeout !== null) st.timeout = timeout;
    if (tagsLoaded) st.tags = mtags.map((x) => ({ tag_id: x.id, value: x.value.trim() }));
    if (probesLoaded && remoteOk && probes.length > 0)
      st.locations = { include_local: locLocal, probe_ids: [...locProbeIds], down_when: locDownWhen, notify_partial: locNotify };
    return st;
  }

  async function applyTemplate(tpl: MonitorTemplate) {
    const st = tpl.settings;
    if (!isEdit && st.type && typeDef(st.type as MonitorType)) {
      if (st.type !== type) pickType(st.type as MonitorType);
      pickerOpen = false;
      await tick();
    }
    if (st.interval) {
      if (PRESETS.includes(st.interval)) intervalPreset = String(st.interval);
      else {
        intervalPreset = 'custom';
        customInterval = st.interval;
      }
    }
    if (st.retry_interval !== undefined) retryInterval = st.retry_interval;
    if (st.max_retries !== undefined) maxRetries = st.max_retries;
    if (st.resend_every !== undefined) resendEvery = st.resend_every;
    if (st.timeout !== undefined && hasTimeout(type)) {
      timeoutAuto = false;
      timeout = st.timeout;
    }
    if (st.notification_ids) {
      const ids = st.notification_ids;
      notifIds = channelsLoaded ? ids.filter((n) => channels.some((c) => c.id === n)) : [...ids];
    }
    if (st.tags && tagsLoaded) mtags = st.tags.filter((x) => tagById.has(x.tag_id)).map((x) => ({ id: x.tag_id, value: x.value }));
    if (st.locations && remoteOk) {
      locDefaulted = true;
      locLocal = st.locations.include_local;
      locProbeIds = (st.locations.probe_ids ?? []).filter((pid) => !probesLoaded || probes.some((pr) => pr.id === pid));
      locDownWhen = st.locations.down_when || 'any';
      locNotify = !!st.locations.notify_partial;
    }
    toast.success(t('monitors.templates.applied', { name: tpl.name }));
  }

  const cancelHref = $derived(isEdit ? `#/monitors/${id}` : '#/');
</script>

<a class="back" href={cancelHref}><Icon name="chevron-left" size={16} /> {isEdit ? t('monitors.form.backToMonitor') : t('nav.monitors')}</a>
<div class="page-head">
  <h1>{isEdit ? t('monitors.form.titleEdit') : t('nav.titles.newMonitor')}<span class="dot">.</span></h1>
</div>

{#if loading}
  <div class="skeleton" style="height:420px;max-width:820px"></div>
{:else if loadError}
  <div class="card empty">
    <h3>{t('monitors.form.loadFailed')}</h3>
    <p>{loadError}</p>
    <a class="btn primary" href="#/">{t('nav.backToMonitors')}</a>
  </div>
{:else}
  <form class="form" onsubmit={submit} novalidate>
    {#if fromClone && !live.byId(id!)?.active}
      <div class="alert info small">
        {t('monitors.form.cloneNote')}
      </div>
    {/if}
    <section class="card">
      <MonitorTemplateBar current={templateSettings} suggestName={() => name} onpick={applyTemplate} />
    </section>
    <section class="card">
      <div class="tp-head">
        <h2 class="card-title">{t('monitors.form.type')}</h2>
        {#if pickerOpen}
          <div class="tsearch">
            <span class="s-ic"><Icon name="search" size={15} /></span>
            <input
              class="input"
              type="search"
              placeholder={t('monitors.form.typeSearchPh')}
              bind:value={typeQuery}
              aria-label={t('monitors.form.typeSearchAria')}
              aria-describedby="tsearch-hint"
              onkeydown={typeSearchKey}
            />
          </div>
        {/if}
      </div>
      {#if !pickerOpen && def}
        <div class="tcur">
          <span class="ticon on"><Icon name={def.icon} size={20} /></span>
          <span class="tcur-t">
            <span class="tlabel">{def.label}{#if experimental.has(def.key)}<span class="exp">{t('monitors.form.experimental')}</span>{/if}</span>
            <span class="tdesc">{def.desc}</span>
          </span>
          <button type="button" class="btn sm" onclick={() => (pickerOpen = true)}>{t('monitors.form.change')}</button>
        </div>
        {#if experimental.has(def.key)}
          <p class="help tp-exp">{t('monitors.form.experimentalHelp')}</p>
        {/if}
      {:else}
        {#if isEdit}
          <p class="help tp-warn">{t('monitors.form.typeChangeWarn')}</p>
        {/if}
        <p id="tsearch-hint" class="sr-only">{t('monitors.form.typeKbdHint')}</p>
        {#if searching}
          {#if searchResults.length}
            <h3 class="tgroup">{t('monitors.form.typeResults', { count: searchResults.length })}</h3>
            {@render typeCards(searchResults, t('monitors.form.typeResults', { count: searchResults.length }))}
          {:else}
            <p class="muted small nomargin">
              {t('monitors.form.noTypeMatch', { q: typeQuery })}
              <button type="button" class="linkbtn" onclick={() => (typeQuery = '')}>{t('monitors.form.clearSearch')}</button>
            </p>
          {/if}
        {:else}
          {#if recentDefs.length}
            <h3 class="tgroup">{t('monitors.form.typeRecent')}</h3>
            {@render typeCards(recentDefs, t('monitors.form.typeRecent'))}
          {/if}
          {#if popularDefs.length}
            <h3 class="tgroup">{t('monitors.form.typePopular')}</h3>
            {@render typeCards(popularDefs, t('monitors.form.typePopular'))}
          {/if}
          {#each typeGroups as g (g.key)}
            <h3 class="tgroup">
              <button type="button" class="tg-btn" aria-expanded={isGroupOpen(g.key)} onclick={() => toggleGroup(g.key)}>
                <span class={["tg-chev", { open: isGroupOpen(g.key) }]}><Icon name="chevron-right" size={14} /></span>
                {g.label}
                <span class="tg-n">{g.types.length}</span>
              </button>
            </h3>
            {#if isGroupOpen(g.key)}
              {@render typeCards(g.types, g.label)}
            {/if}
          {/each}
        {/if}
        {#if isEdit}
          <button type="button" class="linkbtn tp-close" onclick={() => (pickerOpen = false)}>{t('monitors.form.closeList')}</button>
        {/if}
      {/if}
    </section>

    <section class="card stack">
      <div class="field">
        <label for="name">{t('common.name')}</label>
        <input id="name" class="input" bind:value={name} maxlength="100" placeholder={t('monitors.form.namePh')} />
      </div>

      {#if type === 'http'}
        <div class="field">
          <label for="url">{t('monitors.form.url')}</label>
          <input
            id="url"
            class="input"
            type="url"
            inputmode="url"
            autocapitalize="none"
            spellcheck="false"
            bind:value={url}
            onblur={urlBlur}
            placeholder={t('monitors.form.urlPh')}
          />
        </div>
      {:else if type === 'tcp'}
        <div class="grid-host">
          <div class="field">
            <label for="host">{t('monitors.form.host')}</label>
            <input
              id="host"
              class="input"
              autocapitalize="none"
              spellcheck="false"
              bind:value={host}
              onblur={hostBlur}
              placeholder={t('monitors.form.hostPh')}
            />
          </div>
          <div class="field">
            <label for="port">{t('monitorTypes.f.port')}</label>
            <input id="port" class="input" type="number" min="1" max="65535" bind:value={port} placeholder="443" />
          </div>
        </div>
      {:else if type === 'ping'}
        <div class="grid-host">
          <div class="field">
            <label for="host">{t('monitors.form.host')}</label>
            <input
              id="host"
              class="input"
              autocapitalize="none"
              spellcheck="false"
              bind:value={host}
              onblur={hostBlur}
              placeholder={t('monitors.form.hostPh')}
            />
          </div>
          <div class="field">
            <label for="count">{t('monitors.form.packets')}</label>
            <input id="count" class="input" type="number" min="1" max="10" bind:value={pingCount} />
          </div>
        </div>
        <div class="grid-2">
          <div class="field">
            <label for="pmaxloss">{t('monitors.form.pingMaxLoss')}</label>
            <input id="pmaxloss" class="input" type="number" min="0" max="99" bind:value={pingMaxLoss} />
            <span class="help">{t('monitors.form.pingMaxLossHelp')}</span>
          </div>
          <div class="field">
            <label for="pmaxms">{t('monitors.form.pingMaxMs')}</label>
            <input id="pmaxms" class="input" type="number" min="0" max="60000" bind:value={pingMaxMs} />
            <span class="help">{t('monitors.form.pingMaxMsHelp')}</span>
          </div>
        </div>
      {:else if type === 'dns'}
        <div class="field">
          <label for="host">{t('monitors.form.domain')}</label>
          <input
            id="host"
            class="input"
            autocapitalize="none"
            spellcheck="false"
            bind:value={host}
            onblur={hostBlur}
            placeholder={t('monitors.form.domainPh')}
          />
        </div>
        <div class="grid-3">
          <div class="field">
            <label for="rt">{t('monitors.form.recordType')}</label>
            <select id="rt" class="input" bind:value={recordType}>
              {#each RECORD_TYPES as r (r)}<option value={r}>{r}</option>{/each}
            </select>
          </div>
          <div class="field">
            <label for="dsrv">{t('monitors.form.dnsServer')}</label>
            <input id="dsrv" class="input" autocapitalize="none" spellcheck="false" bind:value={dnsServer} placeholder="1.1.1.1" />
          </div>
          <div class="field">
            <label for="dport">{t('monitorTypes.f.port')}</label>
            <input id="dport" class="input" type="number" min="1" max="65535" bind:value={dnsPort} />
          </div>
        </div>
        <div class="field">
          <label for="dexp">{t('monitorTypes.f.expectedValue')} <span class="muted">{t('monitors.optionalParen')}</span></label>
          <input id="dexp" class="input" bind:value={dnsExpected} placeholder={t('monitors.form.dnsExpectedPh')} />
          <span class="help">{t('monitors.form.dnsExpectedHelp')}</span>
        </div>
        <label class="check">
          <input type="checkbox" bind:checked={dnsSec} />
          <span>{t('monitors.form.dnssec')}<small>{t('monitors.form.dnssecHelp')}</small></span>
        </label>
        <label class="check">
          <input type="checkbox" bind:checked={dnsAllNS} />
          <span>{t('monitors.form.dnsAllNS')}<small>{t('monitors.form.dnsAllNSHelp')}</small></span>
        </label>
        <div class="field">
          <label for="dres">{t('monitors.form.dnsResolvers')} <span class="muted">{t('monitors.optionalParen')}</span></label>
          <input id="dres" class="input" autocapitalize="none" spellcheck="false" bind:value={dnsResolvers} placeholder="1.1.1.1, 8.8.8.8, 9.9.9.9" />
          <span class="help">{t('monitors.form.dnsResolversHelp')}</span>
        </div>
        <label class="check">
          <input type="checkbox" bind:checked={dnsChange} />
          <span>{t('monitors.form.dnsChange')}<small>{t('monitors.form.dnsChangeHelp')}</small></span>
        </label>
      {:else if type === 'push'}
        {#if isEdit && pushUrl}
          <div class="field">
            <span class="label">{t('monitors.form.pushAddress')}</span>
            <div class="pushbox">
              <code>{pushUrl}</code>
              <CopyButton text={pushUrl} />
              <button type="button" class="btn sm" onclick={regeneratePush} disabled={regenerating} title={t('monitors.form.pushRegenerateTitle')}>
                {#if regenerating}<span class="spinner"></span>{:else}<Icon name="refresh" size={14} />{/if}
                {t('monitors.form.pushRegenerate')}
              </button>
            </div>
            <span class="help">{t('monitors.form.pushAddressHelp')}</span>
          </div>
          <div class="field">
            <span class="label">{t('monitors.form.pushRunExample')}</span>
            <div class="pushbox">
              <code class="pre">{pushRunCmd}</code>
              <CopyButton text={pushRunCmd} />
            </div>
            <span class="help">{t('monitors.form.pushRunHelp')}</span>
          </div>
        {:else}
          <div class="alert info">
            {#each tParts('monitors.form.pushInfo') as p, i (i)}{#if p.slot === 'push'}<b>{t('monitors.form.pushUrl')}</b>{:else}{p.text}{/if}{/each}
          </div>
        {/if}
      {:else if type === 'group'}
        <div class="field">
          <span class="label" id="grp-l">{t('monitors.detail.children')}</span>
          <MonitorPicker bind:selected={groupIds} exclude={isEdit ? [id!] : []} label={t('monitors.detail.children')} id="grp" />
        </div>
        <div class="field">
          <span class="label" id="grp-mode">{t('monitors.form.mode')}</span>
          <div class="seg seg-stack" role="radiogroup" aria-labelledby="grp-mode">
            {#each GROUP_MODES as gm (gm.v)}
              <button type="button" role="radio" aria-checked={groupMode === gm.v} class={{ active: groupMode === gm.v }} onclick={() => (groupMode = gm.v)}>
                {gm.l}
              </button>
            {/each}
          </div>
          <span class="help">{t('monitors.childrenHelp')}</span>
        </div>
        {#if groupMode === 'percent_down'}
          <div class="field pct">
            <label for="grp-pct">{t('monitorTypes.groupModes.percentLabel')}</label>
            <input id="grp-pct" class="input" type="number" min="0" max="99" bind:value={groupPercent} />
            <span class="help">{t('monitorTypes.groupModes.percentHelp')}</span>
          </div>
        {/if}
      {:else if type === 'http_steps'}
        <HttpStepsEditor bind:model={stepsModel} />
        <div class="try-row">
          <button type="button" class="btn" onclick={tryNow} disabled={trying}>
            <Icon name={trying ? 'refresh' : 'play'} size={15} />
            {trying ? t('monitors.steps.trying') : t('monitors.steps.try')}
          </button>
          <span class="help">{t('monitors.steps.tryHelp')}</span>
        </div>
        {#if tryErr}<div class="alert error" role="alert">{tryErr}</div>{/if}
        {#if tryRes}
          <div class="try-res" aria-live="polite">
            <div class={["try-sum", { ok: tryRes.up }]}>
              <Icon name={tryRes.up ? 'check' : 'x'} size={15} />
              <span>{tryRes.message || (tryRes.up ? t('monitors.steps.res.ok') : t('monitors.steps.res.fail'))}</span>
            </div>
            {#if tryRes.detail?.steps?.length}
              <StepResults steps={tryRes.detail.steps} total={stepsModel.steps.length} />
            {/if}
          </div>
        {/if}
      {:else if genericFields.length}
        {#if def?.about}<p class="about text-2 small">{def.about}</p>{/if}
        {#if def?.note}<div class="alert warning">{def.note}</div>{/if}
        <ConfigFields fields={genericFields} bind:values={extra} idPrefix="mt" part="basic" onsuggest={suggestName} />
      {/if}

      {#if IP_FAMILY_TYPES.includes(type)}
        <div class="field ipfam">
          <label for="ipfam">{t('monitors.form.ipFamily')}</label>
          <select id="ipfam" class="input" bind:value={ipFamily}>
            <option value="">{t('monitors.form.ipAuto')}</option>
            <option value="4">IPv4</option>
            <option value="6">IPv6</option>
          </select>
          <span class="help">{t('monitors.form.ipFamilyHelp')}</span>
        </div>
      {/if}

      {#if rebindMsg}
        <div class="alert warning small" role="status">{rebindMsg}</div>
      {/if}

      {#if type === 'push'}
        <div class="field pmode">
          <label for="pmode">{t('monitors.form.pushMode')}</label>
          <select id="pmode" class="input" bind:value={pushMode}>
            <option value="interval">{t('monitors.form.pushModeInterval')}</option>
            <option value="cron">{t('monitors.form.pushModeCron')}</option>
          </select>
        </div>
      {/if}
      {#if type === 'push' && pushMode === 'cron'}
        <div class="grid-cron">
          <div class="field">
            <label for="pcron">{t('monitors.form.pushCron')}</label>
            <input id="pcron" class="input mono" bind:value={pushCron} placeholder="0 2 * * *" autocapitalize="none" spellcheck="false" />
          </div>
          <div class="field">
            <label for="ptz">{t('monitors.form.pushTz')}</label>
            <input id="ptz" class="input" list="ptzs" bind:value={pushTz} placeholder="Europe/Istanbul" autocapitalize="none" spellcheck="false" />
            {#if timezones.length}
              <datalist id="ptzs">
                {#each timezones as z (z)}<option value={z}></option>{/each}
              </datalist>
            {/if}
          </div>
        </div>
        <span class="help int-help">{t('monitors.form.pushCronHelp')}</span>
        {#if cronPreviewErr}
          <div class="alert warning small" role="status">{cronPreviewErr}</div>
        {:else if cronPreview.length}
          <div class="cron-next small" role="status">
            <span class="text-2">{t('monitors.form.pushCronNext')}</span>
            <ul>
              {#each cronPreview as v, i (i)}<li>{v}</li>{/each}
            </ul>
          </div>
        {/if}
      {:else if type !== 'incoming' && type !== 'manual'}
      <div class="grid-int">
        <div class="field">
          <label for="int">{type === 'push' ? t('monitors.form.intervalPush') : t('monitors.form.interval')}</label>
          <select id="int" class="input" bind:value={intervalPreset} onchange={clipTimeout}>
            {#each PRESETS as p (p)}<option value={String(p)}>{fmtInterval(p)}</option>{/each}
            <option value="custom">{t('monitors.form.custom')}</option>
          </select>
        </div>
        {#if intervalPreset === 'custom'}
          <div class="field">
            <label for="cint">{t('monitors.form.seconds')}</label>
            <input id="cint" class="input" type="number" min={MIN_INTERVAL} max="86400" bind:value={customInterval} onchange={clipTimeout} />
          </div>
        {/if}
      </div>
      <span class="help int-help">
        {type === 'push' ? t('monitors.form.intervalPushHelp') : t('monitors.form.intervalHelp')}
      </span>
      {#if timeoutClipped !== null}
        <span class="help clip-note" role="status">{t('monitors.form.timeoutClipped', { n: timeoutClipped })}</span>
      {/if}
      {/if}
      {#if type === 'push'}
        <div class="field grace">
          <label for="pgrace">{t('monitors.form.pushGrace')}</label>
          <input id="pgrace" class="input" type="number" min="0" max="86400" step="1" bind:value={pushGrace} />
          <span class="help">{t('monitors.form.pushGraceHelp')}</span>
        </div>
        <div class="field grace">
          <label for="pmaxrun">{t('monitors.form.pushMaxRuntime')}</label>
          <input id="pmaxrun" class="input" type="number" min="0" max="86400" step="1" bind:value={pushMaxRuntime} />
          <span class="help">{t('monitors.form.pushMaxRuntimeHelp')}</span>
        </div>
        <div class="field grace">
          <label for="pkwdown">{t('monitors.form.pushKwDown')}</label>
          <input id="pkwdown" class="input mono" type="text" maxlength="200" placeholder="ERROR" bind:value={pushKwDown} />
          <span class="help">{t('monitors.form.pushKwDownHelp')}</span>
        </div>
        <div class="field grace">
          <label for="pkwup">{t('monitors.form.pushKwUp')}</label>
          <input id="pkwup" class="input mono" type="text" maxlength="200" placeholder="backup ok" bind:value={pushKwUp} />
          <span class="help">{t('monitors.form.pushKwUpHelp')}</span>
        </div>
      {/if}
    </section>

    <section class="card">
      <h2 class="card-title">{t('nav.notifications')}</h2>
      {#if !channelsLoaded}
        <div class="skeleton" style="height:40px"></div>
      {:else if channels.length === 0}
        <p class="muted small nomargin">
          {#each tParts('monitors.form.noChannels') as p, i (i)}{#if p.slot === 'link'}<a href="#/notifications">{t('nav.notifications')}</a
            >{:else}{p.text}{/if}{/each}
        </p>
      {:else}
        <p class="help nomargin sp">{t('monitors.form.notifyHelp')}</p>
        <div class="channels">
          {#each channels as ch (ch.id)}
            {const viaTag = $derived(tagNotifIds.includes(ch.id) && !notifIds.includes(ch.id))}
            <label class={["check ch", { "via-tag": viaTag }]} title={viaTag ? t('monitors.form.viaTagHelp') : undefined}>
              {#if viaTag}
                <input type="checkbox" checked disabled />
              {:else}
                <input type="checkbox" value={ch.id} bind:group={notifIds} />
              {/if}
              <span>
                {ch.name}
                <small
                  >{NOTIFY_LABELS[ch.type] ?? ch.type}{ch.active ? '' : ` · ${t('monitors.inactive')}`}{ch.is_default
                    ? ` · ${t('monitors.form.isDefault')}`
                    : ''}{viaTag ? ` · ${t('monitors.form.viaTag')}` : ''}</small
                >
              </span>
            </label>
          {/each}
        </div>
      {/if}
    </section>

    <section class="card">
      <h2 class="card-title"><Icon name="tag" size={17} /> {t('monitors.tags')}</h2>
      {#if !tagsLoaded}
        <div class="skeleton" style="height:40px"></div>
      {:else}
        {#if mtags.length}
          <ul class="mtags">
            {#each mtags as mt (mt.id)}
              {const tg = $derived(tagById.get(mt.id))}
              <li>
                <span class="mt-chip"><TagChip name={tg?.name ?? `#${mt.id}`} color={tg?.color ?? ''} /></span>
                <input
                  id="tv-{mt.id}"
                  class="input mt-val"
                  maxlength="100"
                  bind:value={mt.value}
                  placeholder={t('monitors.form.tagValuePh')}
                  aria-label={t('monitors.form.tagValueAria', { name: tg?.name ?? t('monitors.tagFallback') })}
                />
                <button
                  type="button"
                  class="btn ghost icon sm"
                  aria-label={t('monitors.removeTag', { name: tg?.name ?? '' })}
                  onclick={() => (mtags = mtags.filter((x) => x.id !== mt.id))}><Icon name="x" size={15} /></button
                >
              </li>
            {/each}
          </ul>
          <p class="help sp">{t('monitors.form.tagValueHelp')}</p>
        {/if}
        <div class="tag-add">
          {#if addableTags.length}
            <select class="input" bind:value={tagPick} onchange={() => addTag(tagPick)} aria-label={t('monitors.addTag')}>
              <option value="">{t('monitors.addTagOption')}</option>
              {#each addableTags as tg (tg.id)}<option value={String(tg.id)}>{tg.name}</option>{/each}
            </select>
          {:else if allTags.length === 0}
            <span class="muted small">{t('monitors.noTags')}</span>
          {/if}
          <button
            type="button"
            class="btn sm"
            onclick={() => {
              tagDialogKey++;
              tagDialogOpen = true;
            }}><Icon name="plus" size={14} /> {t('monitors.newTag')}</button
          >
        </div>
      {/if}
    </section>

    {#if servers.length > 0}
      <section class="card">
        <h2 class="card-title"><Icon name="server" size={17} /> {t('monitors.form.server')}</h2>
        <div class="field">
          <label for="mon-server">{t('monitors.form.serverLabel')}</label>
          <select id="mon-server" class="input" bind:value={serverId} onchange={() => (serverTouched = true)}>
            <option value={0}>{t('monitors.form.serverNone')}</option>
            {#each servers as sv (sv.id)}
              <option value={sv.id}>{sv.name}</option>
            {/each}
          </select>
          <span class="help">{t('monitors.form.serverHelp')}</span>
          {#if suggestion}
            <span class="help">
              {t('monitors.form.serverMatch', {
                name: suggestion.name,
                value: suggestion.value,
                how: t(`monitors.form.serverHow.${suggestion.match}`),
              })}
              {#if serverId !== suggestion.server_id}
                <button
                  type="button"
                  class="btn sm"
                  onclick={() => {
                    serverId = suggestion!.server_id;
                    serverTouched = true;
                  }}>{t('monitors.form.serverUse')}</button
                >
              {/if}
            </span>
          {/if}
        </div>
      </section>
    {/if}

    {#if parentOptions.length > 0}
      <section class="card">
        <h2 class="card-title"><Icon name="link" size={17} /> {t('monitors.form.depends')}</h2>
        <div class="field">
          <label for="mon-depends">{t('monitors.form.dependsLabel')}</label>
          <select id="mon-depends" class="input" bind:value={dependsOn}>
            <option value={0}>{t('monitors.form.dependsNone')}</option>
            {#each parentOptions as pm (pm.id)}
              <option value={pm.id}>{pm.name}</option>
            {/each}
          </select>
          <span class="help">{t('monitors.form.dependsHelp')}</span>
        </div>
      </section>
    {/if}

    {#if remoteOk}
      <section class="card">
        <h2 class="card-title"><Icon name="map-pin" size={17} /> {t('monitors.form.locations')}</h2>
        {#if !probesLoaded}
          <div class="skeleton" style="height:40px"></div>
        {:else if probes.length === 0}
          <p class="muted small nomargin">
            {t('monitors.form.localOnly')}
            {#if session.isAdmin}
              {#each tParts('monitors.form.addProbeAdmin') as p, i (i)}{#if p.slot === 'link'}<a href="#/settings/probes"
                    >{t('monitors.form.probesPath')}</a
                  >{:else}{p.text}{/if}{/each}
            {:else}
              {#each tParts('monitors.form.addProbeUser') as p, i (i)}{#if p.slot === 'path'}<b>{t('monitors.form.probesPath')}</b
                  >{:else}{p.text}{/if}{/each}
            {/if}
          </p>
        {:else}
          <p class="help nomargin sp">{t('monitors.form.locHelp')}</p>
          <div class="locs">
            <label class="check loc">
              <input type="checkbox" bind:checked={locLocal} />
              <span class="loc-t">
                <span class="odot up" aria-hidden="true"></span>
                <span>{session.localName || t('monitors.form.mainServer')}<small>{t('monitors.form.mainServerDesc')}</small></span>
              </span>
            </label>
            {#each probes as p (p.id)}
              <label class={["check loc", { off: !p.active }]}>
                <input type="checkbox" value={p.id} bind:group={locProbeIds} />
                <span class="loc-t">
                  <span class="odot {!p.active ? 'paused' : p.online ? 'up' : 'down'}" aria-hidden="true"></span>
                  <span
                    >{p.name}<small
                      >{!p.active ? t('monitors.form.probeDisabled') : p.online ? t('monitors.form.online') : t('monitors.form.offline')}</small
                    ></span
                  >
                </span>
              </label>
            {/each}
          </div>
          <div class="field dw">
            <label for="dw">{t('monitors.form.downRule')}</label>
            <select id="dw" class="input" bind:value={locDownWhen} disabled={locCount < 2}>
              {#each DOWN_WHEN as d (d.v)}<option value={d.v}>{t(d.l)}</option>{/each}
            </select>
            <span class="help">{t('monitors.form.downRuleHelp')}</span>
          </div>
          <label class="check partial-check">
            <input type="checkbox" bind:checked={locNotify} disabled={locCount < 2} />
            <span>{t('monitors.form.notifyPartial')}<small>{t('monitors.form.notifyPartialHelp')}</small></span>
          </label>
        {/if}
      </section>
    {/if}

    <section class="card adv">
      <button type="button" class="adv-toggle" aria-expanded={showAdvanced} onclick={() => (showAdvanced = !showAdvanced)}>
        <span>{t('monitors.form.advanced')}</span>
        <span class={["chev", { open: showAdvanced }]}><Icon name="chevron-down" /></span>
      </button>

      {#if showAdvanced}
        <div class="adv-body stack">
          <div class="grid-2">
            <!-- Grup kendisi ağa çıkmaz: tekrar deneme ve zaman aşımı alt monitörlerde uygulanır, burada gizlenir. -->
            {#if type !== 'group' && type !== 'manual'}
              <div class="field">
                <label for="mr">{t('monitors.form.retries')}</label>
                <input id="mr" class="input" type="number" min="0" max="20" bind:value={maxRetries} />
                <span class="help">{t('monitors.form.retriesHelp')}</span>
              </div>
              <div class="field">
                <label for="ri">{t('monitors.form.retryInterval')}</label>
                <input
                  id="ri"
                  class="input"
                  type="number"
                  min={MIN_INTERVAL}
                  max="86400"
                  bind:value={retryInterval}
                  placeholder={t('monitors.form.retryIntervalPh', { n: interval || 60 })}
                />
                <span class="help">{t('monitors.form.retryIntervalHelp')}</span>
              </div>
              <div class="field">
                <label for="rr">{t('monitors.form.recovery')}</label>
                <input id="rr" class="input" type="number" min="0" max="10" bind:value={recoveryRetries} />
                <span class="help">{t('monitors.form.recoveryHelp')}</span>
              </div>
              <div class="field">
                <label for="fc">{t('monitors.form.flap')}</label>
                <input id="fc" class="input" type="number" min="0" max="20" bind:value={flapChanges} />
                <span class="help">{t('monitors.form.flapHelp')}</span>
              </div>
              <div class="field">
                <label for="fw">{t('monitors.form.flapWindow')}</label>
                <input id="fw" class="input" type="number" min="5" max="1440" bind:value={flapWindow} disabled={!flapChanges} />
                <span class="help">{t('monitors.form.flapWindowHelp')}</span>
              </div>
            {/if}
            {#if hasTimeout(type)}
              <div class="field">
                <label for="to">{t('monitors.form.timeout')}</label>
                <input id="to" class="input" type="number" min="1" max="300" bind:value={timeout} oninput={() => ((timeoutAuto = false), (timeoutClipped = null))} />
                {#if timeoutTooLong}
                  <span class="help tp-warn">{t('monitors.form.timeoutTooLong', { n: timeoutLimit })}</span>
                {:else}
                  <span class="help">{t('monitors.form.timeoutHelp')}</span>
                {/if}
              </div>
            {/if}
            <div class="field">
              <label for="re">{t('monitors.form.resend')}</label>
              <input id="re" class="input" type="number" min="0" max="10000" bind:value={resendEvery} />
              <span class="help">{t('monitors.form.resendHelp')}</span>
            </div>
          </div>

          {#if type !== 'group'}
            <div class="grid-2">
              <div class="field">
                <label for="sm">{t('monitors.form.slowMs')}</label>
                <input id="sm" class="input" type="number" min="0" max="600000" step="100" bind:value={slowMs} placeholder="0" />
                <span class="help">{t('monitors.form.slowMsHelp')}</span>
              </div>
              {#if (slowMs ?? 0) > 0 || (slowFactor ?? 0) > 0}
                <div class="field">
                  <label for="sc">{t('monitors.form.slowChecks')}</label>
                  <input id="sc" class="input" type="number" min="1" max="100" bind:value={slowChecks} />
                  <span class="help">{t('monitors.form.slowChecksHelp')}</span>
                </div>
              {/if}
            </div>
            <div class="grid-2">
              <div class="field">
                <label for="sf">{t('monitors.form.slowFactor')}</label>
                <input id="sf" class="input" type="number" min="0" max="20" step="0.5" bind:value={slowFactor} placeholder="0" />
                <span class="help">{t('monitors.form.slowFactorHelp')}</span>
              </div>
              {#if (slowFactor ?? 0) > 0}
                <div class="field">
                  <label for="smm">{t('monitors.form.slowMinMs')}</label>
                  <input id="smm" class="input" type="number" min="0" max="600000" step="50" bind:value={slowMinMs} placeholder="0" />
                  <span class="help">{t('monitors.form.slowMinMsHelp')}</span>
                </div>
              {/if}
            </div>
          {/if}

          {#if hasDomainExpiry(type)}
            <label class="check">
              <input type="checkbox" bind:checked={domainExpiry} />
              <span>{t('monitors.form.domainExpiry')}<small>{t('monitors.form.domainExpiryHelp')}</small></span>
            </label>
          {/if}

          {#if hasUpsideDown(type)}
            <label class="check">
              <input type="checkbox" bind:checked={upsideDown} />
              <span>{t('monitors.form.upsideDown')}<small>{t('monitors.form.upsideDownHelp')}</small></span>
            </label>
          {/if}

          {#if hasAdvancedFields}
            <div class="divider"></div>
            <h3>{t('monitors.form.typeSettings', { type: def?.label ?? '' })}</h3>
            <ConfigFields fields={genericFields} bind:values={extra} idPrefix="mta" part="advanced" onsuggest={suggestName} />
          {/if}

          {#if type === 'incoming'}
            <div class="divider"></div>
            <h3>{t('monitors.routes.title')}</h3>
            <IncomingRoutesEditor bind:routes={incRoutes} {channels} />
          {/if}

          {#if type === 'http'}
            <div class="divider"></div>
            <h3>{t('monitors.form.httpRequest')}</h3>
            <div class="grid-2">
              <div class="field">
                <label for="method">{t('monitors.form.method')}</label>
                {#if bodyMode === 'graphql'}
                  <select id="method" class="input" disabled><option>POST</option></select>
                {:else}
                  <select id="method" class="input" bind:value={method}>
                    {#each METHODS as m (m)}<option value={m}>{m}</option>{/each}
                  </select>
                {/if}
              </div>
              <div class="field">
                <label for="codes">{t('monitors.form.codes')}</label>
                <input id="codes" class="input" bind:value={acceptedCodes} placeholder="200-399" />
                <span class="help">{t('monitors.form.codesHelp')}</span>
              </div>
            </div>
            <div class="field">
              <label for="hdr">{t('monitors.form.headers')}</label>
              {#if headers === MASK}
                <!-- Başlıklar gizli alan: sunucu maskeli döndürür; değiştirilmezse kayıtlı değer korunur. -->
                <div class="kept-row">
                  <span class="help">{t('monitors.form.headersKept')}</span>
                  <button type="button" id="hdr" class="btn sm" onclick={() => (headers = '')}>{t('monitors.form.change')}</button>
                </div>
              {:else}
                <textarea id="hdr" class="input" rows="3" bind:value={headers} placeholder={t('monitors.form.headersPh')}></textarea>
                <span class="help"
                  >{#each tParts('monitors.form.headersHelp') as p, i (i)}{#if p.slot === 'code'}<code>{t('monitors.form.headersHelpCode')}</code
                      >{:else}{p.text}{/if}{/each}</span
                >
              {/if}
            </div>
            <div class="seg" role="radiogroup" aria-label={t('monitors.form.body')}>
              <button type="button" role="radio" aria-checked={bodyMode === 'raw'} class={{ active: bodyMode === 'raw' }} onclick={() => (bodyMode = 'raw')}
                >{t('monitors.form.body')}</button
              >
              <button type="button" role="radio" aria-checked={bodyMode === 'graphql'} class={{ active: bodyMode === 'graphql' }} onclick={() => (bodyMode = 'graphql')}
                >GraphQL</button
              >
            </div>
            {#if bodyMode === 'graphql'}
              <div class="field">
                <label for="gqlq">{t('monitors.form.gqlQuery')}</label>
                <textarea id="gqlq" class="input mono" rows="5" bind:value={gqlQuery} placeholder={'query {\n  health { status }\n}'}></textarea>
                <span class="help">{t('monitors.form.gqlHelp')}</span>
              </div>
              <div class="field">
                <label for="gqlv">{t('monitors.form.gqlVars')}</label>
                <textarea id="gqlv" class="input mono" rows="2" bind:value={gqlVars} placeholder={'{"id": 1}'}></textarea>
              </div>
            {:else}
              <div class="field">
                <label for="body">{t('monitors.form.body')}</label>
                <textarea id="body" class="input" rows="3" bind:value={body} placeholder={t('monitors.form.bodyPh')}></textarea>
                <span class="help">{t('monitors.form.bodyHelp')}</span>
              </div>
            {/if}
            <div class="grid-2">
              <div class="field">
                <label for="am">{t('monitors.form.authMethod')}</label>
                <select id="am" class="input" bind:value={authMethod}>
                  <option value="">{t('monitors.form.authBasic')}</option>
                  <option value="ntlm">NTLM (Windows)</option>
                </select>
              </div>
              <div class="field">
                <label for="bu">{t('monitors.form.basicUser')}</label>
                <input id="bu" class="input" autocomplete="off" bind:value={basicUser} placeholder={authMethod === 'ntlm' ? t('monitors.form.ntlmUserPh') : ''} />
                {#if authMethod === 'ntlm'}<span class="help">{t('monitors.form.ntlmHelp')}</span>{/if}
              </div>
              <div class="field">
                <label for="bp">{t('monitors.form.basicPass')}</label>
                <input id="bp" class="input" type="password" autocomplete="new-password" bind:value={basicPass} />
                {#if basicPass === MASK}<span class="help">{t('monitors.form.passKept')}</span>{/if}
              </div>
              <div class="field">
                <label for="rd">{t('monitors.form.maxRedirects')}</label>
                <input id="rd" class="input" type="number" min="0" max="30" bind:value={maxRedirects} />
                <span class="help">{t('monitors.form.maxRedirectsHelp')}</span>
              </div>
            </div>
            <label class="check">
              <input type="checkbox" bind:checked={ignoreTls} />
              <span>{t('monitors.form.ignoreTls')}<small>{t('monitorTypes.f.ignoreTlsHelp')}</small></span>
            </label>
            <label class="check">
              <input type="checkbox" bind:checked={cacheBust} />
              <span>{t('monitors.form.cacheBust')}<small>{t('monitors.form.cacheBustHelp')}</small></span>
            </label>
            <label class="check">
              <input type="checkbox" bind:checked={certExpiry} />
              <span>{t('monitors.form.certExpiry')}<small>{t('monitors.form.certExpiryHelp')}</small></span>
            </label>
            <div class="field">
              <label for="certchg">{t('monitors.form.certChange')}</label>
              <select id="certchg" class="input" bind:value={certChange}>
                <option value="">{t('monitors.form.certChangeOff')}</option>
                <option value="unexpected">{t('monitors.form.certChangeUnexpected')}</option>
                <option value="any">{t('monitors.form.certChangeAny')}</option>
              </select>
              <span class="help">{t('monitors.form.certChangeHelp')}</span>
            </div>

            <div class="divider"></div>
            <h3>{t('monitors.form.content')}</h3>
            <div class="seg" role="radiogroup" aria-label={t('monitors.form.content')}>
              <button
                type="button"
                role="radio"
                aria-checked={contentMode === 'none'}
                class={{ active: contentMode === 'none' }}
                onclick={() => (contentMode = 'none')}>{t('common.none')}</button
              >
              <button
                type="button"
                role="radio"
                aria-checked={contentMode === 'keyword'}
                class={{ active: contentMode === 'keyword' }}
                onclick={() => (contentMode = 'keyword')}>{t('monitors.form.keyword')}</button
              >
              <button type="button" role="radio" aria-checked={contentMode === 'json'} class={{ active: contentMode === 'json' }} onclick={() => (contentMode = 'json')}>JSON</button>
              <button type="button" role="radio" aria-checked={contentMode === 'prom'} class={{ active: contentMode === 'prom' }} onclick={() => (contentMode = 'prom')}>Prometheus</button>
            </div>
            {#if contentMode === 'keyword'}
              <div class="field">
                <label for="kw">{t('monitors.form.keywordLabel')}</label>
                <input id="kw" class="input" bind:value={keyword} placeholder={t('monitors.form.keywordPh')} />
                <span class="help">{t('monitors.form.keywordHelp')}</span>
              </div>
              <label class="check">
                <input type="checkbox" bind:checked={keywordInvert} />
                <span>{t('monitors.form.invert')}<small>{t('monitors.form.invertHelp')}</small></span>
              </label>
              <label class="check">
                <input type="checkbox" bind:checked={keywordCase} />
                <span>{t('monitors.form.caseSensitive')}</span>
              </label>
            {:else if contentMode === 'json'}
              <div class="grid-3">
                <div class="field">
                  <label for="jp">{t('monitorTypes.f.mqtt.jsonPath')}</label>
                  <input id="jp" class="input mono" autocapitalize="none" spellcheck="false" bind:value={jsonPath} placeholder="data.status" />
                </div>
                <div class="field">
                  <label for="jo">{t('monitorTypes.f.snmp.condition')}</label>
                  <select id="jo" class="input" bind:value={jsonOp}>
                    {#each JSON_OPS as o (o.v)}<option value={o.v}>{o.l}</option>{/each}
                  </select>
                </div>
                {#if jsonOp !== 'exists'}
                  <div class="field">
                    <label for="je">{t('monitorTypes.f.expectedValue')}</label>
                    <input id="je" class="input" bind:value={jsonExpected} placeholder="ok" />
                  </div>
                {/if}
              </div>
              <span class="help">
                {#each tParts('monitors.form.jsonHelp') as p, i (i)}{#if p.slot === 'a'}<code>status</code>{:else if p.slot === 'b'}<code
                      >data.status</code
                    >{:else if p.slot === 'c'}<code>items.0.name</code>{:else if p.slot === 'd'}<code>items.#</code>{:else}{p.text}{/if}{/each}
              </span>
            {:else if contentMode === 'prom'}
              <div class="grid-3">
                <div class="field">
                  <label for="pm">{t('monitors.form.promMetric')}</label>
                  <input id="pm" class="input mono" autocapitalize="none" spellcheck="false" maxlength="500" bind:value={promMetric} placeholder={'up{job="api"}'} />
                </div>
                <div class="field">
                  <label for="po">{t('monitorTypes.f.snmp.condition')}</label>
                  <select id="po" class="input" bind:value={promOp}>
                    {#each PROM_OPS as o (o.v)}<option value={o.v}>{o.l}</option>{/each}
                  </select>
                </div>
                <div class="field">
                  <label for="pv">{t('monitorTypes.f.expectedValue')}</label>
                  <input id="pv" class="input mono" inputmode="decimal" bind:value={promValue} placeholder="1" />
                </div>
              </div>
              <span class="help">{t('monitors.form.promHelp')}</span>
            {/if}
            <label class="check">
              <input type="checkbox" bind:checked={contentChange} />
              <span>{t('monitors.form.contentChange')}<small>{t('monitors.form.contentChangeHelp')}</small></span>
            </label>
            {#if contentChange}
              <div class="field">
                <label for="cre">{t('monitors.form.contentRegex')}</label>
                <input id="cre" class="input mono" autocapitalize="none" spellcheck="false" maxlength="500" bind:value={contentRegex} placeholder={'<h1>(.*?)</h1>'} />
                <span class="help">{t('monitors.form.contentRegexHelp')}</span>
              </div>
            {/if}

            <div class="divider"></div>
            <h3>{t('monitors.form.hdrTitle')}</h3>
            <div class="grid-2">
              <div class="field">
                <label for="mxms">{t('monitors.form.maxMs')}</label>
                <input id="mxms" class="input" type="number" min="0" max="300000" step="100" bind:value={maxMs} />
                <span class="help">{t('monitors.form.maxMsHelp')}</span>
              </div>
            </div>
            {#if hdrAsserts.length}
              <ul class="hdr-asserts">
                {#each hdrAsserts as a, i (i)}
                  <li>
                    <input
                      id={`ha-n${i}`}
                      class="input mono"
                      autocapitalize="none"
                      spellcheck="false"
                      bind:value={a.name}
                      placeholder="Cache-Control"
                      aria-label={t('monitors.form.hdrName')}
                    />
                    <select class="input" bind:value={a.op} aria-label={t('monitors.form.hdrOp')}>
                      {#each HDR_OPS as o (o)}<option value={o}>{t(`monitors.form.hdrOps.${o}`)}</option>{/each}
                    </select>
                    {#if a.op !== 'exists'}
                      <input
                        id={`ha-v${i}`}
                        class="input mono"
                        autocapitalize="none"
                        spellcheck="false"
                        bind:value={a.value}
                        placeholder={a.op === 'regex' ? 'max-age=\\d+' : 'no-store'}
                        aria-label={t('monitors.form.hdrValue')}
                      />
                    {:else}
                      <span class="hdr-gap"></span>
                    {/if}
                    <button
                      type="button"
                      class="btn ghost icon sm"
                      aria-label={t('monitors.form.hdrRemove')}
                      onclick={() => (hdrAsserts = hdrAsserts.filter((_, j) => j !== i))}><Icon name="x" size={15} /></button
                    >
                  </li>
                {/each}
              </ul>
            {/if}
            <div>
              <button
                type="button"
                class="btn sm"
                disabled={hdrAsserts.length >= 10}
                onclick={() => (hdrAsserts = [...hdrAsserts, { name: '', op: 'exists', value: '' }])}
                ><Icon name="plus" size={14} /> {t('monitors.form.hdrAdd')}</button
              >
            </div>
            <span class="help">{t('monitors.form.hdrHelp')}</span>

            <div class="divider"></div>
            <h3>{t('monitors.form.connAuth')}</h3>
            <ConfigFields fields={HTTP_EXTRA_FIELDS} bind:values={httpExtra} idPrefix="hx" />
          {/if}

          <div class="divider"></div>
          <div class="field">
            <label for="desc">{t('monitors.form.description')} <span class="muted">{t('monitors.optionalParen')}</span></label>
            <textarea
              id="desc"
              class="input plain"
              rows="2"
              maxlength="500"
              bind:value={description}
              placeholder={t('monitors.form.descPh')}
            ></textarea>
          </div>
          <div class="field">
            <label for="runbook">{t('monitors.form.runbook')} <span class="muted">{t('monitors.optionalParen')}</span></label>
            <input id="runbook" class="input" type="url" inputmode="url" maxlength="500" bind:value={runbook} placeholder="https://" />
            <span class="help">{t('monitors.form.runbookHelp')}</span>
          </div>
        </div>
      {/if}
    </section>

    {#if error}
      <div class="alert error" role="alert" id="mf-error" bind:this={errorEl}>
        {#if moreErrors.length}
          <ul class="errs">
            <li>{error}</li>
            {#each moreErrors as m, i (i)}<li>{m}</li>{/each}
          </ul>
        {:else}
          {error}
        {/if}
      </div>
    {/if}

    <div class="actions">
      <a class="btn" href={cancelHref}>{t('common.cancel')}</a>
      <button class="btn primary" type="submit" disabled={saving}>
        {#if saving}<span class="spinner"></span>{/if}
        {isEdit ? t('common.save') : t('monitors.form.submitNew')}
      </button>
    </div>
  </form>

  {#key tagDialogKey}
    {#if tagDialogKey > 0}
      <TagDialog bind:open={tagDialogOpen} onsaved={tagCreated} />
    {/if}
  {/key}
{/if}


{#snippet typeCards(list: MonitorTypeDef[], label: string)}
  <div class="types" role="radiogroup" aria-label={label}>
    {#each list as tp (tp.key)}
      <button
        type="button"
        role="radio"
        aria-checked={type === tp.key}
        class={["type", { active: type === tp.key, kbd: kbdList[kbdIdx] === tp }]}
        onclick={() => chooseType(tp.key)}
      >
        <span class="ticon"><Icon name={tp.icon} size={20} /></span>
        <span class="tlabel"
          >{tp.label}{#if experimental.has(tp.key)}<span class="exp" title={t('monitors.form.experimentalHelp')}
              >{t('monitors.form.experimental')}</span
            >{/if}</span
        >
        <span class="tdesc">{tp.desc}</span>
      </button>
    {/each}
  </div>
{/snippet}

<style>
  .pushbox {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
    padding: 8px 10px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm, 8px);
    background: var(--card-2, var(--bg-2));
  }
  .pushbox code {
    flex: 1 1 240px;
    min-width: 0;
    word-break: break-all;
    font-size: 0.85rem;
  }
  .pushbox code.pre {
    white-space: pre-wrap;
  }

  .errs {
    margin: 0;
    padding-left: 18px;
    display: flex;
    flex-direction: column;
    gap: 3px;
  }
  .back {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    color: var(--text-2);
    font-size: 0.88rem;
    margin-bottom: 14px;
  }
  .form {
    max-width: 820px;
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  .types {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
    gap: 8px;
  }
  .tp-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
    margin-bottom: 14px;
  }
  .tp-head .card-title {
    margin: 0;
  }
  .tsearch {
    position: relative;
    flex: 0 1 260px;
    min-width: 0;
  }
  .tsearch .input {
    height: 36px;
    padding-left: 34px;
  }
  .s-ic {
    position: absolute;
    left: 11px;
    top: 50%;
    transform: translateY(-50%);
    display: inline-flex;
    color: var(--muted);
    pointer-events: none;
  }
  .clip-note {
    display: block;
    color: var(--warn, inherit);
  }
  .tp-warn {
    margin: -6px 0 10px;
  }
  .tp-close {
    margin-top: 12px;
    font-size: 0.88rem;
  }
  .tcur {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 10px 10px 12px;
    border-radius: 10px;
    border: 1px solid var(--accent);
    background: var(--accent-soft);
  }
  .tcur-t {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .tcur .ticon {
    margin: 0;
    flex-shrink: 0;
  }
  .ticon.on {
    background: var(--accent);
    color: var(--accent-contrast);
  }
  .tgroup {
    font-size: 0.78rem;
    color: var(--muted);
    text-transform: uppercase;
    letter-spacing: 0.05em;
    margin: 16px 0 8px;
  }
  .sr-only + .tgroup {
    margin-top: 0;
  }
  .tg-btn {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 32px;
    padding: 0 6px 0 2px;
    margin-left: -2px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: inherit;
    font: inherit;
    letter-spacing: inherit;
    text-transform: inherit;
    cursor: pointer;
  }
  @media (max-width: 640px) {
    .tg-btn {
      min-height: 44px;
    }
  }
  .tg-btn:hover {
    color: var(--text);
  }
  .tg-chev {
    display: inline-flex;
    transition: transform 0.15s;
  }
  .tg-chev.open {
    transform: rotate(90deg);
  }
  .tg-n {
    font-weight: 600;
    color: var(--muted);
    text-transform: none;
    letter-spacing: 0;
  }
  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
    white-space: nowrap;
  }
  .type.kbd {
    outline: 2px solid var(--accent);
    outline-offset: 1px;
  }
  .about {
    margin: -4px 0 0;
  }
  /* Yatay kart: 20 tip tek bakışta sığsın diye simge solda, ad ve açıklama sağda. */
  .type {
    display: grid;
    grid-template-columns: 34px minmax(0, 1fr);
    grid-template-areas:
      'icon label'
      'icon desc';
    column-gap: 12px;
    row-gap: 1px;
    align-items: center;
    padding: 10px 12px;
    border-radius: 10px;
    border: 1px solid var(--border-strong);
    background: var(--input);
    color: var(--text);
    font: inherit;
    text-align: left;
    cursor: pointer;
    transition:
      border-color 0.15s,
      background 0.15s;
  }
  @media (hover: hover) {
    .type:hover {
      border-color: var(--border-hover);
    }
  }
  .type.active {
    border-color: var(--accent);
    background: var(--accent-soft);
    box-shadow: 0 0 0 1px var(--accent) inset;
  }
  .ticon {
    display: inline-flex;
    width: 34px;
    height: 34px;
    border-radius: 9px;
    align-items: center;
    justify-content: center;
    background: var(--card-2);
    color: var(--text-2);
    grid-area: icon;
  }
  /* Seçili kartın açıklaması vurgu zemininde okunur kalsın (≥ 4,5:1). */
  .type.active .tdesc,
  .tcur .tdesc {
    color: var(--text-2);
  }
  .type.active .ticon {
    background: var(--accent);
    color: var(--accent-contrast);
  }
  .tlabel {
    grid-area: label;
    font-weight: 700;
    font-size: 0.93rem;
    line-height: 1.3;
  }
  .partial-check {
    margin-top: 14px;
  }
  /* Deneysel tür etiketi: adın yanında küçük, sakin bir işaret. */
  .exp {
    display: inline-block;
    margin-left: 6px;
    padding: 0 6px;
    border-radius: 999px;
    border: 1px solid var(--border-strong);
    color: var(--warn-text);
    font-size: 0.68rem;
    font-weight: 600;
    line-height: 1.5;
    vertical-align: 1px;
  }
  .tp-exp {
    margin: 8px 0 0;
  }
  .tdesc {
    grid-area: desc;
    font-size: 0.76rem;
    color: var(--muted);
    line-height: 1.35;
    overflow: hidden;
    text-overflow: ellipsis;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
  }
  .card-title :global(svg) {
    vertical-align: -3px;
    margin-right: 4px;
    color: var(--accent-text);
  }
  .mtags {
    list-style: none;
    margin: 0 0 6px;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .mtags li {
    display: grid;
    grid-template-columns: minmax(0, 200px) minmax(0, 1fr) auto;
    align-items: center;
    gap: 10px;
  }
  .mt-chip {
    display: flex;
    min-width: 0;
  }
  .mt-val {
    height: 34px;
  }
  .hdr-asserts {
    list-style: none;
    margin: 0 0 10px;
    padding: 0;
    display: grid;
    gap: 8px;
  }
  .hdr-asserts li {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 150px minmax(0, 1fr) auto;
    gap: 8px;
    align-items: center;
  }
  @media (max-width: 640px) {
    .hdr-asserts {
      gap: 18px;
    }
    .hdr-asserts li {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .hdr-asserts li > :nth-child(2),
    .hdr-asserts li > :nth-child(3) {
      grid-column: 1 / -1;
    }
    .hdr-asserts li > .hdr-gap {
      display: none;
    }
    .hdr-asserts li > button {
      grid-row: 1;
      grid-column: 2;
    }
  }
  .tag-add {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }
  .tag-add select {
    width: auto;
    min-width: 200px;
    height: 34px;
    flex: 0 1 260px;
  }
  .locs {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
    gap: 10px;
  }
  .loc {
    padding: 10px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--input);
  }
  .loc.off .loc-t {
    opacity: 0.65;
  }
  .loc-t {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    min-width: 0;
  }
  .odot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    margin-top: 6px;
    flex-shrink: 0;
    background: var(--paused);
  }
  .odot.up {
    background: var(--up);
    box-shadow: 0 0 0 3px var(--up-ring);
  }
  .odot.down {
    background: var(--down);
  }
  .dw {
    margin-top: 14px;
    max-width: 420px;
  }
  .grid-host {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 140px;
    gap: 16px;
  }
  .ipfam select {
    max-width: 220px;
  }
  .grid-int {
    display: grid;
    grid-template-columns: 220px 160px;
    gap: 16px;
  }
  .pmode {
    max-width: 260px;
    margin-bottom: 12px;
  }
  .grid-cron {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
    gap: 16px;
    max-width: 460px;
  }
  .cron-next {
    margin-top: 8px;
  }
  .cron-next ul {
    margin: 4px 0 0;
    padding-left: 18px;
    font-variant-numeric: tabular-nums;
  }
  .grace {
    margin-top: 12px;
    max-width: 260px;
  }
  .int-help {
    margin-top: -8px;
  }
  .nomargin {
    margin: 0;
  }
  .sp {
    margin-bottom: 12px;
  }
  .channels {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px 16px;
  }
  .ch {
    padding: 10px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--input);
  }
  .ch.via-tag {
    border-style: dashed;
    cursor: default;
  }
  .adv {
    padding: 0;
  }
  .adv-toggle {
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: space-between;
    background: none;
    border: none;
    color: var(--text);
    font: inherit;
    font-weight: 700;
    font-size: 1.02rem;
    padding: 18px 20px;
    cursor: pointer;
  }
  .chev {
    display: inline-flex;
    color: var(--muted);
    transition: transform 0.2s;
  }
  .chev.open {
    transform: rotate(180deg);
  }
  .adv-body {
    padding: 0 20px 20px;
  }
  .divider {
    height: 1px;
    background: var(--border);
    margin: 4px 0;
  }
  h3 {
    font-size: 0.95rem;
    margin-bottom: -4px;
  }
  textarea.plain {
    font-family: var(--font);
    font-size: 0.92rem;
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 10px;
  }
  .help code {
    color: var(--text-2);
  }

  @media (max-width: 900px) and (min-width: 641px) {
    .types {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
  @media (max-width: 640px) {
    /* Dar ekranda tek sütun, yatay kart: 5 tip için 2 sütunlu ızgarada
       tek kalan kart yerine düzenli bir liste. */
    .types {
      grid-template-columns: minmax(0, 1fr);
      gap: 8px;
    }
    .type {
      padding: 9px 12px;
    }
    .grid-host,
    .ipfam select {
      max-width: none;
    }
    .grid-int,
    .channels,
    .locs {
      grid-template-columns: minmax(0, 1fr);
    }
    .types {
      gap: 6px;
    }
    .tsearch {
      flex: 1 1 100%;
    }
    .mtags li {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .mt-chip {
      grid-column: 1 / -1;
    }
    .mt-val {
      grid-column: 1;
    }
    .tag-add select {
      flex: 1 1 100%;
      min-width: 0;
    }
    .adv-toggle {
      padding: 16px;
    }
    .adv-body {
      padding: 0 16px 16px;
    }
    .actions > :global(*) {
      flex: 1;
    }
  }
  .kept-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 8px 10px;
    border: 1px dashed var(--border-strong);
    border-radius: var(--radius-sm);
  }
  .try-row {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px 12px;
    margin-top: 14px;
  }
  .try-res {
    display: grid;
    gap: 10px;
    margin-top: 12px;
  }
  .try-sum {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    font-weight: 600;
    color: var(--down-text-2, var(--down));
    word-break: break-word;
  }
  .try-sum.ok {
    color: var(--up);
  }
  .try-sum :global(svg) {
    flex: none;
    margin-top: 2px;
  }
</style>

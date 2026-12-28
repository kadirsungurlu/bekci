<script lang="ts">
  // Herkese açık durum sayfası (/durum/<kısa-ad> veya özel alan adı). Giriş gerektirmez,
  // canlı akışla (SSE sinyali) anında, akış yoksa 60 saniyede bir yenilenir ve
  // sistemin açık/koyu tema tercihini izler.
  // previewId verilirse yönetim panelinden önizleme olarak açılır (yayında/şifre yok sayılır).
  // Sayfanın gövdesi StatusView'dedir (düzenleyicideki canlı önizleme de onu kullanır).
  import { onDestroy, onMount, tick, untrack } from 'svelte';
  import { api, ApiError, errorMessage, type PublicHistory, type PublicLocked, type PublicPage } from '../lib/api';
  import { publicHistoryFromPath } from '../lib/router.svelte';
  import { nowSec } from '../lib/format';
  import Icon from '../components/Icon.svelte';
  import StatusView, { type HistoryView } from '../components/StatusView.svelte';
  import SubscribePanel from '../components/SubscribePanel.svelte';
  import { i18n, isLocale, setLocale, t, tIn, type Locale, type TKey, type TParams } from '../lib/i18n';

  let { slug = '', previewId }: { slug?: string; previewId?: number } = $props();

  // Sayfa kendi dilinde gösterilir (sayfa ayarı; eski sunucuda tr). Dil
  // tarayıcıda hatırlanmaz. Yönetim panelindeki önizlemede arayüzün dili
  // değişmez (önizleme çubuğu ve sekme başlığı yöneticinin dilinde kalır);
  // yalnızca sayfanın gövdesi (StatusView) sayfanın dilinde çizilir.
  const prevLocale = i18n.locale;
  const isPreview = untrack(() => previewId !== undefined);
  let pageLang = $state<Locale>(i18n.locale);
  function applyPageLang(l: unknown) {
    const want = isLocale(l) ? l : 'tr';
    pageLang = want;
    if (!isPreview && i18n.locale !== want) setLocale(want, false);
  }

  // Çok dilli içerik (ÜRÜN-49): ziyaretçinin dili (?lang= ya da tarayıcı)
  // çevirisi olan bir dilse sayfa o dilde, çeviri metinleriyle çizilir;
  // boş çeviri alanı sayfanın kendi metnine düşer. Önizleme sayfanın dilinde.
  const langParam = new URLSearchParams(location.search).get('lang') ?? '';
  function localize(p: PublicPage): PublicPage {
    const own: Locale = isLocale(p.lang) ? p.lang : 'tr';
    const tr = p.translations;
    if (isPreview) return p;
    const wanted = [langParam, ...(navigator.languages ?? [navigator.language])].map((l) => (l || '').slice(0, 2).toLowerCase());
    const pick = wanted.find((l) => l === own || (isLocale(l) && (tr?.[l] || p.sections.some((s) => s.titles?.[l]) || p.announcements.some((a) => a.translations?.[l]))));
    if (!pick || pick === own || !isLocale(pick)) return p;
    const x = tr?.[pick] ?? {};
    const sections = p.sections.map((s) => (s.titles?.[pick] ? { ...s, key: s.title, title: s.titles[pick]! } : s));
    const announcements = p.announcements.map((a) => {
      const at = a.translations?.[pick];
      return at ? { ...a, title: at.title || a.title, body: at.body || a.body } : a;
    });
    return { ...p, lang: pick, sections, announcements, title: x.title || p.title, description: x.description || p.description, footer: x.footer || p.footer };
  }
  // Alt bilgideki dil bağlantıları: sayfanın kendi dili + çevirisi olanlar.
  let langLinks = $state.raw<{ code: Locale; href: string }[]>([]);
  function setLangLinks(p: PublicPage) {
    const own: Locale = isLocale(p.lang) ? p.lang : 'tr';
    const extra = new Set([...Object.keys(p.translations ?? {}), ...p.sections.flatMap((s) => Object.keys(s.titles ?? {})), ...p.announcements.flatMap((a) => Object.keys(a.translations ?? {}))]);
    const codes = [own, ...[...extra].filter((l): l is Locale => isLocale(l) && l !== own)];
    langLinks = isPreview || codes.length < 2 ? [] : codes.map((code) => ({ code, href: `${location.pathname}?lang=${code}` }));
  }

  let page = $state.raw<PublicPage | null>(null);
  let locked = $state.raw<PublicLocked | null>(null);
  let notFound = $state(false);
  let loadError = $state('');
  let loadedAt = $state(0);

  async function load(fresh = false) {
    try {
      const raw = previewId !== undefined ? await api.previewPage(previewId) : await api.publicPage(slug, fresh);
      setLangLinks(raw);
      const p = localize(raw);
      applyPageLang(p.lang);
      page = p;
      locked = null;
      notFound = false;
      loadError = '';
      loadedAt = nowSec();
    } catch (e) {
      if (e instanceof ApiError && e.status === 401 && (e.data as PublicLocked | null)?.password_required) {
        locked = e.data as PublicLocked;
        applyPageLang(locked.lang);
        page = null;
      } else if (e instanceof ApiError && e.status === 404) {
        notFound = true;
        page = null;
      } else if (!page) {
        loadError = errorMessage(e);
      }
    }
  }

  // Tema: yönetim paneli koyu kalır; bu sayfa sistem tercihini izler (açık
  // tercihte kök öğeye .pub-light, bkz. app.css).
  const root = document.documentElement;
  const metaScheme = document.querySelector<HTMLMetaElement>('meta[name="color-scheme"]');
  const metaTheme = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]');
  const prevScheme = metaScheme?.content ?? 'dark';
  const prevTheme = metaTheme?.content ?? '';
  const lightMq = matchMedia('(prefers-color-scheme: light)');
  let light = $state(lightMq.matches);

  function applyThemeColor() {
    light = lightMq.matches;
    if (metaTheme) metaTheme.content = getComputedStyle(root).getPropertyValue('--bg').trim() || prevTheme;
  }

  // Canlı akış: sunucu yalnızca "değişti" sinyali yollar, sayfa genel uçtan
  // yeniden alınır. Akış koparsa tarayıcı kendisi yeniden bağlanır; kapanırsa
  // (sunucu reddi, ağ) artan aralıkla yeniden denenir. Akış yokken 60 sn'lik
  // yenileme sürer.
  let live = $state(false);
  let es: EventSource | null = null;
  let retryTimer: ReturnType<typeof setTimeout> | undefined;
  let retryDelay = 5_000;
  let destroyed = false;
  let liveSlug = '';
  let wasLive = false;
  let liveOffTimer: ReturnType<typeof setTimeout> | undefined;

  function connect(s: string) {
    if (destroyed || typeof EventSource === 'undefined') return;
    clearTimeout(retryTimer);
    es?.close();
    liveSlug = s;
    const src = new EventSource(`/api/public/pages/${encodeURIComponent(s)}/events`);
    es = src;
    src.onopen = () => {
      if (es !== src) return;
      clearTimeout(liveOffTimer);
      // Kopukken kaçan değişiklikler: yeniden bağlanınca bir kez tazelenir.
      if (wasLive) load(true);
      live = wasLive = true;
      retryDelay = 5_000;
    };
    src.onmessage = () => {
      if (es === src) load(true);
    };
    src.onerror = () => {
      if (es !== src) return;
      // Tarayıcının kendi yeniden bağlanması kısa sürer: gösterge hemen
      // "60 sn" metnine düşüp geri dönmesin (titreme), 8 sn bağlanamazsa düşer.
      clearTimeout(liveOffTimer);
      liveOffTimer = setTimeout(() => {
        if (es !== src || src.readyState !== EventSource.OPEN) live = false;
      }, 8_000);
      if (src.readyState === EventSource.CLOSED) {
        es = null;
        retryTimer = setTimeout(() => connect(s), retryDelay);
        retryDelay = Math.min(retryDelay * 2, 60_000);
      }
    };
  }

  $effect(() => {
    const s = !isPreview && page ? page.slug : '';
    if (s && s !== liveSlug) untrack(() => connect(s));
  });

  let timer: ReturnType<typeof setInterval> | undefined;
  const onVisible = () => {
    if (!document.hidden && !live && nowSec() - loadedAt > 30) load();
  };

  onMount(() => {
    root.classList.add('public');
    if (metaScheme) metaScheme.content = 'light dark';
    applyThemeColor();
    lightMq.addEventListener('change', applyThemeColor);
    load();
    if (!isPreview) handleSubscriptionLink();
    timer = setInterval(() => {
      if (!live) load();
    }, 60_000);
    document.addEventListener('visibilitychange', onVisible);
  });

  onDestroy(() => {
    destroyed = true;
    clearTimeout(retryTimer);
    clearTimeout(liveOffTimer);
    es?.close();
    clearInterval(timer);
    document.removeEventListener('visibilitychange', onVisible);
    lightMq.removeEventListener('change', applyThemeColor);
    root.classList.remove('public');
    if (metaScheme) metaScheme.content = prevScheme;
    if (metaTheme) metaTheme.content = prevTheme;
    if (i18n.locale !== prevLocale) setLocale(prevLocale, false);
  });

  // Önizlemede sekme başlığını yönetim paneli (App) yönetir.
  $effect(() => {
    if (isPreview) return;
    const title = page?.title ?? locked?.title;
    document.title = notFound ? t('pub.notFoundDoc') : title ? t('pub.docTitle', { title }) : t('pub.docTitleDefault');
  });

  // Olay geçmişi arşivi (ÜRÜN-93): /durum/<ad>/gecmis ya da özel alan adında /gecmis.
  const historyMode = !isPreview && publicHistoryFromPath();
  const basePath = isPreview ? '' : location.pathname.replace(/\/gecmis\/?$/, '').replace(/\/$/, '');
  const historyUrl = $derived(!isPreview && page ? `${basePath}/gecmis` : '');
  let hist = $state.raw<PublicHistory | null>(null);
  let histMonth = $state(historyMode ? (new URLSearchParams(location.search).get('ay') ?? '') : '');
  let histLoading = $state(false);
  let histError = $state('');
  let histSeq = 0;
  async function loadHistory(month: string) {
    const seq = ++histSeq;
    histLoading = true;
    histError = '';
    try {
      const h = await api.publicHistory(slug, month);
      if (seq !== histSeq) return;
      hist = h;
      histMonth = h.month;
    } catch (e) {
      if (seq !== histSeq) return;
      histError = `${t('pub.historyFailed')}: ${errorMessage(e)}`;
    } finally {
      if (seq === histSeq) histLoading = false;
    }
  }
  function goMonth(m: string) {
    const q = new URLSearchParams(location.search);
    q.set('ay', m);
    history.replaceState(history.state, '', `${location.pathname}?${q}`);
    histMonth = m;
    hist = hist ? { ...hist, month: m, incidents: [] } : null;
    loadHistory(m);
  }
  // Sayfa (kilit açıldıktan sonra) yüklenince arşiv bir kez alınır.
  $effect(() => {
    if (historyMode && page && !hist && !histLoading && !histError) untrack(() => loadHistory(histMonth));
  });
  const historyView = $derived<HistoryView | null>(
    historyMode
      ? {
          month: hist?.month ?? histMonth ?? '',
          oldest: hist?.oldest,
          incidents: hist?.incidents ?? [],
          truncated: hist?.truncated,
          loading: histLoading,
          error: histError,
          backUrl: basePath || '/',
          onMonth: goMonth,
        }
      : null,
  );

  // RSS akışı: gerçek sayfada (önizlemede değil); şifreli sayfanın akışı
  // okuyuculara açık olmadığından bağlantı gösterilmez.
  const feedUrl = $derived(!isPreview && page && !page.has_password ? `/api/public/pages/${page.slug}/feed.xml` : '');
  // Planlı bakım takvimi: webcal ile takvim uygulaması abone olur (yenilenir).
  const icsUrl = $derived(
    !isPreview && page && !page.has_password
      ? `webcal://${location.host}/durum/${page.slug}/bakim.ics`
      : '',
  );
  // Arama motorlarından gizle (ÜRÜN-80): sunucu X-Robots-Tag da gönderir;
  // meta etiketi yalnız başlığı okumayan tarayıcılar için.
  $effect(() => {
    if (isPreview || !page?.noindex) return;
    const m = document.createElement('meta');
    m.name = 'robots';
    m.content = 'noindex, nofollow';
    document.head.appendChild(m);
    return () => m.remove();
  });
  // Ziyaretçi analitiği (ÜRÜN-44): yalnız gerçek sayfada, bir kez. CSP bu
  // sayfanın index.html yanıtında sağlayıcıya açılır (api/pages_analytics.go);
  // GA4 inline betik gerektirmesin diye gtag kuyruğu buradan kurulur.
  let analyticsLoaded = false;
  $effect(() => {
    const a = page?.analytics;
    if (isPreview || !a || analyticsLoaded) return;
    analyticsLoaded = true;
    const s = document.createElement('script');
    s.async = true;
    s.src = a.src;
    if (a.provider === 'plausible') s.dataset.domain = a.site;
    else if (a.provider === 'umami') s.dataset.websiteId = a.site;
    else if (a.provider === 'ga4') {
      const w = window as unknown as { dataLayer?: unknown[] };
      w.dataLayer = w.dataLayer || [];
      const gtag = function (..._args: unknown[]) {
        // gtag.js arguments nesnesini bekler.
        // eslint-disable-next-line prefer-rest-params
        w.dataLayer!.push(arguments);
      };
      gtag('js', new Date());
      gtag('config', a.site);
    }
    document.head.appendChild(s);
  });

  $effect(() => {
    if (!feedUrl) return;
    const link = document.createElement('link');
    link.rel = 'alternate';
    link.type = 'application/rss+xml';
    link.title = t('pub.rssTitle');
    link.href = feedUrl;
    document.head.appendChild(link);
    return () => link.remove();
  });

  const logo = $derived.by(() => {
    const p = page ?? locked;
    if (!p?.has_logo) return '';
    if (previewId !== undefined) return `/api/status-pages/${previewId}/logo?v=${page?.updated_at ?? 0}`;
    return p.logo_url ?? '';
  });

  // Sekme simgesi (ÜRÜN-105): logo varsa favicon olur. Sunucu index.html'de
  // zaten yazar; bu, uygulama içi geçişte ve logo sonradan yüklenince de doğru olsun diye.
  $effect(() => {
    if (isPreview || !logo) return;
    const link = document.querySelector<HTMLLinkElement>('link[rel="icon"]');
    if (!link) return;
    const prev = { href: link.getAttribute('href'), type: link.getAttribute('type') };
    link.removeAttribute('type');
    link.href = logo;
    return () => {
      if (prev.href) link.setAttribute('href', prev.href);
      if (prev.type) link.setAttribute('type', prev.type);
    };
  });

  // E-posta aboneliği: e-postadaki onay/çıkış bağlantısı (?abonelik=onay|cik&t=)
  // sayfa açılınca işlenir, sonuç üstte şerit olarak gösterilir ve parametreler
  // adresten temizlenir (yenilemede tekrar gönderilmesin).
  // Metin anahtar olarak saklanır, sayfanın dilinde (pageLang) çizilir.
  let subNotice = $state<{ kind: 'ok' | 'error'; key: TKey; params?: TParams } | null>(null);
  // ?abonelik=tercih&t=: abonelik paneli tercih kipinde açılır (ÜRÜN-53b).
  let prefsToken = $state('');

  async function handleSubscriptionLink() {
    const q = new URLSearchParams(location.search);
    const action = q.get('abonelik');
    const token = q.get('t') ?? '';
    if (action !== 'onay' && action !== 'cik' && action !== 'tercih') return;
    q.delete('abonelik');
    q.delete('t');
    const rest = q.toString();
    history.replaceState(history.state, '', location.pathname + (rest ? `?${rest}` : '') + location.hash);
    if (action === 'tercih') {
      if (token) prefsToken = token;
      else subNotice = { kind: 'error', key: 'pub.subscribe.prefsFailed' };
      return;
    }
    if (!token) {
      subNotice = { kind: 'error', key: action === 'onay' ? 'pub.subscribe.confirmFailed' : 'pub.subscribe.unsubscribeFailed' };
      return;
    }
    try {
      if (action === 'onay') {
        const r = await api.publicConfirmSubscription(token);
        subNotice = r.page
          ? { kind: 'ok', key: 'pub.subscribe.confirmedPage', params: { page: r.page } }
          : { kind: 'ok', key: 'pub.subscribe.confirmed' };
      } else {
        await api.publicUnsubscribe(token);
        subNotice = { kind: 'ok', key: 'pub.subscribe.unsubscribed' };
      }
    } catch {
      subNotice = { kind: 'error', key: action === 'onay' ? 'pub.subscribe.confirmFailed' : 'pub.subscribe.unsubscribeFailed' };
    }
  }

  // Şifre --------------------------------------------------------------------------------
  let password = $state('');
  let unlockError = $state('');
  let unlocking = $state(false);

  // Yalnız panel kullanıcıları (ÜRÜN-69): girişten sonra bu sayfaya dönülür (App.svelte).
  function signIn() {
    sessionStorage.setItem('bekci.sonra', location.pathname);
    location.href = '/';
  }

  async function unlock(e: SubmitEvent) {
    e.preventDefault();
    unlockError = '';
    if (!password) return (unlockError = t('pub.errPassword'));
    unlocking = true;
    try {
      await api.publicUnlock(slug, password);
      password = '';
      await load();
    } catch (err) {
      unlockError = errorMessage(err);
    } finally {
      unlocking = false;
    }
  }

  async function focusPw() {
    await tick();
    document.getElementById('pub-pw')?.focus();
  }
  // Şifre ekranı ilk açıldığında odaklan; 60 sn'lik yenilemede (yeni nesne gelse de)
  // odağı tekrar çalma, dokunmatikte ise klavyeyi kendiliğinden açma.
  const isLocked = $derived(!!locked);
  $effect(() => {
    if (isLocked && !matchMedia('(hover: none)').matches) untrack(focusPw);
  });
</script>

<div class={["pub", { "pub-light": light }]}>
  {#if previewId !== undefined}
    <div class="preview-bar" role="note">
      <Icon name="eye" size={15} />
      <span>{t('pub.preview')}</span>
      <a href="#/status-pages/{previewId}">{t('pub.backToEdit')}</a>
    </div>
  {/if}

  <!-- Kalıcı canlı bölge: şerit sonradan içine girer ki ekran okuyucu duyursun. -->
  <div role="status">
    {#if subNotice}
      <div class="sub-notice {subNotice.kind}" data-testid="sub-notice" data-state={subNotice.kind}>
        <Icon name={subNotice.kind === 'ok' ? 'check-circle' : 'alert-circle'} size={16} />
        <span>{tIn(pageLang, subNotice.key, subNotice.params)}</span>
        <button type="button" class="sub-notice-x" aria-label={tIn(pageLang, 'pub.subscribe.dismiss')} onclick={() => (subNotice = null)}>
          <Icon name="x" size={15} />
        </button>
      </div>
    {/if}
  </div>

  {#if notFound}
    <div class="center">
      <div class="panel msg">
        <div class="msg-ic"><Icon name="layout" size={26} /></div>
        <h1>{t('pub.notFoundTitle')}</h1>
        <p>{t('pub.notFoundText')}</p>
      </div>
    </div>
  {:else if locked}
    <div class="center">
      <form class="panel lock" onsubmit={unlock} novalidate>
        {#if logo}<img class="lock-logo" src={logo} alt={locked.title} />{/if}
        <h1>{locked.title}</h1>
        <p class="lock-sub"><Icon name="lock" size={15} /> {t(locked.members_only ? 'pub.membersOnly' : 'pub.locked')}</p>
        {#if locked.members_only}
          <button class="btn primary big" type="button" onclick={signIn} data-testid="pub-signin">{t('pub.signIn')}</button>
          {#if locked.has_password}<p class="lock-or muted">{t('pub.orPassword')}</p>{/if}
        {/if}
        {#if locked.has_password !== false}
          <div class="field">
            <label for="pub-pw">{t('pub.password')}</label>
            <input id="pub-pw" class="input" type="password" autocomplete="current-password" bind:value={password} />
          </div>
          {#if unlockError}<div class="alert error" role="alert">{unlockError}</div>{/if}
          <button class="btn {locked.members_only ? '' : 'primary'} big" type="submit" disabled={unlocking}>
            {#if unlocking}<span class="spinner"></span>{/if}
            {t('pub.unlock')}
          </button>
        {/if}
      </form>
    </div>
  {:else if !page}
    {#if loadError}
      <div class="center">
        <div class="panel msg">
          <h1>{t('pub.loadFailed')}</h1>
          <p>{loadError}</p>
          <button class="btn primary" onclick={() => load()}>{t('common.retry')}</button>
        </div>
      </div>
    {:else}
      <div class="center"><span class="spinner"></span></div>
    {/if}
  {:else}
    <StatusView {page} {logo} {light} lang={pageLang} foldKey="durum-kapali:{previewId ?? slug}" {feedUrl} {icsUrl} {live} {langLinks} {historyUrl} history={historyView}>
      {#snippet actions()}
        {#if !isPreview && page?.subscribe}
          <SubscribePanel
            slug={page.slug}
            lang={pageLang}
            {prefsToken}
            groups={page.sections.map((s) => ({ key: (s.key ?? s.title).trim(), label: s.title })).filter((g) => g.key)}
          />
        {/if}
      {/snippet}
    </StatusView>
  {/if}
</div>

<style>
  .pub {
    min-height: 100vh;
    min-height: 100dvh;
    background: var(--bg);
    color: var(--text);
    display: flex;
    flex-direction: column;
  }
  .center {
    flex: 1;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 24px 16px;
  }
  .panel {
    background: var(--card);
    border: 1px solid var(--border);
    border-radius: 14px;
    box-shadow: var(--pub-shadow);
  }
  .preview-bar {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    flex-wrap: wrap;
    padding: 8px 16px;
    background: var(--maint-soft);
    color: var(--maint-text);
    border-bottom: 1px solid var(--maint-border);
    font-size: 0.86rem;
    text-align: center;
  }
  .preview-bar a {
    color: inherit;
    font-weight: 700;
    text-decoration: underline;
  }

  /* Abonelik onay/çıkış sonucu */
  .sub-notice {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    padding: 6px 8px 6px 16px;
    font-size: 0.88rem;
    border-bottom: 1px solid var(--border);
    background: var(--bg-elev);
    overflow-wrap: anywhere;
  }
  .sub-notice :global(svg) {
    flex: none;
  }
  .sub-notice.ok {
    color: var(--up);
    background: var(--up-soft);
  }
  .sub-notice.error {
    color: var(--down);
    background: var(--down-soft);
  }
  .sub-notice span {
    color: var(--text);
  }
  .sub-notice-x {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    flex: none;
    border: 0;
    border-radius: 7px;
    background: none;
    color: var(--muted);
    cursor: pointer;
  }
  .sub-notice-x:hover {
    color: var(--text);
  }
  .sub-notice-x:focus-visible {
    outline: 2px solid var(--accent);
  }

  /* Mesaj ve şifre kartları */
  .msg,
  .lock {
    width: 100%;
    max-width: 400px;
    padding: 28px;
    text-align: center;
  }
  .msg h1,
  .lock h1 {
    font-size: 1.3rem;
    margin-bottom: 8px;
  }
  .msg p {
    color: var(--text-2);
    margin: 0 0 16px;
  }
  .msg-ic {
    display: flex;
    justify-content: center;
    color: var(--muted);
    margin-bottom: 10px;
  }
  .lock {
    display: flex;
    flex-direction: column;
    gap: 14px;
    text-align: left;
  }
  .lock h1 {
    text-align: center;
    margin: 0;
  }
  .lock-or {
    margin: 0;
    text-align: center;
    font-size: 0.85rem;
  }
  .lock-logo {
    max-height: 48px;
    max-width: 200px;
    object-fit: contain;
    align-self: center;
  }
  .lock-sub {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    color: var(--text-2);
    margin: -6px 0 4px;
    font-size: 0.92rem;
  }
  .big {
    height: 44px;
  }
  @media (max-width: 640px) {
    .msg,
    .lock {
      padding: 22px 18px;
    }
  }
</style>

<script lang="ts">
  import LangSwitch from './components/LangSwitch.svelte';
  import { onMount, untrack } from 'svelte';
  import { api, errorMessage, onPasswordChangeRequired, onTwoFactorRequired, onUnauthorized, type AuthState, type User } from './lib/api';
  import { live } from './lib/live.svelte';
  import { servers } from './lib/servers.svelte';
  import { publicSlugFromPath, router } from './lib/router.svelte';
  import { ROLE_LABELS, roleRank, session } from './lib/session.svelte';
  import { toast } from './lib/ui.svelte';
  import { pwa, stripAppManifest } from './lib/pwa.svelte';
  import { isThemePref, theme } from './lib/theme.svelte';
  import ThemeToggle from './components/ThemeToggle.svelte';
  import { deviceLocale, isLocale, setLocale, t, tOr } from './lib/i18n';
  import { APP_NAME } from './lib/brand';
  import Icon, { type IconName } from './components/Icon.svelte';
  import UpdateBanner from './components/UpdateBanner.svelte';
  import LicenseBanner from './components/LicenseBanner.svelte';
  import ProPage from './pages/ProPage.svelte';
  import { license, PRO_MENU, proDurum, proMenuItem } from './lib/pro.svelte';
  import Toasts from './components/Toasts.svelte';
  import ConfirmDialog from './components/ConfirmDialog.svelte';
  import Tooltip from './components/Tooltip.svelte';
  import CommandPalette from './components/CommandPalette.svelte';
  import Auth from './pages/Auth.svelte';
  import ForcePassword from './pages/ForcePassword.svelte';
  import ForceTwoFactor from './pages/ForceTwoFactor.svelte';
  import PublicStatus from './pages/PublicStatus.svelte';
  import MonitorList from './pages/MonitorList.svelte';
  import MonitorDetail from './pages/MonitorDetail.svelte';
  import MonitorForm from './pages/MonitorForm.svelte';
  import Incidents from './pages/Incidents.svelte';
  import IncidentDetail from './pages/IncidentDetail.svelte';
  import Notifications from './pages/Notifications.svelte';
  import Settings from './pages/Settings.svelte';
  import StatusPages from './pages/StatusPages.svelte';
  import StatusPageEditor from './pages/StatusPageEditor.svelte';
  import MaintenanceList from './pages/MaintenanceList.svelte';
  import MaintenanceForm from './pages/MaintenanceForm.svelte';
  import More from './pages/More.svelte';
  import ServerList from './pages/ServerList.svelte';
  import ServerDetail from './pages/ServerDetail.svelte';
  import TvBoard from './pages/TvBoard.svelte';

  type Phase = 'loading' | 'public' | 'setup' | 'login' | 'password' | 'twofa' | 'app' | 'error';

  let phase = $state<Phase>('loading');
  $effect(() => {
    if (phase !== 'loading') document.documentElement.classList.remove('boot-topo');
  });
  // Giriş ekranı için: şifremi unuttum kullanılabilir mi, SSO düğmesi.
  let authInfo = $state<Pick<AuthState, 'password_reset' | 'oidc'>>({});
  let loadError = $state('');
  let publicSlug = $state('');

  async function init() {
    phase = 'loading';
    // Herkese açık durum sayfası: /durum/<kısa-ad> veya sayfaya bağlı özel alan adı.
    // Özel alan adında yönetim API'si (ör. /api/auth/state) 404 verdiği için önce bu sorulur.
    const fromPath = publicSlugFromPath();
    if (fromPath !== null) {
      publicSlug = fromPath;
      phase = 'public';
      theme.suspend(true); // herkese açık sayfa kendi (sistem) temasını kullanır
      stripAppManifest();
      return;
    }
    try {
      const r = await api.publicResolve();
      if (r.slug) {
        publicSlug = r.slug;
        phase = 'public';
        theme.suspend(true);
        stripAppManifest();
        return;
      }
    } catch {
      /* eski sunucu veya ağ hatası: yönetim paneliyle devam */
    }
    theme.suspend(false);
    // Yönetim paneli: ana ekran uygulaması için servis çalışanı (yalnızca derlenmiş sürüm).
    pwa.register();
    try {
      const s = await api.authState();
      session.version = s.version;
      session.localName = s.local_location_name ?? '';
      session.idleMin = s.session_idle_min ?? 0;
      authInfo = { password_reset: s.password_reset, oidc: s.oidc };
      if (s.setup_needed) phase = 'setup';
      else if (!s.user) phase = 'login';
      else enter(s.user);
    } catch (e) {
      loadError = errorMessage(e);
      phase = 'error';
    }
  }

  function enter(u: User) {
    // Hesapta dil tercihi varsa o (bu cihazda hatırlanmaz); yoksa cihazın dili
    // (giriş ekranında seçilen veya tarayıcı dili). Tema da aynı kural.
    setLocale(isLocale(u.lang) ? u.lang : deviceLocale(), false);
    if (isThemePref(u.theme) && u.theme) theme.set(u.theme, false);
    session.set(u);
    if (u.must_change_password) {
      live.stop();
      phase = 'password';
      return;
    }
    if (u.two_factor_required) {
      live.stop();
      phase = 'twofa';
      return;
    }
    // "Yalnız panel kullanıcıları" durum sayfasından girişe gelindiyse (ÜRÜN-69)
    // girişten sonra o sayfaya dönülür; yalnız /durum/ yolları kabul edilir.
    const back = sessionStorage.getItem('bekci.sonra');
    if (back) {
      sessionStorage.removeItem('bekci.sonra');
      if (/^\/durum\/[a-z0-9-]+$/i.test(back)) {
        location.replace(back);
        return;
      }
    }
    phase = 'app';
    live.start();
    // Giriş formundan gelindiyse konum adı henüz alınmadı (durum yanıtında yalnız oturumla gelir).
    if (!session.localName)
      void api
        .authState()
        .then((s) => {
          session.localName = s.local_location_name ?? '';
          session.idleMin = s.session_idle_min ?? 0;
        })
        .catch(() => {});
  }

  async function logout() {
    try {
      await api.logout();
    } catch {
      /* oturum zaten kapanmış olabilir */
    }
    live.stop();
    session.set(null);
    setLocale(deviceLocale(), false); // giriş ekranı bu cihazın dilinde
    phase = 'login';
  }

  // Boşta zaman aşımı (ÜRÜN-61): açık sekme arka planda istek yapmayı sürdürdüğü
  // için sunucu bu oturumu boşta saymaz; kullanıcı etkinliği yoksa çıkışı arayüz yapar.
  $effect(() => {
    const min = session.idleMin;
    if (phase !== 'app' || min <= 0) return;
    let last = Date.now();
    const mark = () => (last = Date.now());
    const evs = ['pointerdown', 'keydown', 'wheel', 'touchstart'] as const;
    for (const e of evs) window.addEventListener(e, mark, { passive: true });
    const timer = setInterval(() => {
      if (Date.now() - last < min * 60_000) return;
      void logout().then(() => toast.info(t('nav.sessionExpired')));
    }, 30_000);
    return () => {
      clearInterval(timer);
      for (const e of evs) window.removeEventListener(e, mark);
    };
  });

  onUnauthorized(() => {
    if (phase !== 'app' && phase !== 'password' && phase !== 'twofa') return;
    live.stop();
    session.set(null);
    setLocale(deviceLocale(), false);
    phase = 'login';
    toast.info(t('nav.sessionExpired'));
  });

  onPasswordChangeRequired(() => {
    if (phase !== 'app') return;
    live.stop();
    if (session.user) session.set({ ...session.user, must_change_password: true });
    phase = 'password';
  });

  onTwoFactorRequired(() => {
    if (phase !== 'app') return;
    live.stop();
    if (session.user) session.set({ ...session.user, two_factor_required: true });
    phase = 'twofa';
  });

  onMount(init);

  interface NavItem {
    href: string;
    label: string;
    short?: string;
    icon: IconName;
    match: string[];
  }

  // label/short getter: her okumada geçerli dilde (dil değişince menü yeniden çizilir).
  const NAV_MONITORS: NavItem = {
    href: '#/',
    get label() {
      return t('nav.monitors');
    },
    icon: 'activity',
    match: ['list', 'new', 'detail', 'edit'],
  };
  const NAV_SERVERS: NavItem = {
    href: '#/servers',
    get label() {
      return t('nav.servers');
    },
    icon: 'server',
    match: ['servers', 'server'],
  };
  const NAV_INCIDENTS: NavItem = {
    href: '#/incidents',
    get label() {
      return t('nav.incidents');
    },
    icon: 'zap',
    match: ['incidents', 'incident'],
  };
  const NAV_PAGES: NavItem = {
    href: '#/status-pages',
    get label() {
      return t('nav.statusPages');
    },
    get short() {
      return t('nav.statusPagesShort');
    },
    icon: 'layout',
    match: ['pages', 'page-new', 'page-edit'],
  };
  const NAV_MAINT: NavItem = {
    href: '#/maintenance',
    get label() {
      return t('nav.maintenance');
    },
    icon: 'wrench',
    match: ['maintenance', 'maint-new', 'maint-edit'],
  };
  const NAV_NOTIF: NavItem = {
    href: '#/notifications',
    get label() {
      return t('nav.notifications');
    },
    icon: 'bell',
    match: ['notifications'],
  };
  const NAV_SETTINGS: NavItem = {
    href: '#/settings',
    get label() {
      return t('nav.settings');
    },
    icon: 'settings',
    match: ['settings'],
  };
  const NAV_MORE: NavItem = {
    href: '#/more',
    get label() {
      return t('nav.more');
    },
    icon: 'menu',
    match: ['more', 'pro', 'maintenance', 'maint-new', 'maint-edit', 'notifications', 'settings', 'pages', 'page-new', 'page-edit'],
  };

  // İzleyici bildirim kanallarını ve durum sayfalarını yönetemez; yalnızca seçili
  // monitörleri gören (müşteri) izleyici Sunucular'ı kendisine sunucu atanmışsa görür.
  const nav = $derived<NavItem[]>(
    session.isAdmin
      ? [NAV_MONITORS, NAV_SERVERS, NAV_INCIDENTS, NAV_PAGES, NAV_MAINT, NAV_NOTIF, NAV_SETTINGS]
      : session.canEdit
      ? [NAV_MONITORS, NAV_SERVERS, NAV_INCIDENTS, NAV_PAGES, NAV_MAINT, NAV_NOTIF, NAV_SETTINGS]
      : session.restricted
        ? session.canSeeServers
          ? [NAV_MONITORS, NAV_SERVERS, NAV_INCIDENTS, NAV_MAINT, NAV_SETTINGS]
          : [NAV_MONITORS, NAV_INCIDENTS, NAV_MAINT, NAV_SETTINGS]
        : [NAV_MONITORS, NAV_SERVERS, NAV_INCIDENTS, NAV_MAINT, NAV_SETTINGS],
  );
  // Mobil sekme çubuğu en fazla 4 öğe: az kullanılanlar "Daha fazla" altında.
  const tabs = $derived<NavItem[]>(
    session.restricted && !session.canSeeServers
      ? [NAV_MONITORS, NAV_INCIDENTS, NAV_MORE]
      : [NAV_MONITORS, NAV_SERVERS, NAV_INCIDENTS, NAV_MORE],
  );

  // Kenar çubuğundaki sorunlu sunucu sayısı için liste uygulama açılınca bir kez
  // yüklenir; sonrası canlı akışla güncellenir.
  $effect(() => {
    if (phase === 'app' && session.user && session.canSeeServers) untrack(() => servers.ensure());
  });

  // Lisans durumu: oturum açıkken bir kez + 10 dakikada bir (lib/pro.svelte.ts).
  const signedIn = $derived(phase === 'app' && !!session.user);
  $effect(() => {
    if (signedIn) {
      untrack(() => license.start());
      return () => license.stop();
    }
  });

  // Kenar çubuğundaki Pro grubu: kilitliyken soluk + kilit ikonu; lisans açıyor ama sayfa bu derlemede
  // yoksa kilit yerine "Yakında" etiketi.
  const proNav = $derived(
    PRO_MENU.filter((m) => roleRank(session.role) >= roleRank(m.rol)).map((m) => ({
      ...m,
      durum: proDurum(m),
    })),
  );

  const route = $derived(router.route);
  const downCount = $derived(live.monitors.reduce((n, m) => n + (m.active && m.status === 0 ? 1 : 0), 0));

  const pageTitle = $derived.by(() => {
    switch (route.name) {
      case 'list':
        return t('nav.monitors');
      case 'new':
        return t('nav.titles.newMonitor');
      case 'detail':
      case 'edit':
        return live.byId(route.id)?.name ?? t('nav.titles.monitor');
      case 'incidents':
        return t('nav.incidents');
      case 'incident':
        return t('nav.titles.incident');
      case 'notifications':
        return t('nav.notifications');
      case 'pages':
      case 'page-new':
      case 'page-edit':
      case 'page-preview':
        return t('nav.statusPages');
      case 'maintenance':
      case 'maint-new':
      case 'maint-edit':
        return t('nav.titles.maintenanceWindows');
      case 'settings':
        return t('nav.settings');
      case 'servers':
        return t('nav.servers');
      case 'server':
        return servers.byId(route.id)?.name ?? t('nav.titles.server');
      case 'more':
        return t('nav.more');
      case 'tv':
        return t('tv.open');
      case 'pro': {
        const it = proMenuItem(route.id);
        return it ? t(`license.pages.${it.metin}`) : t('nav.titles.notFound');
      }
      default:
        return t('nav.titles.notFound');
    }
  });

  $effect(() => {
    if (phase === 'public') return; // başlığı sayfanın kendisi belirler
    if (phase === 'app') document.title = `${downCount > 0 ? `(${downCount}) ` : ''}${pageTitle} · ${APP_NAME}`;
    else if (phase === 'setup') document.title = `${t('nav.titles.setup')} · ${APP_NAME}`;
    else if (phase === 'password') document.title = `${t('nav.titles.newPassword')} · ${APP_NAME}`;
    else document.title = `${t('nav.titles.login')} · ${APP_NAME}`;
  });

  // Ana ekran uygulamasında tarayıcının yenile düğmesi yok: üst çubukta elle yenileme.
  let syncing = $state(false);
  function resync() {
    if (syncing) return;
    syncing = true;
    live.resync();
    if (session.canSeeServers) servers.load();
    setTimeout(() => (syncing = false), 800);
  }

  // Komut paleti (ÜRÜN-78): Ctrl+K / Cmd+K, oturum açıkken.
  let paletteOpen = $state(false);
  const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform);
  function paletteKey(e: KeyboardEvent) {
    if (phase !== 'app' || !session.user) return;
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      paletteOpen = !paletteOpen;
    }
  }

  const editorOnly = $derived(
    ['notifications', 'pages', 'page-new', 'page-edit', 'page-preview', 'new', 'edit', 'maint-new', 'maint-edit'].includes(route.name),
  );
</script>

<svelte:window onkeydown={paletteKey} />
<Tooltip />
<Toasts />
<ConfirmDialog />

{#if pwa.updateReady && phase !== 'public'}
  <div class="update" role="status">
    <Icon name="refresh" size={16} />
    <span>{t('nav.updateReady')}</span>
    <button type="button" class="btn sm primary" onclick={() => pwa.applyUpdate()}>{t('common.refresh')}</button>
    <button type="button" class="btn sm ghost icon" aria-label={t('common.later')} onclick={() => pwa.dismissUpdate()}><Icon name="x" size={15} /></button>
  </div>
{/if}

{#snippet forbidden()}
  <div class="card empty">
    <div class="lock"><Icon name="lock" size={28} /></div>
    <h3>{t('nav.forbiddenTitle')}</h3>
    <p>{t('nav.forbiddenText')}</p>
    <a class="btn primary" href="#/">{t('nav.backToMonitors')}</a>
  </div>
{/snippet}

{#snippet noServers()}
  <div class="card empty">
    <div class="lock"><Icon name="lock" size={28} /></div>
    <h3>{t('nav.noServersTitle')}</h3>
    <p>{t('nav.noServersText')}</p>
    <a class="btn primary" href="#/">{t('nav.backToMonitors')}</a>
  </div>
{/snippet}

{#if phase === 'loading'}
  <div class="center"><span class="spinner"></span></div>
{:else if phase === 'public'}
  <PublicStatus slug={publicSlug} />
{:else if phase === 'error'}
  <div class="center">
    <div class="card errcard">
      <h2>{t('nav.connectFailed')}</h2>
      <p class="muted">{loadError}</p>
      <button class="btn primary" onclick={init}>{t('common.retry')}</button>
    </div>
  </div>
{:else if phase === 'setup' || phase === 'login'}
  {#key phase}
    <Auth mode={phase} info={authInfo} onDone={enter} />
  {/key}
{:else if phase === 'password'}
  <ForcePassword onDone={init} onLogout={logout} />
{:else if phase === 'twofa'}
  <ForceTwoFactor onDone={init} onLogout={logout} />
{:else if route.name === 'tv'}
  <TvBoard />
{:else if route.name === 'page-preview' && session.canEdit}
  {#key route.id}<PublicStatus previewId={route.id} />{/key}
{:else}
  <div class="shell">
    <aside class="sidebar">
      <a class="logo" href="#/"><span class="logo-dot"></span> {APP_NAME}</a>
      <button class="cp-open" onclick={() => (paletteOpen = true)} aria-keyshortcuts="Control+K Meta+K">
        <Icon name="search" size={16} />
        <span>{t('nav.palette.open')}</span>
        <kbd>{isMac ? '⌘K' : t('nav.palette.shortcut')}</kbd>
      </button>
      <nav aria-label={t('nav.mainMenu')}>
        {#each nav as n (n.href)}
          <a href={n.href} class:active={n.match.includes(route.name)} aria-current={n.match.includes(route.name) ? 'page' : undefined}>
            <Icon name={n.icon} />
            <span>{n.label}</span>
            {#if n.href === '#/' && downCount > 0}<span class="count">{downCount}</span>{/if}
            {#if n.href === '#/servers' && servers.problems > 0}<span class="count">{servers.problems}</span>{/if}
          </a>
        {/each}
      </nav>
      {#if proNav.length}
        <nav class="pro-nav" aria-label={t('nav.pro')} data-testid="nav-pro">
          <span class="grp">{t('nav.pro')}</span>
          {#each proNav as p (p.id)}
            <a
              href="#/pro/{p.id}"
              class:locked={p.durum === 'kilitli'}
              class:soon={p.durum === 'hazirlaniyor'}
              class:active={route.name === 'pro' && route.id === p.id}
              aria-current={route.name === 'pro' && route.id === p.id ? 'page' : undefined}
              title={p.durum === 'kilitli' ? t('nav.proLocked') : p.durum === 'hazirlaniyor' ? t('license.pro.soonMenu') : undefined}
            >
              <Icon name={p.ikon} size={17} />
              <span>{tOr(`license.menu.${p.metin}`, t(`license.pages.${p.metin}`))}</span>
              {#if p.durum === 'kilitli'}<span class="lk" aria-label={t('license.pro.locked')}><Icon name="lock" size={13} /></span>
              {:else if p.durum === 'hazirlaniyor'}<span class="soon-tag">{t('license.pro.soonTag')}</span>{/if}
            </a>
          {/each}
        </nav>
      {/if}
      <div class="side-foot">
        {#if !live.connected && live.loaded}
          <div class="offline" title={t('nav.offlineTip')}><Icon name="wifi-off" size={15} /> <span>{t('nav.offline')}</span></div>
        {/if}
        <a class="who" href="#/settings" title={t('nav.myAccount')}>
          <Icon name="user" size={16} />
          <span class="who-t">
            <span class="who-n">{session.displayName}</span>
            <span class="who-r">{ROLE_LABELS[session.role]}</span>
          </span>
        </a>
        <div class="foot-row">
          <button class="logout" onclick={logout}><Icon name="logout" size={16} /> {t('common.logout')}</button>
          <span class="foot-tools"><ThemeToggle /><LangSwitch /></span>
        </div>
      </div>
    </aside>

    <header class="topbar">
      <a class="logo" href="#/"><span class="logo-dot"></span> {APP_NAME}</a>
      <div class="top-right">
        {#if !live.connected && live.loaded}
          <span class="offline" title={t('nav.offlineTip')}><Icon name="wifi-off" size={14} /> {t('nav.offline')}</span>
        {/if}
        {#if pwa.standalone}
          <button class="btn ghost icon top-btn" class:spin={syncing} onclick={resync} aria-label={t('nav.refreshData')}>
            <Icon name="refresh" size={18} />
          </button>
        {/if}
        <button class="btn ghost icon top-btn" onclick={() => (paletteOpen = true)} aria-label={t('nav.palette.open')} title={t('nav.palette.open')}><Icon name="search" size={18} /></button>
        <!-- Çıkış üst çubukta birincil konumda durmaz (yanlışlıkla basılıyordu); "Daha fazla" sayfasında. -->
        <a class="btn ghost icon top-btn" href="#/settings" aria-label={t('nav.myAccount')} title={t('nav.myAccount')}><Icon name="user" size={18} /></a>
      </div>
    </header>

    <CommandPalette bind:open={paletteOpen} />
    <main class="main">
      <div
        class="content"
        class:wide={route.name === 'list' || route.name === 'servers' || route.name === 'incidents' || route.name === 'notifications' || route.name === 'pages' || route.name === 'maintenance' || route.name === 'page-edit' || route.name === 'page-new' || (route.name === 'pro' && !!proMenuItem(route.id)?.genis)}
        class:form-page={route.name === 'new' || route.name === 'edit' || route.name === 'maint-new' || route.name === 'maint-edit'}
      >
        {#if session.isAdmin}<UpdateBanner />{/if}
        <LicenseBanner />
        {#if editorOnly && !session.canEdit}
          {@render forbidden()}
        {:else if (route.name === 'servers' || route.name === 'server') && !session.canSeeServers}
          {@render noServers()}
        {:else if route.name === 'servers'}
          <ServerList />
        {:else if route.name === 'server'}
          {#key route.id}<ServerDetail id={route.id} />{/key}
        {:else if route.name === 'list'}
          <MonitorList />
        {:else if route.name === 'new'}
          <MonitorForm />
        {:else if route.name === 'detail'}
          {#key route.id}<MonitorDetail id={route.id} />{/key}
        {:else if route.name === 'edit'}
          {#key route.id}<MonitorForm id={route.id} />{/key}
        {:else if route.name === 'incidents'}
          <Incidents />
        {:else if route.name === 'incident'}
          {#key route.id}<IncidentDetail id={route.id} />{/key}
        {:else if route.name === 'notifications'}
          <Notifications />
        {:else if route.name === 'pages'}
          <StatusPages />
        {:else if route.name === 'page-new'}
          <StatusPageEditor />
        {:else if route.name === 'page-edit'}
          {#key route.id}<StatusPageEditor id={route.id} />{/key}
        {:else if route.name === 'maintenance'}
          <MaintenanceList />
        {:else if route.name === 'maint-new'}
          <MaintenanceForm />
        {:else if route.name === 'maint-edit'}
          {#key route.id}<MaintenanceForm id={route.id} />{/key}
        {:else if route.name === 'settings'}
          <Settings tab={route.tab} />
        {:else if route.name === 'more'}
          <More onLogout={logout} />
        {:else if route.name === 'pro'}
          {#key route.id}<ProPage id={route.id} yol={route.yol} />{/key}
        {:else}
          <div class="card empty">
            <h3>{t('nav.notFoundTitle')}</h3>
            <p>{t('nav.notFoundText')}</p>
            <a class="btn primary" href="#/">{t('nav.backToMonitors')}</a>
          </div>
        {/if}
      </div>
    </main>

    <nav class="tabbar" aria-label={t('nav.mainMenu')} style="--tabs:{tabs.length}">
      {#each tabs as n (n.href)}
        <a href={n.href} class:active={n.match.includes(route.name)} aria-current={n.match.includes(route.name) ? 'page' : undefined}>
          <span class="ti">
            <Icon name={n.icon} size={20} />
            {#if n.href === '#/' && downCount > 0}<span class="count">{downCount}</span>{/if}
            {#if n.href === '#/servers' && servers.problems > 0}<span class="count">{servers.problems}</span>{/if}
          </span>
          <span>{n.short ?? n.label}</span>
        </a>
      {/each}
    </nav>
  </div>
{/if}

<style>
  .center {
    min-height: 100vh;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 16px;
  }
  .errcard {
    max-width: 420px;
    text-align: center;
  }
  .errcard h2 {
    margin-bottom: 8px;
  }
  .lock {
    display: flex;
    justify-content: center;
    color: var(--muted);
  }

  .shell {
    min-height: 100vh;
  }
  .sidebar {
    position: fixed;
    inset: 0 auto 0 0;
    width: var(--sidebar-w);
    background: var(--sidebar-bg);
    border-right: 1px solid var(--sidebar-border);
    display: flex;
    flex-direction: column;
    padding: 20px 14px;
    z-index: 20;
    overflow-y: auto;
  }
  .logo {
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: 1.25rem;
    font-weight: 800;
    color: var(--text);
    padding: 4px 10px 22px;
    text-decoration: none;
    letter-spacing: -0.01em;
  }
  .logo:hover {
    text-decoration: none;
  }
  .logo-dot {
    width: 12px;
    height: 12px;
    border-radius: 50%;
    background: var(--up);
    box-shadow: 0 0 0 4px var(--up-ring);
  }
  nav {
    display: flex;
    flex-direction: column;
    gap: 3px;
  }
  .sidebar nav a {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 12px;
    border-radius: 9px;
    color: var(--text-2);
    font-weight: 600;
    font-size: 0.93rem;
    text-decoration: none;
  }
  @media (hover: hover) {
    .sidebar nav a:hover {
      background: var(--sidebar-hover);
      color: var(--text);
    }
    .logout:hover {
      color: var(--down-text-2);
    }
    .who:hover .who-n {
      text-decoration: underline;
    }
  }
  .sidebar nav a.active {
    background: var(--sidebar-active);
    box-shadow: inset 0 0 0 1px var(--sidebar-active-border);
    color: var(--text);
  }
  .sidebar nav a:focus-visible {
    outline-offset: -2px;
  }
  .sidebar nav a.active :global(svg) {
    color: var(--up);
  }
  .pro-nav {
    margin-top: 18px;
    gap: 1px;
  }
  .pro-nav .grp {
    padding: 0 12px 4px;
    font-size: 0.72rem;
    font-weight: 700;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--muted);
  }
  .sidebar .pro-nav a {
    padding: 7px 12px;
    font-size: 0.88rem;
  }
  .sidebar .pro-nav a.locked {
    color: var(--muted);
  }
  .sidebar .pro-nav a.locked > :global(svg) {
    opacity: 0.6;
  }
  .lk {
    margin-left: auto;
    display: inline-flex;
    color: var(--muted);
  }
  .sidebar .pro-nav a.soon {
    color: var(--text-2);
  }
  .soon-tag {
    margin-left: auto;
    font-size: 0.7rem;
    font-weight: 600;
    line-height: 1;
    padding: 3px 6px;
    border-radius: 5px;
    border: 1px solid var(--border-strong);
    color: var(--muted);
    white-space: nowrap;
  }
  .count {
    margin-left: auto;
    min-width: 20px;
    height: 20px;
    padding: 0 6px;
    border-radius: 10px;
    background: var(--down);
    color: var(--on-down);
    font-size: 0.78rem; /* ≥ 11,5 px: kırmızı zeminde beyaz yazı okunaklı kalsın */
    font-weight: 700;
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }
  .foot-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .foot-tools {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .cp-open {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    height: 36px;
    margin: 0 0 10px;
    padding: 0 8px 0 10px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--input);
    color: var(--muted);
    font: inherit;
    font-size: 13px;
    cursor: pointer;
  }
  .cp-open span {
    flex: 1;
    text-align: left;
  }
  .cp-open kbd {
    font: inherit;
    font-size: 11px;
    padding: 1px 6px;
    border: 1px solid var(--border-strong);
    border-radius: 5px;
    color: var(--text-2);
  }
  .cp-open:hover {
    border-color: var(--border-hover);
    color: var(--text-2);
  }
  .cp-open:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 1px;
  }
  .side-foot {
    margin-top: auto;
    border-top: 1px solid var(--sidebar-border);
    padding: 14px 8px 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .who {
    display: flex;
    align-items: center;
    gap: 9px;
    color: var(--text-2);
    font-size: 0.9rem;
    overflow: hidden;
    text-decoration: none;
    border-radius: 6px;
  }
  .who-t {
    display: flex;
    flex-direction: column;
    min-width: 0;
    line-height: 1.3;
  }
  .who-n {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text);
    font-weight: 600;
  }
  .who-r {
    font-size: 0.76rem;
    color: var(--muted);
  }
  .logout {
    display: flex;
    align-items: center;
    gap: 8px;
    background: none;
    border: none;
    color: var(--muted);
    font: inherit;
    font-size: 0.88rem;
    padding: 4px 0;
    cursor: pointer;
    text-align: left;
    border-radius: 6px;
    white-space: nowrap; /* "Sign out" tema/dil düğmelerinin yanında iki satıra bölünmesin */
  }
  .offline {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 26px;
    padding: 0 10px;
    margin-bottom: 4px;
    border-radius: 999px;
    background: var(--pending-soft);
    color: var(--pending);
    font-size: 0.78rem;
    font-weight: 600;
    white-space: nowrap;
    align-self: flex-start;
  }

  .topbar,
  .tabbar {
    display: none;
  }

  /* "Yeni sürüm hazır" çubuğu (servis çalışanı güncellemesi). */
  .update {
    position: fixed;
    left: calc(var(--sidebar-w) + 20px);
    bottom: 20px;
    z-index: 1050;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 8px 8px 14px;
    border-radius: 12px;
    background: var(--tip-bg);
    color: var(--tip-text);
    border: 1px solid var(--accent-border);
    box-shadow: var(--shadow);
    font-size: 0.9rem;
    font-weight: 600;
  }
  .update > :global(svg) {
    color: var(--accent-text);
  }

  .main {
    margin-left: var(--sidebar-w);
    min-height: 100vh;
  }
  .content {
    max-width: 1320px;
    margin: 0 auto;
    padding: 32px 36px 48px;
  }
  /* Liste ekranları (monitörler, sunucular) ve durum sayfası düzenleyicisi (canlı
     önizlemeye yer kalsın) geniş ekranı kullanır: ek sütunlar
     liste genişliğine göre açılır. */
  .content.wide {
    max-width: 1920px;
  }
  /* Tek sütunlu formlar (monitör, bakım): başlık, form ve düğmeler aynı genişlikte
     ve ortada; geniş ekranda form sola yaslı kalıp sağda boşluk bırakmasın. */
  .content.form-page {
    max-width: calc(820px + 72px);
  }
  @media (min-width: 901px) {
    .content.wide {
      padding-left: clamp(24px, 2.2vw, 48px);
      padding-right: clamp(24px, 2.2vw, 48px);
    }
  }

  @media (max-width: 900px) {
    .sidebar {
      display: none;
    }
    .main {
      margin-left: 0;
    }
    .content {
      padding: 18px max(16px, env(safe-area-inset-right)) calc(88px + env(safe-area-inset-bottom)) max(16px, env(safe-area-inset-left));
    }
    /* Ana ekran uygulamasında (black-translucent durum çubuğu) içerik çentiğin
       altından başlar; yatay kenarlarda da güvenli alan bırakılır. */
    .topbar {
      position: sticky;
      top: 0;
      z-index: 20;
      display: flex;
      align-items: center;
      justify-content: space-between;
      height: calc(54px + env(safe-area-inset-top));
      padding: env(safe-area-inset-top) max(8px, env(safe-area-inset-right)) 0 max(6px, env(safe-area-inset-left));
      background: var(--topbar-bg);
      border-bottom: 1px solid var(--sidebar-border);
    }
    .top-btn {
      height: 44px;
      min-width: 44px;
      padding: 0 12px;
    }
    .top-btn.icon {
      padding: 0;
    }
    .top-btn.spin :global(svg) {
      animation: spin 0.8s linear infinite;
    }
    .update {
      left: max(12px, env(safe-area-inset-left));
      right: max(12px, env(safe-area-inset-right));
      bottom: calc(72px + env(safe-area-inset-bottom));
    }
    .update span {
      flex: 1;
    }
    .topbar .logo {
      min-height: 44px;
      padding: 0 10px;
      font-size: 1.1rem;
    }
    .top-right {
      display: flex;
      align-items: center;
      gap: 6px;
    }
    .top-right .offline {
      height: 24px;
      margin: 0;
      font-size: 0.72rem;
    }
    .tabbar {
      position: fixed;
      left: 0;
      right: 0;
      bottom: 0;
      z-index: 20;
      display: grid;
      grid-template-columns: repeat(var(--tabs), minmax(0, 1fr));
      background: var(--tabbar-bg);
      backdrop-filter: blur(8px);
      border-top: 1px solid var(--border);
      padding: 0 env(safe-area-inset-right) env(safe-area-inset-bottom) env(safe-area-inset-left);
    }
    .tabbar a {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: 3px;
      min-height: 52px;
      padding: 9px 2px 8px;
      color: var(--muted);
      font-size: 0.7rem;
      font-weight: 600;
      text-decoration: none;
      white-space: nowrap;
      min-width: 0;
    }
    .tabbar a > span:last-child {
      max-width: 100%;
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .tabbar a:focus-visible {
      outline-offset: -2px;
      border-radius: 8px;
    }
    .tabbar a.active {
      color: var(--text);
    }
    .tabbar a.active :global(svg) {
      color: var(--up);
    }
    .ti {
      position: relative;
      display: inline-flex;
    }
    .ti .count {
      position: absolute;
      top: -6px;
      right: -12px;
      height: 16px;
      min-width: 16px;
      font-size: 0.62rem;
      padding: 0 4px;
    }
  }
</style>

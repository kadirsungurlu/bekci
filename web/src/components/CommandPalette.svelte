<script lang="ts" module>
  // Komut paleti (ÜRÜN-78): Ctrl+K / Cmd+K ile açılır; izleyici, sunucu, son 50 olay,
  // durum sayfası, ayar sekmesi ve sayfalarda bulanık arama + klavye gezinme.
  // Yeni Go ucu yok: izleyici/sunucu canlı listelerden, olay ve sayfa açılınca bir kez.

  /** Türkçe harfleri sadeleştirip küçültür ("Sunucu Çökmesi" -> "sunucu cokmesi"). */
  export function fold(s: string): string {
    return s
      .toLocaleLowerCase('tr')
      .replace(/[ıİ]/g, 'i')
      .replace(/ş/g, 's')
      .replace(/ğ/g, 'g')
      .replace(/ü/g, 'u')
      .replace(/ö/g, 'o')
      .replace(/ç/g, 'c')
      .normalize('NFD')
      .replace(/[̀-ͯ]/g, '');
  }

  /**
   * Bulanık eşleşme puanı (küçük = iyi); eşleşmezse -1. Önce düz alt dize
   * (başta ya da sözcük başında daha iyi), yoksa harf sırası korunan dağınık eşleşme.
   */
  export function fuzzyScore(q: string, text: string): number {
    if (!q) return 0;
    const t = fold(text);
    const i = t.indexOf(q);
    if (i === 0) return 0;
    if (i > 0) return (/[\s\-_./:]/.test(t[i - 1]) ? 10 : 20) + i;
    let pos = -1;
    let gaps = 0;
    for (const ch of q) {
      if (ch === ' ') continue;
      const n = t.indexOf(ch, pos + 1);
      if (n < 0) return -1;
      if (pos >= 0) gaps += n - pos - 1;
      pos = n;
    }
    // Çok dağınık eşleşme gürültüdür (ör. "srv" her uzun adda bulunur).
    return gaps > q.length * 3 ? -1 : 100 + gaps;
  }
</script>

<script lang="ts">
  import { api, type Incident, type StatusPageListItem } from '../lib/api';
  import { live } from '../lib/live.svelte';
  import { servers } from '../lib/servers.svelte';
  import { session } from '../lib/session.svelte';
  import { lockScroll } from '../lib/ui.svelte';
  import { t } from '../lib/i18n';
  import { fmtDate } from '../lib/format';
  import type { SettingsTab } from '../lib/router.svelte';
  import Icon, { type IconName } from './Icon.svelte';

  let { open = $bindable(false) }: { open?: boolean } = $props();

  type Group = 'go' | 'monitors' | 'servers' | 'incidents' | 'pages' | 'settings';
  type Item = { id: string; group: Group; label: string; sub?: string; href: string; icon: IconName; keys?: string };

  const uid = $props.id();
  let dialog: HTMLDialogElement | undefined = $state();
  let input: HTMLInputElement | undefined = $state();
  let listEl: HTMLElement | undefined = $state();
  let q = $state('');
  let active = $state(0);
  let incidents = $state.raw<Incident[]>([]);
  let pages = $state.raw<StatusPageListItem[]>([]);
  let loadedAt = 0;

  // Olaylar ve durum sayfaları açılınca yüklenir; 60 sn içinde yeniden açılırsa eldeki kullanılır.
  async function load() {
    if (Date.now() - loadedAt < 60_000) return;
    loadedAt = Date.now();
    const [inc, pg] = await Promise.allSettled([
      api.incidents(0, 50),
      session.canEdit ? api.pages() : Promise.resolve([] as StatusPageListItem[]),
    ]);
    if (inc.status === 'fulfilled') incidents = inc.value ?? [];
    if (pg.status === 'fulfilled') pages = pg.value ?? [];
  }

  $effect(() => {
    if (!dialog) return;
    if (open && !dialog.open) {
      q = '';
      active = 0;
      dialog.showModal();
      input?.focus();
      if (session.canSeeServers) void servers.ensure();
      void load();
    } else if (!open && dialog.open) dialog.close();
  });
  $effect(() => {
    if (open) return lockScroll();
  });

  const SETTINGS: { key: SettingsTab; href: string; icon: IconName; need: 'viewer' | 'editor' | 'admin' }[] = [
    { key: 'account', href: '#/settings', icon: 'user', need: 'viewer' },
    { key: 'users', href: '#/settings/users', icon: 'users', need: 'admin' },
    { key: 'general', href: '#/settings/general', icon: 'settings', need: 'admin' },
    { key: 'login', href: '#/settings/login', icon: 'log-in', need: 'admin' },
    { key: 'tags', href: '#/settings/tags', icon: 'tag', need: 'editor' },
    { key: 'probes', href: '#/settings/probes', icon: 'map-pin', need: 'admin' },
    { key: 'backup', href: '#/settings/backup', icon: 'archive', need: 'admin' },
    { key: 'audit', href: '#/settings/audit', icon: 'list', need: 'admin' },
    { key: 'license', href: '#/settings/license', icon: 'key', need: 'admin' },
  ];
  const can = (need: 'viewer' | 'editor' | 'admin') =>
    need === 'viewer' || (need === 'editor' ? session.canEdit : session.isAdmin);

  const all = $derived.by<Item[]>(() => {
    const out: Item[] = [];
    const go = (id: string, label: string, href: string, icon: IconName) => out.push({ id: 'go-' + id, group: 'go', label, href, icon });
    go('monitors', t('nav.monitors'), '#/', 'activity');
    if (session.canSeeServers) go('servers', t('nav.servers'), '#/servers', 'server');
    go('incidents', t('nav.incidents'), '#/incidents', 'zap');
    if (session.canEdit) {
      go('new', t('nav.palette.newMonitor'), '#/monitors/new', 'plus');
      go('pages', t('nav.statusPages'), '#/status-pages', 'layout');
      go('notif', t('nav.notifications'), '#/notifications', 'bell');
    }
    go('maint', t('nav.maintenance'), '#/maintenance', 'wrench');
    for (const m of live.monitors)
      out.push({ id: 'm' + m.id, group: 'monitors', label: m.name, href: `#/monitors/${m.id}`, icon: 'activity' });
    if (session.canSeeServers)
      for (const s of servers.sorted)
        out.push({ id: 's' + s.id, group: 'servers', label: s.name, href: `#/servers/${s.id}`, icon: 'server' });
    for (const i of incidents) {
      const name = i.title || i.server_name || i.monitor_name || `#${i.id}`;
      const when = fmtDate(i.started_at);
      out.push({
        id: 'i' + i.id,
        group: 'incidents',
        label: name,
        sub: i.resolved_at ? when : `${when}, ${t("nav.palette.ongoing")}`,
        href: `#/incidents/${i.id}`,
        icon: 'zap',
      });
    }
    for (const p of pages)
      out.push({ id: 'p' + p.id, group: 'pages', label: p.title, sub: '/durum/' + p.slug, href: `#/status-pages/${p.id}`, icon: 'layout' });
    for (const s of SETTINGS)
      if (can(s.need))
        out.push({ id: 'set-' + s.key, group: 'settings', label: t(`settings.tabs.${s.key}`), href: s.href, icon: s.icon });
    return out;
  });

  const GROUPS: Group[] = ['go', 'monitors', 'servers', 'incidents', 'pages', 'settings'];
  // Boş sorguda her gruptan ilk birkaçı; sorguda puana göre, grup başına en çok 8.
  const results = $derived.by<Item[]>(() => {
    // Kapalıyken liste çizilmez: canlı veri her değiştiğinde gizli listeyi yeniden kurmasın,
    // sayfada görünmeyen sunucu/izleyici adları kalmasın (e2e getByText bunları da sayıyordu).
    if (!open) return [];
    const fq = fold(q.trim());
    const per = fq ? 8 : 5;
    const out: Item[] = [];
    for (const g of GROUPS) {
      const scored: [number, Item][] = [];
      for (const it of all) {
        if (it.group !== g) continue;
        let s = 0;
        if (fq) {
          const a = fuzzyScore(fq, it.label);
          const b = it.sub ? fuzzyScore(fq, it.sub) : -1;
          s = Math.min(a < 0 ? Infinity : a, b < 0 ? Infinity : b + 5);
        }
        if (s !== Infinity) scored.push([s, it]);
      }
      if (fq) scored.sort((a, b) => a[0] - b[0]);
      for (const [, it] of scored.slice(0, per)) out.push(it);
    }
    return out;
  });

  $effect(() => {
    void q;
    active = 0;
  });
  $effect(() => {
    if (active >= results.length) active = Math.max(0, results.length - 1);
  });

  function choose(it: Item | undefined) {
    if (!it) return;
    open = false;
    location.hash = it.href.slice(1);
  }

  function move(d: number) {
    if (!results.length) return;
    active = (active + d + results.length) % results.length;
    queueMicrotask(() => listEl?.querySelector(`#${CSS.escape(optId(active))}`)?.scrollIntoView({ block: 'nearest' }));
  }

  function onkey(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') { e.preventDefault(); move(1); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); move(-1); }
    else if (e.key === 'Home' && results.length) { e.preventDefault(); active = 0; move(0); }
    else if (e.key === 'End' && results.length) { e.preventDefault(); active = results.length - 1; move(0); }
    else if (e.key === 'Enter') { e.preventDefault(); choose(results[active]); }
  }

  const optId = (i: number) => `${uid}-o${i}`;
</script>

<dialog
  bind:this={dialog}
  class="cp"
  aria-label={t('nav.palette.label')}
  onclose={() => (open = false)}
  onmousedown={(e) => { if (e.target === dialog) open = false; }}
>
  <div class="box">
    <div class="cp-field">
      <Icon name="search" size={18} />
      <input
        bind:this={input}
        bind:value={q}
        onkeydown={onkey}
        type="text"
        role="combobox"
        aria-expanded="true"
        aria-controls="{uid}-list"
        aria-activedescendant={results.length ? optId(active) : undefined}
        aria-autocomplete="list"
        autocomplete="off"
        spellcheck="false"
        placeholder={t('nav.palette.placeholder')}
      />
      <button class="close" onclick={() => (open = false)} aria-label={t('common.close')}><Icon name="x" size={18} /></button>
    </div>
    <div class="list" id="{uid}-list" role="listbox" bind:this={listEl} aria-label={t('nav.palette.label')}>
      {#each results as it, i (it.id)}
        {#if i === 0 || results[i - 1].group !== it.group}
          <div class="grp" role="presentation">{t(`nav.palette.groups.${it.group}`)}</div>
        {/if}
        <div
          id={optId(i)}
          class="opt"
          class:on={i === active}
          role="option"
          tabindex="-1"
          aria-selected={i === active}
          onmousemove={() => (active = i)}
          onclick={() => choose(it)}
          onkeydown={() => {}}
        >
          <Icon name={it.icon} size={16} />
          <span class="lbl">{it.label}</span>
          {#if it.sub}<span class="sub">{it.sub}</span>{/if}
        </div>
      {:else}
        <p class="empty">{t('nav.palette.empty')}</p>
      {/each}
    </div>
    <p class="hint">{t('nav.palette.hint')}</p>
  </div>
</dialog>

<style>
  .cp {
    padding: 0;
    border: 0;
    background: transparent;
    max-width: none;
    max-height: none;
    width: 100%;
    margin: 12vh auto 0;
    display: flex;
    justify-content: center;
  }
  .cp:not([open]) {
    display: none;
  }
  .cp::backdrop {
    background: rgba(0, 0, 0, 0.5);
  }
  .box {
    width: min(640px, calc(100vw - 32px));
    background: var(--card);
    border: 1px solid var(--border-strong);
    border-radius: 12px;
    box-shadow: var(--shadow);
    display: flex;
    flex-direction: column;
    max-height: 70vh;
    overflow: hidden;
    color: var(--text);
  }
  .cp-field {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 0 8px 0 16px;
    border-bottom: 1px solid var(--border);
    color: var(--muted);
  }
  .cp-field input {
    flex: 1;
    min-width: 0;
    height: 52px;
    border: 0;
    background: transparent;
    color: var(--text);
    font: inherit;
    font-size: 16px;
    outline: none;
    box-shadow: none;
    padding: 0;
  }
  .cp-field input::placeholder {
    color: var(--placeholder);
  }
  .close {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 44px;
    height: 44px;
    border: 0;
    border-radius: 8px;
    background: transparent;
    color: var(--muted);
    cursor: pointer;
  }
  .close:hover {
    background: var(--card-hover);
    color: var(--text);
  }
  .close:focus-visible {
    outline: 2px solid var(--accent);
  }
  .list {
    overflow-y: auto;
    padding: 6px;
    overscroll-behavior: contain;
  }
  .grp {
    padding: 10px 10px 4px;
    font-size: 12px;
    font-weight: 600;
    color: var(--muted);
  }
  .opt {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 40px;
    padding: 0 10px;
    border-radius: 8px;
    cursor: pointer;
    color: var(--text-2);
  }
  .opt.on {
    background: var(--accent-soft);
    color: var(--text);
  }
  .opt.on :global(svg) {
    color: var(--accent-text);
  }
  .lbl {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sub {
    flex: none;
    max-width: 45%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 12px;
    color: var(--muted);
  }
  .empty {
    margin: 0;
    padding: 28px 12px;
    text-align: center;
    color: var(--muted);
  }
  .hint {
    margin: 0;
    padding: 8px 16px;
    border-top: 1px solid var(--border);
    font-size: 12px;
    color: var(--muted);
  }
  @media (max-width: 640px) {
    .cp {
      margin: 0;
      height: 100%;
    }
    .box {
      width: 100vw;
      height: 100dvh;
      max-height: none;
      border-radius: 0;
      border: 0;
    }
    .opt {
      min-height: 48px;
    }
    .hint {
      display: none;
    }
  }
</style>

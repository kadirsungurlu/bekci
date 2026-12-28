<script lang="ts">
  import EmptyState from '../components/EmptyState.svelte';
  import { onMount } from 'svelte';
  import { api, errorMessage, type Announcement, type AnnouncementInput, type Severity, type StatusPage } from '../lib/api';
  import { clock, confirmDialog, toast } from '../lib/ui.svelte';
  import { fmtDate, isoLocal, parseLocal } from '../lib/format';
  import Modal from '../components/Modal.svelte';
  import RowMenu, { type MenuItem } from '../components/RowMenu.svelte';
  import Icon, { type IconName } from '../components/Icon.svelte';
  import { LOCALES, t, type Locale } from '../lib/i18n';
  import DateTimeField from '../components/DateTimeField.svelte';

  let { pageId, pageLang = 'tr' }: { pageId: number; pageLang?: Locale } = $props();
  // Diğer dildeki başlık/metin (ÜRÜN-49c): sayfanın dili dışındaki diller.
  const otherLangs = $derived(LOCALES.filter((l) => l !== pageLang));

  const SEVERITIES: { v: Severity; c: string; icon: IconName }[] = [
    { v: 'info', c: 'accent', icon: 'info' },
    { v: 'warning', c: 'pending', icon: 'alert' },
    { v: 'danger', c: 'down', icon: 'alert-circle' },
    { v: 'success', c: 'up', icon: 'check-circle' },
  ];
  const sev = (v: Severity) => SEVERITIES.find((s) => s.v === v) ?? SEVERITIES[0];

  let list = $state.raw<Announcement[]>([]);
  let loading = $state(true);
  let loadError = $state('');

  async function load() {
    try {
      list = await api.announcements(pageId);
      loadError = '';
    } catch (e) {
      loadError = errorMessage(e);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  type AnnState = 'scheduled' | 'ended' | 'live';
  function annState(a: Announcement, now: number): { k: AnnState; c: string } {
    if (a.starts_at > now) return { k: 'scheduled', c: 'accent' };
    if (a.ends_at && a.ends_at <= now) return { k: 'ended', c: '' };
    return { k: 'live', c: 'up' };
  }

  const sorted = $derived(list.slice().sort((a, b) => b.starts_at - a.starts_at));

  // Form
  let open = $state(false);
  let editing = $state<Announcement | null>(null);
  let title = $state('');
  let body = $state('');
  let trans = $state<Record<string, { title: string; body: string }>>({});
  let severity = $state<Severity>('info');
  let startsAt = $state('');
  let endsAt = $state('');
  let error = $state('');
  let busy = $state(false);
  // Eklemede: aynı duyurunun kopyası diğer sayfalara da eklenebilir.
  let otherPages = $state.raw<StatusPage[]>([]);
  let copyTo = $state<number[]>([]);
  let allPages = $state(false);

  async function loadOtherPages() {
    try {
      otherPages = (await api.pages()).filter((p) => p.id !== pageId);
    } catch {
      otherPages = [];
    }
  }

  function openForm(a: Announcement | null) {
    editing = a;
    title = a?.title ?? '';
    body = a?.body ?? '';
    trans = Object.fromEntries(LOCALES.map((l) => [l, { title: a?.translations?.[l]?.title ?? '', body: a?.translations?.[l]?.body ?? '' }]));
    severity = a?.severity ?? 'info';
    startsAt = a ? isoLocal(a.starts_at) : '';
    endsAt = a?.ends_at ? isoLocal(a.ends_at) : '';
    copyTo = [];
    allPages = false;
    error = '';
    open = true;
    if (!a) loadOtherPages();
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    if (!title.trim()) return (error = t('pages.ann.errTitle'));
    const s = startsAt ? parseLocal(startsAt) : 0;
    const en = endsAt ? parseLocal(endsAt) : 0;
    if (en && en <= (s || clock.now)) return (error = t('pages.ann.errEnd'));
    const translations = Object.fromEntries(
      otherLangs.map((l) => [l, { title: trans[l].title.trim(), body: trans[l].body.trim() }]).filter(([, v]) => typeof v !== 'string' && (v.title || v.body)),
    );
    const input: AnnouncementInput = { title: title.trim(), body: body.trim(), severity, starts_at: s, ends_at: en, translations };
    busy = true;
    try {
      if (editing) {
        const res = await api.updateAnnouncement(editing.id, input);
        list = list.map((x) => (x.id === res.id ? res : x));
        toast.success(t('pages.ann.updated'));
      } else {
        if (allPages) input.all_pages = true;
        else if (copyTo.length) input.page_ids = copyTo;
        const res = await api.createAnnouncement(pageId, input);
        list = [...list, res];
        toast.success(res.copies ? t('pages.ann.addedCopies', { count: res.copies }) : t('pages.ann.added'));
      }
      open = false;
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  async function endNow(a: Announcement) {
    try {
      const res = await api.updateAnnouncement(a.id, {
        title: a.title,
        body: a.body,
        severity: a.severity,
        starts_at: Math.min(a.starts_at, clock.now - 1),
        ends_at: clock.now,
      });
      list = list.map((x) => (x.id === res.id ? res : x));
      toast.success(t('pages.ann.ended'));
    } catch (e) {
      toast.error(errorMessage(e));
    }
  }

  async function remove(a: Announcement) {
    const ok = await confirmDialog({
      title: t('pages.ann.deleteTitle'),
      message: t('pages.ann.deleteMsg', { name: a.title }),
      confirmText: t('common.delete'),
      danger: true,
    });
    if (!ok) return;
    try {
      await api.deleteAnnouncement(a.id);
      list = list.filter((x) => x.id !== a.id);
      toast.success(t('pages.ann.deleted'));
    } catch (e) {
      toast.error(errorMessage(e));
    }
  }

  function menu(a: Announcement): MenuItem[] {
    const out: MenuItem[] = [{ label: t('common.edit'), icon: 'edit', onclick: () => openForm(a) }];
    if (annState(a, clock.now).k === 'live') out.push({ label: t('pages.ann.endNow'), icon: 'x', onclick: () => endNow(a) });
    out.push({ label: t('common.delete'), icon: 'trash', danger: true, onclick: () => remove(a) });
    return out;
  }
</script>

<section class="card">
  <div class="head">
    <div>
      <h2 class="card-title">{t('pages.ann.title')}</h2>
      <p class="help nomargin">{t('pages.ann.help')}</p>
    </div>
    <button class="btn" onclick={() => openForm(null)}><Icon name="megaphone" size={15} /> {t('pages.ann.add')}</button>
  </div>
  {#if loading}
    <div class="skeleton" style="height:70px"></div>
  {:else if loadError}
    <div class="alert error">{loadError}</div>
  {:else if list.length === 0}
    <EmptyState icon="megaphone" text={t('pages.ann.empty')} />
  {:else}
    <ul class="anns">
      {#each sorted as a (a.id)}
        {const s = $derived(sev(a.severity))}
        {const st = $derived(annState(a, clock.now))}
        <li class={[`ann sev-${a.severity}`, { ended: st.k === 'ended' }]}>
          <span class="ic"><Icon name={s.icon} size={16} /></span>
          <div class="body">
            <div class="t">
              <b>{a.title}</b>
              <span class="badge {s.c}">{t(`pages.ann.sev.${s.v}`)}</span>
              <span class="badge {st.c}">{t(`pages.ann.state.${st.k}`)}</span>
            </div>
            {#if a.body}<p class="txt">{a.body}</p>{/if}
            <div class="when muted small">
              {fmtDate(a.starts_at)} – {a.ends_at ? fmtDate(a.ends_at) : t('pages.ann.indefinite')}
            </div>
          </div>
          <RowMenu items={menu(a)} label={t('pages.ann.actionsFor', { name: a.title })} />
        </li>
      {/each}
    </ul>
  {/if}
</section>

<Modal bind:open title={editing ? t('pages.ann.edit') : t('pages.ann.add')} width={560}>
  <form id="anf" class="stack" onsubmit={save} novalidate>
    <div class="field">
      <label for="an-t">{t('pages.ann.fTitle')}</label>
      <input id="an-t" class="input" maxlength="200" bind:value={title} placeholder={t('pages.ann.titlePlaceholder')} />
    </div>
    <div class="field">
      <span class="label" id="an-sev">{t('pages.ann.severity')}</span>
      <div class="seg" role="radiogroup" aria-labelledby="an-sev">
        {#each SEVERITIES as s (s.v)}
          <button type="button" role="radio" aria-checked={severity === s.v} class={{ active: severity === s.v }} onclick={() => (severity = s.v)}>{t(`pages.ann.sev.${s.v}`)}</button>
        {/each}
      </div>
    </div>
    <div class="field">
      <label for="an-b">{t('pages.ann.body')} <span class="muted">{t('pages.ann.optional')}</span></label>
      <textarea id="an-b" class="input plain" rows="4" maxlength="5000" bind:value={body} placeholder={t('pages.ann.bodyPlaceholder')}></textarea>
    </div>
    {#each otherLangs as l (l)}
      {const tx = $derived(trans[l])}
      <details class="acc trans" open={!!(tx.title || tx.body)}>
        <summary>{t('pages.ann.transTitle', { lang: t(`common.languages.${l}`) })}</summary>
        <div class="stack">
          <p class="help nomargin">{t('pages.ann.transHelp')}</p>
          <div class="field">
            <label for="an-tr-t-{l}">{t('pages.ann.fTitle')} <span class="muted">{t('pages.ann.optional')}</span></label>
            <input id="an-tr-t-{l}" class="input" maxlength="200" lang={l} bind:value={tx.title} placeholder={title} />
          </div>
          <div class="field">
            <label for="an-tr-b-{l}">{t('pages.ann.body')} <span class="muted">{t('pages.ann.optional')}</span></label>
            <textarea id="an-tr-b-{l}" class="input plain" rows="3" maxlength="5000" lang={l} bind:value={tx.body} placeholder={body}></textarea>
          </div>
        </div>
      </details>
    {/each}
    <div class="grid-2">
      <div class="field">
        <label for="an-s">{t('pages.ann.start')}</label>
        <DateTimeField id="an-s" type="datetime-local" bind:value={startsAt} />
        <span class="help">{t('pages.ann.startHelp')}</span>
      </div>
      <div class="field">
        <label for="an-e">{t('pages.ann.end')}</label>
        <DateTimeField id="an-e" type="datetime-local" bind:value={endsAt} />
      </div>
    </div>
    {#if !editing && otherPages.length}
      <fieldset class="copy">
        <legend class="label">{t('pages.ann.copyTitle')}</legend>
        <label class="check inline">
          <input type="checkbox" bind:checked={allPages} />
          <span>{t('pages.ann.copyAll')}</span>
        </label>
        {#if !allPages}
          <div class="copy-list">
            {#each otherPages as p (p.id)}
              <label class="check inline">
                <input type="checkbox" value={p.id} bind:group={copyTo} />
                <span>{p.title} <span class="muted small">/durum/{p.slug}</span></span>
              </label>
            {/each}
          </div>
        {/if}
        <span class="help">{t('pages.ann.copyHelp')}</span>
      </fieldset>
    {/if}
    {#if error}<div class="alert error" role="alert">{error}</div>{/if}
  </form>
  {#snippet footer()}
    <div class="spacer"></div>
    <button type="button" class="btn" onclick={() => (open = false)}>{t('common.cancel')}</button>
    <button type="submit" form="anf" class="btn primary" disabled={busy}>
      {#if busy}<span class="spinner"></span>{/if} {t('common.save')}
    </button>
  {/snippet}
</Modal>

<style>
  .head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
    margin-bottom: 14px;
  }
  .card-title {
    margin: 0 0 4px;
  }
  .nomargin {
    margin: 0;
  }
  .none {
    padding: 6px 0;
  }
  .anns {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .ann {
    display: flex;
    gap: 12px;
    align-items: flex-start;
    padding: 12px 8px 12px 12px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--bg-elev);
  }
  .ann.ended {
    opacity: 0.6;
  }
  .ic {
    display: inline-flex;
    margin-top: 2px;
    color: var(--accent-text);
  }
  .sev-warning .ic {
    color: var(--pending);
  }
  .sev-danger .ic {
    color: var(--down-text-2);
  }
  .sev-success .ic {
    color: var(--up);
  }
  .body {
    flex: 1;
    min-width: 0;
  }
  .t {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }
  .t b {
    overflow-wrap: anywhere;
  }
  .txt {
    margin: 4px 0;
    font-size: 0.88rem;
    color: var(--text-2);
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
  .when {
    margin-top: 2px;
  }
  textarea.plain {
    font-family: var(--font);
    font-size: 0.92rem;
  }
  .trans {
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    padding: 8px 12px;
  }
  .trans[open] > summary {
    margin-bottom: 10px;
  }
  .copy {
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    padding: 6px 12px 10px;
    margin: 0;
    min-width: 0;
  }
  .copy legend {
    padding: 0 6px;
  }
  .copy .check.inline {
    padding: 3px 0;
  }
  .copy-list {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0 12px;
    max-height: 180px;
    overflow-y: auto;
  }
  @media (max-width: 640px) {
    .copy-list {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  .spacer {
    flex: 1;
  }
</style>

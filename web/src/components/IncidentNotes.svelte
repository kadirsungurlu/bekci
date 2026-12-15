<script lang="ts">
  // Olay sonrası (postmortem) kartı ve iç notlar kartı (ÜRÜN-9).
  // Olay sonrası: olayı gören herkes yayınlanmış metni okur, editör taslağı da
  // görür ve yazar. İç notlar yalnız editör ve yöneticiye; genel sayfaya çıkmaz.
  import { api, errorMessage, type IncidentNote, type Postmortem } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { confirmDialog, toast } from '../lib/ui.svelte';
  import { fmtDateSec } from '../lib/format';
  import { t } from '../lib/i18n';
  import Icon from './Icon.svelte';
  import MdText from './MdText.svelte';

  let { incidentId }: { incidentId: number } = $props();

  const canEdit = $derived(session.canEdit);
  let pm = $state<Postmortem>({ body: '', published: false });
  let notes = $state<IncidentNote[]>([]);
  let error = $state('');

  let pmOpen = $state(false);
  let pmBody = $state('');
  let pmPub = $state(false);
  let pmBusy = $state(false);

  let noteOpen = $state(false);
  let noteBody = $state('');
  let noteBusy = $state(false);

  async function load() {
    try {
      pm = await api.postmortem(incidentId);
      if (session.canEdit) notes = await api.incidentNotes(incidentId);
    } catch (err) {
      error = errorMessage(err);
    }
  }
  $effect(() => {
    void incidentId;
    load();
  });

  function editPm() {
    pmBody = pm.body;
    pmPub = pm.published;
    pmOpen = true;
  }

  async function savePm(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    pmBusy = true;
    try {
      pm = await api.savePostmortem(incidentId, { body: pmBody.trim(), published: pmPub });
      pmOpen = false;
      toast.success(t('incidents.postmortem.saved'));
    } catch (err) {
      error = errorMessage(err);
    } finally {
      pmBusy = false;
    }
  }

  async function addNote(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    noteBusy = true;
    try {
      await api.addIncidentNote(incidentId, noteBody.trim());
      noteBody = '';
      noteOpen = false;
      notes = await api.incidentNotes(incidentId);
    } catch (err) {
      error = errorMessage(err);
    } finally {
      noteBusy = false;
    }
  }

  async function removeNote(n: IncidentNote) {
    const ok = await confirmDialog({
      title: t('incidents.notes.deleteTitle'),
      message: t('incidents.notes.deleteMsg'),
      confirmText: t('common.delete'),
      danger: true,
    });
    if (!ok) return;
    try {
      await api.deleteIncidentNote(incidentId, n.id);
      notes = notes.filter((x) => x.id !== n.id);
    } catch (err) {
      error = errorMessage(err);
    }
  }

  const canDelete = (n: IncidentNote) => session.isAdmin || (!!n.user_id && n.user_id === session.user?.id);
</script>

{#if canEdit || pm.body}
  <div class="card pm">
    <div class="card-head">
      <h2 class="card-title">
        {t('incidents.postmortem.title')}
        {#if pm.body && canEdit}
          <span class="pill {pm.published ? 'up' : 'paused'}">{pm.published ? t('incidents.postmortem.published') : t('incidents.postmortem.draft')}</span>
        {/if}
      </h2>
      {#if canEdit && !pmOpen}
        <button class="btn sm" onclick={editPm}>
          <Icon name={pm.body ? 'edit' : 'plus'} size={14} /> {pm.body ? t('incidents.postmortem.edit') : t('incidents.postmortem.write')}
        </button>
      {/if}
    </div>
    {#if canEdit}<p class="help nomargin">{t('incidents.postmortem.help')}</p>{/if}

    {#if pmOpen}
      <form class="stack form" onsubmit={savePm} novalidate>
        <div class="field">
          <textarea aria-label={t('incidents.postmortem.title')} id="pm-body" class="input plain mono" rows="10" maxlength="20000" bind:value={pmBody} placeholder={t('incidents.postmortem.placeholder')}></textarea>
          {#if pm.body}<span class="help">{t('incidents.postmortem.clearHint')}</span>{/if}
        </div>
        <label class="check"><input type="checkbox" bind:checked={pmPub} disabled={!pmBody.trim()} /> {t('incidents.postmortem.publish')}</label>
        <div class="actions">
          <button type="button" class="btn" onclick={() => (pmOpen = false)}>{t('common.cancel')}</button>
          <button type="submit" class="btn primary" disabled={pmBusy}>
            {#if pmBusy}<span class="spinner"></span>{/if}
            {t('incidents.postmortem.save')}
          </button>
        </div>
      </form>
    {:else if pm.body}
      <div class="pm-body"><MdText text={pm.body} /></div>
      {#if pm.updated_at && pm.updated_by}
        <div class="muted small">{t('incidents.postmortem.updated', { date: fmtDateSec(pm.updated_at), user: pm.updated_by })}</div>
      {/if}
    {:else}
      <p class="muted small none">{t('incidents.postmortem.empty')}</p>
    {/if}
  </div>
{/if}

{#if canEdit}
  <div class="card notes">
    <div class="card-head">
      <h2 class="card-title"><Icon name="lock" size={15} /> {t('incidents.notes.title')}</h2>
      {#if !noteOpen}
        <button class="btn sm" onclick={() => (noteOpen = true)}><Icon name="plus" size={14} /> {t('incidents.notes.add')}</button>
      {/if}
    </div>
    <p class="help nomargin">{t('incidents.notes.help')}</p>
    {#if noteOpen}
      <form class="stack form" onsubmit={addNote} novalidate>
        <div class="field">
          <textarea aria-label={t('incidents.notes.title')} id="note-body" class="input plain" rows="3" maxlength="5000" bind:value={noteBody} placeholder={t('incidents.notes.placeholder')}></textarea>
        </div>
        <div class="actions">
          <button type="button" class="btn" onclick={() => (noteOpen = false)}>{t('common.cancel')}</button>
          <button type="submit" class="btn primary" disabled={noteBusy || !noteBody.trim()}>
            {#if noteBusy}<span class="spinner"></span>{/if}
            {t('incidents.notes.save')}
          </button>
        </div>
      </form>
    {/if}
    {#if notes.length === 0}
      <p class="muted small none">{t('incidents.notes.empty')}</p>
    {:else}
      <ol class="list">
        {#each notes as n (n.id)}
          <li>
            <div class="u-b">
              <p class="u-body">{n.body}</p>
              <div class="u-meta muted small">
                <time datetime={new Date(n.time * 1000).toISOString()}>{fmtDateSec(n.time)}</time>
                {#if n.username}<span>· {n.username}</span>{/if}
              </div>
            </div>
            {#if canDelete(n)}
              <button class="btn ghost icon sm" aria-label={t('common.delete')} title={t('common.delete')} onclick={() => removeNote(n)}><Icon name="trash" size={14} /></button>
            {/if}
          </li>
        {/each}
      </ol>
    {/if}
  </div>
{/if}
{#if error}<div class="alert error" role="alert">{error}</div>{/if}

<style>
  .card-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    margin-bottom: 6px;
  }
  .card-title {
    margin: 0;
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .nomargin {
    margin: 0 0 10px;
  }
  .form {
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    padding: 12px;
    margin-bottom: 12px;
  }
  textarea.plain {
    font-family: var(--font);
    font-size: 0.92rem;
  }
  textarea.mono {
    font-family: var(--mono, ui-monospace, monospace);
    font-size: 0.88rem;
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
  .none {
    margin: 4px 0 0;
  }
  .pm-body {
    margin: 0 0 8px;
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .list li {
    display: flex;
    gap: 12px;
    align-items: flex-start;
  }
  .u-b {
    flex: 1;
    min-width: 0;
  }
  .u-body {
    margin: 0 0 2px;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
</style>

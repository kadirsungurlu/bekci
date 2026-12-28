<script lang="ts">
  // Olay birleştirme (ÜRÜN-72): bu olay bir ana olaya bağlıysa üst satır,
  // ana olaysa "Bağlı olaylar" kartı (çocuk listesi + Ayır, editör+).
  import { api, errorMessage, type Incident } from '../lib/api';
  import { fmtDate, fmtDuration, nowSec } from '../lib/format';
  import { session } from '../lib/session.svelte';
  import { toast } from '../lib/ui.svelte';
  import { t } from '../lib/i18n';
  import Icon from './Icon.svelte';

  let { incident, onchanged }: { incident: Incident; onchanged?: () => void } = $props();

  let kids = $state.raw<Incident[]>([]);
  let busy = $state(0);

  async function loadKids(id: number) {
    try {
      kids = await api.incidentChildren(id);
    } catch {
      kids = [];
    }
  }
  $effect(() => {
    // Çocuk olayın kendi çocuğu olamaz; ana olaysa listeyi oku.
    if (incident.parent_id) kids = [];
    else loadKids(incident.id);
  });

  async function unmerge(id: number) {
    busy = id;
    try {
      await api.unmergeIncident(id);
      toast.success(t('incidents.merge.unmerged'));
      if (id === incident.id) onchanged?.();
      else {
        await loadKids(incident.id);
        onchanged?.();
      }
    } catch (e) {
      toast.error(errorMessage(e));
    } finally {
      busy = 0;
    }
  }

  const label = (c: Incident) => (c.kind === 'manual' ? c.title : c.server_name || c.monitor_name || `#${c.id}`);
</script>

{#if incident.parent_id}
  <div class="card linked">
    <Icon name="link" size={16} />
    <span class="txt">{t('incidents.merge.linkedTo', { id: incident.parent_id })}</span>
    <a class="btn sm" href="#/incidents/{incident.parent_id}">{t('incidents.merge.openParent')}</a>
    {#if session.canEdit}
      <button class="btn sm" disabled={busy === incident.id} onclick={() => unmerge(incident.id)}>{t('incidents.merge.unmerge')}</button>
    {/if}
  </div>
{:else if kids.length > 0}
  <div class="card">
    <div class="card-head">
      <h2 class="card-title">{t('incidents.merge.card')}</h2>
      <span class="muted small">{t('incidents.merge.cardHint')}</span>
    </div>
    <ul class="kids">
      {#each kids as c (c.id)}
        {const open = $derived(c.resolved_at === 0)}
        <li>
          <a class="name" href="#/incidents/{c.id}">{label(c)}</a>
          <span class="muted small meta">#{c.id} · {fmtDate(c.started_at)} · {fmtDuration((open ? nowSec() : c.resolved_at) - c.started_at)}</span>
          <span class="badge {open ? 'down' : 'up'}">{open ? t('incidents.table.ongoing') : t('incidents.table.resolved')}</span>
          {#if session.canEdit}
            <button class="btn sm" disabled={busy === c.id} onclick={() => unmerge(c.id)}>{t('incidents.merge.unmerge')}</button>
          {/if}
        </li>
      {/each}
    </ul>
  </div>
{/if}

<style>
  .linked {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 10px;
    color: var(--text-2);
  }
  .linked .txt {
    flex: 1 1 200px;
  }
  .kids {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .kids li {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px 10px;
    padding: 10px 0;
    border-top: 1px solid var(--border);
  }
  .kids li:first-child {
    border-top: 0;
  }
  .name {
    color: var(--text);
    font-weight: 600;
  }
  .meta {
    flex: 1 1 160px;
  }
  @media (max-width: 640px) {
    .btn.sm {
      min-height: 44px;
    }
  }
</style>

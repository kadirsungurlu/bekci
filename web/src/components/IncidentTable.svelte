<script lang="ts">
  import EmptyState from './EmptyState.svelte';
  import { isProbeIncident, isServerIncident, type Incident } from '../lib/api';
  import { fmtDate, fmtDuration } from '../lib/format';
  import { navigate } from '../lib/router.svelte';
  import Icon from './Icon.svelte';
  import { t, tOr } from '../lib/i18n';

  let {
    incidents,
    now,
    showMonitor = false,
    emptyText,
    serverBadge = true,
    selectable = false,
    selected = [],
    ontoggle,
  }: {
    incidents: Incident[];
    now: number;
    showMonitor?: boolean;
    emptyText?: string;
    /** Sunucu rozeti (sunucu ayrıntısında hepsi sunucu olayı olduğundan gizlenir). */
    serverBadge?: boolean;
    /** Birleştirme için seçim kutuları (ÜRÜN-72, editör+). */
    selectable?: boolean;
    selected?: number[];
    ontoggle?: (id: number) => void;
  } = $props();

  // Ana olayı aynı listede olan bağlı olaylar katlanır; ana olayda "+N bağlı" yazar.
  const present = $derived(new Set(incidents.map((i) => i.id)));
  const childCount = $derived.by(() => {
    const m = new Map<number, number>();
    for (const i of incidents) {
      if (i.child_count) m.set(i.id, i.child_count); // sunucu katladı (fold=1)
      else if (i.parent_id && present.has(i.parent_id)) m.set(i.parent_id, (m.get(i.parent_id) ?? 0) + 1);
    }
    return m;
  });
  const shown = $derived(selectable ? incidents : incidents.filter((i) => !(i.parent_id && present.has(i.parent_id))));

  // Monitör ve sunucu olayları birlikte listeleniyorsa sütun başlığı ikisini de söyler.
  const mixed = $derived(incidents.some((i) => isServerIncident(i.kind)));

  // Satırın tamamı olay sayfasına götürür; içteki bağlantılar (monitör adı) kendi işini yapar.
  function open(e: MouseEvent, id: number) {
    if ((e.target as Element | null)?.closest('a, button, label, input')) return;
    if (window.getSelection()?.toString()) return; // metin seçiliyorsa gezinme
    navigate(`/incidents/${id}`);
  }
</script>

{#if incidents.length === 0}
  <EmptyState icon="check-circle" text={emptyText ?? t('incidents.table.empty')} />
{:else}
  <table class={["table responsive", { "with-mon": showMonitor, "sel-on": selectable }]}>
    <thead>
      <tr>
        {#if selectable}<th class="sel-h"><span class="sr">{t('incidents.merge.selectRow')}</span></th>{/if}
        {#if showMonitor}<th>{mixed ? t('incidents.table.source') : t('incidents.table.monitor')}</th>{/if}
        <th>{t('incidents.table.started')}</th>
        <th>{t('incidents.table.duration')}</th>
        <th>{t('incidents.table.cause')}</th>
        <th>{t('incidents.table.status')}</th>
        <th class="go-h"><span class="sr">{t('incidents.table.details')}</span></th>
      </tr>
    </thead>
    <tbody>
      {#each shown as inc (inc.id)}
        {const ongoing = $derived(inc.resolved_at === 0)}
        {const degraded = $derived(inc.kind === 'degraded')}
        {const partial = $derived(inc.kind === 'partial' || degraded)}
        {const server = $derived(isServerIncident(inc.kind))}
        {const probe = $derived(isProbeIncident(inc.kind))}
        {const manual = $derived(inc.kind === 'manual')}
        <!-- Klavyeyle erişim satır sonundaki bağlantıyla; satır tıklaması fare/dokunma kolaylığı. -->
        <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
        <tr class={["inc-row", { partial, child: selectable && !!inc.parent_id }]} onclick={(e) => open(e, inc.id)}>
          {#if selectable}
            <td class="sel">
              <label class="check" aria-label={t('incidents.merge.selectRow')}>
                <input type="checkbox" checked={selected.includes(inc.id)} onchange={() => ontoggle?.(inc.id)} />
              </label>
            </td>
          {/if}
          {#if showMonitor}
            <td data-label={t('incidents.table.monitor')} class="mon">
              {#if manual}
                <a href="#/incidents/{inc.id}"><Icon name="megaphone" size={13} /> {inc.title}</a>
                {#if inc.page_title}<span class="muted small page">{inc.page_title}</span>{/if}
              {:else if probe}
                <a href="#/settings/probes"><Icon name="map-pin" size={13} /> {inc.server_name || (inc.kind === 'mesh' ? t('incidents.kind.meshName') : inc.title)}</a>
              {:else if server}
                <a href="#/servers/{inc.server_id}"><Icon name="server" size={13} /> {inc.server_name}</a>
              {:else}
                <a href="#/monitors/{inc.monitor_id}">{inc.monitor_name}</a>
              {/if}
            </td>
          {/if}
          <td data-label={t('incidents.table.started')} class="nowrap start">{fmtDate(inc.started_at)}</td>
          <td data-label={t('incidents.table.duration')} class={["nowrap dur", { "c-down": ongoing && !partial, "c-pending": ongoing && partial }]}>
            {fmtDuration((ongoing ? now : inc.resolved_at) - inc.started_at)}
          </td>
          <td data-label={t('incidents.table.cause')} class="cause">
            {#if manual}
              <span class="badge {inc.severity === 'minor' ? '' : 'down'} kind">{t('incidents.kind.manual')} · {tOr(`incidents.severity.${inc.severity}`, inc.severity ?? '')}</span>
              {#if inc.state}<span class="badge {inc.state === 'resolved' ? 'up' : 'pending'} kind">{tOr(`incidents.state.${inc.state}`, inc.state)}</span>{/if}
            {:else if degraded}
              <span class="badge pending kind" title={t('incidents.kind.degradedHint')}>{t('incidents.kind.degraded')}</span>
            {:else if partial}
              <span class="badge pending kind" title={t('incidents.kind.partialHint')}>{t('incidents.kind.partial')}</span>
            {:else if probe}
              <span class="badge accent kind">{t('incidents.kind.probe')}</span>
            {:else if server && serverBadge}
              <span class="badge accent kind">{t('incidents.kind.server')}</span>
            {/if}
            {#if inc.parent_id}<span class="badge kind" title={t('incidents.merge.parentOf', { id: inc.parent_id })}><Icon name="link" size={12} /> {t('incidents.merge.childBadge')}</span>{/if}
            {#if childCount.get(inc.id)}<span class="badge accent kind"><Icon name="link" size={12} /> {t('incidents.merge.childrenBadge', { n: childCount.get(inc.id) ?? 0 })}</span>{/if}
            {#if !manual}{inc.cause || '—'}{/if}
            {#if !manual && inc.state}<span class="badge {inc.state === 'resolved' ? 'up' : 'pending'} kind upd">{tOr(`incidents.state.${inc.state}`, inc.state)}</span>{/if}
          </td>
          <td data-label={t('incidents.table.status')} class="st">
            {#if ongoing}
              <span class="badge {partial ? 'pending' : 'down'}">{t('incidents.table.ongoing')}</span>
              {#if (inc.acked_at ?? 0) > 0}
                <span class="badge accent ack" title={t('incidents.ack.ackedBy', { user: inc.acked_by ?? '', date: fmtDate(inc.acked_at ?? 0) })}><Icon name="eye" size={12} /> {t('incidents.ack.acked')}</span>
              {:else if (inc.snoozed_until ?? 0) > now}
                <span class="badge pending ack" title={t('incidents.ack.snoozedUntil', { until: fmtDate(inc.snoozed_until ?? 0) })}><Icon name="bell-off" size={12} /> {t('incidents.ack.snoozed')}</span>
              {/if}
            {:else}
              <span class="badge up" title={t('incidents.table.resolvedAt', { date: fmtDate(inc.resolved_at) })}>{t('incidents.table.resolved')}</span>
            {/if}
          </td>
          <td class="go">
            <a href="#/incidents/{inc.id}" aria-label={t('incidents.table.openDetails')} data-tip={t('incidents.table.openDetails')}><Icon name="chevron-right" size={16} /></a>
          </td>
        </tr>
      {/each}
    </tbody>
  </table>
{/if}

<style>
  .mon a {
    color: var(--text);
    font-weight: 600;
  }
  .badge.ack {
    gap: 4px;
    margin-left: 4px;
  }
  .mon a :global(svg) {
    display: inline-block;
    vertical-align: -2px;
    color: var(--muted);
  }
  .kind {
    gap: 4px;
    margin-right: 6px;
  }
  .kind.upd {
    margin-left: 6px;
    margin-right: 0;
  }
  .mon .page {
    display: block;
    font-weight: 500;
  }
  .cause {
    max-width: 420px;
  }
  .inc-row {
    cursor: pointer;
  }
  @media (hover: hover) {
    .inc-row:hover td {
      background: var(--card-hover);
    }
  }
  .sel-h,
  .sel {
    width: 1%;
  }
  .sel .check {
    display: inline-flex;
    padding: 4px;
    margin: -4px 0;
  }
  .child td {
    background: var(--card-hover);
  }
  .go-h,
  .go {
    width: 1%;
    text-align: right;
  }
  .go a {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 28px;
    height: 28px;
    border-radius: 6px;
    color: var(--muted);
  }
  .go a:focus-visible {
    color: var(--accent-text);
  }
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
    white-space: nowrap;
  }

  /* Dar ekranda her olay kompakt bir kart: ad + durum, neden, başlangıç · süre. */
  @media (max-width: 720px) {
    .table.responsive tr {
      display: grid;
      grid-template-columns: auto minmax(0, 1fr) auto;
      grid-template-areas:
        'cause cause st'
        'start dur dur';
      column-gap: 6px;
      row-gap: 4px;
      align-items: center;
    }
    .sel {
      grid-area: sel;
      align-self: start;
    }
    .table.responsive.sel-on tr {
      grid-template-columns: auto auto minmax(0, 1fr) auto;
      grid-template-areas:
        'sel cause cause st'
        'sel start dur dur';
    }
    .table.responsive.with-mon.sel-on tr {
      grid-template-areas:
        'sel mon mon st'
        'sel cause cause cause'
        'sel start dur dur';
    }
    .table.responsive.with-mon tr {
      grid-template-areas:
        'mon mon st'
        'cause cause cause'
        'start dur dur';
    }
    /* Dar ekranda kartın tamamı dokunulabilir; ok simgesi gizlenir. */
    .go {
      display: none !important;
    }
    .table.responsive td {
      display: block;
      width: auto;
      padding: 0;
      min-width: 0;
    }
    .table.responsive td::before {
      display: none;
    }
    .mon {
      grid-area: mon;
      font-size: 0.95rem;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .st {
      grid-area: st;
      justify-self: end;
    }
    .cause {
      grid-area: cause;
      max-width: none;
      font-size: 0.86rem;
    }
    .start,
    .dur {
      font-size: 0.8rem;
      color: var(--muted);
    }
    .start {
      grid-area: start;
    }
    .dur {
      grid-area: dur;
    }
    .table.responsive td.dur::before {
      display: inline;
      content: '·';
      margin-right: 6px;
      color: var(--muted);
    }
    .dur.c-down {
      color: var(--down-text-2);
    }
  }
</style>

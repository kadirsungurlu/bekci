<script lang="ts">
  // En çok CPU / bellek kullanan süreçler (ajanın son örneği, anlık).
  import type { ProcInfo } from '../lib/api';
  import { fmtBytes } from '../lib/format';
  import { t } from '../lib/i18n';
  import { fmtPct1, metricLabel } from '../lib/servers.svelte';
  import Icon from './Icon.svelte';

  let { procs }: { procs: ProcInfo[] } = $props();

  type Key = 'cpu' | 'mem';
  let sortKey = $state<Key>('cpu');

  const rows = $derived(
    procs.slice().sort((a, b) => (sortKey === 'cpu' ? b.cpu - a.cpu || b.mem - a.mem : b.mem - a.mem || b.cpu - a.cpu)).slice(0, 10),
  );
  const ariaSort = (k: Key) => (sortKey === k ? 'descending' : 'none');
</script>

<div class="pt" role="table" aria-label={t('servers.detail.procs.title')}>
  <div class="hrow" role="row">
    <span role="columnheader" class="h-name">{t('common.name')}</span>
    <span role="columnheader" class="h-pid">PID</span>
    {#each ['cpu', 'mem'] as const as k (k)}
      <span role="columnheader" aria-sort={ariaSort(k)}>
        <button type="button" class={{ on: sortKey === k }} onclick={() => (sortKey = k)}>
          {metricLabel(k)}
          {#if sortKey === k}<Icon name="arrow-down" size={12} />{/if}
        </button>
      </span>
    {/each}
  </div>
  {#each rows as p (p.pid)}
    <div class="prow" role="row">
      <span class="p-name" role="cell" title={p.name}>{p.name}</span>
      <span class="p-pid" role="cell"><span class="ml">PID</span>{p.pid}</span>
      <span class="p-cpu" role="cell"><span class="ml">{metricLabel('cpu')}</span>{fmtPct1(p.cpu)}</span>
      <span class="p-mem" role="cell"><span class="ml">{metricLabel('mem')}</span>{fmtBytes(p.mem)}</span>
    </div>
  {/each}
</div>

<style>
  .hrow,
  .prow {
    display: grid;
    grid-template-columns: minmax(0, 2fr) minmax(64px, 0.6fr) minmax(72px, 0.7fr) minmax(96px, 0.9fr);
    gap: 12px;
    align-items: center;
    padding: 8px 4px;
  }
  .hrow {
    border-bottom: 1px solid var(--border);
    padding-top: 0;
    font-size: 0.72rem;
    font-weight: 700;
    letter-spacing: 0.05em;
    text-transform: uppercase;
    color: var(--muted);
  }
  .hrow button {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    background: none;
    border: none;
    padding: 2px 0;
    font: inherit;
    color: var(--muted);
    cursor: pointer;
    border-radius: 4px;
  }
  .hrow button.on {
    color: var(--text);
  }
  .prow {
    border-bottom: 1px solid var(--border);
    font-size: 0.88rem;
    font-variant-numeric: tabular-nums;
  }
  .prow:last-child {
    border-bottom: none;
  }
  .p-name {
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .p-pid,
  .p-mem {
    color: var(--text-2);
    white-space: nowrap;
  }
  .ml {
    display: none;
  }
  @media (max-width: 640px) {
    .hrow {
      display: flex;
      justify-content: flex-end;
      gap: 8px;
      padding-bottom: 0;
    }
    .hrow .h-name,
    .hrow .h-pid {
      display: none;
    }
    .hrow button {
      min-height: 44px;
      padding: 0 6px;
    }
    .prow {
      display: flex;
      flex-wrap: wrap;
      gap: 2px 14px;
      padding: 9px 2px;
      font-size: 0.82rem;
    }
    .p-name {
      flex: 1 1 100%;
      min-width: 0;
      font-size: 0.9rem;
    }
    .ml {
      display: inline;
      color: var(--muted);
      margin-right: 4px;
      font-weight: 600;
    }
  }
</style>

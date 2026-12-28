<script lang="ts">
  // İzleyici başına SLA hedefi ve hata bütçesi (ÜRÜN-48). Hedef yoksa yalnız editöre görünür.
  import { api, type MonitorSLA } from '../lib/api';
  import { fmtDuration, fmtPct } from '../lib/format';
  import { i18n, t } from '../lib/i18n';
  import { session } from '../lib/session.svelte';
  import { toast } from '../lib/ui.svelte';
  import Modal from './Modal.svelte';
  import UsageBar from './UsageBar.svelte';

  let {
    monitorId,
    sla,
    onsaved,
  }: { monitorId: number; sla: MonitorSLA | undefined; onsaved: (v: MonitorSLA | undefined) => void } = $props();

  const WINDOWS = [7, 30, 90];
  const PRESETS = [99, 99.5, 99.9, 99.95, 99.99];
  let open = $state(false);
  let busy = $state(false);
  let error = $state('');
  let target = $state('99.9');
  let windowDays = $state(30);

  /** Hedef yüzdesi sondaki sıfırlar olmadan: tr %99,9 / en 99.9%. */
  function fmtTarget(v: number): string {
    const n = new Intl.NumberFormat(i18n.locale, { maximumFractionDigits: 3 }).format(v);
    return i18n.locale === 'tr' ? '%' + n : n + '%';
  }

  const used = $derived(sla?.left_pct == null ? null : Math.min(100, Math.max(0, 100 - sla.left_pct)));
  const tone = $derived(
    ({ ok: 'c-up', low: 'c-warn', exhausted: 'c-down', nodata: 'muted' } as const)[sla?.state ?? 'nodata'],
  );

  function edit() {
    target = String(sla?.target ?? 99.9);
    windowDays = sla?.window_days ?? 30;
    error = '';
    open = true;
  }

  async function save(remove = false) {
    const v = remove ? 0 : Number(String(target).replace(',', '.'));
    if (!remove && !(v >= 90 && v <= 99.999)) {
      error = t('monitors.sla.invalid');
      return;
    }
    busy = true;
    error = '';
    try {
      const r = await api.setMonitorSLA(monitorId, v, windowDays);
      onsaved(r.sla ?? undefined);
      open = false;
      toast.success(remove ? t('monitors.sla.removed') : t('monitors.sla.saved'));
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = false;
    }
  }
</script>

{#if sla || session.canEdit}
  <div class="card block sla">
    <div class="head">
      <h2 class="card-title">{t('monitors.sla.title')}</h2>
      {#if sla}<span class="muted small">{t('monitors.sla.sub', { target: fmtTarget(sla.target), days: sla.window_days })}</span>{/if}
      <div class="spacer"></div>
      {#if session.canEdit}
        <button type="button" class="btn sm" onclick={edit}>{sla ? t('common.edit') : t('monitors.sla.set')}</button>
      {/if}
    </div>
    {#if !sla}
      <p class="muted small none">{t('monitors.sla.none')}</p>
    {:else if sla.state === 'nodata'}
      <p class="muted small none">{t('monitors.sla.nodata')}</p>
    {:else}
      <div class="grid">
        <div>
          <div class="label">{t('monitors.sla.left')}</div>
          <div class="big {tone}">{sla.state === 'exhausted' ? t('monitors.sla.exhausted') : fmtPct(sla.left_pct)}</div>
        </div>
        <div>
          <div class="label">{t('monitors.sla.uptime')}</div>
          <div class="big">{fmtPct(sla.uptime)}</div>
        </div>
        <div class="bar">
          <UsageBar value={used} bare />
          <div class="small text-2">
            {t('monitors.sla.usedOf', {
              used: fmtDuration((sla.used_min ?? 0) * 60),
              allowed: fmtDuration(sla.allowed_min * 60),
            })}
          </div>
        </div>
      </div>
    {/if}
  </div>
{/if}

<Modal bind:open title={t('monitors.sla.title')} width={460}>
  <form id="slaform" class="stack" onsubmit={(e) => (e.preventDefault(), save())}>
    <p class="small text-2">{t('monitors.sla.help')}</p>
    <div class="field">
      <label for="sla-target">{t('monitors.sla.target')}</label>
      <div class="row">
        <input id="sla-target" class="input" inputmode="decimal" bind:value={target} />
        <span class="muted">%</span>
      </div>
      <div class="presets">
        {#each PRESETS as p (p)}
          <button type="button" class={["btn sm", { active: Number(target) === p }]} onclick={() => (target = String(p))}>{fmtTarget(p)}</button>
        {/each}
      </div>
    </div>
    <div class="field">
      <label for="sla-win">{t('monitors.sla.window')}</label>
      <select id="sla-win" class="input" bind:value={windowDays}>
        {#each WINDOWS as d (d)}<option value={d}>{t('monitors.sla.days', { days: d })}</option>{/each}
      </select>
    </div>
    {#if error}<div class="alert error" role="alert">{error}</div>{/if}
  </form>
  {#snippet footer()}
    {#if sla}
      <button type="button" class="btn danger" disabled={busy} onclick={() => save(true)}>{t('monitors.sla.remove')}</button>
    {/if}
    <div class="spacer"></div>
    <button type="button" class="btn" onclick={() => (open = false)}>{t('common.cancel')}</button>
    <button type="submit" form="slaform" class="btn primary" disabled={busy}>
      {#if busy}<span class="spinner"></span>{/if}
      {t('common.save')}
    </button>
  {/snippet}
</Modal>

<style>
  .sla {
    margin-bottom: 16px;
  }
  .head {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }
  .head .card-title {
    margin: 0;
  }
  .spacer {
    flex: 1;
  }
  .none {
    margin: 8px 0 0;
  }
  .grid {
    display: grid;
    grid-template-columns: auto auto 1fr;
    gap: 28px;
    align-items: end;
    margin-top: 12px;
  }
  .big {
    font-size: 1.5rem;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .bar {
    display: grid;
    gap: 6px;
    padding-bottom: 4px;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .row .input {
    max-width: 140px;
  }
  .presets {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: 8px;
  }
  .presets .active {
    border-color: var(--accent);
    color: var(--accent);
  }
  @media (max-width: 640px) {
    .grid {
      grid-template-columns: 1fr 1fr;
      gap: 16px;
    }
    .bar {
      grid-column: 1 / -1;
    }
    .presets .btn {
      min-height: 44px;
    }
  }
</style>

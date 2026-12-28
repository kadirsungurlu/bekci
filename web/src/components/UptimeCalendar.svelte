<script lang="ts">
  // Takvim ısı haritası (ÜRÜN-90): son 365 günün günlük çalışma oranı, haftalar
  // sütun, günler satır (Pazartesi üstte). Veri /series?range=365d, kart açılınca bir kez.
  import { api, type Bucket } from '../lib/api';
  import { fmtDay, fmtNum, fmtPct } from '../lib/format';
  import { i18n, t } from '../lib/i18n';
  import EmptyState from './EmptyState.svelte';

  let { monitorId }: { monitorId: number } = $props();

  type Cell = { key: string; ts: number; pct: number | null; down: number; total: number; future: boolean };

  let points = $state<Bucket[] | null>(null);
  let scroller: HTMLDivElement | undefined = $state();
  let failed = $state(false);

  $effect(() => {
    const id = monitorId;
    points = null;
    failed = false;
    api.calendar(id).then(
      (r) => id === monitorId && (points = r.points),
      () => id === monitorId && (failed = true),
    );
  });

  // Dar ekranda ızgara yatay kayar: açılışta en yeni hafta görünsün.
  $effect(() => {
    if (points && scroller) scroller.scrollLeft = scroller.scrollWidth;
  });

  function dayKey(d: Date): string {
    return `${d.getFullYear()}-${d.getMonth() + 1}-${d.getDate()}`;
  }

  // 53 hafta x 7 gün; son sütun bugünün haftası, bugünden sonrası boş (future).
  const grid = $derived.by(() => {
    const byDay = new Map<string, Bucket>();
    for (const b of points ?? []) byDay.set(dayKey(new Date(b.t * 1000)), b);
    const today = new Date();
    today.setHours(0, 0, 0, 0);
    const dow = (today.getDay() + 6) % 7; // Pazartesi = 0
    const start = new Date(today.getFullYear(), today.getMonth(), today.getDate() - dow - 52 * 7);
    const weeks: Cell[][] = [];
    const months: { col: number; label: string }[] = [];
    const fmtMonth = new Intl.DateTimeFormat(i18n.locale, { month: 'short' });
    let lastMonth = -1;
    for (let w = 0; w < 53; w++) {
      const col: Cell[] = [];
      for (let d = 0; d < 7; d++) {
        const day = new Date(start.getFullYear(), start.getMonth(), start.getDate() + w * 7 + d);
        const b = byDay.get(dayKey(day));
        const total = b ? b.up + b.down : 0;
        col.push({
          key: dayKey(day),
          ts: Math.floor(day.getTime() / 1000),
          pct: total > 0 ? (b!.up / total) * 100 : null,
          down: b?.down ?? 0,
          total,
          future: day > today,
        });
        if (d === 0 && day.getMonth() !== lastMonth) {
          // İlk sütun yarımsa ay adı bir sonraki ayın başına bırakılır (üst üste binmesin).
          if (w > 0 || day.getDate() <= 7) months.push({ col: w, label: fmtMonth.format(day) });
          lastMonth = day.getMonth();
        }
      }
      weeks.push(col);
    }
    return { weeks, months };
  });

  const summary = $derived.by(() => {
    let up = 0;
    let total = 0;
    let bad = 0;
    for (const b of points ?? []) {
      up += b.up;
      total += b.up + b.down;
      if (b.down > 0) bad++;
    }
    return { pct: total > 0 ? (up / total) * 100 : null, bad };
  });

  function tone(c: Cell): string {
    if (c.future) return 'future';
    if (c.pct === null) return 'none';
    if (c.pct >= 100) return 'full';
    if (c.pct >= 99.9) return 'good';
    if (c.pct >= 99) return 'warn';
    return 'bad';
  }

  function tip(c: Cell): string {
    const day = fmtDay(c.ts);
    if (c.pct === null) return `${day}: ${t('monitors.calendar.noData')}`;
    const base = `${day}: ${fmtPct(c.pct)}`;
    return c.down > 0 ? `${base}, ${t('monitors.calendar.failed', { n: fmtNum(c.down) })}` : base;
  }
</script>

<div class="card block cal">
  <div class="head">
    <h2 class="card-title">{t('monitors.calendar.title')}</h2>
    {#if points && summary.pct !== null}
      <span class="muted small">{t('monitors.calendar.sub', { pct: fmtPct(summary.pct), days: fmtNum(summary.bad) })}</span>
    {/if}
  </div>
  {#if failed}
    <EmptyState icon="info" text={t('monitors.calendar.error')} />
  {:else if points && points.length === 0}
    <EmptyState icon="info" text={t('monitors.calendar.empty')} />
  {:else}
    <div class="scroll" bind:this={scroller}>
    <div class={["wrap", { loading: !points }]} aria-label={t('monitors.calendar.title')} role="img">
      <div class="months" aria-hidden="true">
        {#each grid.months as m (m.col)}
          <span style="grid-column:{m.col + 1}">{m.label}</span>
        {/each}
      </div>
      <div class="grid">
        {#each grid.weeks as col, w (w)}
          {#each col as c (c.key)}
            <span class="c {points ? tone(c) : 'none'}" data-tip={points && !c.future ? tip(c) : undefined}></span>
          {/each}
        {/each}
      </div>
    </div>
    </div>
    <div class="legend muted small" aria-hidden="true">
      <span><i class="c none"></i>{t('monitors.calendar.noData')}</span>
      <span><i class="c full"></i>{fmtPct(100)}</span>
      <span><i class="c good"></i>{t('monitors.calendar.good')}</span>
      <span><i class="c warn"></i>{t('monitors.calendar.warn')}</span>
      <span><i class="c bad"></i>{t('monitors.calendar.bad')}</span>
    </div>
  {/if}
</div>

<style>
  .head {
    display: flex;
    align-items: baseline;
    gap: 10px;
    flex-wrap: wrap;
    margin-bottom: 12px;
  }
  .wrap {
    display: grid;
    gap: 4px;
  }
  .wrap.loading {
    opacity: 0.5;
  }
  .months,
  .grid {
    display: grid;
    grid-template-columns: repeat(53, minmax(0, 1fr));
    column-gap: 3px;
  }
  .months {
    font-size: 11px;
    color: var(--muted);
    height: 14px;
  }
  .months span {
    white-space: nowrap;
    overflow: visible;
  }
  .grid {
    grid-template-rows: repeat(7, auto);
    grid-auto-flow: column;
    row-gap: 3px;
  }
  .c {
    display: block;
    aspect-ratio: 1;
    border-radius: 2px;
    background: var(--empty-bar);
  }
  .c.full {
    background: var(--up);
  }
  .c.good {
    background: color-mix(in srgb, var(--up) 55%, var(--empty-bar));
  }
  .c.warn {
    background: var(--warn);
  }
  .c.bad {
    background: var(--down);
  }
  .c.future {
    background: transparent;
  }
  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 14px;
    margin-top: 12px;
  }
  .legend span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .legend i {
    width: 10px;
    height: 10px;
  }
  @media (max-width: 640px) {
    /* 53 hafta 360 px'e sığınca hücre 5 px kalıyor: en az 10 px hücre, kart içinde kayar. */
    .scroll {
      overflow-x: auto;
      scrollbar-width: thin;
      padding-bottom: 6px;
    }
    .wrap {
      min-width: 690px;
    }
    .months,
    .grid {
      column-gap: 2px;
    }
    .grid {
      row-gap: 2px;
    }
  }
</style>

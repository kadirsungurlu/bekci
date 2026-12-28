<script lang="ts">
  // Olay istatistikleri şeridi (ÜRÜN-89): listenin süzgecine bağlı toplam,
  // süren, MTTA, MTTR ve en çok olay çıkaran izleyiciler.
  import type { IncidentStatsResp } from '../lib/api';
  import { fmtDuration, fmtDurationShort } from '../lib/format';
  import { t } from '../lib/i18n';

  let { data, ranged }: { data: IncidentStatsResp; ranged: boolean } = $props();
  const st = $derived(data.stats);
</script>

<section class="card istats" aria-label={t('incidents.stats.label')}>
  <div class="nums">
    <div class="num">
      <span class="v">{st.total}</span>
      <span class="l">{t('incidents.stats.total')} <span class="muted">· {ranged ? t('incidents.stats.range') : t('incidents.stats.last30')}</span></span>
    </div>
    <div class="num">
      <span class={["v", { hot: st.open > 0 }]}>{st.open}</span>
      <span class="l">{t('incidents.stats.open')}</span>
    </div>
    <div class="num" title={t('incidents.stats.mttaHint', { n: st.acked })}>
      <span class="v">{st.acked ? fmtDuration(st.mtta_sec) : t('incidents.stats.none')}</span>
      <span class="l">{t('incidents.stats.mtta')} <abbr class="muted">MTTA</abbr></span>
    </div>
    <div class="num" title={t('incidents.stats.mttrHint', { n: st.resolved })}>
      <span class="v">{st.resolved ? fmtDuration(st.mttr_sec) : t('incidents.stats.none')}</span>
      <span class="l">{t('incidents.stats.mttr')} <abbr class="muted">MTTR</abbr></span>
    </div>
  </div>
  {#if st.top.length > 1 || (st.top.length === 1 && st.top[0].count > 1)}
    <div class="top">
      <span class="tl">{t('incidents.stats.top')}</span>
      <ol>
        {#each st.top as m (m.monitor_id)}
          <li>
            <a href={`#/monitors/${m.monitor_id}`}>{m.name || `#${m.monitor_id}`}</a>
            <span class="muted">{t('incidents.stats.topRow', { n: m.count, d: fmtDurationShort(m.down_sec) })}</span>
          </li>
        {/each}
      </ol>
    </div>
  {/if}
</section>

<style>
  .istats {
    padding: 14px 18px;
    margin-bottom: 14px;
    display: grid;
    gap: 12px;
  }
  .nums {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 12px 20px;
  }
  .num {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .v {
    font-size: 1.35rem;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    color: var(--text);
    line-height: 1.2;
  }
  .v.hot {
    color: var(--down-text);
  }
  .l {
    font-size: 0.8rem;
    color: var(--text-2);
  }
  abbr {
    text-decoration: none;
    font-size: 0.72rem;
  }
  .top {
    display: flex;
    gap: 10px;
    align-items: baseline;
    border-top: 1px solid var(--border);
    padding-top: 10px;
    font-size: 0.85rem;
    min-width: 0;
  }
  .tl {
    color: var(--text-2);
    white-space: nowrap;
  }
  ol {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-wrap: wrap;
    gap: 4px 18px;
    min-width: 0;
  }
  li {
    display: flex;
    gap: 6px;
    align-items: baseline;
    min-width: 0;
    max-width: 100%;
  }
  li a {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 22ch;
  }
  li .muted {
    white-space: nowrap;
  }
  @media (max-width: 640px) {
    .istats {
      padding: 12px 14px;
    }
    .nums {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .top {
      flex-direction: column;
      gap: 6px;
    }
    ol {
      flex-direction: column;
    }
    li {
      min-height: 32px;
      align-items: center;
    }
  }
</style>

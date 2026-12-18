<script lang="ts">
  // Aylık ağ trafiği toplamı ve 95. yüzdelik (ÜRÜN-119).
  import { api, type ServerTraffic } from '../lib/api';
  import { fmtBytes } from '../lib/format';
  import { intlLocale, t } from '../lib/i18n';

  let { id }: { id: number } = $props();

  // Son 12 ay, yeniden eskiye (yerel saat; panel de kendi saat diliminde hesaplar).
  const months = (() => {
    const out: { key: string; label: string }[] = [];
    const d = new Date();
    d.setDate(1);
    const fmt = new Intl.DateTimeFormat(intlLocale(), { month: 'long', year: 'numeric' });
    for (let i = 0; i < 12; i++) {
      const key = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
      out.push({ key, label: fmt.format(d) });
      d.setMonth(d.getMonth() - 1);
    }
    return out;
  })();

  let month = $state(months[0].key);
  let data = $state<ServerTraffic | null>(null);
  let failed = $state(false);

  $effect(() => {
    const m = month;
    const sid = id;
    failed = false;
    api
      .getServerTraffic(sid, m)
      .then((r) => {
        if (m === month && sid === id) data = r;
      })
      .catch(() => {
        if (m === month) failed = true;
      });
  });

  function mbps(bps: number): string {
    const v = (bps * 8) / 1e6;
    return `${v.toLocaleString(intlLocale(), { maximumFractionDigits: v < 10 ? 2 : v < 100 ? 1 : 0 })} Mbit/s`;
  }
</script>

<section class="card block traffic" aria-labelledby="traffic-h">
  <div class="sec-h">
    <h2 class="card-title" id="traffic-h">{t('servers.detail.traffic.title')}</h2>
    <select class="input" bind:value={month} aria-label={t('servers.detail.traffic.month')}>
      {#each months as m (m.key)}<option value={m.key}>{m.label}</option>{/each}
    </select>
  </div>
  {#if failed}
    <p class="muted">{t('servers.detail.traffic.error')}</p>
  {:else if data && data.month === month}
    {#if data.buckets === 0}
      <p class="muted">{t('servers.detail.traffic.empty')}</p>
    {:else}
      <div class="figs">
        <div class="fig">
          <span class="lbl">{t('servers.detail.traffic.rx')}</span>
          <span class="val">{fmtBytes(data.rx_bytes)}</span>
          <span class="sub">{t('servers.detail.traffic.peak', { v: mbps(data.rx_max_bps) })}</span>
        </div>
        <div class="fig">
          <span class="lbl">{t('servers.detail.traffic.tx')}</span>
          <span class="val">{fmtBytes(data.tx_bytes)}</span>
          <span class="sub">{t('servers.detail.traffic.peak', { v: mbps(data.tx_max_bps) })}</span>
        </div>
        <div class="fig">
          <span class="lbl">{t('servers.detail.traffic.total')}</span>
          <span class="val">{fmtBytes(data.rx_bytes + data.tx_bytes)}</span>
        </div>
        <div class="fig" title={t('servers.detail.traffic.p95Hint')}>
          <span class="lbl">{t('servers.detail.traffic.p95')}</span>
          <span class="val">{mbps(data.p95_bps)}</span>
          <span class="sub">{t('servers.detail.traffic.rx')} {mbps(data.rx_p95_bps)} / {t('servers.detail.traffic.tx')} {mbps(data.tx_p95_bps)}</span>
        </div>
      </div>
      <p class="note">{t('servers.detail.traffic.note', { res: data.res, pct: Math.round(data.coverage * 1000) / 10 })}</p>
    {/if}
  {/if}
</section>

<style>
  .sec-h {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    margin-bottom: 12px;
  }
  .sec-h .card-title {
    margin: 0;
  }
  .sec-h select {
    width: auto;
    min-width: 170px;
  }
  .figs {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 12px;
  }
  .fig {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .lbl,
  .sub {
    color: var(--muted);
    font-size: 12.5px;
  }
  .val {
    font-size: 20px;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .note {
    margin: 12px 0 0;
    color: var(--muted);
    font-size: 12.5px;
  }
  @media (max-width: 640px) {
    .figs {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .sec-h select {
      min-width: 0;
      min-height: 44px;
    }
  }
</style>

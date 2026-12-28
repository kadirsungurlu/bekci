<script lang="ts">
  // Çok adımlı HTTP denetiminin adım özeti (ÜRÜN-15e): "Şimdi dene" sonucu ve
  // olay ayrıntısı. Çekilen değişkenlerin değeri sunucudan gelmez, yalnız uzunluğu.
  import type { StepDetail } from '../lib/api';
  import { fmtMs } from '../lib/format';
  import { t } from '../lib/i18n';
  import Icon from './Icon.svelte';

  let { steps, total }: { steps: StepDetail[]; total?: number } = $props();
  // Düşen adımdan sonrakiler çalışmadı: toplam adım sayısı verilirse gösterilir.
  const skipped = $derived(total && total > steps.length ? total - steps.length : 0);
</script>

<table class="steps-res">
  <thead>
    <tr>
      <th class="n">#</th>
      <th>{t('monitors.steps.res.step')}</th>
      <th>{t('monitors.steps.res.result')}</th>
      <th class="num">{t('monitors.steps.res.time')}</th>
    </tr>
  </thead>
  <tbody>
    {#each steps as s, i (i)}
      <tr class={{ bad: !s.ok }}>
        <td class="n">{i + 1}</td>
        <td>
          <span class="nm">{s.name}</span>
          {#if s.vars?.length}
            <span class="vars">
              {#each s.vars as v (v.name)}
                <span class="var" title={t('monitors.steps.res.varLen', { n: v.len })}>{v.name}</span>
              {/each}
            </span>
          {/if}
        </td>
        <td>
          <span class={["st", { ok: s.ok }]}>
            <Icon name={s.ok ? 'check' : 'x'} size={13} />
            {s.code ? s.code : s.ok ? t('monitors.steps.res.ok') : t('monitors.steps.res.fail')}
          </span>
        </td>
        <td class="num">{!s.ok && !s.ms ? "—" : fmtMs(s.ms)}</td>
      </tr>
    {/each}
    {#if skipped}
      <tr class="skip">
        <td class="n"></td>
        <td colspan="3">{t('monitors.steps.res.skipped', { n: skipped })}</td>
      </tr>
    {/if}
  </tbody>
</table>

<style>
  .steps-res {
    width: 100%;
    border-collapse: collapse;
    font-size: 0.86rem;
    background: var(--input);
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
  }
  th,
  td {
    text-align: left;
    padding: 8px 12px;
    border-bottom: 1px solid var(--border);
    vertical-align: top;
  }
  tbody tr:last-child td {
    border-bottom: none;
  }
  th {
    color: var(--muted);
    font-size: 0.78rem;
    font-weight: 600;
  }
  .n {
    width: 1%;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .num {
    text-align: right;
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
  .nm {
    font-weight: 600;
    word-break: break-word;
  }
  .vars {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    margin-top: 4px;
  }
  .var {
    font-family: var(--mono, ui-monospace, monospace);
    font-size: 0.76rem;
    padding: 1px 6px;
    border-radius: 4px;
    border: 1px solid var(--border);
    color: var(--text-2, var(--muted));
  }
  .st {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    white-space: nowrap;
    color: var(--down-text-2, var(--down));
    font-weight: 600;
  }
  .st.ok {
    color: var(--up);
  }
  tr.bad td {
    background: color-mix(in srgb, var(--down) 6%, transparent);
  }
  .skip td {
    color: var(--muted);
    font-style: italic;
  }
</style>

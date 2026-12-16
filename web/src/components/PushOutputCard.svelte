<script lang="ts">
  // Push sinyalinin POST gövdesi (ÜRÜN-57): izleyici ayrıntısında son çıktı,
  // olay ayrıntısında olayı açan sinyalin çıktısı.
  import { fmtDateSec, fmtSize } from '../lib/format';
  import { t } from '../lib/i18n';
  import CopyButton from './CopyButton.svelte';

  let {
    title,
    body,
    time = 0,
    up,
    size = 0,
    truncated = false,
  }: { title: string; body: string; time?: number; up?: boolean; size?: number; truncated?: boolean } = $props();
</script>

<div class="card pout">
  <div class="card-head">
    <h2 class="card-title">{title}</h2>
    <div class="tools"><CopyButton text={body} /></div>
  </div>
  <div class="meta text-2 small">
    {#if up !== undefined}<span class="st {up ? 'c-up' : 'c-down'}">{up ? t('monitors.out.up') : t('monitors.out.down')}</span>{/if}
    {#if time}<span>{fmtDateSec(time)}</span>{/if}
    {#if truncated}<span>{t('monitors.out.truncated', { size: fmtSize(size) })}</span>{/if}
  </div>
  <pre class="out">{body}</pre>
</div>

<style>
  .meta {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 14px;
    margin: -4px 0 10px;
  }
  .pout {
    margin-bottom: 16px;
  }
  .card-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px 12px;
    margin-bottom: 12px;
  }
  .card-head .card-title {
    margin: 0;
  }
  .st {
    font-weight: 600;
  }
  .out {
    margin: 0;
    background: var(--input);
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    padding: 10px 12px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    max-height: 320px;
    overflow: auto;
    font-family: var(--mono);
    font-size: 0.82rem;
    line-height: 1.45;
  }
</style>

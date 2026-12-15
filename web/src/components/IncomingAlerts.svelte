<script lang="ts">
  // Gelen uyarı monitörünün açık uyarıları (ÜRÜN-19d-2): başlık (olaya bağlantı),
  // şiddet, başlangıç, son görülme. stamp değişince (yeni sonuç/durum) yenilenir.
  import { api, type IncomingAlert } from '../lib/api';
  import { fmtDate, fmtRelative } from '../lib/format';
  import { clock } from '../lib/ui.svelte';
  import { t } from '../lib/i18n';
  import EmptyState from './EmptyState.svelte';
  import Icon from './Icon.svelte';

  let { monitorId, stamp = 0, count = $bindable(0) }: { monitorId: number; stamp?: number; count?: number } = $props();

  let list = $state.raw<IncomingAlert[] | null>(null);
  let failed = $state(false);

  async function load() {
    try {
      list = await api.incomingAlerts(monitorId);
      count = list.length;
      failed = false;
    } catch {
      failed = true;
    }
  }
  $effect(() => {
    void monitorId;
    void stamp;
    load();
  });

  // Şiddet adları kaynakta serbest; bilinenler renk alır.
  function sevClass(s: string): string {
    if (['critical', 'error', 'high', 'page', 'disaster'].includes(s)) return 'down';
    if (['warning', 'warn', 'medium', 'average'].includes(s)) return 'pending';
    return 'paused';
  }
</script>

<div class="card block">
  <h2 class="card-title">
    {t('monitors.incoming.openTitle')}{#if list && list.length}<span class="muted cnt">{list.length}</span>{/if}
  </h2>
  {#if failed && !list}
    <p class="small text-2">{t('monitors.incoming.openFail')}</p>
  {:else if !list}
    <div class="skeleton" style="height:96px"></div>
  {:else if list.length === 0}
    <EmptyState icon="check-circle" title={t('monitors.incoming.openNone')} text={t('monitors.incoming.openNoneText')} />
  {:else}
    <div class="wrap">
      <table class="table">
        <thead>
          <tr>
            <th>{t('monitors.incoming.colTitle')}</th>
            <th>{t('monitors.incoming.colSeverity')}</th>
            <th class="st">{t('monitors.incoming.colStarted')}</th>
            <th>{t('monitors.incoming.colSeen')}</th>
          </tr>
        </thead>
        <tbody>
          {#each list as a (a.fingerprint)}
            <tr>
              <td class="ttl">
                {#if a.incident_id}
                  <a href="#/incidents/{a.incident_id}">{a.title || a.fingerprint}</a>
                {:else}
                  <span>{a.title || a.fingerprint}</span>
                {/if}
              </td>
              <td><span class="pill {sevClass(a.severity)}">{a.severity}</span></td>
              <td class="nowrap st" title={fmtDate(a.first_seen)}>{fmtRelative(a.first_seen, clock.now)}</td>
              <td class="nowrap" title={fmtDate(a.last_seen)}>{fmtRelative(a.last_seen, clock.now)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <p class="help foot"><Icon name="info" size={13} /> {t('monitors.incoming.openHelp')}</p>
  {/if}
</div>

<style>
  .cnt {
    margin-left: 8px;
    font-weight: 500;
  }
  .wrap {
    overflow-x: auto;
    margin: 0 -4px;
  }
  .ttl {
    min-width: 180px;
    word-break: break-word;
  }
  .nowrap {
    white-space: nowrap;
  }
  @media (max-width: 640px) {
    .st {
      display: none;
    }
    .ttl {
      min-width: 0;
    }
  }
  .foot {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 10px 0 0;
  }
</style>

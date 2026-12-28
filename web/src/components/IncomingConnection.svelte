<script lang="ts">
  // Gelen uyarı monitörünün bağlantı bilgileri (ÜRÜN-19d): adres, belirteç
  // durumu, Alertmanager YAML ve Grafana adımları. Düz belirteç yalnız
  // oluşturma/yenileme yanıtında bir kez görünür.
  import { api, errorMessage, type IncomingTokenState } from '../lib/api';
  import { confirmDialog, toast } from '../lib/ui.svelte';
  import { fmtDate } from '../lib/format';
  import { t } from '../lib/i18n';
  import CopyButton from './CopyButton.svelte';

  let { monitorId }: { monitorId: number } = $props();

  let info = $state<IncomingTokenState | null>(null);
  let failed = $state(false);
  let busy = $state(false);
  let fresh = $state(''); // bu oturumda yeni üretilen düz belirteç

  const url = $derived(`${location.origin}/api/incoming`);
  const tok = $derived(fresh || t('monitors.incoming.tokPh'));
  const yaml = $derived(
    `receivers:\n  - name: bekci\n    webhook_configs:\n      - url: ${url}\n        send_resolved: true\n        http_config:\n          authorization:\n            type: Bearer\n            credentials: ${tok}`,
  );
  const curl = $derived(
    `curl -fsS -X POST -H "Authorization: Bearer ${tok}" -H "Content-Type: application/json" \\\n  -d '{"version":"4","status":"firing","alerts":[{"status":"firing","labels":{"alertname":"Deneme","severity":"warning"}}]}' \\\n  ${url}`,
  );

  async function load() {
    try {
      info = await api.incomingToken(monitorId);
    } catch {
      failed = true; // görüntüleyici (403) ya da hata: kart yalnız adresi gösterir
    }
  }
  $effect(() => {
    void monitorId;
    load();
  });

  async function rotate() {
    if (info?.exists) {
      const ok = await confirmDialog({
        title: t('monitors.incoming.rotate'),
        message: t('monitors.incoming.rotateMsg'),
        confirmText: t('monitors.incoming.rotate'),
        danger: true,
      });
      if (!ok) return;
    }
    busy = true;
    try {
      const res = await api.rotateIncomingToken(monitorId);
      fresh = res.token ?? '';
      info = { ...res, token: undefined };
      toast.success(t('monitors.incoming.created'));
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      busy = false;
    }
  }
</script>

<div class="card block">
  <div class="head">
    <h2 class="card-title">{t('monitors.incoming.title')}</h2>
    {#if info && !failed}
      <button class={["btn sm", { primary: !info.exists }]} onclick={rotate} disabled={busy}>
        {info.exists ? t('monitors.incoming.rotate') : t('monitors.incoming.create')}
      </button>
    {/if}
  </div>
  <p class="text-2 small intro">{t('monitors.incoming.intro')}</p>

  <div class="label">{t('monitors.incoming.url')}</div>
  <div class="copybox">
    <code>{url}</code>
    <CopyButton text={url} />
  </div>

  <div class="label mt">{t('monitors.incoming.token')}</div>
  {#if fresh}
    <div class="copybox">
      <code>{fresh}</code>
      <CopyButton text={fresh} />
    </div>
    <p class="help warn">{t('monitors.incoming.once')}</p>
  {:else if info?.exists}
    <p class="small">
      {t('monitors.incoming.state', {
        created: fmtDate(info.created_at ?? 0),
        used: info.last_used_at ? fmtDate(info.last_used_at) : t('monitors.incoming.never'),
      })}
    </p>
  {:else if info}
    <p class="small text-2">{t('monitors.incoming.none')}</p>
  {:else if failed}
    <p class="small text-2">{t('monitors.incoming.noAccess')}</p>
  {/if}

  <div class="label mt">{t('monitors.incoming.am')}</div>
  <div class="copybox">
    <code class="pre">{yaml}</code>
    <CopyButton text={yaml} />
  </div>

  <div class="label mt">{t('monitors.incoming.grafana')}</div>
  <ol class="steps small">
    <li>{t('monitors.incoming.g1')}</li>
    <li>{t('monitors.incoming.g2', { url })}</li>
    <li>{t('monitors.incoming.g3')}</li>
    <li>{t('monitors.incoming.g4')}</li>
  </ol>

  <div class="label mt">{t('monitors.incoming.test')}</div>
  <div class="copybox">
    <code class="pre">{curl}</code>
    <CopyButton text={curl} />
  </div>
  <p class="help mt">{t('monitors.incoming.pathAlt')}</p>
</div>

<style>
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .intro {
    margin: 6px 0 14px;
  }
  .label {
    font-size: 13px;
    font-weight: 600;
    color: var(--text-2);
    margin-bottom: 6px;
  }
  .mt {
    margin-top: 14px;
  }
  .copybox {
    display: flex;
    align-items: center;
    gap: 10px;
    background: var(--input);
    border: 1px solid var(--border-strong);
    border-radius: var(--radius-sm);
    padding: 8px 8px 8px 12px;
  }
  .copybox code {
    flex: 1;
    min-width: 0;
    word-break: break-all;
    color: var(--text);
  }
  .copybox code.pre {
    white-space: pre-wrap;
  }
  .steps {
    margin: 0;
    padding-left: 20px;
    color: var(--text);
    line-height: 1.6;
  }
  .warn {
    color: var(--warn-text);
  }
  p.small:not(.intro) {
    margin: 0;
  }
  @media (max-width: 640px) {
    .copybox {
      flex-direction: column;
      align-items: stretch;
    }
  }
</style>

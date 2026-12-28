<script lang="ts">
  // Panel push anahtarı (ÜRÜN-34): /api/push/k/<anahtar>/<ad> ile adla sinyal.
  // Düz anahtar yalnız üretildiği yanıtta bir kez görünür.
  import { api, errorMessage } from '../lib/api';
  import { confirmDialog, toast } from '../lib/ui.svelte';
  import { t } from '../lib/i18n';
  import CopyButton from './CopyButton.svelte';

  let set = $state<boolean | null>(null);
  let fresh = $state('');
  let busy = $state(false);

  const key = $derived(fresh || t('settings.general.pushKey.keyPh'));
  const url = $derived(`${location.origin}/api/push/k/${key}/gece-yedegi`);
  const curl = $derived(`curl -fsS -m 10 --retry 3 "${url}?create=1"`);

  $effect(() => {
    api
      .pushKey()
      .then((r) => (set = r.set))
      .catch(() => (set = null));
  });

  async function rotate() {
    if (set) {
      const ok = await confirmDialog({
        title: t('settings.general.pushKey.rotate'),
        message: t('settings.general.pushKey.rotateMsg'),
        confirmText: t('settings.general.pushKey.rotate'),
        danger: true,
      });
      if (!ok) return;
    }
    busy = true;
    try {
      const r = await api.rotatePushKey();
      fresh = r.key;
      set = true;
      toast.success(t('settings.general.pushKey.created'));
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      busy = false;
    }
  }

  async function remove() {
    const ok = await confirmDialog({
      title: t('settings.general.pushKey.remove'),
      message: t('settings.general.pushKey.removeMsg'),
      confirmText: t('settings.general.pushKey.remove'),
      danger: true,
    });
    if (!ok) return;
    busy = true;
    try {
      await api.deletePushKey();
      fresh = '';
      set = false;
      toast.success(t('settings.general.pushKey.removed'));
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      busy = false;
    }
  }
</script>

{#if set !== null}
  <div class="card stack">
    <div class="head">
      <h2 class="card-title">{t('settings.general.pushKey.title')}</h2>
      <div class="btns">
        {#if set}
          <button class="btn sm" onclick={remove} disabled={busy}>{t('settings.general.pushKey.remove')}</button>
        {/if}
        <button class={["btn sm", { primary: !set }]} onclick={rotate} disabled={busy}>
          {set ? t('settings.general.pushKey.rotate') : t('settings.general.pushKey.create')}
        </button>
      </div>
    </div>
    <div class="txt">
      <p class="text-2 small">{t('settings.general.pushKey.intro')}</p>
      <p class="small">{set ? t('settings.general.pushKey.active') : t('settings.general.pushKey.none')}</p>
    </div>
    {#if fresh}
      <div class="copybox"><code>{fresh}</code><CopyButton text={fresh} /></div>
    {/if}
    {#if set}
      <div class="copybox"><code>{curl}</code><CopyButton text={curl} /></div>
    {/if}
  </div>
{/if}

<style>
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    flex-wrap: wrap;
  }
  .head .card-title {
    margin: 0;
  }
  .btns {
    display: flex;
    gap: 0.5rem;
  }
  .txt p {
    margin: 0;
  }
  .txt p + p {
    margin-top: 0.4rem;
  }
  code {
    overflow-wrap: anywhere;
  }
</style>

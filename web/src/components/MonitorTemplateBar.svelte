<script lang="ts">
  // İzleyici şablonları (ÜRÜN-70): "Şablondan başla" seçimi, formdaki ortak
  // ayarları "Şablon olarak kaydet" ve seçili şablonu silme. Şablon yalnız
  // formu doldurur; izleyiciye bağ kalmaz.
  import { onMount } from 'svelte';
  import { api, errorMessage, type MonitorTemplate, type MonitorTemplateSettings } from '../lib/api';
  import { confirmDialog, toast } from '../lib/ui.svelte';
  import { t } from '../lib/i18n';
  import Icon from './Icon.svelte';

  let {
    current,
    suggestName,
    onpick,
  }: {
    /** Formun şu anki ortak ayarları. */
    current: () => MonitorTemplateSettings;
    /** Ad alanına önerilecek metin. */
    suggestName: () => string;
    onpick: (tpl: MonitorTemplate) => void;
  } = $props();

  let list = $state.raw<MonitorTemplate[]>([]);
  let sel = $state<number>(0);
  let naming = $state(false);
  let name = $state('');
  let busy = $state(false);
  let error = $state('');

  onMount(async () => {
    try {
      list = await api.monitorTemplates();
    } catch {
      list = [];
    }
  });

  function pick() {
    const tpl = list.find((x) => x.id === sel);
    if (tpl) onpick(tpl);
  }

  function startSave() {
    error = '';
    name = suggestName().trim().slice(0, 80);
    naming = true;
  }

  async function save() {
    error = '';
    if (!name.trim()) return (error = t('monitors.templates.errName'));
    busy = true;
    try {
      const tpl = await api.createMonitorTemplate({ name: name.trim(), settings: current() });
      list = [...list, tpl].sort((a, b) => a.name.localeCompare(b.name));
      sel = tpl.id;
      naming = false;
      toast.success(t('monitors.templates.saved'));
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busy = false;
    }
  }

  async function remove() {
    const tpl = list.find((x) => x.id === sel);
    if (!tpl) return;
    const ok = await confirmDialog({
      title: t('monitors.templates.deleteTitle'),
      message: t('monitors.templates.deleteMsg', { name: tpl.name }),
      confirmText: t('common.delete'),
      danger: true,
    });
    if (!ok) return;
    try {
      await api.deleteMonitorTemplate(tpl.id);
      list = list.filter((x) => x.id !== tpl.id);
      sel = 0;
    } catch (e) {
      error = errorMessage(e);
    }
  }
</script>

<div class="field tpl">
  <label for={naming ? 'mtpl-name' : 'mtpl-sel'}>{t('monitors.templates.label')}</label>
  {#if naming}
    <div class="row">
      <input
        id="mtpl-name"
        class="input"
        maxlength="80"
        bind:value={name}
        placeholder={t('monitors.templates.namePlaceholder')}
        aria-label={t('monitors.templates.name')}
        onkeydown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault();
            save();
          }
        }}
      />
      <button type="button" class="btn" onclick={() => (naming = false)}>{t('common.cancel')}</button>
      <button type="button" class="btn primary" disabled={busy} onclick={save}>
        {#if busy}<span class="spinner"></span>{/if}
        {t('common.save')}
      </button>
    </div>
  {:else}
    <div class="row">
      <select id="mtpl-sel" class="input" bind:value={sel} onchange={pick} aria-label={t('monitors.templates.pick')}>
        <option value={0}>{list.length ? t('monitors.templates.pick') : t('monitors.templates.none')}</option>
        {#each list as tpl (tpl.id)}
          <option value={tpl.id}>{tpl.name}</option>
        {/each}
      </select>
      {#if sel}
        <button type="button" class="btn icon" aria-label={t('monitors.templates.deleteTitle')} title={t('monitors.templates.deleteTitle')} onclick={remove}>
          <Icon name="trash" size={15} />
        </button>
      {/if}
      <button type="button" class="btn" onclick={startSave}>{t('monitors.templates.saveAs')}</button>
    </div>
  {/if}
  <p class="help">{t('monitors.templates.help')}</p>
  {#if error}<div class="alert error" role="alert">{error}</div>{/if}
</div>

<style>
  .tpl {
    margin: 0;
  }
  .tpl .help {
    margin-bottom: 0;
  }
  .tpl .alert {
    margin-top: 8px;
  }
  .row {
    display: flex;
    gap: 8px;
    align-items: center;
  }
  .row .input {
    flex: 1;
    min-width: 0;
  }
  .row .btn {
    flex: none;
  }
  @media (max-width: 640px) {
    .row {
      flex-wrap: wrap;
    }
    .row .input {
      flex-basis: 100%;
    }
  }
</style>

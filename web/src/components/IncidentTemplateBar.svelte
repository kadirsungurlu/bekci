<script lang="ts">
  // Olay güncellemesi şablonları (ÜRÜN-43): "Şablondan doldur" seçimi, formdaki
  // değerleri "Şablon olarak kaydet" ve seçili şablonu silme. Şablon yalnız
  // formu doldurur; olaya bağ kalmaz.
  import { onMount } from 'svelte';
  import { api, errorMessage, type IncidentTemplate, type IncidentTemplateInput } from '../lib/api';
  import { confirmDialog, toast } from '../lib/ui.svelte';
  import { t } from '../lib/i18n';
  import Icon from './Icon.svelte';

  let {
    id,
    current,
    onpick,
  }: {
    id: string;
    /** Formun şu anki değerleri (kaydetmek için; ad hariç). */
    current: () => Omit<IncidentTemplateInput, 'name'>;
    onpick: (tpl: IncidentTemplate) => void;
  } = $props();

  let list = $state.raw<IncidentTemplate[]>([]);
  let sel = $state<number>(0);
  let naming = $state(false);
  let name = $state('');
  let busy = $state(false);
  let error = $state('');

  onMount(async () => {
    try {
      list = await api.incidentTemplates();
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
    const c = current();
    if (!c.title.trim() && !c.body.trim()) {
      error = t('incidents.templates.errEmpty');
      return;
    }
    name = c.title.trim().slice(0, 80);
    naming = true;
  }

  async function save() {
    error = '';
    if (!name.trim()) return (error = t('incidents.templates.errName'));
    busy = true;
    try {
      const tpl = await api.createIncidentTemplate({ ...current(), name: name.trim() });
      list = [...list, tpl].sort((a, b) => a.name.localeCompare(b.name));
      sel = tpl.id;
      naming = false;
      toast.success(t('incidents.templates.saved'));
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
      title: t('incidents.templates.deleteTitle'),
      message: t('incidents.templates.deleteMsg', { name: tpl.name }),
      confirmText: t('common.delete'),
      danger: true,
    });
    if (!ok) return;
    try {
      await api.deleteIncidentTemplate(tpl.id);
      list = list.filter((x) => x.id !== tpl.id);
      sel = 0;
    } catch (e) {
      error = errorMessage(e);
    }
  }
</script>

<div class="field tpl">
  <label for={naming ? `${id}-name` : `${id}-sel`}>{t('incidents.templates.label')}</label>
  {#if naming}
    <div class="row">
      <input
        id="{id}-name"
        class="input"
        maxlength="80"
        bind:value={name}
        placeholder={t('incidents.templates.namePlaceholder')}
        aria-label={t('incidents.templates.name')}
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
      <select id="{id}-sel" class="input" bind:value={sel} onchange={pick} aria-label={t('incidents.templates.pick')}>
        <option value={0}>{list.length ? t('incidents.templates.pick') : t('incidents.templates.none')}</option>
        {#each list as tpl (tpl.id)}
          <option value={tpl.id}>{tpl.name}</option>
        {/each}
      </select>
      {#if sel}
        <button type="button" class="btn icon" aria-label={t('incidents.templates.deleteTitle')} title={t('incidents.templates.deleteTitle')} onclick={remove}>
          <Icon name="trash" size={15} />
        </button>
      {/if}
      <button type="button" class="btn" onclick={startSave}>{t('incidents.templates.saveAs')}</button>
    </div>
  {/if}
  {#if error}<div class="alert error" role="alert">{error}</div>{/if}
</div>

<style>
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
</style>

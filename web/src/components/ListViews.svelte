<script lang="ts">
  // İzleyici listesinde kayıtlı süzgeç görünümleri (ÜRÜN-108): durum süzgeci,
  // sıralama, etiket ve arama bir adla kullanıcının hesabına kaydedilir.
  import Icon from './Icon.svelte';
  import { api, errorMessage, type ListView } from '../lib/api';
  import { toast } from '../lib/ui.svelte';
  import { t } from '../lib/i18n';
  import { onMount } from 'svelte';

  let { current, onapply }: { current: Omit<ListView, 'name'>; onapply: (v: ListView) => void } = $props();

  let views = $state<ListView[]>([]);
  let open = $state(false);
  let name = $state('');
  let busy = $state(false);
  let root: HTMLDivElement | undefined = $state();
  let btn: HTMLButtonElement | undefined = $state();

  onMount(() => {
    api
      .listViews()
      .then((r) => (views = r.views))
      .catch(() => {});
  });

  const same = (v: ListView) =>
    v.filter === current.filter && v.sort === current.sort && v.tag === current.tag && v.search === current.search.trim();
  const active = $derived(views.find(same));

  async function store(next: ListView[], msg: string) {
    busy = true;
    try {
      views = (await api.saveListViews(next)).views;
      toast.success(msg);
      return true;
    } catch (e) {
      toast.error(errorMessage(e));
      return false;
    } finally {
      busy = false;
    }
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    const n = name.trim();
    if (!n) return;
    if (views.some((v) => v.name.toLocaleLowerCase() === n.toLocaleLowerCase())) return toast.error(t('monitors.list.viewExists'));
    if (views.length >= 20) return toast.error(t('monitors.list.viewLimit'));
    if (await store([...views, { name: n, ...current, search: current.search.trim() }], t('monitors.list.viewSaved'))) name = '';
  }

  function apply(v: ListView) {
    onapply(v);
    open = false;
  }

  function onDoc(e: MouseEvent) {
    if (open && root && !root.contains(e.target as Node)) open = false;
  }
  function onKey(e: KeyboardEvent) {
    if (open && e.key === 'Escape') {
      open = false;
      btn?.focus();
    }
  }
</script>

<svelte:document onclick={onDoc} onkeydown={onKey} />

<div class="lv" bind:this={root}>
  <button
    bind:this={btn}
    type="button"
    class={["input lv-btn", { on: !!active }]}
    aria-haspopup="dialog"
    aria-expanded={open}
    onclick={() => (open = !open)}
  >
    <Icon name="layers" size={15} />
    <span class="lv-txt">{active?.name ?? t('monitors.list.views')}</span>
  </button>
  {#if open}
    <div class="pop" role="dialog" aria-label={t('monitors.list.viewsTitle')}>
      <div class="hd">{t('monitors.list.viewsTitle')}</div>
      {#if views.length}
        <ul>
          {#each views as v (v.name)}
            <li class={{ cur: active === v }}>
              <button type="button" class="pick" onclick={() => apply(v)}>
                {#if active === v}<Icon name="check" size={14} />{:else}<span class="sp"></span>{/if}
                <span class="nm">{v.name}</span>
              </button>
              <button
                type="button"
                class="del"
                disabled={busy}
                aria-label={t('monitors.list.viewDelete', { name: v.name })}
                title={t('monitors.list.viewDelete', { name: v.name })}
                onclick={() => store(views.filter((x) => x !== v), t('monitors.list.viewDeleted'))}
              >
                <Icon name="trash" size={14} />
              </button>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="empty">{t('monitors.list.viewsEmpty')}</p>
      {/if}
      {#if !active}
        <form onsubmit={save}>
          <label class="lbl" for="lv-name">{t('monitors.list.viewSaveCurrent')}</label>
          <div class="row">
            <input id="lv-name" class="input" maxlength="60" placeholder={t('monitors.list.viewName')} bind:value={name} />
            <button type="submit" class="btn primary" disabled={busy || !name.trim()}>{t('monitors.list.viewSave')}</button>
          </div>
        </form>
      {/if}
    </div>
  {/if}
</div>

<style>
  .lv {
    position: relative;
    display: flex;
    flex: 0 1 auto;
    min-width: 0;
  }
  .lv-btn {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    width: auto;
    max-width: 200px;
    cursor: pointer;
    color: var(--text);
    text-align: left;
  }
  .lv-btn.on {
    border-color: var(--accent-border);
  }
  .lv-btn :global(svg) {
    flex: none;
    color: var(--muted);
  }
  .lv-txt {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .pop {
    position: absolute;
    right: 0;
    top: calc(100% + 4px);
    z-index: 30;
    width: 300px;
    max-width: calc(100vw - 32px);
    background: var(--bg-elev);
    border: 1px solid var(--border-strong);
    border-radius: 10px;
    box-shadow: var(--shadow);
    padding: 6px;
  }
  .hd {
    padding: 6px 8px 4px;
    font-size: 0.8rem;
    color: var(--muted);
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    max-height: 280px;
    overflow-y: auto;
  }
  li {
    display: flex;
    align-items: center;
    border-radius: 7px;
  }
  .pick,
  .del {
    background: none;
    border: none;
    font: inherit;
    color: var(--text);
    cursor: pointer;
    border-radius: 7px;
    min-height: 36px;
  }
  .pick {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 8px;
    text-align: left;
    font-size: 0.9rem;
  }
  .sp {
    width: 14px;
    flex: none;
  }
  .nm {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  li.cur .pick {
    font-weight: 600;
  }
  .del {
    flex: none;
    width: 36px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: var(--muted);
  }
  .pick:focus-visible,
  .del:focus-visible {
    background: var(--card-2);
    outline: none;
  }
  @media (hover: hover) {
    .pick:hover,
    .del:hover {
      background: var(--card-2);
    }
    .del:hover {
      color: var(--down-text-2);
    }
  }
  .empty {
    margin: 0;
    padding: 4px 8px 8px;
    font-size: 0.85rem;
    color: var(--muted);
    line-height: 1.45;
  }
  form {
    border-top: 1px solid var(--border);
    margin-top: 4px;
    padding: 8px 4px 4px;
  }
  .lbl {
    display: block;
    font-size: 0.8rem;
    color: var(--muted);
    margin: 0 4px 6px;
  }
  .row {
    display: flex;
    gap: 6px;
  }
  .row .input {
    flex: 1;
    min-width: 0;
  }
  @media (max-width: 640px) {
    .pick,
    .del {
      min-height: 44px;
    }
    .del {
      width: 44px;
    }
    .lv {
      flex: 1 1 100%;
    }
    .lv-btn {
      max-width: none;
      width: 100%;
    }
    .pop {
      left: 0;
      right: 0;
      width: auto;
      max-width: none;
    }
  }
</style>

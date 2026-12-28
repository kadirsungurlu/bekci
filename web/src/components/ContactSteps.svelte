<script lang="ts">
  // Hesabım › Bildirim yollarım (ÜRÜN-11b): sıralı kişisel adımlar + kendime deneme.
  // Nöbet çizelgesi (Pro) bu adımları kullanır; ücretsiz sürümde kişisel ayardır.
  import { onMount } from 'svelte';
  import { api, errorMessage, type NotificationChannel, type UserContact } from '../lib/api';
  import { session } from '../lib/session.svelte';
  import { toast } from '../lib/ui.svelte';
  import { t } from '../lib/i18n';
  import Icon from './Icon.svelte';
  import EmptyState from './EmptyState.svelte';

  const MAX = 5;
  const MAX_DELAY = 60;

  let steps = $state<UserContact[]>([]);
  let saved = $state('[]');
  let channels = $state.raw<NotificationChannel[]>([]);
  let loaded = $state(false);
  let error = $state('');
  let saving = $state(false);
  let testing = $state(false);
  let results = $state.raw<Record<string, { ok: boolean; error?: string }>>({});

  const dirty = $derived(JSON.stringify(steps) !== saved);

  onMount(async () => {
    try {
      const cs = await api.myContacts();
      steps = cs;
      saved = JSON.stringify(cs);
      loaded = true;
    } catch (e) {
      error = errorMessage(e);
    }
    // Kanal listesi editör ve üstüne açık; izleyici yalnız kişisel yöntemleri görür.
    if (session.canEdit) {
      try {
        channels = (await api.notifications()).filter((c) => c.active);
      } catch {
        channels = [];
      }
    }
  });

  type Opt = { value: string; label: string; disabled?: boolean };
  const options = $derived.by<Opt[]>(() => {
    const o: Opt[] = [
      { value: 'ios', label: t('account.contacts.ios') },
      { value: 'webpush', label: t('account.contacts.webpush') },
      session.user?.email
        ? { value: 'email', label: t('account.contacts.email') }
        : { value: 'email', label: t('account.contacts.emailNone'), disabled: true },
    ];
    for (const c of channels) o.push({ value: `channel:${c.id}`, label: t('account.contacts.channel', { name: c.name }) });
    return o;
  });
  function optionsFor(cur: string): Opt[] {
    const used = new Set(steps.map((s) => s.method));
    const list: Opt[] = options.map((o) => ({ ...o, disabled: o.disabled || (o.value !== cur && used.has(o.value)) }));
    if (!list.some((o) => o.value === cur)) {
      const id = cur.startsWith('channel:') ? cur.slice(8) : cur;
      list.push({ value: cur, label: t('account.contacts.channelUnknown', { id }) });
    }
    return list;
  }
  function label(m: string): string {
    return optionsFor(m).find((o) => o.value === m)?.label ?? m;
  }

  function add() {
    const used = new Set(steps.map((s) => s.method));
    const free = options.find((o) => !o.disabled && !used.has(o.value));
    if (!free) return;
    const last = steps.at(-1)?.delay_min ?? 0;
    steps.push({ method: free.value, delay_min: steps.length ? Math.min(last + 5, MAX_DELAY) : 0 });
  }
  function move(i: number, d: number) {
    const j = i + d;
    if (j < 0 || j >= steps.length) return;
    const a = steps[i];
    steps[i] = steps[j];
    steps[j] = a;
    // Gecikme sırası azalmaz: yer değişince gecikmeler yerinde kalır.
    const di = steps[i].delay_min;
    steps[i].delay_min = steps[j].delay_min;
    steps[j].delay_min = di;
  }
  function remove(i: number) {
    steps.splice(i, 1);
  }

  const localError = $derived.by(() => {
    let prev = 0;
    const seen = new Set<string>();
    for (const s of steps) {
      const d = Number(s.delay_min);
      if (!Number.isInteger(d) || d < 0 || d > MAX_DELAY || d < prev) return t('account.contacts.errDelay');
      if (seen.has(s.method)) return t('account.contacts.errDup');
      seen.add(s.method);
      prev = d;
    }
    return '';
  });

  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (localError) return;
    saving = true;
    error = '';
    try {
      const cs = await api.setMyContacts(steps.map((s) => ({ method: s.method, delay_min: Number(s.delay_min) })));
      steps = cs;
      saved = JSON.stringify(cs);
      results = {};
      toast.success(t('account.contacts.saved'));
    } catch (err) {
      error = errorMessage(err);
    } finally {
      saving = false;
    }
  }
  async function test() {
    testing = true;
    error = '';
    try {
      const r = await api.testMyContacts();
      results = Object.fromEntries(r.map((x) => [x.method, { ok: x.ok, error: x.error }]));
    } catch (err) {
      error = errorMessage(err);
    } finally {
      testing = false;
    }
  }
</script>

<form class="card stack contacts" onsubmit={save} novalidate>
  <h2 class="card-title"><Icon name="siren" size={17} /> {t('account.contacts.title')}</h2>
  <p class="help nomargin">{t('account.contacts.intro')}</p>
  {#if loaded}
    {#if steps.length === 0}
      <EmptyState icon="bell" title={t('account.contacts.empty')} text={t('account.contacts.emptyText')}>
        <button type="button" class="btn sm" onclick={add}><Icon name="plus" size={14} /> {t('account.contacts.add')}</button>
      </EmptyState>
    {:else}
      <ol class="steps">
        {#each steps as s, i (i)}
          {const r = $derived(results[s.method])}
          <li>
            <span class="n" aria-hidden="true">{i + 1}</span>
            <select class="input m" aria-label={t('account.contacts.method')} bind:value={s.method}>
              {#each optionsFor(s.method) as o (o.value)}
                <option value={o.value} disabled={o.disabled}>{o.label}</option>
              {/each}
            </select>
            <div class="d">
              <input class="input" type="number" min="0" max={MAX_DELAY} step="1" inputmode="numeric" aria-label={t('account.contacts.delay')} bind:value={s.delay_min} />
              <span class="muted small">{Number(s.delay_min) > 0 ? t('account.contacts.minLater') : t('account.contacts.now')}</span>
            </div>
            <div class="acts">
              <button type="button" class="btn ghost icon" aria-label={t('account.contacts.up')} disabled={i === 0} onclick={() => move(i, -1)}><Icon name="arrow-up" size={15} /></button>
              <button type="button" class="btn ghost icon" aria-label={t('account.contacts.down')} disabled={i === steps.length - 1} onclick={() => move(i, 1)}><Icon name="arrow-down" size={15} /></button>
              <button type="button" class="btn ghost icon" aria-label={t('common.remove')} onclick={() => remove(i)}><Icon name="trash" size={15} /></button>
            </div>
            {#if r && !dirty}
              <div class={["res", { bad: !r.ok }]} role="status">
                <Icon name={r.ok ? 'check-circle' : 'alert-circle'} size={14} />
                {label(s.method)}: {r.ok ? t('account.contacts.ok') : r.error}
              </div>
            {/if}
          </li>
        {/each}
      </ol>
      {#if steps.length < MAX}
        <div><button type="button" class="btn sm" onclick={add}><Icon name="plus" size={14} /> {t('account.contacts.add')}</button></div>
      {:else}
        <p class="muted small nomargin">{t('account.contacts.max', { n: MAX })}</p>
      {/if}
    {/if}
  {/if}
  {#if localError}<div class="alert warning small" role="alert">{localError}</div>{/if}
  {#if error}<div class="alert error small" role="alert">{error}</div>{/if}
  {#if loaded && (steps.length > 0 || dirty)}
    <div class="actions">
      <span class="muted small hint">{dirty ? t('account.contacts.testUnsaved') : t('account.contacts.testHint')}</span>
      <button type="button" class="btn" onclick={test} disabled={testing || dirty || steps.length === 0}>
        {#if testing}<span class="spinner"></span>{:else}<Icon name="send" size={14} />{/if}
        {t('account.contacts.test')}
      </button>
      <button type="submit" class="btn primary" disabled={saving || !dirty || !!localError}>
        {#if saving}<span class="spinner"></span>{/if}
        {t('common.save')}
      </button>
    </div>
  {/if}
</form>

<style>
  .card-title {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
  }
  .steps {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .steps li {
    display: grid;
    grid-template-columns: 28px minmax(0, 400px) auto 1fr;
    align-items: center;
    gap: 10px;
    padding: 8px 10px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--input);
  }
  .n {
    width: 28px;
    height: 28px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    font-weight: 600;
    font-size: 0.85rem;
    background: var(--surface, var(--bg));
    border: 1px solid var(--border);
    font-variant-numeric: tabular-nums;
  }
  .d {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .d .input {
    width: 76px;
  }
  .d span {
    min-width: 72px;
  }
  .acts {
    display: flex;
    gap: 2px;
    justify-self: end;
  }
  .res {
    grid-column: 2 / -1;
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 0.85rem;
    color: var(--up, var(--text-2));
  }
  .res.bad {
    color: var(--down, var(--danger));
  }
  .actions {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
    justify-content: flex-end;
  }
  .hint {
    margin-right: auto;
  }
  @media (max-width: 640px) {
    .steps li {
      grid-template-columns: 28px minmax(0, 1fr) auto;
      row-gap: 8px;
    }
    .m {
      grid-column: 2 / -1;
    }
    .d {
      grid-column: 1 / 3;
    }
    .d span {
      min-width: 0;
      white-space: nowrap;
    }
    .acts {
      grid-column: 3;
    }
    .acts .btn {
      min-width: 44px;
      min-height: 44px;
    }
    .res {
      grid-column: 1 / -1;
    }
  }
</style>

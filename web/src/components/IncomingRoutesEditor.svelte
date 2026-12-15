<script module lang="ts">
  import { t } from '../lib/i18n';
  // Gelen uyarı eşleme kuralları (D12): ilk eşleşen kural uygulanır.
  export const ROUTES_MAX = 20;
  export const ROUTE_MATCH_MAX = 20;

  export type RouteCond = { k: string; v: string };
  export type RouteRow = { uid: number; match: RouteCond[]; severity: string; channels: number[]; drop: boolean };

  let seq = 0;
  export function newRoute(): RouteRow {
    return { uid: ++seq, match: [{ k: '', v: '' }], severity: '', channels: [], drop: false };
  }

  export function routesFromConfig(c: Record<string, unknown>): RouteRow[] {
    const raw = Array.isArray(c.routes) ? (c.routes as Record<string, unknown>[]) : [];
    return raw.map((r) => {
      const m = r.match && typeof r.match === 'object' ? (r.match as Record<string, unknown>) : {};
      return {
        uid: ++seq,
        match: Object.entries(m).map(([k, v]) => ({ k, v: String(v ?? '') })),
        severity: typeof r.severity === 'string' ? r.severity : '',
        channels: Array.isArray(r.channels) ? (r.channels as unknown[]).map(Number).filter((n) => n > 0) : [],
        drop: !!r.drop,
      };
    });
  }

  // Boş koşul satırları atlanır; koşulsuz kural her uyarıya uyar.
  export function routesToConfig(rows: RouteRow[]): Record<string, unknown>[] {
    return rows.map((r) => {
      const match: Record<string, string> = {};
      for (const c of r.match) if (c.k.trim()) match[c.k.trim()] = c.v.trim();
      const sev = r.severity.trim().toLowerCase();
      return {
        ...(Object.keys(match).length ? { match } : {}),
        ...(r.drop ? { drop: true } : {}),
        ...(!r.drop && sev ? { severity: sev } : {}),
        ...(!r.drop && r.channels.length ? { channels: r.channels } : {}),
      };
    });
  }

  // İstemci doğrulaması: ilk hata iletisi ya da null (sunucu da aynısını yapar).
  export function routesError(rows: RouteRow[]): string | null {
    for (let i = 0; i < rows.length; i++) {
      const n = i + 1;
      const seen = new Set<string>();
      for (const c of rows[i].match) {
        const k = c.k.trim();
        if (!k) {
          if (c.v.trim()) return t('monitors.routes.v.emptyKey', { n });
          continue;
        }
        if (seen.has(k)) return t('monitors.routes.v.dupKey', { n, k });
        seen.add(k);
        const v = c.v.trim();
        if (v.startsWith('~')) {
          try {
            new RegExp('^(?:' + v.slice(1) + ')$');
          } catch {
            return t('monitors.routes.v.regex', { n, k });
          }
        }
      }
    }
    return null;
  }
</script>

<script lang="ts">
  import Icon from './Icon.svelte';
  import type { NotificationChannel } from '../lib/api';

  let { routes = $bindable(), channels }: { routes: RouteRow[]; channels: NotificationChannel[] } = $props();

  function move(i: number, d: number) {
    const a = routes.slice();
    [a[i], a[i + d]] = [a[i + d], a[i]];
    routes = a;
  }
  function remove(i: number) {
    routes = routes.filter((_, j) => j !== i);
  }
  function add() {
    routes = [...routes, newRoute()];
  }
  function toggleCh(r: RouteRow, id: number, on: boolean) {
    r.channels = on ? [...r.channels, id] : r.channels.filter((x) => x !== id);
  }
</script>

<div class="routes">
  <p class="help nomargin">{t('monitors.routes.about')}</p>

  {#if routes.length}
    <ol class="list">
      {#each routes as r, i (r.uid)}
        <li class="card rule">
          <div class="head">
            <span class="num" aria-hidden="true">{i + 1}</span>
            <span class="title">{t('monitors.routes.ruleN', { n: i + 1 })}</span>
            <div class="tools">
              <button type="button" class="btn icon sm" aria-label={t('monitors.steps.up')} disabled={i === 0} onclick={() => move(i, -1)}
                ><Icon name="arrow-up" size={15} /></button
              >
              <button
                type="button"
                class="btn icon sm"
                aria-label={t('monitors.steps.down')}
                disabled={i === routes.length - 1}
                onclick={() => move(i, 1)}><Icon name="arrow-down" size={15} /></button
              >
              <button type="button" class="btn icon sm" aria-label={t('monitors.routes.remove')} onclick={() => remove(i)}
                ><Icon name="trash" size={15} /></button
              >
            </div>
          </div>

          <div class="sect">
            <span class="lbl">{t('monitors.routes.when')}</span>
            <ul class="conds">
              {#each r.match as c, j (j)}
                <li class="cond">
                  <input
                    class="input mono"
                    maxlength="128"
                    autocapitalize="none"
                    spellcheck="false"
                    bind:value={c.k}
                    placeholder="team"
                    aria-label={t('monitors.routes.label')}
                  />
                  <span class="eq" aria-hidden="true">=</span>
                  <input
                    class="input mono"
                    maxlength="512"
                    autocapitalize="none"
                    spellcheck="false"
                    bind:value={c.v}
                    placeholder="db  ~db-.*"
                    aria-label={t('monitors.routes.value')}
                  />
                  <button
                    type="button"
                    class="btn icon sm"
                    aria-label={t('monitors.routes.removeCond')}
                    onclick={() => (r.match = r.match.filter((_, x) => x !== j))}><Icon name="x" size={15} /></button
                  >
                </li>
              {/each}
            </ul>
            {#if !r.match.some((c) => c.k.trim())}<span class="help">{t('monitors.routes.matchAll')}</span>{/if}
            <button
              type="button"
              class="btn sm add"
              disabled={r.match.length >= ROUTE_MATCH_MAX}
              onclick={() => (r.match = [...r.match, { k: '', v: '' }])}><Icon name="plus" size={14} /> {t('monitors.routes.addCond')}</button
            >
          </div>

          <div class="sect">
            <span class="lbl">{t('monitors.routes.then')}</span>
            <label class="check">
              <input type="checkbox" bind:checked={r.drop} />
              <span>{t('monitors.routes.drop')}<small>{t('monitors.routes.dropHelp')}</small></span>
            </label>
            {#if !r.drop}
              <div class="field sev">
                <label for="rt-sev-{r.uid}">{t('monitors.routes.severity')}</label>
                <input id="rt-sev-{r.uid}" class="input mono" maxlength="64" bind:value={r.severity} placeholder="warning" />
                <span class="help">{t('monitors.routes.severityHelp')}</span>
              </div>
              <div class="field">
                <span class="flabel">{t('monitors.routes.channels')}</span>
                {#if channels.length}
                  <div class="chs">
                    {#each channels as ch (ch.id)}
                      <label class="check ch">
                        <input
                          type="checkbox"
                          checked={r.channels.includes(ch.id)}
                          onchange={(e) => toggleCh(r, ch.id, (e.currentTarget as HTMLInputElement).checked)}
                        />
                        <span>{ch.name}</span>
                      </label>
                    {/each}
                  </div>
                {/if}
                <span class="help">{t('monitors.routes.channelsHelp')}</span>
              </div>
            {/if}
          </div>
        </li>
      {/each}
    </ol>
  {/if}

  <button type="button" class="btn add" disabled={routes.length >= ROUTES_MAX} onclick={add}
    ><Icon name="plus" size={15} /> {t('monitors.routes.add')}</button
  >
  {#if routes.length >= ROUTES_MAX}<span class="help">{t('monitors.routes.max', { n: ROUTES_MAX })}</span>{/if}
</div>

<style>
  .routes {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .list,
  .conds {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
  }
  .list {
    gap: 12px;
  }
  .conds {
    gap: 8px;
  }
  .rule {
    display: flex;
    flex-direction: column;
    gap: 14px;
    padding: 14px;
  }
  .head {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .num {
    flex: none;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    font-size: 13px;
    font-weight: 600;
    background: var(--card-2);
    color: var(--text-2);
  }
  .title {
    flex: 1;
    min-width: 0;
    font-weight: 600;
  }
  .tools {
    display: flex;
    gap: 4px;
    flex: none;
  }
  .sect {
    display: flex;
    flex-direction: column;
    gap: 8px;
    border-top: 1px solid var(--border);
    padding-top: 12px;
  }
  .lbl,
  .flabel {
    font-size: 13px;
    font-weight: 600;
    color: var(--text-2);
  }
  .cond {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto minmax(0, 2fr) auto;
    gap: 8px;
    align-items: center;
  }
  .eq {
    color: var(--text-2);
  }
  .add {
    align-self: flex-start;
  }
  .sev {
    max-width: 280px;
  }
  .chs {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 16px;
  }
  @media (max-width: 640px) {
    .cond {
      grid-template-columns: minmax(0, 1fr) minmax(0, 1.4fr) auto;
    }
    .eq {
      display: none;
    }
    .sev {
      max-width: none;
    }
    .tools :global(.btn),
    .cond :global(.btn) {
      min-width: 40px;
      min-height: 40px;
    }
  }
</style>

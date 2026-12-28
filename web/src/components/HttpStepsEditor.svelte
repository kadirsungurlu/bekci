<script lang="ts">
  // Çok adımlı HTTP düzenleyicisi (ÜRÜN-15d, tasarım D13): adım kartları, doğrulama,
  // değişken çekme, gizli değerler ve yer tutucu ipucu.
  import { tick } from 'svelte';
  import Icon from './Icon.svelte';
  import { MASK } from '../lib/api';
  import { JSON_OPS } from '../lib/monitorTypes';
  import { t } from '../lib/i18n';
  import {
    STEPS_MAX,
    STEP_EXTRACT_MAX,
    STEP_SECRETS_MAX,
    availableVars,
    copyStep,
    newSecret,
    newStep,
    type StepsModel,
  } from '../lib/httpSteps';

  let { model = $bindable() }: { model: StepsModel } = $props();

  const METHODS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS'];
  type PhKey = 'url' | 'headers' | 'body';
  let focus = $state<{ i: number; key: PhKey }>({ i: 0, key: 'url' });

  function move(i: number, d: number) {
    const j = i + d;
    if (j < 0 || j >= model.steps.length) return;
    const a = model.steps.slice();
    [a[i], a[j]] = [a[j], a[i]];
    model.steps = a;
  }
  function dup(i: number) {
    if (model.steps.length >= STEPS_MAX) return;
    const c = copyStep(model.steps[i]);
    c.name = c.name ? `${c.name} 2`.slice(0, 40) : '';
    model.steps = [...model.steps.slice(0, i + 1), c, ...model.steps.slice(i + 1)];
  }
  function remove(i: number) {
    model.steps = model.steps.filter((_, k) => k !== i);
  }
  async function add() {
    if (model.steps.length >= STEPS_MAX) return;
    model.steps = [...model.steps, newStep(model.steps.length)];
    await tick();
    document.getElementById(`hs-url-${model.steps.length - 1}`)?.focus();
  }

  /** Yer tutucuyu son odaklanan alana imleç konumunda ekler. */
  async function insert(i: number, v: string) {
    const key = focus.i === i ? focus.key : 'url';
    const el = document.getElementById(`hs-${key}-${i}`) as HTMLInputElement | HTMLTextAreaElement | null;
    const st = model.steps[i];
    const cur = st[key] === MASK ? '' : st[key];
    const ph = `{{${v}}}`;
    const at = el && el.selectionStart !== null && st[key] !== MASK ? el.selectionStart : cur.length;
    const end = el && el.selectionEnd !== null && st[key] !== MASK ? el.selectionEnd : at;
    st[key] = cur.slice(0, at) + ph + cur.slice(end);
    await tick();
    if (el) {
      el.focus();
      el.setSelectionRange(at + ph.length, at + ph.length);
    }
  }
</script>

<div class="steps">
  <p class="about text-2 small">{t('monitors.steps.about')}</p>

  <ol class="list">
    {#each model.steps as st, i (st.uid)}
      {const vars = $derived(availableVars(model, i))}
      <li class="card step">
        <div class="head">
          <span class="num" aria-hidden="true">{i + 1}</span>
          <input
            id="hs-name-{i}"
            class="input name"
            maxlength="40"
            bind:value={st.name}
            aria-label={t('monitors.steps.name')}
            placeholder={t('monitors.steps.stepN', { n: i + 1 })}
          />
          <div class="tools">
            <button type="button" class="btn icon sm" aria-label={t('monitors.steps.up')} disabled={i === 0} onclick={() => move(i, -1)}
              ><Icon name="arrow-up" size={15} /></button
            >
            <button
              type="button"
              class="btn icon sm"
              aria-label={t('monitors.steps.down')}
              disabled={i === model.steps.length - 1}
              onclick={() => move(i, 1)}><Icon name="arrow-down" size={15} /></button
            >
            <button
              type="button"
              class="btn icon sm"
              aria-label={t('monitors.steps.copy')}
              disabled={model.steps.length >= STEPS_MAX}
              onclick={() => dup(i)}><Icon name="copy" size={15} /></button
            >
            <button
              type="button"
              class="btn icon sm"
              aria-label={t('monitors.steps.remove')}
              disabled={model.steps.length === 1}
              onclick={() => remove(i)}><Icon name="trash" size={15} /></button
            >
          </div>
        </div>

        <div class="req">
          <div class="field">
            <label for="hs-m-{i}">{t('monitors.form.method')}</label>
            <select id="hs-m-{i}" class="input" bind:value={st.method}>
              {#each METHODS as m (m)}<option value={m}>{m}</option>{/each}
            </select>
          </div>
          <div class="field">
            <label for="hs-url-{i}">{t('monitors.form.url')}</label>
            <input
              id="hs-url-{i}"
              class="input mono"
              inputmode="url"
              autocapitalize="none"
              spellcheck="false"
              bind:value={st.url}
              onfocus={() => (focus = { i, key: 'url' })}
              placeholder="https://api.ornek.com/login"
            />
          </div>
        </div>

        <div class="field">
          <label for="hs-headers-{i}">{t('monitors.form.headers')}</label>
          <textarea
            id="hs-headers-{i}"
            class="input mono"
            rows="2"
            spellcheck="false"
            bind:value={st.headers}
            onfocus={() => (focus = { i, key: 'headers' })}
            placeholder={'Authorization: Bearer {{token}}'}
          ></textarea>
        </div>
        {#if st.method !== 'GET' && st.method !== 'HEAD'}
          <div class="field">
            <label for="hs-body-{i}">{t('monitors.form.body')}</label>
            <textarea
              id="hs-body-{i}"
              class="input mono"
              rows="3"
              spellcheck="false"
              bind:value={st.body}
              onfocus={() => (focus = { i, key: 'body' })}
              placeholder={'{"user":"izleme","pass":"{{secret.parola}}"}'}
            ></textarea>
          </div>
        {/if}
        {#if st.headers === MASK || st.body === MASK}
          <span class="help">{t('monitors.steps.maskedHelp')}</span>
        {/if}

        <div class="vars">
          <span class="text-2 small">{t('monitors.steps.varsLabel')}</span>
          {#if vars.length}
            {#each vars as v (v)}
              <button type="button" class="var mono" title={t('monitors.steps.insert')} onclick={() => insert(i, v)}>{`{{${v}}}`}</button>
            {/each}
          {:else}
            <span class="text-2 small">{t(i === 0 ? 'monitors.steps.varsFirst' : 'monitors.steps.varsNone')}</span>
          {/if}
        </div>

        <details class="sub acc">
          <summary>{t('monitors.steps.checks')}</summary>
          <div class="grid-2">
            <div class="field">
              <label for="hs-codes-{i}">{t('monitors.form.codes')}</label>
              <input id="hs-codes-{i}" class="input mono" bind:value={st.codes} placeholder="200-299" />
            </div>
            <div class="field">
              <label for="hs-mx-{i}">{t('monitors.form.maxMs')}</label>
              <input id="hs-mx-{i}" class="input" type="number" min="0" max="300000" step="100" bind:value={st.max_ms} placeholder="0" />
            </div>
          </div>
          <div class="field">
            <label for="hs-kw-{i}">{t('monitors.steps.keyword')}</label>
            <input id="hs-kw-{i}" class="input" bind:value={st.keyword} />
          </div>
          {#if st.keyword}
            <label class="check">
              <input type="checkbox" bind:checked={st.keyword_invert} />
              <span>{t('monitors.form.invert')}</span>
            </label>
          {/if}
          <div class="grid-3">
            <div class="field">
              <label for="hs-jp-{i}">{t('monitorTypes.f.mqtt.jsonPath')}</label>
              <input id="hs-jp-{i}" class="input mono" autocapitalize="none" spellcheck="false" bind:value={st.json_path} placeholder="data.status" />
            </div>
            {#if st.json_path.trim()}
              <div class="field">
                <label for="hs-jo-{i}">{t('monitorTypes.f.snmp.condition')}</label>
                <select id="hs-jo-{i}" class="input" bind:value={st.json_op}>
                  {#each JSON_OPS as o (o.v)}<option value={o.v}>{o.l}</option>{/each}
                </select>
              </div>
              {#if st.json_op !== 'exists'}
                <div class="field">
                  <label for="hs-je-{i}">{t('monitorTypes.f.expectedValue')}</label>
                  <input id="hs-je-{i}" class="input" bind:value={st.json_expected} placeholder="ok" />
                </div>
              {/if}
            {/if}
          </div>
        </details>

        <details class="sub acc" open={st.extract.length > 0}>
          <summary>{t('monitors.steps.extract')}{st.extract.length ? ` (${st.extract.length})` : ''}</summary>
          <span class="help">{t('monitors.steps.extractHelp')}</span>
          {#if st.extract.length}
            <ul class="rows">
              {#each st.extract as e, k (k)}
                <li class="row">
                  <input
                    id="hs-ev-{i}-{k}"
                    class="input mono"
                    autocapitalize="none"
                    spellcheck="false"
                    bind:value={e.var}
                    placeholder="token"
                    aria-label={t('monitors.steps.varName')}
                  />
                  <select class="input" bind:value={e.from} aria-label={t('monitors.steps.from')}>
                    <option value="json">{t('monitors.steps.fromJson')}</option>
                    <option value="header">{t('monitors.steps.fromHeader')}</option>
                    <option value="regex">{t('monitors.steps.fromRegex')}</option>
                  </select>
                  <input
                    id="hs-ep-{i}-{k}"
                    class="input mono"
                    autocapitalize="none"
                    spellcheck="false"
                    bind:value={e.path}
                    placeholder={e.from === 'json' ? 'data.token' : e.from === 'header' ? 'Location' : 'id=([0-9]+)'}
                    aria-label={t('monitors.steps.path')}
                  />
                  <button
                    type="button"
                    class="btn icon"
                    aria-label={t('monitors.steps.removeVar')}
                    onclick={() => (st.extract = st.extract.filter((_, x) => x !== k))}><Icon name="x" size={15} /></button
                  >
                </li>
              {/each}
            </ul>
          {/if}
          <button
            type="button"
            class="btn sm"
            disabled={st.extract.length >= STEP_EXTRACT_MAX}
            onclick={() => (st.extract = [...st.extract, { var: '', from: 'json', path: '' }])}
            ><Icon name="plus" size={14} /> {t('monitors.steps.addVar')}</button
          >
        </details>
      </li>
    {/each}
  </ol>

  <button type="button" class="btn add" disabled={model.steps.length >= STEPS_MAX} onclick={add}>
    <Icon name="plus" size={15} />
    {model.steps.length >= STEPS_MAX ? t('monitors.steps.maxReached', { n: STEPS_MAX }) : t('monitors.steps.add')}
  </button>

  <div class="divider"></div>
  <h3>{t('monitors.steps.secrets')}</h3>
  <span class="help">{t('monitors.steps.secretsHelp')}</span>
  {#if model.secrets.length}
    <ul class="rows">
      {#each model.secrets as r, j (r.uid)}
        <li class="row sec">
          <input
            id="hs-sn-{j}"
            class="input mono"
            autocapitalize="none"
            spellcheck="false"
            bind:value={r.name}
            placeholder="parola"
            aria-label={t('monitors.steps.secretName')}
          />
          <input
            id="hs-sv-{j}"
            class="input"
            type="password"
            autocomplete="new-password"
            bind:value={r.value}
            aria-label={t('monitors.steps.secretValue')}
          />
          <button
            type="button"
            class="btn icon"
            aria-label={t('monitors.steps.removeSecret')}
            onclick={() => (model.secrets = model.secrets.filter((x) => x.uid !== r.uid))}><Icon name="x" size={15} /></button
          >
        </li>
      {/each}
    </ul>
  {/if}
  <div>
    <button
      type="button"
      class="btn sm"
      disabled={model.secrets.length >= STEP_SECRETS_MAX}
      onclick={() => (model.secrets = [...model.secrets, newSecret()])}><Icon name="key" size={14} /> {t('monitors.steps.addSecret')}</button
    >
  </div>

  <div class="divider"></div>
  <h3>{t('monitors.steps.common')}</h3>
  <div class="grid-2">
    <div class="field">
      <label for="hs-rd">{t('monitors.form.maxRedirects')}</label>
      <input id="hs-rd" class="input" type="number" min="0" max="30" bind:value={model.max_redirects} />
    </div>
  </div>
  <label class="check">
    <input type="checkbox" bind:checked={model.ignore_tls} />
    <span>{t('monitors.form.ignoreTls')}</span>
  </label>
  <label class="check">
    <input type="checkbox" bind:checked={model.cert_expiry} />
    <span>{t('monitors.steps.certExpiry')}</span>
  </label>
</div>

<style>
  .steps {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .step {
    display: flex;
    flex-direction: column;
    gap: 12px;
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
  .name {
    flex: 1;
    min-width: 0;
    font-weight: 600;
  }
  .tools {
    display: flex;
    gap: 4px;
    flex: none;
  }
  .req {
    display: grid;
    grid-template-columns: 130px 1fr;
    gap: 12px;
  }
  .vars {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .var {
    font-size: 12px;
    padding: 3px 8px;
    border-radius: 6px;
    border: 1px solid var(--border);
    background: transparent;
    color: var(--text);
    cursor: pointer;
  }
  .var:hover {
    border-color: var(--border-strong);
  }
  .sub {
    border-top: 1px solid var(--border);
    padding-top: 10px;
  }
  .sub > summary {
    font-size: 14px;
  }
  .sub[open] {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .rows {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .row {
    display: grid;
    grid-template-columns: 1fr 150px 2fr auto;
    gap: 8px;
    align-items: center;
  }
  .row.sec {
    grid-template-columns: 1fr 2fr auto;
  }
  .add {
    align-self: flex-start;
  }
  h3 {
    margin: 0;
    font-size: 15px;
  }
  @media (max-width: 640px) {
    .req {
      grid-template-columns: 1fr;
    }
    .row {
      grid-template-columns: 1fr 1fr auto;
    }
    .row > :nth-child(3) {
      grid-column: 1 / -1;
      grid-row: 2;
    }
    .tools :global(.btn) {
      min-width: 36px;
      min-height: 36px;
    }
  }
</style>

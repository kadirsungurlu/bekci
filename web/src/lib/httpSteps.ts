// Çok adımlı HTTP (http_steps) form modeli: config <-> düzenleyici durumu ve doğrulama.
// Sınırlar sunucuyla aynı (internal/check/http_steps.go, docs/API-ADIMLI-TASARIM.md D1-D6).

import { t } from './i18n';

export const STEPS_MAX = 10;
export const STEP_NAME_MAX = 40;
export const STEP_EXTRACT_MAX = 10;
export const STEP_VARS_TOTAL_MAX = 20;
export const STEP_SECRETS_MAX = 10;
export const STEP_REGEX_MAX = 200;
export const VAR_RE = /^[a-z_][a-z0-9_]{0,31}$/;

export type ExtractFrom = 'json' | 'header' | 'regex';
export interface StepExtractRow {
  var: string;
  from: ExtractFrom;
  path: string;
}

export interface StepRow {
  /** Yalnız arayüz: {#each} anahtarı. */
  uid: number;
  name: string;
  method: string;
  url: string;
  headers: string;
  body: string;
  codes: string;
  keyword: string;
  keyword_invert: boolean;
  keyword_case: boolean;
  json_path: string;
  json_op: string;
  json_expected: string;
  max_ms: number | null;
  extract: StepExtractRow[];
  /** Arayüzde düzenlenmeyen alanlar (header_asserts) aynen geri gönderilir. */
  header_asserts: unknown[];
}

export interface SecretRow {
  uid: number;
  name: string;
  value: string;
}

export interface StepsModel {
  steps: StepRow[];
  secrets: SecretRow[];
  ignore_tls: boolean;
  max_redirects: number | null;
  cert_expiry: boolean;
}

let seq = 0;
const uid = () => ++seq;

export function newStep(n: number): StepRow {
  return {
    uid: uid(),
    name: '',
    method: 'GET',
    url: '',
    headers: '',
    body: '',
    codes: n === 0 ? '200-399' : '200-299',
    keyword: '',
    keyword_invert: false,
    keyword_case: false,
    json_path: '',
    json_op: '==',
    json_expected: '',
    max_ms: null,
    extract: [],
    header_asserts: [],
  };
}

export const copyStep = (s: StepRow): StepRow => ({
  ...s,
  uid: uid(),
  extract: s.extract.map((e) => ({ ...e })),
  header_asserts: [...s.header_asserts],
});

export const newSecret = (): SecretRow => ({ uid: uid(), name: '', value: '' });

const s = (o: Record<string, unknown>, k: string, d = '') => (typeof o[k] === 'string' ? (o[k] as string) : d);

export function stepsFromConfig(c: Record<string, unknown>): StepsModel {
  const raw = Array.isArray(c.steps) ? (c.steps as Record<string, unknown>[]) : [];
  const steps = raw.map((o, i): StepRow => {
    const codes = Array.isArray(o.accepted_codes) ? (o.accepted_codes as string[]).join(', ') : '';
    return {
      ...newStep(i),
      name: s(o, 'name'),
      method: s(o, 'method', 'GET') || 'GET',
      url: s(o, 'url'),
      headers: s(o, 'headers'),
      body: s(o, 'body'),
      codes,
      keyword: s(o, 'keyword'),
      keyword_invert: o.keyword_invert === true,
      keyword_case: o.keyword_case === true,
      json_path: s(o, 'json_path'),
      json_op: s(o, 'json_op', '==') || '==',
      json_expected: s(o, 'json_expected'),
      max_ms: typeof o.max_ms === 'number' && o.max_ms > 0 ? o.max_ms : null,
      extract: Array.isArray(o.extract)
        ? (o.extract as Record<string, unknown>[]).map((e) => ({
            var: s(e, 'var'),
            from: (['json', 'header', 'regex'].includes(s(e, 'from')) ? s(e, 'from') : 'json') as ExtractFrom,
            path: s(e, 'path'),
          }))
        : [],
      header_asserts: Array.isArray(o.header_asserts) ? (o.header_asserts as unknown[]) : [],
    };
  });
  const sec = c.secrets && typeof c.secrets === 'object' ? (c.secrets as Record<string, unknown>) : {};
  return {
    steps: steps.length ? steps : [newStep(0)],
    secrets: Object.keys(sec)
      .sort()
      .map((k) => ({ uid: uid(), name: k, value: typeof sec[k] === 'string' ? (sec[k] as string) : '' })),
    ignore_tls: c.ignore_tls === true,
    max_redirects: typeof c.max_redirects === 'number' ? c.max_redirects : 10,
    cert_expiry: c.cert_expiry !== false,
  };
}

const parseCodes = (v: string) =>
  v
    .split(/[\s,]+/)
    .map((x) => x.trim())
    .filter(Boolean);

export function stepsToConfig(m: StepsModel): Record<string, unknown> {
  const secrets: Record<string, string> = {};
  for (const r of m.secrets) if (r.name.trim()) secrets[r.name.trim()] = r.value;
  return {
    steps: m.steps.map((st) => {
      const json = !!st.json_path.trim();
      return {
        name: st.name.trim(),
        method: st.method,
        url: st.url.trim(),
        headers: st.headers,
        body: st.method === 'GET' || st.method === 'HEAD' ? '' : st.body,
        accepted_codes: parseCodes(st.codes).length ? parseCodes(st.codes) : ['200-299'],
        keyword: st.keyword,
        keyword_invert: st.keyword ? st.keyword_invert : false,
        keyword_case: st.keyword ? st.keyword_case : false,
        json_path: st.json_path.trim(),
        json_op: json ? st.json_op : '',
        json_expected: json && st.json_op !== 'exists' ? st.json_expected : '',
        header_asserts: st.header_asserts,
        max_ms: st.max_ms ?? 0,
        extract: st.extract
          .filter((e) => e.var.trim() || e.path.trim())
          .map((e) => ({ var: e.var.trim(), from: e.from, path: e.path.trim() })),
      };
    }),
    secrets,
    ignore_tls: m.ignore_tls,
    max_redirects: m.max_redirects ?? 10,
    cert_expiry: m.cert_expiry,
  };
}

/** i adımında kullanılabilir yer tutucular: önceki adımların değişkenleri + secret.*. */
export function availableVars(m: StepsModel, i: number): string[] {
  const out: string[] = [];
  for (const st of m.steps.slice(0, i)) for (const e of st.extract) if (VAR_RE.test(e.var.trim())) out.push(e.var.trim());
  for (const r of m.secrets) if (VAR_RE.test(r.name.trim())) out.push(`secret.${r.name.trim()}`);
  return [...new Set(out)];
}

const PH_RE = /\{\{\s*(raw:)?([a-z0-9_.]+)\s*\}\}/gi;
const CODE_RE = /^([1-5]\d\d)(-([1-5]\d\d))?$/;

/** Formdaki ilk hata; alan kimliği düzenleyicideki input id'si ile aynı (hs-<alan>-<i>). */
export function stepsError(m: StepsModel): { msg: string; field?: string } | null {
  if (!m.steps.length) return { msg: t('monitors.steps.v.none') };
  if (m.steps.length > STEPS_MAX) return { msg: t('monitors.steps.v.tooMany', { n: STEPS_MAX }) };
  const secretNames = new Set<string>();
  for (const [j, r] of m.secrets.entries()) {
    const n = r.name.trim();
    if (!n && !r.value) continue;
    if (!VAR_RE.test(n)) return { msg: t('monitors.steps.v.secretName'), field: `hs-sn-${j}` };
    if (secretNames.has(n)) return { msg: t('monitors.steps.v.secretDup', { name: n }), field: `hs-sn-${j}` };
    if (!r.value) return { msg: t('monitors.steps.v.secretValue', { name: n }), field: `hs-sv-${j}` };
    secretNames.add(n);
  }
  if (secretNames.size > STEP_SECRETS_MAX) return { msg: t('monitors.steps.v.secretsMax', { n: STEP_SECRETS_MAX }) };
  const names = new Set<string>();
  let total = 0;
  for (const [i, st] of m.steps.entries()) {
    const label = st.name.trim() || t('monitors.steps.stepN', { n: i + 1 });
    if (st.name.trim().length > STEP_NAME_MAX) return { msg: t('monitors.steps.v.nameLong', { n: STEP_NAME_MAX }), field: `hs-name-${i}` };
    if (names.has(label)) return { msg: t('monitors.steps.v.nameDup', { name: label }), field: `hs-name-${i}` };
    names.add(label);
    const u = st.url.trim();
    if (!/^(https?:\/\/[^\s/]+|\{\{)/i.test(u)) return { msg: t('monitors.steps.v.url', { step: label }), field: `hs-url-${i}` };
    const bad = parseCodes(st.codes).find((c) => !CODE_RE.test(c));
    if (bad) return { msg: t('monitors.steps.v.code', { step: label, code: bad }), field: `hs-codes-${i}` };
    if (st.max_ms !== null && (st.max_ms < 0 || st.max_ms > 300000)) return { msg: t('monitors.steps.v.maxMs', { step: label }), field: `hs-mx-${i}` };
    if (st.method === 'HEAD' && (st.keyword || st.json_path.trim())) return { msg: t('monitors.steps.v.headBody', { step: label }), field: `hs-kw-${i}` };
    // Yer tutucular yalnız önceki adımların değişkenleri ve secret.* olabilir (D5).
    const ok = new Set(availableVars(m, i));
    for (const [k, v] of [['url', st.url], ['headers', st.headers], ['body', st.body]] as const) {
      for (const mt of v.matchAll(PH_RE)) {
        if (!ok.has(mt[2])) return { msg: t('monitors.steps.v.unknownVar', { step: label, name: mt[2] }), field: `hs-${k}-${i}` };
      }
    }
    const rows = st.extract.filter((e) => e.var.trim() || e.path.trim());
    if (rows.length > STEP_EXTRACT_MAX) return { msg: t('monitors.steps.v.extractMax', { step: label, n: STEP_EXTRACT_MAX }) };
    for (const [k, e] of st.extract.entries()) {
      if (!e.var.trim() && !e.path.trim()) continue;
      if (!VAR_RE.test(e.var.trim())) return { msg: t('monitors.steps.v.varName', { step: label }), field: `hs-ev-${i}-${k}` };
      if (!e.path.trim()) return { msg: t('monitors.steps.v.varPath', { step: label, name: e.var.trim() }), field: `hs-ep-${i}-${k}` };
      if (e.from === 'regex') {
        if (e.path.length > STEP_REGEX_MAX) return { msg: t('monitors.steps.v.regexLong', { n: STEP_REGEX_MAX }), field: `hs-ep-${i}-${k}` };
        try {
          new RegExp(e.path);
        } catch {
          return { msg: t('monitors.steps.v.regexBad', { step: label }), field: `hs-ep-${i}-${k}` };
        }
      }
    }
    total += rows.length;
  }
  if (total > STEP_VARS_TOTAL_MAX) return { msg: t('monitors.steps.v.varsTotal', { n: STEP_VARS_TOTAL_MAX }) };
  if (m.max_redirects !== null && (m.max_redirects < 0 || m.max_redirects > 30)) return { msg: t('monitors.form.v.redirectsRange'), field: 'hs-rd' };
  return null;
}

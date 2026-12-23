// Monitör tipi seçicisi: arama puanı, son kullanılanlar, sık kullanılanlar.
// 300'den çok tipte aranabilir ve klavyeyle seçilebilir liste için saf yardımcılar.
import { MONITOR_TYPES, CATEGORY_LABELS, typeDef, type MonitorTypeDef } from './monitorTypes';
import { tIn, type TKey } from './i18n';
import { lower } from './format';

/** Türkçe ı/İ ve aksanlar aramada fark etmesin: "Şifre" ~ "sifre". */
export function fold(s: string): string {
  return lower(s)
    .replace(/ı/g, 'i')
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '');
}

type Hay = { label: string; short: string; rest: string };
const hayCache = new Map<string, Hay>();

function both(key: string): string {
  const k = key as TKey;
  const tr = tIn('tr', k);
  const en = tIn('en', k);
  return tr === key ? '' : tr === en ? tr : `${tr} ${en}`;
}

/** Arama metni: geçerli ad + iki dildeki ad (eş ad), kısa ad, anahtar, açıklama, anahtar sözcükler. */
function hay(d: MonitorTypeDef, experimentalWord: string): Hay {
  const c = hayCache.get(d.key);
  if (c) return c;
  const h: Hay = {
    label: fold(`${d.label} ${both(`monitorTypes.types.${d.key}.label`)}`),
    short: fold(`${d.badge} ${d.key} ${d.key.replace(/_/g, ' ')}`),
    rest: fold(
      `${d.desc} ${both(`monitorTypes.types.${d.key}.desc`)} ${d.keywords ?? ''} ${CATEGORY_LABELS[d.category]} ${both(`monitorTypes.categories.${d.category}`)} ${experimentalWord}`,
    ),
  };
  hayCache.set(d.key, h);
  return h;
}

const wordStart = (s: string, w: string) => s.startsWith(w) || s.includes(` ${w}`) || s.includes(`(${w}`);

/** Sorgu puanı; 0 = eşleşmez. Her sözcük bir yerde geçmeli; ad eşleşmesi açıklamadan önce gelir. */
export function typeScore(d: MonitorTypeDef, query: string, experimentalWord = ''): number {
  const words = fold(query).split(/\s+/).filter(Boolean);
  if (!words.length) return 1;
  const h = hay(d, experimentalWord);
  const full = words.join(' ');
  let score = 0;
  if (h.label === full || h.short.split(' ').includes(full)) score += 1000;
  else if (h.label.startsWith(full)) score += 500;
  for (const w of words) {
    if (wordStart(h.label, w)) score += 100;
    else if (wordStart(h.short, w)) score += 80;
    else if (h.label.includes(w) || h.short.includes(w)) score += 50;
    else if (wordStart(h.rest, w)) score += 20;
    else if (h.rest.includes(w)) score += 5;
    else return 0;
  }
  return score;
}

/** Sorguya uyan tipler, en iyi eşleşme önce (eşitlikte listedeki sıra). */
export function searchTypes(query: string, experimental: Set<string>, experimentalWord: string): MonitorTypeDef[] {
  return MONITOR_TYPES.map((d, i) => ({ d, i, s: typeScore(d, query, experimental.has(d.key) ? experimentalWord : '') }))
    .filter((x) => x.s > 0)
    .sort((a, b) => b.s - a.s || a.i - b.i)
    .map((x) => x.d);
}

const RECENT_KEY = 'uptime.types.recent';
const RECENT_MAX = 6;

export function loadRecent(): string[] {
  try {
    const v = JSON.parse(localStorage.getItem(RECENT_KEY) ?? '[]');
    return Array.isArray(v) ? v.filter((k) => typeof k === 'string' && typeDef(k)).slice(0, RECENT_MAX) : [];
  } catch {
    return [];
  }
}

export function pushRecent(key: string): string[] {
  const next = [key, ...loadRecent().filter((k) => k !== key)].slice(0, RECENT_MAX);
  try {
    localStorage.setItem(RECENT_KEY, JSON.stringify(next));
  } catch {
    /* gizli kip: yok say */
  }
  return next;
}

/** Bu panelde en çok kullanılan tipler; az monitör varsa yaygın tiplerle tamamlanır. */
export const COMMON_TYPES = ['http', 'keyword', 'ping', 'tcp', 'dns', 'tlscert', 'push', 'docker', 'postgres', 'mysql', 'redis'];

export function popularTypes(used: { type: string }[], n = 6, exclude: string[] = []): MonitorTypeDef[] {
  const count = new Map<string, number>();
  for (const m of used) count.set(m.type, (count.get(m.type) ?? 0) + 1);
  const byUse = [...count.entries()].sort((a, b) => b[1] - a[1]).map(([k]) => k);
  const out: MonitorTypeDef[] = [];
  for (const k of [...byUse, ...COMMON_TYPES]) {
    if (out.length >= n) break;
    const d = typeDef(k);
    if (d && !exclude.includes(k) && !out.includes(d)) out.push(d);
  }
  return out;
}

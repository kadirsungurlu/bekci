// Mobil cihazlar uçtan uca: mobil giriş (belirteç), Ayarlar > Hesap listesi,
// ana ekran ucu, izin dışı uç 403 (mobile_scope), arayüzden iptal sonrası 401;
// 390 px taşma denetimi.
// Çalışan bir panele karşı:  BASE=http://127.0.0.1:8080 node mobil.mjs
// SHOTS=<klasör> verilirse 1920 ve 390 görüntüleri kaydedilir.
import { chromium } from 'playwright';
import { mkdirSync } from 'node:fs';

const BASE = process.env.BASE || 'http://127.0.0.1:8080';
const SHOTS = process.env.SHOTS || '';
const USER = 'e2e';
const PASS = 'e2e-parola-12345';
const H = { 'Content-Type': 'application/json', 'X-Uptime': '1' };
const DEV = 'Test iPhone ' + Date.now();

function fail(msg) {
  console.error('HATA:', msg);
  process.exit(1);
}

const browser = await chromium.launch();
try {
  const ctx = await browser.newContext({ viewport: { width: 1920, height: 1080 } });
  const rq = ctx.request;
  await rq.post(BASE + '/api/auth/setup', { data: { username: USER, password: PASS }, headers: H });
  const login = await rq.post(BASE + '/api/auth/login', { data: { username: USER, password: PASS }, headers: H });
  if (!login.ok()) fail('giriş: ' + login.status());
  if (SHOTS) mkdirSync(SHOTS, { recursive: true });
  const shot = async (p, ad) => {
    if (SHOTS) await p.screenshot({ path: `${SHOTS}/${ad}.jpg`, type: 'jpeg', quality: 60 });
  };

  const page = await ctx.newPage();
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));

  // Cihaz yokken boş durum.
  await page.goto(BASE + '/#/settings');
  const card = page.locator('.card', { has: page.getByRole('heading', { name: /Mobil cihazlar|Mobile devices/ }) });
  await card.waitFor();
  if (!(await card.locator('.es').count()) && !(await card.getByText(DEV).count())) {
    await card.locator('.es').waitFor();
  }
  await shot(page, 'bos-1920');

  // Çerezsiz istemci: mobil giriş.
  const k = await browser.newContext();
  const info = await k.request.get(BASE + '/api/mobile/info');
  if (info.status() !== 200 || (await info.json()).app !== 'bekci') fail('info');
  const bad = await k.request.post(BASE + '/api/mobile/login', { data: { username: USER, password: 'yanlis-parola' } });
  if (bad.status() !== 401) fail('yanlış parola: ' + bad.status());
  const ok = await k.request.post(BASE + '/api/mobile/login', {
    data: { username: USER, password: PASS, device_name: DEV, platform: 'ios', app_version: '1.0.0', locale: 'tr', access: 'manage' },
  });
  if (ok.status() !== 200) fail('mobil giriş: ' + ok.status());
  const { token } = await ok.json();
  if (!token || !token.startsWith('ubm_')) fail('belirteç biçimi');
  const bearer = { Authorization: 'Bearer ' + token };

  const home = await k.request.get(BASE + '/api/mobile/home', { headers: bearer });
  if (home.status() !== 200) fail('home: ' + home.status());
  const hb = await home.json();
  for (const key of ['summary', 'open_incidents', 'problem_monitors', 'problem_servers', 'maintenance']) {
    if (!(key in hb)) fail('home alanı yok: ' + key);
  }
  // Yönetim düzeyi: yönetim uçları açık (rol yönetici), panelde kalanlar 403 mobile_scope.
  for (const u of ['/api/users', '/api/settings', '/api/audit']) {
    const r = await k.request.get(BASE + u, { headers: bearer });
    if (r.status() !== 200) fail(`${u}: ${r.status()} (yönetim düzeyinde 200 beklenirdi)`);
  }
  for (const u of ['/api/api-keys', '/api/export']) {
    const r = await k.request.get(BASE + u, { headers: bearer });
    if (r.status() !== 403 || (await r.json()).code !== 'mobile_scope') fail(`${u}: ${r.status()} (403 mobile_scope beklenirdi)`);
  }

  // Liste: cihaz görünür; belirteç sızmaz.
  await page.reload();
  const row = page.locator('li', { hasText: DEV });
  await row.waitFor();
  const text = await row.textContent();
  if (text.includes(token)) fail('belirteç listede göründü');
  const lvl = row.getByTestId('mobile-access');
  if (!/Yönetim|Manage/.test(await lvl.textContent())) fail('düzey sütunu: ' + (await lvl.textContent()));
  await shot(page, 'liste-1920');

  const audit = await (await rq.get(BASE + '/api/audit?limit=20')).json();
  const items = Array.isArray(audit) ? audit : audit.items || [];
  if (!items.some((a) => a.action === 'mobile_device.login' && a.target_name === DEV)) fail('işlem kaydı yok');

  // Dar ekran: yatay taşma yok, iptal düğmesi >= 44 px.
  await page.setViewportSize({ width: 390, height: 844 });
  await page.reload();
  await row.waitFor();
  await row.scrollIntoViewIfNeeded();
  const over = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
  if (over > 1) fail('390 px yatay taşma: ' + over);
  const btn = row.locator('button.icon');
  const box = await btn.boundingBox();
  if (!box || box.width < 44 || box.height < 44) fail('iptal düğmesi küçük: ' + JSON.stringify(box));
  const mb = await row.getByTestId('mobile-manage-off').boundingBox();
  if (!mb || mb.height < 44) fail('yönetimi kapat düğmesi küçük: ' + JSON.stringify(mb));
  await shot(page, 'liste-390');

  // Yönetimi kapat: arayüzden; düzey Müdahale, yönetim ucu 403 mobile_manage_off.
  await row.getByTestId('mobile-manage-off').click();
  await page.locator('dialog[open] .box button').last().click();
  await row.getByTestId('mobile-manage-off').waitFor({ state: 'detached' });
  if (!/Müdahale|Respond/.test(await lvl.textContent())) fail('kapatma sonrası düzey: ' + (await lvl.textContent()));
  const off = await k.request.get(BASE + '/api/users', { headers: bearer });
  if (off.status() !== 403 || (await off.json()).code !== 'mobile_manage_off') fail('kapatma sonrası /api/users: ' + off.status());

  // İptal: arayüzden; sonra belirteç 401, satır kaybolur.
  await btn.click();
  await page.locator('dialog[open] .box button.danger').click();
  await row.waitFor({ state: 'detached' });
  const gone = await k.request.get(BASE + '/api/mobile/home', { headers: bearer });
  if (gone.status() !== 401) fail('iptal sonrası: ' + gone.status());
  if (errors.length) fail('sayfa hatası: ' + errors.join(' | '));
  console.log('mobil e2e tamam');
} finally {
  await browser.close();
}

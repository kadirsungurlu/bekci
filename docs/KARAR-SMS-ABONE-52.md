# ÜRÜN-52 karar notu: durum sayfası SMS abonesi

Durum: KARAR NOTU (2026-12-17). Kod yok. Kaynak: docs/URUN-BOSLUK-2026-12.md 4. tur #52 (Statuspage SMS aboneliği).

## Ne isteniyor
Durum sayfası ziyaretçisi telefon numarasıyla abone olur; kesinti, düzelme, bakım ve duyuru kısa mesajla gelir.

## Bugün olan (kanıt: grep, gelistirme fe795a6)
- Abone yolları: e-posta (`api/subscribers.go`, çift onay, IP 5/15 dk, `subscribers_notify.go` 60 sn birleştirme, abone başına saatte 6,
  grup seçimi `sections`), webhook/Slack (`store/page_webhooks.go`, kind webhook|slack, yalnız editör ekler), RSS.
- SMS gönderen kanallar ZATEN var: `notify/kanal/netgsm.go` (klasik GET, usercode/password/msgheader, Türkçe karakter seçeneği)
  ve `notify/kanal/twilio.go` (Messages + Calls). Yani sağlayıcı istemcisi yazmak gerekmiyor; eksik olan abone kaydı ve dağıtım.
- Birleştirme/hız sınırı/grup süzgeci (`subEnqueue` -> `subFlush` -> `subItemsFor`) türden bağımsız; SMS bunun üstüne bir gönderici olarak eklenir.

## Risk (karar bunun için)
1. Maliyet: her SMS para; Twilio uluslararası 0,05-0,30 USD, NetGSM yurt içi paket. 1000 abone x 1 kesinti (aç + kapa) = 2000 SMS.
2. SMS pompalama (toll fraud): genel bir "numara gir, onay kodu gelsin" ucu, saldırganın pahalı yabancı numaralara binlerce kod
   göndertmesine açıktır. Twilio ve benzerleri bunu en yaygın kötüye kullanım olarak belgeliyor. Çift onay burada koruma değil, saldırının kendisi.
3. Mevzuat: Türkiye'de ticari elektronik iletide İYS kaydı gerekir; hizmet/bilgilendirme iletisi (kesinti bildirimi) için gerekip
   gerekmediğini BİLMİYORUM; ihtimal: bilgilendirme iletisi muaf, ama gönderici başlığı (msgheader) ve abone onayı kaydı saklanmalı.
   Kullanıcı/hukuk onayı gerekir. KVKK: telefon numarası kişisel veri, e-postadaki gibi çıkış yolu ve aydınlatma metni şart.

## Seçenekler
| | Yol | Artı | Eksi |
|---|---|---|---|
| A | Genel kayıt: ziyaretçi numara girer, SMS onay kodu (OTP) | Statuspage ile aynı deneyim | Pompalama yüzeyi; captcha + ülke izin listesi + günlük OTP tavanı + IP sınırı şart; captcha dış bağımlılık |
| B | Yalnız editör ekler: Aboneler kartında "SMS abonesi" (numara, ad, grup seçimi), CSV içe aktarma "consented" kalıbı | Genel uç YOK, pompalama yok; B2B kullanımda (müşterinin nöbetçileri, yöneticiler) asıl ihtiyaç bu | Ziyaretçi kendisi abone olamaz |
| C | Yapma; webhook abonesini SMS ağ geçidine yönlendirmeyi belgele | Kod yok | Kullanıcı kendi köprüsünü kurar; çoğu kişi kurmaz |

## Öneri
1. Önce B (2 parça, her biri 20-25 dk):
   - 52a Go: sayfa ayarı `sms_channel_id` (mevcut netgsm/twilio bildirim kanalını gösterir; başka tür 400), migration
     `page_sms_subscribers(id, page_id, phone E.164, name, sections, lang, created_by, created_at, last_at, last_error)`;
     uçlar `GET/POST/DELETE /api/status-pages/{id}/sms-subscribers` (editör, işlem kaydı, sayfa başına en çok 500);
     `subFlush` sonunda SMS: tek satır özet (GSM-7 160 karakter, Türkçe karakter kanal ayarına göre), kanalın `Send`'i
     `GSM/To` yalnız o numarayla ezilmiş kopya yapılandırmayla çağrılır; sayfa başına AYLIK SMS tavanı `sms_month_limit`
     (varsayılan 1000, dolunca gönderim durur + yöneticiye bir kez uyarı + işlem kaydı). Testler sahte kanal ile.
   - 52b arayüz + belge: StatusPageEditor Aboneler kartında SMS bölümü (kanal seçimi, tavan, numara listesi), TR+EN, belge 07, openapi.
   - Çıkış: SMS'e "DUR" yanıtı sağlayıcıya göre değişir; ilk sürümde yalnız editör siler, metinde "çıkmak için <sayfa sahibi>" yok (160 karaktere sığmaz).
2. A yalnız talep gelirse ve B'nin üstüne: OTP ucu ayrı ayar (varsayılan kapalı), ülke kodu izin listesi (varsayılan yalnız +90),
   numara başına 24 saatte 3, IP başına 15 dk'da 3, sayfa başına günlük OTP tavanı 50; captcha olmadan açılmaz.
3. C belge notu olarak B ile birlikte yazılabilir (Twilio Studio / NetGSM webhook köprüsü), ayrı iş değil.

## Açık sorular (kullanıcı)
- B yeterli mi, yoksa genel kayıt (A) Statuspage eşdeğerliği için şart mı?
- Bu özellik Pro'ya mı girsin (maliyet ve B2B kullanım; Pro müşteri kapsamıyla doğal), ücretsizde mi kalsın?
- İYS/bilgilendirme iletisi muafiyeti: hukuki onay kimde?

## VM KABUL
- 52a/b yapılırsa: gerçek NetGSM hesabıyla iki gruplu sayfada SMS abonesine yalnız kendi grubunun kesintisi; aylık tavan dolunca gönderimin durması.

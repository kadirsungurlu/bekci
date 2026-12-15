# Çok adımlı API denetimi (ÜRÜN-15) — tasarım

Durum: tasarım (2026-12-15). Kod yok. Parçalar en altta (ÜRÜN-15a..15f), her biri 20-25 dk.
Kaynak: docs/URUN-BOSLUK-2026-12.md #15 (Checkly "multistep", Better Stack "API checks" karşılığı).

## Amaç
Tek HTTP isteği yetmeyen akışlar: giriş yap -> belirteci al -> korumalı ucu çağır -> oluşturduğun kaydı sil.
Bir adımın yanıtından değer çekilir (JSON yolu, başlık, düzenli ifade), sonraki adımların adres/başlık/gövdesinde
`{{ad}}` ile kullanılır. Bir adım düşerse denetim düşer; ileti hangi adımın neden düştüğünü söyler.

## Kapsam dışı (bilinçli)
- Betik (JS) çalıştırma yok: Checkly'nin Node betiği yerine bildirimsel adımlar. Betik Pro'daki imzalı betik hattı işidir.
- Döngü, koşullu dallanma, paralel adım yok. Adımlar sırayla, ilk hatada durur.
- Tarayıcı (Playwright) adımı yok.
- gRPC/WebSocket adımı yok; yalnız HTTP(S).

## Yeni monitör türü: `http_steps`
Mevcut `http` türüne alan eklemek yerine ayrı tür: `http` yapılandırması zaten 30 alan, form ve gizli alan kuralları
tek istek üzerine kurulu. Ayrı tür `check.Register("http_steps", ...)`; Ücretsiz (Pro değil; rakiplerde temel özellik).

```json
{
  "steps": [
    {
      "name": "giriş",
      "method": "POST",
      "url": "https://api.ornek.com/login",
      "headers": "Content-Type: application/json",
      "body": "{\"user\":\"izleme\",\"pass\":\"{{secret.parola}}\"}",
      "accepted_codes": ["200-299"],
      "keyword": "", "json_path": "", "json_op": "", "json_expected": "",
      "header_asserts": [],
      "max_ms": 0,
      "extract": [
        {"var": "token", "from": "json", "path": "data.token"},
        {"var": "konum", "from": "header", "path": "Location"},
        {"var": "kimlik", "from": "regex", "path": "id=([0-9]+)"}
      ]
    },
    {"name": "profil", "method": "GET", "url": "https://api.ornek.com/me",
     "headers": "Authorization: Bearer {{token}}", "accepted_codes": ["200"]}
  ],
  "secrets": {"parola": "..."},
  "ignore_tls": false, "ip_family": "", "max_redirects": 10, "cert_expiry": true
}
```

### Kararlar
- D1 En çok 10 adım; adım adı 1-40 karakter, benzersiz (iletide ve ayrıntıda kullanılır). Boşsa "Adım N".
- D2 Adım alanları `HTTPConfig`'in istek + doğrulama alt kümesi: method, url, headers, body, accepted_codes,
  keyword(+invert/case), json_path/op/expected, header_asserts, max_ms. Doğrulama kodu ortak: `http.go` içindeki
  tek istek çekirdeği `doHTTP(ctx, client, req) (resp, body, ms, err)` ve `assertResponse(...)` olarak ayrılır,
  `http` türü de bunları çağırır (davranış değişmez; mevcut testler bekçi).
- D3 Monitör düzeyi (tüm adımlara ortak): ignore_tls, ip_family, max_redirects, cert_expiry (yalnız ilk adımın
  sertifikası, TLS uyarısı mevcut yoldan), proxy/mTLS/OAuth2 İLK SÜRÜMDE YOK (gerekirse 15f sonrası).
- D4 Değişken çekme `extract`: `from` = `json` (mevcut evalJSON yol sözdizimi: `a.b.0.c`), `header` (ilk değer,
  ad büyük/küçük duyarsız), `regex` (RE2, ilk yakalama grubu, yoksa tüm eşleşme; desen en çok 200 karakter,
  gövdenin ilk 64 KB'ı). Değer bulunamazsa adım düşer: "'token' değişkeni bulunamadı (giriş: data.token)".
  Değişken adı `[a-z_][a-z0-9_]{0,31}`; adım başına en çok 10, toplam en çok 20; değer en çok 4 KB.
- D5 Yer tutucu `{{ad}}`: url, headers, body içinde. Bilinmeyen ad kaydederken hata (sözdizimsel denetim: yalnız
  ÖNCEKİ adımların değişkenleri ve `secret.*` kullanılabilir). URL'de yerine koyarken değer yol/sorgu kaçışı ile
  (`url.PathEscape` değil: yer tutucunun sorgu mu yol mu olduğuna bakılmaz, değer `url.QueryEscape` ile; ham isteyen
  `{{raw:ad}}`). JSON gövdede değer JSON dizesi kaçışıyla (`"` ve `\`), çünkü gövde JSON ise değer tırnak içinde
  yazılır; JSON değilse ham. Başlıkta CR/LF içeren değer adımı düşürür (başlık enjeksiyonu).
- D6 Gizli değerler `secrets` (ad -> değer, en çok 10): yalnız `{{secret.ad}}` ile kullanılır, ayrıntıda/iletide
  maskelenir. Çekilen değişkenler de GİZLİ sayılır (belirteç taşırlar): ayrıntıda değerleri `***`, yalnız ad ve
  uzunluk görünür. Adımlardaki `headers` ve `body` alanları da http türündeki gibi gizli alan muamelesi görür.
- D7 Zaman: monitör zaman aşımı TÜM akış için (ctx). Varsayılan zaman aşımı mevcut kural (min(30, aralık/2)), üst sınır mevcut 300 sn
  (api/monitors.go); akış uzunsa kullanıcı artırır. En küçük aralık 60 sn (her turda N istek).
  PingMs = adımların toplam süresi; ayrıntıda adım başına ms.
- D8 Bağlantı: tek `http.Client` + tek Transport tüm adımlarda (keep-alive; aynı ana makineye tek TLS el sıkışması),
  çerez kabı (cookiejar, yalnız bu çalıştırma) açık: oturum çerezli girişler değişkensiz çalışır. Netguard dialer
  her adımda geçerli (SSRF koruması; değişkenden gelen URL de aynı dialer'dan geçer).
- D9 Sonuç iletisi: başarılıda "4 adım, 812 ms"; düşende "Adım 2/4 'profil': 401 Unauthorized" (mevcut statusLine
  biçimi). Olay ayrıntısı (Detail) düşen adımın istek/yanıtı (mevcut detail.go) + `Steps []StepDetail{name, code,
  ms, ok, vars[]}` özeti (en çok 10 satır, değişken değerleri maskeli). Detail.Sanitize adımlara da uygulanır.
- D10 Ajanlar (kontrol noktaları) aynı `check` paketini kullanır: tür kayıtlı olduğu için ajan tarafı otomatik.
  Eski ajan türü bilmez -> mevcut "bilinmeyen tür" yolu (ajan sürümü kapısı: `probe` jobs süzgeci, panel 1.11'den
  eski ajana bu türü göndermez; ilgili yer engine/locations + api/probes jobs).
- D11 Gizli alan koruması (api/monitors.go): monitorSecrets üst düzey anahtarlarla çalışıyor; `http_steps` için
  iç içe maskeleme gerekir: `secrets.*` değerleri ve her `steps[i].headers/body` maskelenir. Maskeli kayıt geri
  gönderilince: adım sayısı, sırası, her adımın method/url ana makinesi değişmediyse eski değerler adım ADIYLA
  geri konur; herhangi bir adımın ana makinesi değiştiyse ya da gizli değeri olan adım silindiyse 400
  "gizli alanları yeniden girin" (monitorSecretBound mantığının adım genellemesi: sırrı başka sunucuya yollatmayı
  engeller). Ayrı fonksiyon `maskSteps/restoreSteps` + tablo testi.
- D12 Dışa/içe aktarma (backup): tür yalnız yapılandırma JSON'u, ek iş yok; Kuma/UptimeRobot içe aktarmada karşılığı yok.
- D13 Arayüz: MonitorForm'da tür "HTTP (çok adımlı)"; adım kartları (sırala yukarı/aşağı, sil, kopyala), her kartta
  istek alanları + katlanır "Doğrulama" + "Değişken çek" tablosu; yer tutucu ipucu (kullanılabilir değişkenler
  listesi, tıklayınca imlece ekle). "Şimdi dene" düğmesi: yeni POST /api/monitors/try (editör+, kaydetmeden çalıştırır,
  IP/kullanıcı hız sınırı; 2026-12-15 kontrol: böyle bir uç YOK, 15e ekler) adım adım sonuç tablosu gösterir. Tasarım: mevcut form kartları, sol renkli çizgi YOK.
- D14 iOS: ilk sürümde düzenleme yok; MonitorKind listesinde "yalnız web'de düzenlenir" (ComingSoonSheet kalıbı),
  ayrıntı ekranı mevcut genel ileti/ayrıntıyı gösterir.
- D15 Belge: site 07-ilk-adimlar TR+EN `#http-adimli`; openapi'de config şeması.

## Güvenlik notları
- SSRF: değişkenden gelen URL netguard dialer'dan geçer; ek olarak her adım URL'si yer tutucu çözüldükten sonra
  şema http/https denetiminden geçer.
- Gövde okuma adım başına mevcut http sınırı (check/http.go maxBody 10 MB), çekme için ilk 64 KB.
- Regex RE2 (Go regexp) -> geri izleme patlaması yok.
- Günlük/işlem kaydına değişken değeri YAZILMAZ.

## Parçalar (KUYRUK P0, sırayla)
- 15a check: http.go çekirdeğini ayır (doHTTP/assertResponse), davranış aynı; mevcut http testleri GEÇMELİ.
- 15b check: `http_steps` türü (Normalize: D1/D4/D5/D6 doğrulama; Check: D7/D8/D9; yer tutucu çözücü + kaçış
  kuralları ayrı dosya `http_steps_vars.go`), i18n TR/EN iletiler; testler: sahte sunucuyla giriş->belirteç->uç,
  çerez, bulunamayan değişken, CRLF reddi, 10 adım sınırı, zaman aşımı ortasında.
- 15c api: D11 maskeleme/geri koyma + tablo testi; ajan sürüm kapısı D10.
- 15d web: MonitorForm adım düzenleyicisi D13 (çek/sırala/sil, değişken ipucu), TR/EN; 1920/390 görüntü.
- 15e web+api: "Şimdi dene" adım tablosu (yeni POST /api/monitors/try) + olay ayrıntısında adım özeti.
- 15f belge: site 07 TR+EN `#http-adimli` + openapi şeması; iOS D14 satırı.

VM KABUL (toplu): gerçek bir OAuth'suz giriş API'si (ör. yerel Keycloak parola akışı ya da kendi sahte servisimiz)
ile 3 adım; ajan üzerinden aynı monitör; eski sürüm ajana gönderilmediği.

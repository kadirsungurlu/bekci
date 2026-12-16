---
id: integrations
title: Entegrasyonlar: webhook, Prometheus, RSS ve CSV
nav: Entegrasyonlar
description: Webhook bildirimlerinin JSON gövdesi ve HMAC imzasını doğrulama, Prometheus /metrics ucu, durum sayfası RSS akışı ve olayların CSV dışa aktarımı.
section: Kullanım
order: 13
slug: entegrasyonlar
---

Bekci'yi kendi sistemlerinize bağlamanın dört yolu: genel **webhook** kanalı (imzalı), **Prometheus** metrikleri, durum sayfalarının **RSS** akışı ve olayların **CSV** dışa aktarımı.

## Webhook bildirimi {#webhook}

**Bildirimler → Yeni kanal → Webhook** seçin. Her olayda verdiğiniz adrese `POST` (ya da `PUT`) ile JSON gövde gönderilir. İsteğe bağlı **Başlıklar** alanı (`Authorization: Bearer …` gibi) her isteğe eklenir.

```json title="Gönderilen gövde (örnek)"
{
  "event": "down",
  "title": "Web sitesi çalışmıyor",
  "text": "Web sitesi çalışmıyor\nHedef: https://ornek.com\n…",
  "message": "HTTP 503 Service Unavailable",
  "time": "2026-09-27T10:15:00+03:00",
  "downtime_seconds": 0,
  "monitor": { "id": 1, "name": "Web sitesi", "type": "http", "target": "https://ornek.com", "url": "https://bekci.ornek.com/#/monitors/1" },
  "incident": { "id": 42, "url": "https://bekci.ornek.com/#/incidents/42" }
}
```

`event` değerleri: `down`, `up`, `reminder`, `cert`, `slow`, `slow_resolved`, `location_down`, `location_up`, `server_alert`, `server_resolved`, `server_reboot`, `probe_offline`, `probe_online`, `acked` (yalnızca bu türü seçen kanallara; `ack: { by, note }` nesnesiyle), `test`. Sunucu uyarılarında ek `server` nesnesi (`metric`, `value`, `threshold`, `minutes`), yavaş yanıt olaylarında `slow` nesnesi (`avg_ms`, `threshold_ms`, `checks`), çok konumlu monitörlerde `locations` dizisi gelir. İzleyicide açıklama ya da runbook adresi varsa `monitor` nesnesinde `note` ve `runbook` alanları da gelir; e-posta, Slack, Teams, Telegram gibi metin kanallarında kesinti bildiriminin gövdesine "Açıklama" ve "Runbook" satırları eklenir. [Bildirim kuralları](/docs/ilk-adimlar/#bildirim-kurallari) devredeyse `escalated: true` (eskalasyon kanalına N dakikadır süren olay), `delayed: true` (gecikme kuralı ya da sessiz saat sonrası gönderildi) ve `elapsed_seconds` (o ana kadar geçen süre) alanları eklenir.

### HMAC imzası {#webhook-imza}

Alıcınızın isteğin gerçekten Bekci'den geldiğini doğrulaması için kanal ayarındaki **İmza anahtarı (HMAC)** alanına uzun, rastgele bir değer yazın (ör. `openssl rand -hex 32`). O andan sonra her istek şu başlığı taşır:

```plaintext
X-Bekci-Signature: t=1759000000,v1=5f3b1c…e2a9
```

- `t`: isteğin gönderildiği an (Unix saniye).
- `v1`: `HMAC-SHA256(anahtar, t + "." + ham gövde)` değerinin onaltılık (hex) hali.

Doğrulamak için başlığı ayırın, aynı hesabı **ham gövde** üzerinde yapın (JSON'u yeniden serileştirmeyin) ve sabit zamanlı karşılaştırın. Eski istekleri (ör. 5 dakikadan eski `t`) reddederek tekrar saldırılarını engelleyin.

```javascript title="Node.js (Express) doğrulama"
import crypto from 'node:crypto';
import express from 'express';

const SECRET = process.env.BEKCI_SECRET;
const app = express();

app.post('/bekci', express.raw({ type: 'application/json' }), (req, res) => {
  const sig = Object.fromEntries((req.get('X-Bekci-Signature') ?? '').split(',').map((p) => p.split('=')));
  const t = Number(sig.t);
  if (!t || Math.abs(Date.now() / 1000 - t) > 300) return res.status(400).end('eski istek');
  const want = crypto.createHmac('sha256', SECRET).update(`${t}.`).update(req.body).digest('hex');
  if (!sig.v1 || !crypto.timingSafeEqual(Buffer.from(want), Buffer.from(sig.v1))) return res.status(401).end('imza yanlış');
  const ev = JSON.parse(req.body);
  console.log(ev.event, ev.monitor?.name);
  res.end('ok');
});
app.listen(3000);
```

```python title="Python (Flask) doğrulama"
import hmac, hashlib, time, os
from flask import Flask, request, abort

SECRET = os.environ["BEKCI_SECRET"].encode()
app = Flask(__name__)

@app.post("/bekci")
def bekci():
    parts = dict(p.split("=", 1) for p in request.headers.get("X-Bekci-Signature", "").split(",") if "=" in p)
    t = int(parts.get("t", 0))
    if not t or abs(time.time() - t) > 300:
        abort(400)
    want = hmac.new(SECRET, f"{t}.".encode() + request.get_data(), hashlib.sha256).hexdigest()
    if not hmac.compare_digest(want, parts.get("v1", "")):
        abort(401)
    ev = request.get_json()
    print(ev["event"], ev["monitor"]["name"])
    return "ok"
```

> [!TIP]
> İmza anahtarı diğer gizli alanlar gibi saklanır: kaydettikten sonra arayüzde maskeli görünür, yalnızca değiştirmek için yeniden yazılır. Kanalın **Örnek bildirim gönder** düğmesi imzalı istek de gönderir; alıcınızı onunla deneyin.

### Özel gövde şablonu {#webhook-sablon}

Alıcı belirli bir JSON (ya da düz metin, form, XML) bekliyorsa kanalda **Gövde şablonu** alanını doldurun; boşsa yukarıdaki standart gövde gider. Şablonda yalnız adlandırılmış yer tutucular vardır, kod çalışmaz:

`{{event}}`, `{{status}}` (`down` / `up`), `{{title}}`, `{{text}}`, `{{message}}`, `{{monitor}}`, `{{monitor_id}}`, `{{type}}`, `{{target}}`, `{{url}}` (olay ya da monitör sayfası), `{{time}}` (RFC 3339), `{{unix}}`, `{{incident_id}}`, `{{incident_url}}`, `{{downtime_seconds}}`, `{{note}}` (izleyici açıklaması), `{{runbook}}` (izleyicinin runbook adresi).

```json
{"text": "{{title}}", "status": "{{status}}", "link": "{{url}}"}
```

Değerler **İçerik türü** seçimine göre kaçışlanır: `application/json` için JSON dizesi içi (yer tutucuyu tırnak içine yazın), form için URL kodlaması, XML için öğe kaçışı; `{{raw:ad}}` değeri kaçışsız yazar (ör. sayı alanı `"id": {{raw:incident_id}}`). JSON şablonu kaydederken örnek olayla doldurulup denetlenir; bilinmeyen yer tutucu reddedilir. Şablon en fazla 8 KB; imza bu gövde üzerinden hesaplanır.

## Alertmanager ve Grafana uyarıları {#gelen-uyari}

Prometheus Alertmanager ya da Grafana uyarılarını Bekci'ye webhook ile gönderebilirsiniz: her uyarı ayrı bir olay açar, `resolved` gelince kapanır ve Bekci'nin bildirim kanalları, onay, susturma ve nöbet akışı bu olaylarda da çalışır. Kurulum (belirteç, `alertmanager.yml` alıcısı, Grafana kişi noktası) ve eşleme kuralları için [Gelen uyarı monitörü](/docs/ilk-adimlar/#gelen-uyari) bölümüne bakın. Uç: `POST https://⟦bekci.ornek.com⟧/api/incoming` (`Authorization: Bearer ⟦BELIRTEC⟧`).

## Olayları CSV olarak dışa aktarma {#csv}

**Olaylar** sayfasındaki **CSV indir** düğmesi, seçili süzgeçteki olayları (en fazla 10.000 satır, en yeniden eskiye) indirir. Aynı dosya API'den de alınabilir; oturum çerezi ya da API anahtarı yeter ve kullanıcı yalnızca görmeye yetkili olduğu olayları alır:

```bash
curl -H "Authorization: Bearer upk_…" "https://⟦bekci.ornek.com⟧/api/incidents?format=csv&kind=monitor" -o olaylar.csv
```

`kind` süzgeci: `monitor` (kesintiler), `partial` (kısmi erişim kesintileri), `server` (sunucu ve kontrol noktası olayları); boşsa hepsi. Sütunlar:

| Sütun | Anlamı |
|---|---|
| `id` | Olayın kimliği (`/#/incidents/<id>`) |
| `kind` | `monitor`, `degraded` (yavaş yanıt), `partial`, `server_offline`, `server_alert`, `probe_offline` |
| `source` | Monitörün ya da sunucunun / kontrol noktasının adı |
| `started_at`, `resolved_at` | Yerel saatte RFC 3339; süren olayda `resolved_at` boş |
| `duration_seconds` | Süre (saniye); süren olayda şu ana kadar |
| `cause` | Neden (istek dilinde) |

Dosya UTF-8'dir ve Excel'in Türkçe karakterleri doğru açması için BOM ile başlar.

### Son kontroller ve işlem kaydı {#json-listeler}

Aynı kimlik doğrulamayla iki liste daha alınabilir:

- `GET /api/monitors/<id>/beats?limit=50` monitörün en son kontrollerini yeniden eskiye döner (`limit` en fazla 200). Her satırda `time` (unix), `status` (0 çalışmıyor, 1 çalışıyor, 2 tekrar deneniyor, 3 bakım), `ping_ms` (−1: ölçüm yok), `message` (istek dilinde) ve çok konumlu monitörde `location` bulunur.
- `GET /api/audit` (yalnızca yönetici) işlem kaydını döner; süzgeçler: `user` (kullanıcı adı), `action` (`monitor.delete` gibi tam kod ya da `monitor.` gibi alan öneki), `from`/`to` (unix), `q` (hedef, ayrıntı, kullanıcı ve IP'de arama), `before` (sayfalama: bu kimlikten eskiler) ve `limit` (en fazla 500). `GET /api/audit/facets` süzgeç kutuları için kayıtlarda geçen kullanıcı adlarını ve eylem kodlarını verir.

## OpenAPI belgesi {#openapi}

API'nin tamamı (monitörler, bildirim kanalları, olaylar, durum sayfaları, sunucu/kontrol noktası okuma uçları, Web Push, yedek, kimlik doğrulama) OpenAPI 3.1 biçiminde belgelidir: `GET https://⟦bekci.ornek.com⟧/api/openapi.json` (kimlik gerekmez). Kaynak dosya depoda [`internal/apidocs/openapi.yaml`](https://github.com/kadirsungurlu/bekci/blob/main/internal/apidocs/openapi.yaml) olarak durur; her sürümde kayıtlı rotalarla karşılaştırılır (belgede olmayan rota derleme testini kırar).

Belgeyi [Swagger Editor](https://editor.swagger.io/) ya da [Redocly](https://redocly.github.io/redoc/) gibi bir görüntüleyiciye adresle yükleyebilir, istemci kodu üretebilirsiniz:

```bash title="İstemci üretimi (openapi-generator örneği)"
curl -fsS https://⟦bekci.ornek.com⟧/api/openapi.json -o bekci-openapi.json
npx @openapitools/openapi-generator-cli generate -i bekci-openapi.json -g python -o ./bekci-client
```

Kimlik doğrulama API anahtarıyladır (`Authorization: Bearer upk_…`); tarayıcı oturumuyla yapılan yazma istekleri `X-Uptime: 1` başlığı ister. Belgede yer almayan tek grup kontrol noktası / sunucu ajanı protokolüdür (`/api/probe/*`): ajan ile sunucu arasındaki iç sözleşme olup sürümden sürüme değişebilir.

## Salt okunur API anahtarı {#salt-okunur}

**Ayarlar → API anahtarları → Yeni anahtar** penceresinde **Erişim: Salt okunur** seçilen anahtar yalnız okur; dış betikler ve yönetim araçları için önerilen türdür. Rolü her zaman izleyicidir, sahibi kısıtlı bir kullanıcıysa yalnız ona atanmış kayıtları görür. Anahtarın adı, son kullanım zamanı ve iptali aynı listededir; oluşturma ve iptal işlem kaydına düşer.

Açık olan uçlar (yalnız `GET`):

| Uç | Veri |
|---|---|
| `/api/servers`, `/api/servers/{id}` | Sunucular, son metrikler, disk tahmini, açık uyarılar |
| `/api/servers/{id}/stats`, `/timeline`, `/events`, `/inventory`, `/incidents` | Grafik verisi, olay çizelgesi, uyarılar, envanter, olaylar |
| `/api/server-events` | Tüm sunucuların olayları (`since`, `before`, `kind`, `level`, `limit`) |
| `/api/certs` | Tüm sertifikalar, bitişi en yakın önce (`days`, `ignored=1`) |
| `/api/monitors`, `/api/monitors/{id}` | Monitör durumları |
| `/api/incidents`, `/api/incidents/{id}`, `/api/summary` | Olaylar (`open=1` açık olanlar), özet |

Liste dışındaki her uç, yeni eklenenler dahil, `403` ve `read_only_key` kodu döner. `/metrics` ve rozetler de kapalıdır: Prometheus için tam erişimli, izleyici rollü bir anahtar kullanın. İzleyici görünümü olduğundan monitör ayarları, bildirim bağlantıları, IP adresleri ve bağlantı (mesh) olayları yanıtta yer almaz.

## Prometheus metrikleri {#prometheus}

`GET /metrics` ucu Prometheus metin biçiminde (0.0.4) veri verir. **Ayarlar → API anahtarları** bölümünden bir anahtar alın; `Authorization: Bearer upk_…` başlığıyla ya da Basic kimlikle (kullanıcı `metrics`, şifre anahtar) çağırın. İzleyici yetkisi yeter; kısıtlı bir kullanıcının anahtarı yalnızca ona atanmış monitör ve sunucuları görür.

```yaml title="prometheus.yml (parça)"
scrape_configs:
  - job_name: bekci
    scheme: https
    static_configs: [{ targets: ['⟦bekci.ornek.com⟧'] }]
    basic_auth: { username: metrics, password: upk_… }
```

| Metrik | Etiketler | Anlamı |
|---|---|---|
| `uptime_monitor_status` | `monitor_id`, `monitor_name`, `monitor_type` | 0 çalışmıyor, 1 çalışıyor, 2 bekliyor |
| `uptime_monitor_active` | monitör | 1 etkin, 0 durduruldu |
| `uptime_monitor_response_time_ms` | monitör | Son kontrolün yanıt süresi |
| `uptime_monitor_slow` | monitör | 1 = yanıt süresi eşiği aşılmış (yalnızca eşik tanımlı monitörlerde) |
| `uptime_monitor_cert_days_remaining` | monitör | SSL sertifikasına kalan gün |
| `uptime_monitor_uptime_ratio` | monitör, `window` (24h, 7d, 30d) | Çalışma oranı (0-1) |
| `uptime_server_online` | `server_id`, `server_name` | 1 ajan veri gönderiyor |
| `uptime_server_last_sample_timestamp_seconds` | sunucu | Son örneğin zamanı |
| `uptime_server_cpu_percent`, `uptime_server_memory_percent`, `uptime_server_memory_used_bytes`, `uptime_server_memory_total_bytes`, `uptime_server_swap_percent` | sunucu | Son örnek |
| `uptime_server_load1`, `uptime_server_load5`, `uptime_server_load15`, `uptime_server_load1_per_core` | sunucu | Yük ortalamaları |
| `uptime_server_net_rx_bytes_per_second`, `uptime_server_net_tx_bytes_per_second` | sunucu | Ağ trafiği |
| `uptime_server_disk_read_bytes_per_second`, `uptime_server_disk_write_bytes_per_second` | sunucu | Disk G/Ç |
| `uptime_server_disk_percent` | sunucu, `mount` | Bölüm doluluğu |
| `uptime_server_temperature_celsius` | sunucu | En sıcak sensör |
| `uptime_server_uptime_seconds`, `uptime_server_containers` | sunucu | Açık kalma süresi, konteyner sayısı |
| `uptime_probe_online` | `probe_id`, `probe_name` | 1 kontrol noktası çevrimiçi (yalnızca kısıtsız kullanıcıya) |
| `uptime_incidents_open` | `kind` | Süren olay sayısı (monitor, degraded, partial, server_offline, server_alert, probe_offline) |

Sunucu değerleri ajanın son örneğidir (dakikada bir gelir); konteyner ve sıcaklık sensörü listeleri etiket olarak verilmez, etiket sayısı sunucu sayısıyla sınırlı kalır.

## Durum sayfası RSS akışı {#rss}

Yayındaki her durum sayfasının bir RSS 2.0 akışı vardır; sayfanın alt bilgisindeki **RSS** bağlantısı ve sayfanın `<head>` bölümündeki `alternate` bağlantısı okuyuculara bunu gösterir:

```plaintext
https://⟦bekci.ornek.com⟧/durum/⟦kisa-ad⟧/feed.xml
https://⟦bekci.ornek.com⟧/api/public/pages/⟦kisa-ad⟧/feed.xml
```

Akışta sayfanın olay penceresindeki (varsayılan son 14 gün; düzenleyicide 7/14/30/90) olaylar (sayfada **Olayları göster** açıksa; başlangıç, çözülme ve süre — neden yazılmaz) ve yayına girmiş duyurular (süresi bitmişler dahil, ileri tarihliler hariç) sayfanın dilinde yer alır; süren bir olay çözülünce ayrı bir kayıt olarak eklenir. Elle açılan olaylar başlık ve önemiyle, her olay güncellemesi ("Olay güncellemesi" kategorisinde) ve sayfanın **Planlı bakım** bölümü görünürse süren/yaklaşan bakım pencereleri ("Planlı bakım" kategorisinde) de akışa düşer. Slack, Teams ya da herhangi bir RSS okuyucusu bu adrese abone olabilir.

> [!NOTE]
> Şifre korumalı sayfaların akışı yalnızca şifreyi girmiş tarayıcıya verilir; RSS okuyucularının kullanabileceği bir token yoktur. Bu yüzden şifreli sayfada RSS bağlantısı gösterilmez.

## Statuspage uyumlu JSON {#statuspage}

Yayındaki ve şifresiz her durum sayfası, Atlassian Statuspage'in genel API biçiminde de okunabilir. Statuspage okuyan durum toplayıcıları, sohbet eklentileri ve tarayıcı uzantıları Bekci sayfasını ek ayar olmadan izler:

```plaintext
https://⟦bekci.ornek.com⟧/durum/⟦kisa-ad⟧/api/v2/summary.json
https://⟦bekci.ornek.com⟧/durum/⟦kisa-ad⟧/api/v2/status.json
```

`summary.json` sayfayı, genel durumu (`none`, `minor`, `major`, `maintenance`), bileşenleri, çözülmemiş olayları ve süren/yaklaşan bakımları verir; `status.json` yalnızca sayfa ve genel durumdur. Sayfadaki her izleyici bir bileşendir (görünen adıyla), başlıklı grup ise üyelerinin en kötü durumunu taşıyan grup bileşenidir. İzleyici durumu `operational` (yavaşsa `degraded_performance`), bekleyen `degraded_performance`, kesinti `major_outage`, bakımda ya da duraklatılmış `under_maintenance` olur. Elle açılan olayın önemi `impact` alanına geçer, izleyici olayı `major` sayılır. Kimlikler sayfadaki sıradan türer, izleyici adresi ve hata ayrıntısı yanıta girmez. Yanıt 60 saniye önbelleklenir ve CORS açıktır.

## Durum sayfası webhook ve Slack bildirimi {#sayfa-webhook}

Durum sayfası düzenleyicisindeki **Webhook ve Slack bildirimi** bölümünden sayfaya adres eklenir (editör ya da yönetici). Sayfada gösterilen monitörlerin kesinti ve çözümü, elle açılan olaylar, bakım ve duyurular e-posta abonelerine giden özetle aynı anda (60 saniyelik birleştirme penceresi, adres başına saatte en çok 6 istek) bu adreslere de gönderilir; e-posta aboneliğinin açık olması gerekmez, sayfanın yayında olması yeterlidir.

- **Slack**: Slack'te oluşturulan gelen webhook adresi (`https://hooks.slack.com/...`). İleti sayfa adı bağlantısı ve olay satırlarıdır.
- **Webhook**: JSON gövde `{"page": {"slug", "title", "url"}, "events": [{"kind", "name", "text", "at"}]}`; `kind` değerleri `down`, `up`, `incident`, `resolved`, `maintenance`, `announcement`. Hedef adres ve hata ayrıntısı gönderilmez, monitörün sayfadaki adı kullanılır.

Webhook isteği `X-Bekci-Signature: t=⟦unix zaman⟧,v1=⟦hex⟧` başlığıyla imzalanır: `v1` = HMAC-SHA256(imza anahtarı, `t + "." + gövde`). İmza anahtarı (`whsec_...`) yalnız eklerken bir kez gösterilir. Yönlendirmeler izlenmez; editör iç ağ adresi ekleyemez (yönetici ekleyebilir). Son gönderimin zamanı ve hatası listede görünür.

## GitHub Issues ve Jira {#is-takip}

**Bildirimler → Yeni kanal** altındaki **GitHub Issues** ve **Jira** kanalları kesintiyi iş takip sistemine kayıt olarak açar. Kanalı monitörlere diğer kanallar gibi bağlarsınız; bildirim kuralları (olay süzgeci, sessiz saatler, gecikme) burada da geçerlidir.

- **Kesinti başlayınca** kayıt açılır: başlık bildirim başlığı, gövde bildirim metni ve olay bağlantısıdır; kayda `bekci` etiketi (ve yazdığınız ek etiketler, en çok 10) konur.
- **Hatırlatmalar** aynı kayda yorum olarak düşer; aynı sorun için ikinci kayıt açılmaz.
- **Düzelince** kayda yorum yazılır ve kayıt kapatılır.
- Panel kayıt numarası tutmaz: açık kayıt, olaydan türeyen işaretle bulunur (GitHub'da gövdedeki gizli `<!-- bekci-… -->` yorumu, Jira'da `bekci-…` etiketi). Kaydı elle kapatırsanız sonraki hatırlatma yeni kayıt açar. İşareti ve `bekci` etiketini silmeyin.
- **Test bildirimi** kayıt açmaz, yalnız depo ya da projeye erişimi dener.

**GitHub:** **Depo** `sahip/depo` biçimindedir. **Belirteç** için GitHub'da ince ayarlı (fine-grained) kişisel belirteç oluşturun: yalnız bu depo, **Issues: Read and write** izni yeterlidir (klasik belirteçte `repo` kapsamı gerekir, önerilmez). GitHub Enterprise Server için **API adresi** alanına `https://ghe.firma.com/api/v3` yazın; boşsa github.com kullanılır.

**Jira:** **Jira adresi** Cloud'da `https://firma.atlassian.net`, Data Center'da kendi adresinizdir. **Proje anahtarı** büyük harf ve rakamdır (ör. `OPS`); **Kayıt türü** projede tanımlı bir ad olmalıdır (boşsa `Task`; ör. `Bug`, `Incident`). Ek etiketlerde boşluk kullanılamaz.

| | Jira Cloud | Jira Data Center / Server |
|---|---|---|
| Kimlik | **E-posta** + API belirteci (id.atlassian.com → Güvenlik → API belirteçleri), Basic | **E-posta** boş + kişisel erişim belirteci (PAT), Bearer |
| Gereken izin | Projede kayıt oluşturma, yorum ekleme, geçiş yapma | Aynı |

Düzelmede iş akışındaki "Bitti" (done) kategorisine giden ilk geçiş uygulanır; iş akışında böyle bir geçiş yoksa ya da ek alan istiyorsa kayıt yorumla birlikte açık kalır. Belirteçler panelde maskeli saklanır, formda yeniden gösterilmez.

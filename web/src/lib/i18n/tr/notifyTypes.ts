// Bildirim kanalı tipleri ve alanları (lib/notifyTypes.ts) ile şemadan çizilen
// alanların ortak metinleri (NotificationForm.svelte, ConfigFields.svelte).
// Ürün adları (Telegram, Slack…), teknik belirteçler ve örnek adresler çevrilmez.
export default {
  /** Örnek adreslerdeki alan adı (placeholder, webhook örneği). */
  exampleDomain: 'ornek.com',
  groups: {
    messaging: 'Mesajlaşma',
    emailSms: 'E-posta ve SMS',
    mobile: 'Mobil bildirim',
    incident: 'Olay yönetimi',
    general: 'Genel',
  },
  /** Şemadan çizilen alanların ortak metinleri. */
  form: {
    optional: '(isteğe bağlı)',
    keptHelp: 'Kayıtlı değer korunur; değiştirmek için yenisini yazın.',
    keptKey: 'Kayıtlı anahtar korunuyor',
    keptValue: 'Kayıtlı değer korunuyor (gizli)',
    replace: 'Değiştir',
    keepKey: 'Vazgeç, kayıtlı anahtarı koru',
    keepValue: 'Vazgeç, kayıtlı değeri koru',
  },
  /** Alan doğrulama hataları ({field}: alan etiketi). */
  errors: {
    required: '{field} gerekli.',
    url: '{field} geçerli bir http(s) adresi olmalı.',
    invalid: '{field} geçersiz.',
    integer: '{field} bir tam sayı olmalı.',
    number: '{field} bir sayı olmalı.',
    range: '{field} {min}-{max} arasında olmalı.',
    pem: '{field} PEM biçiminde olmalı (-----BEGIN … ile başlar).',
  },
  whatsapp: {
    help: 'WP API üzerinden WhatsApp mesajı gönderir.',
    fields: {
      url: { label: 'WP API adresi' },
      api_key: { label: 'API anahtarı' },
      to: {
        label: 'Alıcı',
        placeholder: '905xxxxxxxxx veya 1203...@g.us',
        help: 'Ülke koduyla telefon numarası (+ olmadan) ya da @g.us ile biten grup kimliği.',
      },
      from_number_id: {
        label: 'Gönderen numara kimliği',
        help: 'Birden fazla bağlı numaranız varsa hangisinden gönderileceği.',
      },
    },
  },
  telegram: {
    help: '@BotFather ile bot oluşturun, botu gruba/kanala ekleyin ve sohbet kimliğini girin.',
    fields: {
      bot_token: { label: 'Bot token’ı' },
      chat_id: { label: 'Sohbet kimliği (chat ID)' },
      thread_id: {
        label: 'Konu kimliği (thread ID)',
        help: 'Konulara ayrılmış gruplarda mesajın gideceği konu.',
      },
      interactive: {
        label: 'Onayla / 1 sa ertele düğmeleri',
        help: 'Sorun bildirimlerine düğme ekler. Düğmeye basan kişi Telegram hesabını Hesap sayfasından bağlamış bir editör ya da yönetici olmalı. Panel botun güncellemelerini kendisi yoklar: botta webhook kurulu olmamalı ve bot başka bir yerde yoklanmamalı.',
      },
    },
  },
  email: {
    label: 'E-posta (SMTP)',
    fields: {
      host: { label: 'SMTP sunucusu' },
      security: { label: 'Güvenlik', none: 'Yok (25)' },
      from: { label: 'Gönderen' },
      to: { label: 'Alıcılar', help: 'Birden fazla adresi virgülle ayırın.', placeholder: 'ben@ornek.com, ekip@ornek.com' },
      ack_links: {
        label: 'Onay bağlantısı',
        help: 'Sorun bildirimine "Onayla / ertele" bağlantısı ekler: giriş yapmadan olayı onaylar ya da 1 saat erteler. Bağlantı tek kullanımlık, 24 saat geçerli ve işlem kaydına kanal adıyla yazılır. E-postayı alan herkes kullanabilir; genel adres (BASE_URL) gerekir.',
      },
    },
  },
  discord: {
    help: 'Kanal ayarları → Entegrasyonlar → Webhook oluşturun ve adresini yapıştırın.',
    fields: {
      webhook_url: { label: 'Webhook adresi' },
    },
  },
  slack: {
    help: 'Slack uygulamanızda “Incoming Webhooks” açıp oluşan adresi yapıştırın.',
    fields: {
      webhook_url: { label: 'Webhook adresi' },
      ack_links: {
        label: 'Onay düğmesi',
        help: 'Sorun bildirimine "Onayla / ertele" düğmesi ekler: düğme tarayıcıda onay sayfasını açar, olay giriş yapmadan onaylanır ya da 1 saat ertelenir. Bağlantı tek kullanımlık, 24 saat geçerli ve işlem kaydına kanal adıyla yazılır. Kanaldaki herkes kullanabilir; genel adres (BASE_URL) gerekir.',
      },
    },
  },
  webhook: {
    /** Gönderilen JSON örneğindeki monitör adı. */
    exampleName: 'Web sitesi',
    fields: {
      url: { label: 'Adres' },
      method: { label: 'Metot' },
      headers: { label: 'Başlıklar', help: 'Her satıra bir başlık: “Ad: değer”. Gizli bilgi olarak saklanır.' },
      secret: { label: 'İmza anahtarı (HMAC)', help: 'Doluysa her istek X-Bekci-Signature başlığıyla imzalanır: t=<unix>,v1=HMAC-SHA256(anahtar, t + "." + gövde). Alıcı isteğin Bekci’den geldiğini doğrulayabilir.' },
      body_template: { label: 'Gövde şablonu', help: 'Boşsa standart JSON gövde gider. Yer tutucular: {{event}}, {{status}} (down/up), {{title}}, {{text}}, {{message}}, {{monitor}}, {{monitor_id}}, {{type}}, {{target}}, {{url}}, {{time}}, {{unix}}, {{incident_id}}, {{incident_url}}, {{downtime_seconds}}, {{note}} (izleyici açıklaması), {{runbook}}. Değerler içerik türüne göre kaçışlanır (JSON’da tırnak içine yazın); {{raw:ad}} kaçışsız yazar. JSON türünde şablon kaydederken denetlenir.' },
      content_type: { label: 'İçerik türü' },
    },
  },
  ntfy: {
    fields: {
      server: { label: 'Sunucu' },
      topic: { label: 'Konu (topic)', placeholder: 'benim-uptime-konum' },
      token: { label: 'Erişim token’ı', help: 'Korumalı konular için.' },
      priority: { label: 'Öncelik (1-5)', help: 'Sorun bildirimlerinde kullanılır.' },
    },
  },
  gotify: {
    fields: {
      server: { label: 'Sunucu' },
      app_token: { label: 'Uygulama token’ı' },
      priority: { label: 'Öncelik (1-10)' },
    },
  },
  pushover: {
    fields: {
      user_key: { label: 'Kullanıcı anahtarı' },
      app_token: { label: 'Uygulama token’ı' },
      device: { label: 'Cihaz', help: 'Boşsa tüm cihazlara gider.' },
      priority: { label: 'Öncelik', lowest: 'En düşük (-2)', low: 'Düşük (-1)', high: 'Yüksek (1)' },
    },
  },
  teams: {
    help: 'Teams kanalına Adaptive Card ile bildirim gönderir (Workflows webhook’u).',
    fields: {
      webhook_url: {
        label: 'Webhook adresi',
        help: 'Teams kanalında “Workflows” › “Post to a channel when a webhook request is received” akışı oluşturup verilen adresi yapıştırın (eski “Incoming Webhook” bağlayıcısı kapatıldı).',
      },
    },
  },
  googlechat: {
    help: 'Google Chat alanına (space) web kancası ile bildirim gönderir.',
    fields: {
      webhook_url: { label: 'Webhook adresi', help: 'Alan ayarlarından “Web kancaları” ile oluşturun.' },
    },
  },
  mattermost: {
    help: 'Mattermost gelen web kancasına bildirim gönderir.',
    fields: {
      webhook_url: { label: 'Webhook adresi', help: 'Sistem Konsolu › Entegrasyonlar › Gelen Web Kancaları' },
      channel: { label: 'Kanal', placeholder: '#uyarilar', help: 'Boşsa web kancasının kanalı.' },
      username: { label: 'Görünen ad' },
      icon_url: { label: 'Simge adresi', placeholder: 'https://ornek.com/simge.png' },
    },
  },
  rocketchat: {
    help: 'Rocket.Chat gelen web kancasına bildirim gönderir.',
    fields: {
      webhook_url: { label: 'Webhook adresi', help: 'Yönetim › Entegrasyonlar › Gelen' },
      channel: { label: 'Kanal', placeholder: '#uyarilar' },
      alias: { label: 'Görünen ad' },
      avatar: { label: 'Avatar adresi' },
    },
  },
  matrix: {
    help: 'Matrix odasına mesaj gönderir.',
    fields: {
      homeserver_url: { label: 'Sunucu adresi' },
      access_token: {
        label: 'Erişim jetonu',
        help: 'Element › Ayarlar › Yardım ve Hakkında › Gelişmiş › Erişim Jetonu (tercihen ayrı bir bot hesabı).',
      },
      room_id: { label: 'Oda kimliği', help: 'Oda ayarları › Gelişmiş (takma ad değil).' },
    },
  },
  signal: {
    help: 'signal-cli-rest-api sunucusu üzerinden Signal mesajı gönderir.',
    fields: {
      url: { label: 'Sunucu adresi' },
      number: { label: 'Gönderen numara' },
      recipients: { label: 'Alıcılar', help: 'Birden fazla alıcıyı virgülle ayırın.' },
    },
  },
  pagerduty: {
    help: 'PagerDuty’de Events API v2 ile olay açar ve düzelince çözer.',
    fields: {
      routing_key: { help: 'Servisin “Events API v2” entegrasyon anahtarı.' },
      severity: {
        label: 'Önem derecesi',
        help: 'SSL sertifikası uyarıları her zaman “warning” gönderilir.',
        critical: 'Kritik (critical)',
        error: 'Hata (error)',
        warning: 'Uyarı (warning)',
        info: 'Bilgi (info)',
      },
    },
  },
  opsgenie: {
    help: 'Opsgenie’de alarm açar ve düzelince kapatır.',
    fields: {
      api_key: { label: 'API anahtarı', help: 'Takımlar › Entegrasyonlar › API' },
      region: { label: 'Bölge', us: 'ABD (us)', eu: 'Avrupa (eu)' },
      priority: {
        label: 'Öncelik',
        p1: 'P1 — Kritik',
        p2: 'P2 — Yüksek',
        p3: 'P3 — Orta',
        p4: 'P4 — Düşük',
        p5: 'P5 — Bilgi',
      },
    },
  },
  splunkoncall: {
    help: 'Splunk On-Call’da (VictorOps) REST entegrasyonuyla olay açar ve düzelince kapatır.',
    fields: {
      url: { label: 'REST uç adresi', help: 'Entegrasyonlar › REST › Generic sayfasındaki adres; sonundaki “$routing_key” kısmı kendiliğinden atılır.' },
      routing_key: { label: 'Yönlendirme anahtarı', help: 'Ayarlar › Routing Keys’te tanımlı anahtar.' },
      level: {
        label: 'Düzey',
        help: 'SSL sertifikası ve diğer uyarılar en çok “WARNING” gönderilir.',
        critical: 'Kritik (CRITICAL)',
        warning: 'Uyarı (WARNING)',
        info: 'Bilgi (INFO)',
      },
    },
  },
  alertmanager: {
    help: 'Prometheus Alertmanager’a uyarı gönderir (POST /api/v2/alerts) ve düzelince kapatır; yönlendirme, susturma ve gruplama Alertmanager’da yapılır.',
    fields: {
      url: { label: 'Alertmanager adresi', help: 'Kök adres; sonundaki /api/v2/alerts kendiliğinden atılır.' },
      username: { label: 'Kullanıcı adı (isteğe bağlı)', help: 'Önünde temel kimlik doğrulama (Basic) varsa.' },
      password: { label: 'Parola (isteğe bağlı)', help: 'Temel kimlik doğrulama parolası.' },
      alertname: { label: 'Uyarı adı', help: 'alertname etiketi; boşsa Bekci.' },
      severity: { label: 'Önem düzeyi', help: 'severity etiketi; boşsa critical. Başlangıç ve düzelme aynı etiketi taşır.' },
      labels: { label: 'Ek etiketler (isteğe bağlı)', help: 'ad=değer, virgülle ayrılır (en çok 20). Alertmanager yönlendirmesi için.' },
    },
  },
  signl4: {
    help: 'SIGNL4’te ekip webhook’u ile sinyal açar ve düzelince çözer.',
    fields: {
      team_secret: { label: 'Ekip anahtarı', help: 'Takım ayarlarındaki “team secret” ya da tam webhook adresi.' },
      service: { label: 'Servis (isteğe bağlı)', help: 'SIGNL4’teki kategori/servis adı (X-S4-Service).' },
    },
  },
  incidentio: {
    help: 'incident.io HTTP uyarı kaynağı üzerinden uyarı açar, düzelince aynı deduplication_key ile kapatır.',
    fields: {
      source_id: { label: 'Uyarı kaynağı kimliği', help: 'HTTP uyarı kaynağı adresinin sonundaki kimlik ya da tam adres.' },
      token: { label: 'Belirteç', help: 'HTTP uyarı kaynağını oluştururken gösterilen Bearer belirteci.' },
    },
  },
  squadcast: {
    help: "Squadcast'te Incident Webhook uyarı kaynağı üzerinden olay açar, düzelince aynı event_id ile kapatır.",
    fields: {
      webhook_url: { label: 'Webhook adresi', help: 'Hizmetin uyarı kaynaklarındaki Incident Webhook adresi (api.squadcast.com ya da api.eu.squadcast.com).' },
    },
  },
  rootly: {
    help: "Uyarıyı Rootly Generic Webhook uyarı kaynağına gönderir; title/description eşleyin, external_id + status resolved ile kapanır.",
    fields: {
      url: { label: 'Webhook adresi (isteğe bağlı)', help: 'Boş bırakılırsa varsayılan Rootly adresi kullanılır.' },
      token: { label: 'Belirteç', help: 'Generic Webhook uyarı kaynağının Bearer belirteci.' },
    },
  },
  nextcloudtalk: {
    help: 'Nextcloud Talk sohbetine bot üzerinden ileti gönderir (HMAC-SHA256 imzalı istek).',
    fields: {
      server_url: { label: 'Nextcloud adresi', help: 'Örneğin https://bulut.example.com; sohbet bağlantısı (…/call/<belirteç>) da olur.' },
      room: { label: 'Sohbet belirteci', help: 'Sohbet bağlantısında /call/ sonrası; bağlantı adreste ise boş bırakın.' },
      secret: { label: 'Bot sırrı', help: 'occ talk:bot:install komutuna verilen 40-128 karakterlik sır; botu sohbette etkinleştirin.' },
    },
  },
  webex: {
    help: 'Webex odasına bot ile Markdown ileti gönderir.',
    fields: {
      bot_token: { label: 'Bot token', help: 'developer.webex.com › My Apps › Bot oluşturunca verilen erişim belirteci.' },
      room_id: { label: 'Oda kimliği (room ID)', help: 'Bot odaya eklenmiş olmalı; kimlik GET /v1/rooms yanıtında ya da oda bilgisinde görünür.' },
    },
  },
  sns: {
    help: 'Amazon SNS konusuna ileti yayınlar (e-posta, SMS, Lambda, SQS aboneleri).',
    fields: {
      topic_arn: { label: 'Konu ARN', help: 'SNS konusunun ARN değeri.' },
      region: { label: 'Bölge (isteğe bağlı)', help: 'Boş bırakılırsa ARN içindeki bölge kullanılır.' },
      access_key: { label: 'Erişim anahtarı (Access key ID)', help: 'Yalnız sns:Publish izni olan bir IAM kullanıcısı önerilir.' },
      secret_key: { label: 'Gizli anahtar (Secret access key)', help: 'Kayıttan sonra gösterilmez.' },
      session_token: { label: 'Oturum belirteci (isteğe bağlı)', help: 'Yalnız geçici kimlik bilgileri (STS) için.' },
    },
  },
  dingtalk: {
    help: 'DingTalk grup robotuna Markdown ileti gönderir.',
    fields: {
      webhook_url: { label: 'Webhook adresi', help: 'Grup ayarları › Robotlar › Özel robot eklenince verilen access_token içeren adres.' },
      secret: { label: 'İmza anahtarı (isteğe bağlı)', help: 'Robotta “imza” güvenlik ayarı seçildiyse SEC ile başlayan anahtar.' },
    },
  },
  wecom: {
    help: 'WeCom (WeChat Work) grup robotuna Markdown ileti gönderir.',
    fields: {
      webhook_url: { label: 'Webhook adresi', help: 'Grup sohbeti › Grup robotu ekle sonrası verilen key içeren adres.' },
    },
  },
  zulip: {
    help: 'Zulip kanalına (stream) bot hesabıyla ileti gönderir.',
    fields: {
      url: { label: 'Zulip adresi', help: 'Kuruluşunuzun Zulip adresi.' },
      bot_email: { label: 'Bot e-postası', help: 'Kişisel ayarlar › Botlar altında oluşturulan “gelen webhook” ya da “genel” botun e-postası.' },
      api_key: { label: 'API anahtarı', help: 'Botun API anahtarı; kayıttan sonra gösterilmez.' },
      stream: { label: 'Kanal (stream)', help: 'Bot bu kanala yazabilmeli.' },
      topic: { label: 'Konu (isteğe bağlı)', help: 'Boş bırakılırsa her izleyici kendi adıyla ayrı konuya yazar.' },
    },
  },
  feishu: {
    help: 'Feishu ya da Lark grubundaki özel robota metin iletisi gönderir.',
    fields: {
      webhook_url: { label: 'Webhook adresi', help: 'Grup ayarları › Botlar › Özel bot eklenince verilen adres (open.feishu.cn ya da open.larksuite.com).' },
      secret: { label: 'İmza anahtarı (isteğe bağlı)', help: 'Bot güvenlik ayarında “imza doğrulama” açıksa verilen anahtar.' },
    },
  },
  threema: {
    help: 'Threema Gateway (temel kip) ile Threema iletisi gönderir; ileti başına Gateway kredisi harcanır.',
    fields: {
      gateway_id: { label: 'Gateway kimliği', help: 'gateway.threema.ch’de alınan, * ile başlayan 8 karakterlik kimlik.' },
      secret: { label: 'Gateway anahtarı', help: 'Gateway kimliğinin API anahtarı (secret); kayıttan sonra gösterilmez.' },
      recipient_type: { label: 'Alıcı türü', identity: 'Threema kimliği', phone: 'Telefon numarası', email: 'E-posta adresi' },
      recipient: { label: 'Alıcı', help: 'Threema kimliği (8 karakter), ülke koduyla telefon (905321234567) ya da alıcının Threema’ya bağlı e-postası.' },
    },
  },
  pagertree: {
    help: 'PagerTree’de uyarı açar ve düzelince çözer.',
    fields: {
      integration_url: { label: 'Entegrasyon adresi', help: 'PagerTree’de “Webhook” türünde entegrasyon oluşturunca verilen adres.' },
      urgency: {
        label: 'Aciliyet',
        help: 'Uyarı düzeyindeki olaylar en çok “orta” gönderilir.',
        silent: 'Sessiz (silent)',
        low: 'Düşük (low)',
        medium: 'Orta (medium)',
        high: 'Yüksek (high)',
        critical: 'Kritik (critical)',
      },
      keep_open: { label: 'Düzelince açık bırak', help: 'Açıksa izleyici düzelince PagerTree uyarısı çözülmez; elle kapatılır.' },
    },
  },
  homeassistant: {
    help: 'Home Assistant notify servisi üzerinden bildirim gönderir (mobil uygulama vb.).',
    fields: {
      url: { label: 'Home Assistant adresi' },
      token: { label: 'Uzun ömürlü erişim jetonu', help: 'Profil › Güvenlik › Uzun Ömürlü Erişim Jetonları' },
      service: {
        label: 'Bildirim servisi',
        help: '“notify.” öneki olmadan.',
        pattern: 'Bildirim servisi yalnızca küçük harf, rakam ve alt çizgi içerebilir (notify. öneki olmadan).',
      },
    },
  },
  netgsm: {
    help: 'Netgsm üzerinden Türkiye numaralarına SMS gönderir.',
    fields: {
      usercode: { label: 'Kullanıcı kodu' },
      password: { label: 'API şifresi' },
      msgheader: { label: 'Gönderici başlığı', placeholder: 'FIRMA', help: 'Netgsm’de onaylı başlık.' },
      gsm: { label: 'Telefon numaraları', help: 'Virgülle ayırın. 0, 90 ve +90 önekleri otomatik düzeltilir.' },
      turkish_chars: {
        label: 'Türkçe karakterler',
        help: 'Açıksa ç, ğ, ı, ö, ş, ü korunur (SMS başına karakter hakkı azalabilir).',
      },
    },
  },
  twilio: {
    help: 'Twilio ile SMS gönderir ya da sesli arama yapar (ileti okunur).',
    fields: {
      from: { label: 'Gönderen numara', help: 'Ülke koduyla, + ile başlayarak.' },
      to: { label: 'Alıcı numaralar', help: 'Virgülle ayırın; her numara + ve ülke koduyla.' },
      mode: {
        label: 'Gönderim biçimi',
        call: 'Sesli arama',
        both: 'SMS + sesli arama',
        help: 'Aramada olay başlığı Türkçe ya da İngilizce okunur; arama ücreti Twilio hesabınızdan düşer.',
      },
      call_loops: { label: 'Okuma sayısı', help: 'Arama açıldığında iletinin kaç kez okunacağı.' },
    },
  },
  pushbullet: {
    help: 'Pushbullet bildirimi gönderir.',
    fields: {
      access_token: { label: 'Erişim jetonu', help: 'Ayarlar › Erişim Jetonları' },
      channel_tag: { label: 'Kanal etiketi', help: 'Cihaz kimliği ile birlikte kullanılamaz.' },
      device_iden: { label: 'Cihaz kimliği', help: 'Boşsa tüm cihazlarınıza gider.' },
    },
  },
  bark: {
    help: 'Bark uygulamasına iOS bildirimi gönderir.',
    fields: {
      server: { label: 'Sunucu adresi' },
      device_key: { label: 'Cihaz anahtarı' },
      sound: { label: 'Ses' },
      group: { label: 'Grup' },
    },
  },
  line: {
    help: 'LINE Messaging API ile mesaj gönderir (LINE Notify kapatıldı).',
    fields: {
      channel_access_token: { label: 'Kanal erişim jetonu' },
      to: {
        label: 'Alıcı kimliği',
        help: 'Kullanıcı (U…), grup (C…) veya oda (R…) kimliği.',
        pattern: 'Alıcı ID’si U, C veya R ile başlayan 33 karakterlik bir kimlik olmalı.',
      },
    },
  },
  webpush: {
    label: 'Tarayıcı bildirimi (Web Push)',
    help: 'Panele giriş yapan kullanıcıların tarayıcılarına ve ana ekrana eklenmiş uygulamaya doğrudan bildirim gönderir. Kullanıcılar Ayarlar → Hesabım → Tarayıcı bildirimleri’nden cihazlarını kaydeder; müşteri hesapları yalnızca görebildikleri monitörlerin bildirimini alır.',
    fields: {
      users: { label: 'Kullanıcılar', help: 'Virgülle ayrılmış kullanıcı adları. Boş bırakılırsa cihaz kaydetmiş herkese gider.' },
    },
  },
  ios: {
    label: 'iOS uygulaması',
    help: 'Bekci iOS uygulamasında bildirimleri açmış cihazlara anlık bildirim gönderir. Sorun bildirimlerinde kilit ekranından Onayla ve 1 saat ertele seçilebilir. Panelde APNs anahtarı (APNS_KEY_FILE) ya da push rölesi (RELAY_URL) ayarlı olmalı; müşteri hesapları yalnızca görebildikleri monitörlerin bildirimini alır.',
    fields: {
      users: { label: 'Kullanıcılar', help: 'Virgülle ayrılmış kullanıcı adları. Boş bırakılırsa uygulamada bildirim açmış herkese gider.' },
    },
  },
  github: {
    help: 'Kesinti başlayınca GitHub deposunda issue açar (bekci etiketiyle), hatırlatmalar yorum olarak düşer, düzelince yorum yazıp kapatır. Test bildirimi issue açmaz, yalnız depo erişimini dener.',
    fields: {
      repo: { label: 'Depo', help: 'sahip/depo biçiminde' },
      token: { label: 'Belirteç', help: 'İnce ayarlı belirteç: yalnız bu depo, Issues okuma ve yazma' },
      labels: { label: 'Ek etiketler', help: 'Virgülle; bekci etiketi her zaman eklenir' },
      api_url: { label: 'API adresi', help: 'Yalnız GitHub Enterprise için (ör. https://ghe.firma.com/api/v3); boşsa github.com' },
    },
  },
  jira: {
    help: 'Kesinti başlayınca Jira projesinde kayıt açar, hatırlatmalar yorum olarak düşer, düzelince yorum yazıp iş akışındaki ilk "Bitti" geçişini uygular. Test bildirimi kayıt açmaz, yalnız projeye erişimi dener.',
    fields: {
      base_url: { label: 'Jira adresi' },
      email: { label: 'E-posta', help: 'Jira Cloud hesabı; Data Center kişisel erişim belirteci için boş bırakın' },
      api_token: { label: 'API belirteci', help: 'Cloud: id.atlassian.com › Güvenlik › API belirteçleri' },
      project: { label: 'Proje anahtarı' },
      issue_type: { label: 'Kayıt türü', help: 'Projede tanımlı ad (Task, Bug, Incident)' },
      labels: { label: 'Ek etiketler' },
    },
  },
  apprise: {
    help: 'Kendi Apprise API sunucunuz üzerinden 100’den fazla servise gönderir.',
    fields: {
      server: { label: 'Apprise sunucu adresi' },
      urls: { label: 'Apprise URL’leri', help: 'Birden fazla adresi virgülle ayırın. Gizli bilgi olarak saklanır.' },
    },
  },
};

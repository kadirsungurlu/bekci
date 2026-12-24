// Monitör tipleri kayıt defteri.
//
// Yeni bir tip eklemek için (ör. veritabanı, docker, grpc, mqtt, smtp …):
//  1. api.ts'teki MonitorType birliğine sunucudaki tip adını ekleyin.
//  2. Aşağıdaki MONITOR_TYPES listesine bir kayıt ekleyin. `fields` verilirse
//     form bu alanları genel alan çiziciyle (ConfigFields) gösterir ve config
//     nesnesini alan anahtarlarından kurar; özel bir arayüz gerekiyorsa
//     MonitorForm.svelte'e o tip için bir bölüm eklenir.
//  3. Tip sunucuda gizli alan döndürüyorsa (maskeli "••••••") alanı `secret`
//     yapın; değer değiştirilmezse maske aynen geri gönderilir.
//
// Alan kuralları: zorunlu ve sık kullanılan alanlar ana bölümde, geri kalanı
// `advanced: true` ile "Gelişmiş ayarlar"da. `showIf` ile koşullu alanlar
// gizliyken varsayılan değerleriyle gönderilir (sunucu çoğunu zaten temizler).
//
// Dil: metinler (ad, açıklama, alan etiketi/yardımı, seçenek adları) getter'dır;
// her okumada geçerli dilde döner (lib/i18n/{tr,en}/monitorTypes.ts). Bu nesneleri
// yaymayın ({ ...alan }) — yayma getter'ı o anki dilde dondurur. Teknik adlar
// (HTTP(S), Ping, PostgreSQL, OID …) düz metin olarak kalır.

import type { MonitorType } from "./api";
import type { Field, FieldKind } from "./notifyTypes";
import type { IconName } from "../components/Icon.svelte";
import { t, type TKey } from "./i18n";

export type TypeCategory = "web" | "network" | "database" | "system";

export const CATEGORY_LABELS: Record<TypeCategory, string> = {
  get web() {
    return t("monitorTypes.categories.web");
  },
  get network() {
    return t("monitorTypes.categories.network");
  },
  get database() {
    return t("monitorTypes.categories.database");
  },
  get system() {
    return t("monitorTypes.categories.system");
  },
};

export const CATEGORY_ORDER: TypeCategory[] = [
  "web",
  "network",
  "database",
  "system",
];

/** Monitör ayar alanı: bildirim alanlarına ek olarak PEM, koşul ve bölüm bilgisi. */
export interface CfgField extends Omit<Field, "kind"> {
  kind: FieldKind | "pem";
  /** PEM alanı sunucuda gizli tutuluyor (maskeli döner). */
  secret?: boolean;
  /** "Gelişmiş ayarlar" bölümünde gösterilir. */
  advanced?: boolean;
  /** Yalnızca koşul sağlanınca gösterilir; gizliyken varsayılan değeri gönderilir. */
  showIf?: (v: Record<string, string>) => boolean;
  /** Bu alandan önce gösterilecek alt başlık (ve isteğe bağlı açıklaması). */
  section?: string;
  sectionHelp?: string;
  /** Tek satırlık alan eş aralıklı yazı tipiyle gösterilir (OID, seçici vb.). */
  mono?: boolean;
  /** Ad boşken bu alandan ad önerilir. */
  suggestName?: boolean;
}

export interface MonitorTypeDef {
  key: MonitorType;
  /** Tip seçicideki ad. */
  label: string;
  /** Listelerdeki kısa rozet. */
  badge: string;
  /** Tip seçicideki tek satırlık açıklama. */
  desc: string;
  /** Formda alanların üstünde gösterilen açıklama. */
  about?: string;
  /** Formda gösterilen uyarı/ipucu kutusu. */
  note?: string;
  icon: IconName;
  category: TypeCategory;
  /** Arama için ek anahtar kelimeler (iki dilde; gösterilmez). */
  keywords?: string;
  /** Zaman aşımı ayarı anlamlı mı (push ve grup kendi başına istek atmaz). */
  timeout?: boolean;
  /** "Ters mod" anlamlı mı. */
  upsideDown?: boolean;
  /** Kontrol noktalarında (uzak konumlarda) çalıştırılabilir mi. */
  remote?: boolean;
  /** Özel form bölümü olmayan tipler için genel alanlar. */
  fields?: CfgField[];
}

// Ortak alan parçaları --------------------------------------------------------------------

const PORT_RE = /^\d{1,5}$/;

/** Çevrilen seçenek: { v, l } — l her okumada geçerli dilde. */
const opt = (v: string, key: TKey) => ({
  v,
  get l() {
    return t(key);
  },
});

const host = (
  ph: () => string = () => t("monitorTypes.ph.dbHost"),
): CfgField => ({
  key: "host",
  get label() {
    return t("monitorTypes.f.host");
  },
  kind: "text",
  get placeholder() {
    return ph();
  },
  required: true,
  suggestName: true,
});

/** Port alanı; help sözlük anahtarıdır. */
const port = (
  def: number,
  o: { required?: boolean; help?: TKey; advanced?: boolean } = {},
): CfgField => ({
  key: "port",
  get label() {
    return t("monitorTypes.f.port");
  },
  kind: "number",
  def,
  min: 1,
  max: 65535,
  pattern: PORT_RE,
  get patternMsg() {
    return t("monitorTypes.f.portRange");
  },
  required: o.required,
  advanced: o.advanced,
  get help() {
    return o.help ? t(o.help) : undefined;
  },
});

const ignoreTls = (
  o: { help?: TKey; showIf?: CfgField["showIf"] } = {},
): CfgField => ({
  key: "ignore_tls",
  get label() {
    return t("monitorTypes.f.ignoreTls");
  },
  kind: "bool",
  get help() {
    return t(o.help ?? "monitorTypes.f.ignoreTlsHelp");
  },
  advanced: true,
  showIf: o.showIf,
});

interface CredOpts {
  optional?: boolean;
  required?: boolean;
  showIf?: CfgField["showIf"];
  placeholder?: TKey;
  section?: TKey;
}

const username = (o: CredOpts = {}): CfgField => ({
  key: "username",
  get label() {
    return t("common.username");
  },
  kind: "text",
  optional: o.optional,
  required: o.required,
  showIf: o.showIf,
  get placeholder() {
    return o.placeholder ? t(o.placeholder) : undefined;
  },
  get section() {
    return o.section ? t(o.section) : undefined;
  },
});

const password = (o: CredOpts = {}): CfgField => ({
  key: "password",
  get label() {
    return t("common.password");
  },
  kind: "secret",
  optional: o.optional,
});

/** E-posta gidiş-dönüş alanları (SMTP + IMAP çifti, öneki farklı). */
const mailRTHost = (key: string): CfgField => ({
  key,
  get label() {
    return t("monitorTypes.f.host");
  },
  kind: "text",
  get placeholder() {
    return t("monitorTypes.ph.mailHost");
  },
  required: true,
});

const mailRTPort = (key: string, def: number, help: TKey): CfgField => ({
  ...port(def, { help }),
  key,
});

const mailRTSec = (key: string, def: string): CfgField => ({
  key,
  get label() {
    return t("monitorTypes.f.smtp.security");
  },
  kind: "select",
  def,
  wide: true,
  options: [
    opt("tls", "monitorTypes.f.smtp.secTls"),
    { v: "starttls", l: "STARTTLS" },
    opt("none", "monitorTypes.f.smtp.secNone"),
  ],
});

const mailRTText = (
  key: string,
  label: TKey,
  o: { optional?: boolean; help?: TKey; placeholder?: string } = {},
): CfgField => ({
  key,
  get label() {
    return t(label);
  },
  kind: "text",
  optional: o.optional,
  required: !o.optional,
  placeholder: o.placeholder,
  get help() {
    return o.help ? t(o.help) : undefined;
  },
});

/** MySQL, PostgreSQL ve MSSQL'in ortak alanları; tls alanı `advanced: true` ile verilir. */
function sqlFields(def: number, tls: CfgField): CfgField[] {
  return [
    host(),
    port(def),
    username({ placeholder: "monitorTypes.ph.dbUser" }),
    password(),
    {
      key: "database",
      get label() {
        return t("monitorTypes.f.database");
      },
      kind: "text",
      optional: true,
      wide: true,
    },
    {
      key: "query",
      get label() {
        return t("monitorTypes.f.query");
      },
      kind: "text",
      def: "SELECT 1",
      mono: true,
      wide: true,
      advanced: true,
    },
    {
      key: "expected",
      get label() {
        return t("monitorTypes.f.expectedResult");
      },
      kind: "text",
      optional: true,
      advanced: true,
      get help() {
        return t("monitorTypes.f.expectedResultHelp");
      },
    },
    tls,
  ];
}

/** Karşılaştırma işleçleri (MQTT JSON, SNMP, HTTP JSON). */
const cmpOps = () => [
  opt("==", "monitorTypes.ops.eq"),
  opt("!=", "monitorTypes.ops.ne"),
  opt("contains", "monitorTypes.ops.contains"),
  opt(">", "monitorTypes.ops.gt"),
  opt(">=", "monitorTypes.ops.ge"),
  opt("<", "monitorTypes.ops.lt"),
  opt("<=", "monitorTypes.ops.le"),
];

/** Prometheus metrik eşiği koşulları (ÜRÜN-100; contains/exists yok). */
export const PROM_OPS: { v: string; l: string }[] = cmpOps().filter(
  (o) => o.v !== "contains",
);

/** HTTP JSON kontrolünün koşulları (formdaki seçici). */
export const JSON_OPS: { v: string; l: string }[] = [
  ...cmpOps(),
  opt("exists", "monitorTypes.ops.exists"),
];

const hasTopic = (v: Record<string, string>) => !!v.topic?.trim();
const isV3 = (v: Record<string, string>) => v.version === "v3";

// Kayıt defteri ---------------------------------------------------------------------------

export const MONITOR_TYPES: MonitorTypeDef[] = [
  // Web
  {
    key: "http",
    label: "HTTP(S)",
    badge: "HTTP",
    get desc() {
      return t("monitorTypes.types.http.desc");
    },
    icon: "globe",
    category: "web",
    keywords: "web site api url https keyword json",
  },
  {
    key: "http_steps",
    get label() {
      return t("monitorTypes.types.http_steps.label");
    },
    badge: "HTTP+",
    get desc() {
      return t("monitorTypes.types.http_steps.desc");
    },
    icon: "list",
    category: "web",
    keywords:
      "api akış flow login giriş token adım step multi transaction senaryo scenario",
    timeout: true,
    remote: true,
  },

  // Ağ ve protokoller
  {
    key: "tcp",
    label: "TCP Port",
    badge: "TCP",
    get desc() {
      return t("monitorTypes.types.tcp.desc");
    },
    icon: "plug",
    category: "network",
  },
  {
    key: "udp",
    get label() {
      return t("monitorTypes.types.udp.label");
    },
    badge: "UDP",
    get desc() {
      return t("monitorTypes.types.udp.desc");
    },
    get about() {
      return t("monitorTypes.types.udp.about");
    },
    icon: "plug",
    category: "network",
    keywords: "udp port datagram syslog dns radius",
    fields: [
      host(() => t("monitorTypes.ph.udpHost")),
      port(53, { required: true }),
      {
        key: "send",
        get label() {
          return t("monitorTypes.f.udp.send");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.udp.sendHelp");
        },
      },
      {
        key: "send_hex",
        get label() {
          return t("monitorTypes.f.udp.sendHex");
        },
        kind: "bool",
        advanced: true,
        get help() {
          return t("monitorTypes.f.udp.sendHexHelp");
        },
      },
      {
        key: "expect",
        get label() {
          return t("monitorTypes.f.udp.expect");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.udp.expectHelp");
        },
      },
      {
        key: "expect_reply",
        get label() {
          return t("monitorTypes.f.udp.expectReply");
        },
        kind: "bool",
        def: "true",
        advanced: true,
        showIf: (v) => !v.expect?.trim(),
        get help() {
          return t("monitorTypes.f.udp.expectReplyHelp");
        },
      },
    ],
  },
  {
    key: "ping",
    label: "Ping",
    badge: "PING",
    get desc() {
      return t("monitorTypes.types.ping.desc");
    },
    icon: "radio",
    category: "network",
    keywords: "icmp",
  },
  {
    key: "dns",
    label: "DNS",
    badge: "DNS",
    get desc() {
      return t("monitorTypes.types.dns.desc");
    },
    icon: "server",
    category: "network",
  },
  {
    key: "tlscert",
    get label() {
      return t("monitorTypes.types.tlscert.label");
    },
    badge: "TLS",
    get desc() {
      return t("monitorTypes.types.tlscert.desc");
    },
    get about() {
      return t("monitorTypes.types.tlscert.about");
    },
    icon: "certificate",
    category: "network",
    keywords: "ssl sertifika certificate imap ldaps",
    fields: [
      host(() => t("monitorTypes.ph.mailHost")),
      port(443, { required: true, help: "monitorTypes.f.tlscert.portHelp" }),
      {
        key: "server_name",
        get label() {
          return t("monitorTypes.f.tlscert.sni");
        },
        kind: "text",
        optional: true,
        advanced: true,
        get help() {
          return t("monitorTypes.f.tlscert.sniHelp");
        },
      },
      ignoreTls({ help: "monitorTypes.f.tlscert.ignoreHelp" }),
      {
        key: "min_tls",
        get label() {
          return t("monitorTypes.f.tlscert.minTls");
        },
        kind: "select",
        def: "",
        advanced: true,
        options: [
          opt("", "monitorTypes.f.tlscert.minTlsAny"),
          { v: "1.2", l: "TLS 1.2" },
          { v: "1.3", l: "TLS 1.3" },
        ],
        get help() {
          return t("monitorTypes.f.tlscert.minTlsHelp");
        },
      },
      {
        key: "ocsp",
        get label() {
          return t("monitorTypes.f.tlscert.ocsp");
        },
        kind: "bool",
        advanced: true,
        get help() {
          return t("monitorTypes.f.tlscert.ocspHelp");
        },
      },
    ],
  },
  {
    key: "smtp",
    get label() {
      return t("monitorTypes.types.smtp.label");
    },
    badge: "SMTP",
    get desc() {
      return t("monitorTypes.types.smtp.desc");
    },
    get about() {
      return t("monitorTypes.types.smtp.about");
    },
    icon: "mail",
    category: "network",
    keywords: "e-posta mail eposta email starttls",
    fields: [
      host(() => t("monitorTypes.ph.mailHost")),
      port(25, { help: "monitorTypes.f.smtp.portHelp" }),
      {
        key: "security",
        get label() {
          return t("monitorTypes.f.smtp.security");
        },
        kind: "select",
        def: "none",
        wide: true,
        options: [
          opt("none", "monitorTypes.f.smtp.secNone"),
          { v: "starttls", l: "STARTTLS" },
          opt("tls", "monitorTypes.f.smtp.secTls"),
        ],
      },
      ignoreTls({ showIf: (v) => v.security !== "none" }),
      {
        key: "expected_banner",
        get label() {
          return t("monitorTypes.f.smtp.banner");
        },
        kind: "text",
        optional: true,
        advanced: true,
        placeholder: "ESMTP",
        get help() {
          return t("monitorTypes.f.smtp.bannerHelp");
        },
      },
    ],
  },
  {
    key: "rbl",
    get label() {
      return t("monitorTypes.types.rbl.label");
    },
    badge: "RBL",
    get desc() {
      return t("monitorTypes.types.rbl.desc");
    },
    get about() {
      return t("monitorTypes.types.rbl.about");
    },
    icon: "mail",
    category: "network",
    keywords: "dnsbl blacklist kara liste spamhaus spam",
    fields: [
      {
        key: "host",
        get label() {
          return t("monitorTypes.f.rbl.host");
        },
        kind: "text",
        get placeholder() {
          return t("monitorTypes.ph.mailHost");
        },
        required: true,
        suggestName: true,
        get help() {
          return t("monitorTypes.f.rbl.hostHelp");
        },
      },
      {
        key: "lists",
        get label() {
          return t("monitorTypes.f.rbl.lists");
        },
        kind: "textarea",
        optional: true,
        mono: true,
        placeholder: "zen.spamhaus.org",
        get help() {
          return t("monitorTypes.f.rbl.listsHelp");
        },
      },
      {
        key: "server",
        get label() {
          return t("monitorTypes.f.rbl.server");
        },
        kind: "text",
        optional: true,
        advanced: true,
        get help() {
          return t("monitorTypes.f.rbl.serverHelp");
        },
      },
      port(53, { advanced: true }),
    ],
  },
  {
    key: "mailauth",
    get label() {
      return t("monitorTypes.types.mailauth.label");
    },
    badge: "SPF",
    get desc() {
      return t("monitorTypes.types.mailauth.desc");
    },
    get about() {
      return t("monitorTypes.types.mailauth.about");
    },
    icon: "mail",
    category: "network",
    keywords: "spf dmarc dkim mx mta-sts tls-rpt bimi vmc email posta e-posta domain alan adı",
    fields: [
      {
        key: "host",
        get label() {
          return t("monitorTypes.f.mailauth.host");
        },
        kind: "text",
        placeholder: "example.com",
        required: true,
        suggestName: true,
        get help() {
          return t("monitorTypes.f.mailauth.hostHelp");
        },
      },
      {
        key: "selectors",
        get label() {
          return t("monitorTypes.f.mailauth.selectors");
        },
        kind: "textarea",
        optional: true,
        mono: true,
        placeholder: "google",
        get help() {
          return t("monitorTypes.f.mailauth.selectorsHelp");
        },
      },
      {
        key: "dmarc_none",
        get label() {
          return t("monitorTypes.f.mailauth.dmarc_none");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.mailauth.dmarc_noneHelp");
        },
      },
      {
        key: "no_mx",
        get label() {
          return t("monitorTypes.f.mailauth.no_mx");
        },
        kind: "bool",
        advanced: true,
        get help() {
          return t("monitorTypes.f.mailauth.no_mxHelp");
        },
      },
      {
        key: "mta_sts",
        get label() {
          return t("monitorTypes.f.mailauth.mta_sts");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.mailauth.mta_stsHelp");
        },
      },
      {
        key: "sts_enforce",
        get label() {
          return t("monitorTypes.f.mailauth.sts_enforce");
        },
        kind: "bool",
        showIf: (v) => v.mta_sts === "true",
        get help() {
          return t("monitorTypes.f.mailauth.sts_enforceHelp");
        },
      },
      {
        key: "tls_rpt",
        get label() {
          return t("monitorTypes.f.mailauth.tls_rpt");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.mailauth.tls_rptHelp");
        },
      },
      {
        key: "bimi",
        get label() {
          return t("monitorTypes.f.mailauth.bimi");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.mailauth.bimiHelp");
        },
      },
      {
        key: "bimi_selector",
        get label() {
          return t("monitorTypes.f.mailauth.bimi_selector");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "default",
        showIf: (v) => v.bimi === "true",
        get help() {
          return t("monitorTypes.f.mailauth.bimi_selectorHelp");
        },
      },
      {
        key: "bimi_vmc",
        get label() {
          return t("monitorTypes.f.mailauth.bimi_vmc");
        },
        kind: "bool",
        showIf: (v) => v.bimi === "true",
        get help() {
          return t("monitorTypes.f.mailauth.bimi_vmcHelp");
        },
      },
      {
        key: "server",
        get label() {
          return t("monitorTypes.f.rbl.server");
        },
        kind: "text",
        optional: true,
        advanced: true,
        get help() {
          return t("monitorTypes.f.mailauth.serverHelp");
        },
      },
      port(53, { advanced: true }),
    ],
  },
  {
    key: "ct",
    get label() {
      return t("monitorTypes.types.ct.label");
    },
    badge: "CT",
    get desc() {
      return t("monitorTypes.types.ct.desc");
    },
    get about() {
      return t("monitorTypes.types.ct.about");
    },
    icon: "certificate",
    category: "web",
    keywords:
      "ct certificate transparency sertifika şeffaflık crt.sh yeni sertifika phishing ssl tls issuer sağlayıcı",
    fields: [
      {
        key: "domain",
        get label() {
          return t("monitorTypes.f.ct.domain");
        },
        kind: "text",
        mono: true,
        placeholder: "ornek.com",
        suggestName: true,
        get help() {
          return t("monitorTypes.f.ct.domainHelp");
        },
      },
      {
        key: "include_subdomains",
        get label() {
          return t("monitorTypes.f.ct.subs");
        },
        kind: "bool",
        def: "true",
      },
      {
        key: "change_alert",
        get label() {
          return t("monitorTypes.f.ct.change");
        },
        kind: "bool",
        def: "true",
        get help() {
          return t("monitorTypes.f.ct.changeHelp");
        },
      },
      {
        key: "allowed_issuers",
        get label() {
          return t("monitorTypes.f.ct.issuers");
        },
        kind: "textarea",
        optional: true,
        placeholder: "Let's Encrypt",
        get help() {
          return t("monitorTypes.f.ct.issuersHelp");
        },
      },
    ],
  },
  {
    key: "statuspage",
    get label() {
      return t("monitorTypes.types.statuspage.label");
    },
    badge: "STATUS",
    get desc() {
      return t("monitorTypes.types.statuspage.desc");
    },
    get about() {
      return t("monitorTypes.types.statuspage.about");
    },
    icon: "globe",
    category: "web",
    keywords:
      "statuspage durum sayfası status page saas github cloudflare atlassian bağımlılık dependency vendor",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.statuspage.url");
        },
        kind: "url",
        wide: true,
        placeholder: "https://www.githubstatus.com",
        get help() {
          return t("monitorTypes.f.statuspage.urlHelp");
        },
      },
      {
        key: "component",
        get label() {
          return t("monitorTypes.f.statuspage.component");
        },
        kind: "text",
        optional: true,
        placeholder: "API Requests",
        get help() {
          return t("monitorTypes.f.statuspage.componentHelp");
        },
      },
      {
        key: "down_on",
        get label() {
          return t("monitorTypes.f.statuspage.downOn");
        },
        kind: "select",
        def: "major",
        options: [
          opt("minor", "monitorTypes.f.statuspage.minor"),
          opt("major", "monitorTypes.f.statuspage.major"),
          opt("critical", "monitorTypes.f.statuspage.critical"),
        ],
        get help() {
          return t("monitorTypes.f.statuspage.downOnHelp");
        },
      },
    ],
  },
  {
    key: "kuma_status",
    label: "Uptime Kuma",
    badge: "KUMA",
    get desc() {
      return t("monitorTypes.types.kuma_status.desc");
    },
    get about() {
      return t("monitorTypes.types.kuma_status.about");
    },
    icon: "globe",
    category: "web",
    keywords: "uptime kuma durum sayfası status page heartbeat kalp atışı",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.kuma_status.url");
        },
        kind: "text",
        placeholder: "https://kuma.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.kuma_status.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.kuma_status.urlHelp");
        },
      },
      {
        key: "slug",
        get label() {
          return t("monitorTypes.f.kuma_status.slug");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "ana-sayfa",
        get help() {
          return t("monitorTypes.f.kuma_status.slugHelp");
        },
      },
      {
        key: "names",
        get label() {
          return t("monitorTypes.f.kuma_status.names");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.kuma_status.namesHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.kuma_status.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.kuma_status.maxDownHelp");
        },
      },
      {
        key: "pending_down",
        get label() {
          return t("monitorTypes.f.kuma_status.pendingDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.kuma_status.pendingDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "snds",
    get label() {
      return t("monitorTypes.types.snds.label");
    },
    badge: "SNDS",
    get desc() {
      return t("monitorTypes.types.snds.desc");
    },
    get about() {
      return t("monitorTypes.types.snds.about");
    },
    icon: "mail",
    category: "network",
    keywords:
      "snds microsoft outlook hotmail itibar reputation spam engel block",
    fields: [
      {
        key: "key",
        get label() {
          return t("monitorTypes.f.snds.key");
        },
        kind: "secret",
        get help() {
          return t("monitorTypes.f.snds.keyHelp");
        },
      },
      {
        key: "ips",
        get label() {
          return t("monitorTypes.f.snds.ips");
        },
        kind: "textarea",
        optional: true,
        mono: true,
        placeholder: "203.0.113.10",
        get help() {
          return t("monitorTypes.f.snds.ipsHelp");
        },
      },
      {
        key: "yellow_down",
        get label() {
          return t("monitorTypes.f.snds.yellowDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.snds.yellowDownHelp");
        },
      },
    ],
  },
  {
    key: "ntp",
    get label() {
      return t("monitorTypes.types.ntp.label");
    },
    badge: "NTP",
    get desc() {
      return t("monitorTypes.types.ntp.desc");
    },
    get about() {
      return t("monitorTypes.types.ntp.about");
    },
    icon: "clock",
    category: "network",
    keywords: "ntp sntp saat time clock chrony",
    fields: [
      {
        key: "host",
        get label() {
          return t("monitorTypes.f.ntp.host");
        },
        kind: "text",
        get placeholder() {
          return t("monitorTypes.ph.ntpHost");
        },
        required: true,
        suggestName: true,
      },
      {
        key: "max_offset_ms",
        get label() {
          return t("monitorTypes.f.ntp.maxOffset");
        },
        kind: "number",
        def: 500,
        min: 1,
        max: 3600000,
        pattern: /^\d{1,7}$/,
        get patternMsg() {
          return t("monitorTypes.f.ntp.maxOffsetMsg");
        },
        get help() {
          return t("monitorTypes.f.ntp.maxOffsetHelp");
        },
      },
      {
        key: "max_stratum",
        get label() {
          return t("monitorTypes.f.ntp.maxStratum");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 15,
        pattern: /^\d{1,2}$/,
        get patternMsg() {
          return t("monitorTypes.f.ntp.maxStratumMsg");
        },
        advanced: true,
        get help() {
          return t("monitorTypes.f.ntp.maxStratumHelp");
        },
      },
      port(123, { advanced: true }),
    ],
  },
  {
    key: "sip",
    get label() {
      return t("monitorTypes.types.sip.label");
    },
    badge: "SIP",
    get desc() {
      return t("monitorTypes.types.sip.desc");
    },
    get about() {
      return t("monitorTypes.types.sip.about");
    },
    icon: "radio",
    category: "network",
    keywords: "sip voip santral pbx asterisk freeswitch options telefon phone",
    fields: [
      {
        key: "host",
        get label() {
          return t("monitorTypes.f.sip.host");
        },
        kind: "text",
        get placeholder() {
          return t("monitorTypes.ph.sipHost");
        },
        required: true,
        suggestName: true,
      },
      {
        key: "transport",
        get label() {
          return t("monitorTypes.f.sip.transport");
        },
        kind: "select",
        def: "udp",
        options: [
          { v: "udp", l: "UDP" },
          { v: "tcp", l: "TCP" },
          { v: "tls", l: "TLS" },
        ],
      },
      {
        key: "only_2xx",
        get label() {
          return t("monitorTypes.f.sip.only2xx");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.sip.only2xxHelp");
        },
      },
      ignoreTls({ showIf: (v) => v.transport === "tls" }),
      {
        key: "port",
        get label() {
          return t("monitorTypes.f.port");
        },
        kind: "number",
        min: 1,
        max: 65535,
        pattern: PORT_RE,
        optional: true,
        get patternMsg() {
          return t("monitorTypes.f.portRange");
        },
        advanced: true,
        get placeholder() {
          return "5060";
        },
        get help() {
          return t("monitorTypes.f.sip.portHelp");
        },
      },
    ],
  },
  {
    key: "radius",
    get label() {
      return t("monitorTypes.types.radius.label");
    },
    badge: "RAD",
    get desc() {
      return t("monitorTypes.types.radius.desc");
    },
    get about() {
      return t("monitorTypes.types.radius.about");
    },
    icon: "radio",
    category: "network",
    keywords: "radius aaa freeradius nps isp wifi vpn 802.1x kimlik auth",
    fields: [
      host(() => t("monitorTypes.ph.radiusHost")),
      {
        key: "secret",
        get label() {
          return t("monitorTypes.f.radius.secret");
        },
        kind: "secret",
        get help() {
          return t("monitorTypes.f.radius.secretHelp");
        },
      },
      username({ optional: true, placeholder: "monitorTypes.ph.radiusUser" }),
      password({ optional: true }),
      {
        key: "expect",
        get label() {
          return t("monitorTypes.f.radius.expect");
        },
        kind: "select",
        def: "any",
        options: [
          {
            v: "any",
            get l() {
              return t("monitorTypes.f.radius.expectAny");
            },
          },
          {
            v: "accept",
            get l() {
              return t("monitorTypes.f.radius.expectAccept");
            },
          },
        ],
        get help() {
          return t("monitorTypes.f.radius.expectHelp");
        },
      },
      {
        key: "nas_identifier",
        get label() {
          return t("monitorTypes.f.radius.nasId");
        },
        kind: "text",
        optional: true,
        advanced: true,
        placeholder: "bekci",
      },
      port(1812, { advanced: true }),
    ],
  },
  {
    key: "ldap",
    get label() {
      return t("monitorTypes.types.ldap.label");
    },
    badge: "LDAP",
    get desc() {
      return t("monitorTypes.types.ldap.desc");
    },
    get about() {
      return t("monitorTypes.types.ldap.about");
    },
    icon: "server",
    category: "network",
    keywords:
      "ldap ldaps active directory ad dc domain openldap freeipa bind dizin kimlik auth",
    fields: [
      host(() => t("monitorTypes.ph.ldapHost")),
      port(389, { help: "monitorTypes.f.ldap.portHelp" }),
      {
        key: "security",
        get label() {
          return t("monitorTypes.f.smtp.security");
        },
        kind: "select",
        def: "none",
        wide: true,
        options: [
          opt("none", "monitorTypes.f.smtp.secNone"),
          { v: "starttls", l: "StartTLS" },
          opt("tls", "monitorTypes.f.ldap.secTls"),
        ],
      },
      ignoreTls({ showIf: (v) => v.security !== "none" }),
      {
        key: "bind_dn",
        get label() {
          return t("monitorTypes.f.ldap.bindDn");
        },
        kind: "text",
        optional: true,
        wide: true,
        placeholder: "cn=bekci,ou=Hizmet,dc=ornek,dc=com",
        get help() {
          return t("monitorTypes.f.ldap.bindDnHelp");
        },
      },
      password({ optional: true }),
      {
        key: "base_dn",
        get label() {
          return t("monitorTypes.f.ldap.baseDn");
        },
        kind: "text",
        optional: true,
        wide: true,
        placeholder: "dc=ornek,dc=com",
        get help() {
          return t("monitorTypes.f.ldap.baseDnHelp");
        },
      },
    ],
  },
  {
    key: "gameserver",
    get label() {
      return t("monitorTypes.types.gameserver.label");
    },
    badge: "GAME",
    get desc() {
      return t("monitorTypes.types.gameserver.desc");
    },
    get about() {
      return t("monitorTypes.types.gameserver.about");
    },
    icon: "server",
    category: "network",
    keywords:
      "oyun game minecraft steam source a2s counter-strike cs2 rust ark valheim tf2 gmod",
    fields: [
      {
        key: "protocol",
        get label() {
          return t("monitorTypes.f.gameserver.protocol");
        },
        kind: "select",
        def: "minecraft",
        options: [
          {
            v: "minecraft",
            get l() {
              return t("monitorTypes.f.gameserver.minecraft");
            },
          },
          {
            v: "a2s",
            get l() {
              return t("monitorTypes.f.gameserver.a2s");
            },
          },
        ],
      },
      host(() => t("monitorTypes.ph.gameHost")),
      {
        key: "min_players",
        get label() {
          return t("monitorTypes.f.gameserver.minPlayers");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        pattern: /^\d{1,6}$/,
        get patternMsg() {
          return t("monitorTypes.f.gameserver.minPlayersMsg");
        },
        get help() {
          return t("monitorTypes.f.gameserver.minPlayersHelp");
        },
        advanced: true,
      },
      {
        key: "port",
        get label() {
          return t("monitorTypes.f.port");
        },
        kind: "number",
        min: 1,
        max: 65535,
        pattern: PORT_RE,
        optional: true,
        get patternMsg() {
          return t("monitorTypes.f.portRange");
        },
        advanced: true,
        placeholder: "25565 / 27015",
        get help() {
          return t("monitorTypes.f.gameserver.portHelp");
        },
      },
    ],
  },
  {
    key: "sftp",
    get label() {
      return t("monitorTypes.types.sftp.label");
    },
    badge: "SFTP",
    get desc() {
      return t("monitorTypes.types.sftp.desc");
    },
    get about() {
      return t("monitorTypes.types.sftp.about");
    },
    icon: "terminal",
    category: "network",
    keywords: "sftp ssh dosya file yedek backup",
    fields: [
      host(() => t("monitorTypes.ph.fileHost")),
      port(22),
      username({ required: true }),
      password({ optional: true }),
      {
        key: "path",
        get label() {
          return t("monitorTypes.f.file.path");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "/var/yedek/gunluk.tgz",
        get help() {
          return t("monitorTypes.f.file.pathHelp");
        },
      },
      {
        key: "private_key",
        get label() {
          return t("monitorTypes.f.sftp.key");
        },
        kind: "pem",
        secret: true,
        advanced: true,
        placeholder: "-----BEGIN OPENSSH PRIVATE KEY-----",
        get help() {
          return t("monitorTypes.f.sftp.keyHelp");
        },
      },
      {
        key: "passphrase",
        get label() {
          return t("monitorTypes.f.sftp.passphrase");
        },
        kind: "secret",
        optional: true,
        advanced: true,
      },
      {
        key: "host_key",
        get label() {
          return t("monitorTypes.f.sftp.hostKey");
        },
        kind: "text",
        optional: true,
        advanced: true,
        mono: true,
        placeholder: "SHA256:...",
        get help() {
          return t("monitorTypes.f.sftp.hostKeyHelp");
        },
      },
    ],
  },
  {
    key: "ssh",
    get label() {
      return t("monitorTypes.types.ssh.label");
    },
    badge: "SSH",
    get desc() {
      return t("monitorTypes.types.ssh.desc");
    },
    get about() {
      return t("monitorTypes.types.ssh.about");
    },
    icon: "terminal",
    category: "network",
    keywords: "ssh host key anahtar parmak izi fingerprint openssh banner",
    fields: [
      host(() => t("monitorTypes.ph.fileHost")),
      port(22),
      {
        key: "host_key",
        get label() {
          return t("monitorTypes.f.ssh.hostKey");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "SHA256:...",
        get help() {
          return t("monitorTypes.f.ssh.hostKeyHelp");
        },
      },
      {
        key: "banner",
        get label() {
          return t("monitorTypes.f.ssh.banner");
        },
        kind: "text",
        optional: true,
        advanced: true,
        mono: true,
        placeholder: "OpenSSH_9",
        get help() {
          return t("monitorTypes.f.ssh.bannerHelp");
        },
      },
    ],
  },
  {
    key: "ftp",
    get label() {
      return t("monitorTypes.types.ftp.label");
    },
    badge: "FTP",
    get desc() {
      return t("monitorTypes.types.ftp.desc");
    },
    get about() {
      return t("monitorTypes.types.ftp.about");
    },
    icon: "archive",
    category: "network",
    keywords: "ftp ftps dosya file yedek backup tls",
    fields: [
      host(() => t("monitorTypes.ph.fileHost")),
      port(21, { help: "monitorTypes.f.ftp.portHelp" }),
      {
        key: "security",
        get label() {
          return t("monitorTypes.f.ftp.security");
        },
        kind: "select",
        def: "none",
        wide: true,
        options: [
          opt("none", "monitorTypes.f.ftp.secNone"),
          opt("explicit", "monitorTypes.f.ftp.secExplicit"),
          opt("implicit", "monitorTypes.f.ftp.secImplicit"),
        ],
      },
      ignoreTls({ showIf: (v) => v.security !== "none" }),
      username({ optional: true, placeholder: "monitorTypes.ph.anonymous" }),
      password({ optional: true }),
      {
        key: "path",
        get label() {
          return t("monitorTypes.f.file.path");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "/yedek",
        get help() {
          return t("monitorTypes.f.file.pathHelp");
        },
      },
    ],
  },
  {
    key: "mailrt",
    get label() {
      return t("monitorTypes.types.mailrt.label");
    },
    badge: "MAIL RT",
    get desc() {
      return t("monitorTypes.types.mailrt.desc");
    },
    get about() {
      return t("monitorTypes.types.mailrt.about");
    },
    icon: "mail",
    category: "network",
    keywords:
      "e-posta mail eposta email gidiş dönüş round trip teslim delivery smtp imap posta kutusu",
    fields: [
      {
        ...mailRTHost("smtp_host"),
        get section() {
          return t("monitorTypes.f.mailrt.smtpSection");
        },
      },
      mailRTPort("smtp_port", 587, "monitorTypes.f.mailrt.smtpPortHelp"),
      mailRTText("smtp_user", "common.username", {
        optional: true,
        help: "monitorTypes.f.mailrt.smtpUserHelp",
      }),
      {
        ...mailRTText("smtp_password", "common.password", { optional: true }),
        kind: "secret",
      },
      mailRTText("from", "monitorTypes.f.mailrt.from", {
        placeholder: "bekci@ornek.com",
      }),
      mailRTText("to", "monitorTypes.f.mailrt.to", {
        placeholder: "izleme@ornek.com",
      }),
      mailRTSec("smtp_security", "starttls"),
      {
        ...mailRTHost("imap_host"),
        get section() {
          return t("monitorTypes.f.mailrt.imapSection");
        },
        get sectionHelp() {
          return t("monitorTypes.f.mailrt.imapSectionHelp");
        },
      },
      mailRTPort("imap_port", 993, "monitorTypes.f.mail.imapPortHelp"),
      mailRTText("imap_user", "common.username"),
      { ...mailRTText("imap_password", "common.password"), kind: "secret" },
      mailRTSec("imap_security", "tls"),
      {
        ...mailRTText("folder", "monitorTypes.f.mailrt.folder", {
          optional: true,
          help: "monitorTypes.f.mailrt.folderHelp",
          placeholder: "INBOX",
        }),
        advanced: true,
      },
      ignoreTls(),
    ],
  },
  {
    key: "imap",
    get label() {
      return t("monitorTypes.types.imap.label");
    },
    badge: "IMAP",
    get desc() {
      return t("monitorTypes.types.imap.desc");
    },
    get about() {
      return t("monitorTypes.types.imap.about");
    },
    icon: "mail",
    category: "network",
    keywords:
      "e-posta mail eposta email posta kutusu mailbox imap tls starttls",
    fields: [
      host(() => t("monitorTypes.ph.mailHost")),
      port(993, { help: "monitorTypes.f.mail.imapPortHelp" }),
      {
        key: "security",
        get label() {
          return t("monitorTypes.f.smtp.security");
        },
        kind: "select",
        def: "tls",
        wide: true,
        options: [
          opt("tls", "monitorTypes.f.smtp.secTls"),
          { v: "starttls", l: "STARTTLS" },
          opt("none", "monitorTypes.f.smtp.secNone"),
        ],
      },
      ignoreTls({ showIf: (v) => v.security !== "none" }),
      {
        ...username({ optional: true }),
        get help() {
          return t("monitorTypes.f.mail.userHelp");
        },
      },
      password({ optional: true }),
    ],
  },
  {
    key: "pop3",
    get label() {
      return t("monitorTypes.types.pop3.label");
    },
    badge: "POP3",
    get desc() {
      return t("monitorTypes.types.pop3.desc");
    },
    get about() {
      return t("monitorTypes.types.pop3.about");
    },
    icon: "mail",
    category: "network",
    keywords: "e-posta mail eposta email posta kutusu mailbox pop3 tls stls",
    fields: [
      host(() => t("monitorTypes.ph.mailHost")),
      port(995, { help: "monitorTypes.f.mail.pop3PortHelp" }),
      {
        key: "security",
        get label() {
          return t("monitorTypes.f.smtp.security");
        },
        kind: "select",
        def: "tls",
        wide: true,
        options: [
          opt("tls", "monitorTypes.f.smtp.secTls"),
          { v: "starttls", l: "STLS" },
          opt("none", "monitorTypes.f.smtp.secNone"),
        ],
      },
      ignoreTls({ showIf: (v) => v.security !== "none" }),
      {
        ...username({ optional: true }),
        get help() {
          return t("monitorTypes.f.mail.userHelp");
        },
      },
      password({ optional: true }),
    ],
  },
  {
    key: "websocket",
    label: "WebSocket",
    badge: "WS",
    get desc() {
      return t("monitorTypes.types.websocket.desc");
    },
    get about() {
      return t("monitorTypes.types.websocket.about");
    },
    icon: "arrows-lr",
    category: "network",
    keywords: "ws wss socket",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.ws.url");
        },
        kind: "text",
        get placeholder() {
          return t("monitorTypes.ph.wsUrl");
        },
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^wss?:\/\/\S+$/i,
        get patternMsg() {
          return t("monitorTypes.f.ws.urlMsg");
        },
      },
      {
        key: "send",
        get label() {
          return t("monitorTypes.f.ws.send");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: '{"type":"ping"}',
        advanced: true,
        get section() {
          return t("monitorTypes.f.ws.message");
        },
      },
      {
        key: "keyword",
        get label() {
          return t("monitorTypes.f.expectedKeyword");
        },
        kind: "text",
        optional: true,
        wide: true,
        advanced: true,
        get help() {
          return t("monitorTypes.f.ws.keywordHelp");
        },
      },
      {
        key: "headers",
        get label() {
          return t("monitorTypes.f.headers");
        },
        kind: "textarea",
        secret: true,
        optional: true,
        placeholder: "Authorization: Bearer abc123",
        advanced: true,
        get help() {
          return t("monitorTypes.f.headerPerLine");
        },
      },
      ignoreTls(),
    ],
  },
  {
    key: "grpc",
    get label() {
      return t("monitorTypes.types.grpc.label");
    },
    badge: "GRPC",
    get desc() {
      return t("monitorTypes.types.grpc.desc");
    },
    get about() {
      return t("monitorTypes.types.grpc.about");
    },
    icon: "cpu",
    category: "network",
    keywords: "grpc health protobuf",
    fields: [
      {
        key: "target",
        get label() {
          return t("monitorTypes.f.host");
        },
        kind: "text",
        get placeholder() {
          return t("monitorTypes.ph.grpcTarget");
        },
        required: true,
        mono: true,
        suggestName: true,
        pattern: /^\S+:\d{1,5}$/,
        get patternMsg() {
          return t("monitorTypes.f.grpc.targetMsg");
        },
      },
      {
        key: "service",
        get label() {
          return t("monitorTypes.f.grpc.service");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.grpc.serviceHelp");
        },
      },
      {
        key: "tls",
        get label() {
          return t("monitorTypes.f.useTls");
        },
        kind: "bool",
      },
      ignoreTls({ showIf: (v) => v.tls === "true" }),
      {
        key: "metadata",
        get label() {
          return t("monitorTypes.f.grpc.metadata");
        },
        kind: "textarea",
        secret: true,
        optional: true,
        placeholder: "authorization: Bearer abc123",
        advanced: true,
        get help() {
          return t("monitorTypes.f.headerPerLine");
        },
      },
    ],
  },
  {
    key: "rabbitmq",
    get label() {
      return t("monitorTypes.types.rabbitmq.label");
    },
    badge: "AMQP",
    get desc() {
      return t("monitorTypes.types.rabbitmq.desc");
    },
    get about() {
      return t("monitorTypes.types.rabbitmq.about");
    },
    icon: "layers",
    category: "network",
    keywords: "rabbitmq amqp kuyruk queue mesaj message broker",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.rabbitmq.url");
        },
        kind: "text",
        placeholder: "http://mq.example.com:15672",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s?#@]+$/i,
        get patternMsg() {
          return t("monitorTypes.f.rabbitmq.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.rabbitmq.urlHelp");
        },
      },
      username({ required: true }),
      password(),
      {
        key: "queue",
        get label() {
          return t("monitorTypes.f.rabbitmq.queue");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.rabbitmq.queueHelp");
        },
      },
      {
        key: "max_messages",
        get label() {
          return t("monitorTypes.f.rabbitmq.maxMessages");
        },
        kind: "number",
        def: 0,
        min: 0,
        pattern: /^\d{1,12}$/,
        showIf: (v) => !!v.queue,
        get help() {
          return t("monitorTypes.f.rabbitmq.maxMessagesHelp");
        },
      },
      {
        key: "min_consumers",
        get label() {
          return t("monitorTypes.f.rabbitmq.minConsumers");
        },
        kind: "number",
        def: 0,
        min: 0,
        pattern: /^\d{1,6}$/,
        showIf: (v) => !!v.queue,
        get help() {
          return t("monitorTypes.f.rabbitmq.minConsumersHelp");
        },
      },
      {
        key: "vhost",
        get label() {
          return t("monitorTypes.f.rabbitmq.vhost");
        },
        kind: "text",
        def: "/",
        mono: true,
        advanced: true,
        showIf: (v) => !!v.queue,
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "elasticsearch",
    label: "Elasticsearch",
    badge: "ES",
    get desc() {
      return t("monitorTypes.types.elasticsearch.desc");
    },
    get about() {
      return t("monitorTypes.types.elasticsearch.about");
    },
    icon: "database",
    category: "database",
    keywords: "elasticsearch opensearch elastic küme cluster health shard parça arama search",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.elasticsearch.url");
        },
        kind: "text",
        placeholder: "https://es.example.com:9200",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s?#@]+$/i,
        get patternMsg() {
          return t("monitorTypes.f.elasticsearch.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.elasticsearch.urlHelp");
        },
      },
      username({ optional: true }),
      password({ optional: true }),
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.elasticsearch.apiKey");
        },
        kind: "secret",
        optional: true,
        mono: true,
        showIf: (v) => !v.username,
        get help() {
          return t("monitorTypes.f.elasticsearch.apiKeyHelp");
        },
      },
      {
        key: "yellow_ok",
        get label() {
          return t("monitorTypes.f.elasticsearch.yellowOk");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.elasticsearch.yellowOkHelp");
        },
      },
      {
        key: "max_unassigned",
        get label() {
          return t("monitorTypes.f.elasticsearch.maxUnassigned");
        },
        kind: "number",
        def: 0,
        min: 0,
        pattern: /^\d{1,7}$/,
        advanced: true,
        get help() {
          return t("monitorTypes.f.elasticsearch.maxUnassignedHelp");
        },
      },
      {
        key: "min_nodes",
        get label() {
          return t("monitorTypes.f.elasticsearch.minNodes");
        },
        kind: "number",
        def: 0,
        min: 0,
        pattern: /^\d{1,5}$/,
        advanced: true,
        get help() {
          return t("monitorTypes.f.elasticsearch.minNodesHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "vault",
    label: "Vault",
    badge: "VLT",
    get desc() {
      return t("monitorTypes.types.vault.desc");
    },
    get about() {
      return t("monitorTypes.types.vault.about");
    },
    icon: "database",
    category: "database",
    keywords: "vault hashicorp openbao seal sealed mühür unseal secret sır standby yedek",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.vault.url");
        },
        kind: "text",
        placeholder: "https://vault.example.com:8200",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.vault.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.vault.urlHelp");
        },
      },
      {
        key: "require_active",
        get label() {
          return t("monitorTypes.f.vault.requireActive");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.vault.requireActiveHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "consul",
    label: "Consul",
    badge: "CSL",
    get desc() {
      return t("monitorTypes.types.consul.desc");
    },
    get about() {
      return t("monitorTypes.types.consul.about");
    },
    icon: "database",
    category: "database",
    keywords: "consul hashicorp service discovery servis keşfi raft leader lider health sağlık acl",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.consul.url");
        },
        kind: "text",
        placeholder: "http://consul.example.com:8500",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.consul.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.consul.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.consul.token");
        },
        kind: "secret",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.consul.tokenHelp");
        },
      },
      {
        key: "services",
        get label() {
          return t("monitorTypes.f.consul.services");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "web,api",
        get help() {
          return t("monitorTypes.f.consul.servicesHelp");
        },
      },
      {
        key: "max_critical",
        get label() {
          return t("monitorTypes.f.consul.maxCritical");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.consul.maxCriticalHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "alertmanager",
    label: "Alertmanager",
    badge: "AM",
    get desc() {
      return t("monitorTypes.types.alertmanager.desc");
    },
    get about() {
      return t("monitorTypes.types.alertmanager.about");
    },
    icon: "server",
    category: "system",
    keywords: "alertmanager prometheus alert uyarı cluster küme peer eş gossip settling",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.alertmanager.url");
        },
        kind: "text",
        placeholder: "http://am.example.com:9093",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.alertmanager.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.alertmanager.urlHelp");
        },
      },
      {
        key: "min_peers",
        get label() {
          return t("monitorTypes.f.alertmanager.minPeers");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.alertmanager.minPeersHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.alertmanager.username");
        },
        kind: "text",
        optional: true,
        advanced: true,
        get help() {
          return t("monitorTypes.f.alertmanager.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.alertmanager.password");
        },
        kind: "secret",
        optional: true,
        advanced: true,
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "couchbase",
    label: "Couchbase",
    badge: "CB",
    get desc() {
      return t("monitorTypes.types.couchbase.desc");
    },
    get about() {
      return t("monitorTypes.types.couchbase.about");
    },
    icon: "database",
    category: "database",
    keywords: "couchbase nosql document belge cluster küme node düğüm failover yük devri rebalance dengeleme",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.couchbase.url");
        },
        kind: "text",
        placeholder: "http://cb.example.com:8091",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.couchbase.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.couchbase.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.couchbase.username");
        },
        kind: "text",
        required: true,
        get help() {
          return t("monitorTypes.f.couchbase.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.couchbase.password");
        },
        kind: "secret",
        optional: true,
      },
      {
        key: "max_unhealthy",
        get label() {
          return t("monitorTypes.f.couchbase.maxUnhealthy");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.couchbase.maxUnhealthyHelp");
        },
      },
      {
        key: "fail_unbalanced",
        get label() {
          return t("monitorTypes.f.couchbase.failUnbalanced");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.couchbase.failUnbalancedHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "couchdb",
    label: "CouchDB",
    badge: "CDB",
    get desc() {
      return t("monitorTypes.types.couchdb.desc");
    },
    get about() {
      return t("monitorTypes.types.couchdb.about");
    },
    icon: "database",
    category: "database",
    keywords: "couchdb apache couch nosql document belge cluster küme membership üyelik node düğüm maintenance bakım",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.couchdb.url");
        },
        kind: "text",
        placeholder: "http://couch.example.com:5984",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.couchdb.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.couchdb.urlHelp");
        },
      },
      {
        key: "membership",
        get label() {
          return t("monitorTypes.f.couchdb.membership");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.couchdb.membershipHelp");
        },
      },
      {
        key: "max_missing",
        get label() {
          return t("monitorTypes.f.couchdb.maxMissing");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        showIf: (v) => v.membership === "true",
        get help() {
          return t("monitorTypes.f.couchdb.maxMissingHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.couchdb.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.couchdb.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.couchdb.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "solr",
    label: "Apache Solr",
    badge: "SLR",
    get desc() {
      return t("monitorTypes.types.solr.desc");
    },
    get about() {
      return t("monitorTypes.types.solr.about");
    },
    icon: "database",
    category: "database",
    keywords: "solr apache lucene search arama core çekirdek initfailures ping index dizin solrcloud",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.solr.url");
        },
        kind: "text",
        placeholder: "http://solr.example.com:8983",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.solr.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.solr.urlHelp");
        },
      },
      {
        key: "cores",
        get label() {
          return t("monitorTypes.f.solr.cores");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "urunler,siparisler",
        get help() {
          return t("monitorTypes.f.solr.coresHelp");
        },
      },
      {
        key: "ping",
        get label() {
          return t("monitorTypes.f.solr.ping");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.solr.pingHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.solr.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.solr.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.solr.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "nomad",
    label: "Nomad",
    badge: "NMD",
    get desc() {
      return t("monitorTypes.types.nomad.desc");
    },
    get about() {
      return t("monitorTypes.types.nomad.about");
    },
    icon: "database",
    category: "database",
    keywords: "nomad hashicorp scheduler zamanlayıcı orchestration raft leader lider node düğüm drain acl",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.nomad.url");
        },
        kind: "text",
        placeholder: "http://nomad.example.com:4646",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.nomad.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.nomad.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.nomad.token");
        },
        kind: "secret",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.nomad.tokenHelp");
        },
      },
      {
        key: "datacenters",
        get label() {
          return t("monitorTypes.f.nomad.datacenters");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "dc1,dc2",
        get help() {
          return t("monitorTypes.f.nomad.datacentersHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.nomad.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.nomad.maxDownHelp");
        },
      },
      {
        key: "count_ineligible",
        get label() {
          return t("monitorTypes.f.nomad.countIneligible");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.nomad.countIneligibleHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "etcd",
    label: "etcd",
    badge: "ETC",
    get desc() {
      return t("monitorTypes.types.etcd.desc");
    },
    get about() {
      return t("monitorTypes.types.etcd.about");
    },
    icon: "database",
    category: "database",
    keywords: "etcd kubernetes raft leader lider health sağlık quota kota mtls",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.etcd.url");
        },
        kind: "text",
        placeholder: "https://etcd1.example.com:2379",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.etcd.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.etcd.urlHelp");
        },
      },
      {
        key: "metrics",
        get label() {
          return t("monitorTypes.f.etcd.metrics");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.etcd.metricsHelp");
        },
      },
      {
        key: "max_leader_changes",
        get label() {
          return t("monitorTypes.f.etcd.maxLeaderChanges");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        showIf: (v) => !!v.metrics,
        get help() {
          return t("monitorTypes.f.etcd.maxLeaderChangesHelp");
        },
      },
      {
        key: "max_db_pct",
        get label() {
          return t("monitorTypes.f.etcd.maxDbPct");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        showIf: (v) => !!v.metrics,
        get help() {
          return t("monitorTypes.f.etcd.maxDbPctHelp");
        },
      },
      {
        key: "tls_cert",
        get label() {
          return t("monitorTypes.f.http.tlsCert");
        },
        kind: "pem",
        optional: true,
        advanced: true,
        placeholder: "-----BEGIN CERTIFICATE-----",
        get help() {
          return t("monitorTypes.f.etcd.mtlsHelp");
        },
      },
      {
        key: "tls_key",
        get label() {
          return t("monitorTypes.f.http.tlsKey");
        },
        kind: "pem",
        secret: true,
        optional: true,
        advanced: true,
        placeholder: "-----BEGIN PRIVATE KEY-----",
      },
      {
        key: "tls_ca",
        get label() {
          return t("monitorTypes.f.http.tlsCa");
        },
        kind: "pem",
        optional: true,
        advanced: true,
        placeholder: "-----BEGIN CERTIFICATE-----",
        get help() {
          return t("monitorTypes.f.http.tlsCaHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "nats",
    label: "NATS",
    badge: "NAT",
    get desc() {
      return t("monitorTypes.types.nats.desc");
    },
    get about() {
      return t("monitorTypes.types.nats.about");
    },
    icon: "database",
    category: "database",
    keywords: "nats jetstream mesaj kuyruğu message queue broker healthz varz slow consumer yavaş tüketici",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.nats.url");
        },
        kind: "text",
        placeholder: "http://nats.example.com:8222",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.nats.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.nats.urlHelp");
        },
      },
      {
        key: "max_conn_pct",
        get label() {
          return t("monitorTypes.f.nats.maxConnPct");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.nats.maxConnPctHelp");
        },
      },
      {
        key: "slow_consumers",
        get label() {
          return t("monitorTypes.f.nats.slow");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.nats.slowHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "influxdb",
    label: "InfluxDB",
    badge: "IFX",
    get desc() {
      return t("monitorTypes.types.influxdb.desc");
    },
    get about() {
      return t("monitorTypes.types.influxdb.about");
    },
    icon: "database",
    category: "database",
    keywords: "influxdb influx tsdb zaman serisi time series flux telegraf görev task",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.influxdb.url");
        },
        kind: "text",
        placeholder: "http://influx.ornek.com:8086",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.influxdb.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.influxdb.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.influxdb.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.influxdb.tokenHelp");
        },
      },
      {
        key: "org",
        get label() {
          return t("monitorTypes.f.influxdb.org");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.influxdb.orgHelp");
        },
      },
      {
        key: "tasks",
        get label() {
          return t("monitorTypes.f.influxdb.tasks");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.influxdb.tasksHelp");
        },
      },
      {
        key: "max_failed",
        get label() {
          return t("monitorTypes.f.influxdb.maxFailed");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.influxdb.maxFailedHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "kapacitor",
    label: "Kapacitor",
    badge: "KAP",
    get desc() {
      return t("monitorTypes.types.kapacitor.desc");
    },
    get about() {
      return t("monitorTypes.types.kapacitor.about");
    },
    icon: "database",
    category: "database",
    keywords: "kapacitor influxdata tick uyarı alert tickscript görev task akış stream",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.kapacitor.url");
        },
        kind: "text",
        placeholder: "http://kapacitor.ornek.com:9092",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.kapacitor.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.kapacitor.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.kapacitor.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.kapacitor.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.kapacitor.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      {
        key: "tasks",
        get label() {
          return t("monitorTypes.f.kapacitor.tasks");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.kapacitor.tasksHelp");
        },
      },
      {
        key: "max_failed",
        get label() {
          return t("monitorTypes.f.kapacitor.maxFailed");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.kapacitor.maxFailedHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "kopia",
    label: "Kopia",
    badge: "KOP",
    get desc() {
      return t("monitorTypes.types.kopia.desc");
    },
    get about() {
      return t("monitorTypes.types.kopia.about");
    },
    icon: "server",
    category: "system",
    keywords: "kopia yedek backup snapshot anlık görüntü restic borg tazelik",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.kopia.url");
        },
        kind: "text",
        placeholder: "https://yedek.ornek.com:51515",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.kopia.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.kopia.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.kopia.username");
        },
        kind: "text",
        optional: true,
        placeholder: "server-control",
        get help() {
          return t("monitorTypes.f.kopia.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.kopia.password");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.kopia.passwordHelp");
        },
      },
      {
        key: "sources",
        get label() {
          return t("monitorTypes.f.kopia.sources");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.kopia.sourcesHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.kopia.maxAge");
        },
        kind: "number",
        def: 26,
        min: 1,
        max: 8760,
        get help() {
          return t("monitorTypes.f.kopia.maxAgeHelp");
        },
      },
      {
        key: "max_stale",
        get label() {
          return t("monitorTypes.f.kopia.maxStale");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.kopia.maxStaleHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "duplicati",
    label: "Duplicati",
    badge: "DUP",
    get desc() {
      return t("monitorTypes.types.duplicati.desc");
    },
    get about() {
      return t("monitorTypes.types.duplicati.about");
    },
    icon: "server",
    category: "system",
    keywords: "duplicati yedek backup iş job tazelik nas",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.duplicati.url");
        },
        kind: "text",
        placeholder: "http://nas.ornek.lan:8200",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.duplicati.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.duplicati.urlHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.duplicati.password");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.duplicati.passwordHelp");
        },
      },
      {
        key: "backups",
        get label() {
          return t("monitorTypes.f.duplicati.backups");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.duplicati.backupsHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.duplicati.maxAge");
        },
        kind: "number",
        def: 26,
        min: 1,
        max: 8760,
        get help() {
          return t("monitorTypes.f.duplicati.maxAgeHelp");
        },
      },
      {
        key: "max_stale",
        get label() {
          return t("monitorTypes.f.duplicati.maxStale");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.duplicati.maxStaleHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "traccar",
    label: "Traccar",
    badge: "TRC",
    get desc() {
      return t("monitorTypes.types.traccar.desc");
    },
    get about() {
      return t("monitorTypes.types.traccar.about");
    },
    icon: "server",
    category: "system",
    keywords: "traccar gps izleme araç filo cihaz konum tracking fleet vehicle device",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.traccar.url");
        },
        kind: "text",
        placeholder: "https://gps.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.traccar.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.traccar.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.traccar.token");
        },
        kind: "secret",
        get help() {
          return t("monitorTypes.f.traccar.tokenHelp");
        },
      },
      {
        key: "user",
        get label() {
          return t("monitorTypes.f.traccar.user");
        },
        kind: "text",
        get help() {
          return t("monitorTypes.f.traccar.userHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.traccar.password");
        },
        kind: "secret",
      },
      {
        key: "devices",
        get label() {
          return t("monitorTypes.f.traccar.devices");
        },
        kind: "text",
        wide: true,
        get help() {
          return t("monitorTypes.f.traccar.devicesHelp");
        },
      },
      {
        key: "group",
        get label() {
          return t("monitorTypes.f.traccar.group");
        },
        kind: "text",
        get help() {
          return t("monitorTypes.f.traccar.groupHelp");
        },
      },
      {
        key: "max_offline",
        get label() {
          return t("monitorTypes.f.traccar.maxOffline");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.traccar.maxOfflineHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "qbittorrent",
    label: "qBittorrent",
    badge: "QBT",
    get desc() {
      return t("monitorTypes.types.qbittorrent.desc");
    },
    get about() {
      return t("monitorTypes.types.qbittorrent.about");
    },
    icon: "server",
    category: "system",
    keywords: "qbittorrent torrent indirme bittorrent seedbox download webui",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.qbittorrent.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.qbittorrent.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.qbittorrent.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.qbittorrent.username");
        },
        kind: "text",
        get help() {
          return t("monitorTypes.f.qbittorrent.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.qbittorrent.password");
        },
        kind: "secret",
      },
      {
        key: "category",
        get label() {
          return t("monitorTypes.f.qbittorrent.category");
        },
        kind: "text",
        get help() {
          return t("monitorTypes.f.qbittorrent.categoryHelp");
        },
      },
      {
        key: "max_errored",
        get label() {
          return t("monitorTypes.f.qbittorrent.maxErrored");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.qbittorrent.maxErroredHelp");
        },
      },
      {
        key: "max_stalled",
        get label() {
          return t("monitorTypes.f.qbittorrent.maxStalled");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.qbittorrent.maxStalledHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "transmission",
    label: "Transmission",
    badge: "TRM",
    get desc() {
      return t("monitorTypes.types.transmission.desc");
    },
    get about() {
      return t("monitorTypes.types.transmission.about");
    },
    icon: "server",
    category: "system",
    keywords: "transmission torrent indirme bittorrent seedbox download rpc",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.transmission.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:9091",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.transmission.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.transmission.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.transmission.username");
        },
        kind: "text",
        get help() {
          return t("monitorTypes.f.transmission.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.transmission.password");
        },
        kind: "secret",
      },
      {
        key: "max_errored",
        get label() {
          return t("monitorTypes.f.transmission.maxErrored");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.transmission.maxErroredHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "nzbget",
    label: "NZBGet",
    badge: "NZB",
    get desc() {
      return t("monitorTypes.types.nzbget.desc");
    },
    get about() {
      return t("monitorTypes.types.nzbget.about");
    },
    icon: "server",
    category: "system",
    keywords: "nzbget usenet nzb indirme download jsonrpc",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.nzbget.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:6789",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.nzbget.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.nzbget.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.nzbget.username");
        },
        kind: "text",
        get help() {
          return t("monitorTypes.f.nzbget.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.nzbget.password");
        },
        kind: "secret",
      },
      {
        key: "max_failed",
        get label() {
          return t("monitorTypes.f.nzbget.maxFailed");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.nzbget.maxFailedHelp");
        },
      },
      {
        key: "window_h",
        get label() {
          return t("monitorTypes.f.nzbget.windowH");
        },
        kind: "number",
        def: 24,
        min: 1,
        max: 720,
        get help() {
          return t("monitorTypes.f.nzbget.windowHHelp");
        },
      },
      {
        key: "min_free_mb",
        get label() {
          return t("monitorTypes.f.nzbget.minFreeMb");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000000,
        get help() {
          return t("monitorTypes.f.nzbget.minFreeMbHelp");
        },
      },
      {
        key: "paused_down",
        get label() {
          return t("monitorTypes.f.nzbget.pausedDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.nzbget.pausedDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "synapse",
    label: "Matrix Synapse",
    badge: "MTX",
    get desc() {
      return t("monitorTypes.types.synapse.desc");
    },
    get about() {
      return t("monitorTypes.types.synapse.about");
    },
    icon: "server",
    category: "system",
    keywords: "matrix synapse element federation federasyon homeserver chat sohbet",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.synapse.url");
        },
        kind: "text",
        placeholder: "https://matrix.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.synapse.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.synapse.urlHelp");
        },
      },
      {
        key: "admin_token",
        get label() {
          return t("monitorTypes.f.synapse.adminToken");
        },
        kind: "secret",
        get help() {
          return t("monitorTypes.f.synapse.adminTokenHelp");
        },
      },
      {
        key: "max_failing",
        get label() {
          return t("monitorTypes.f.synapse.maxFailing");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.synapse.maxFailingHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "wordpress",
    label: "WordPress",
    badge: "WP",
    get desc() {
      return t("monitorTypes.types.wordpress.desc");
    },
    get about() {
      return t("monitorTypes.types.wordpress.about");
    },
    icon: "server",
    category: "web",
    keywords: "wordpress wp site health saglik eklenti plugin blog cms rest",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.wordpress.url");
        },
        kind: "text",
        placeholder: "https://ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.wordpress.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.wordpress.urlHelp");
        },
      },
      {
        key: "user",
        get label() {
          return t("monitorTypes.f.wordpress.user");
        },
        kind: "text",
        get help() {
          return t("monitorTypes.f.wordpress.userHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.wordpress.password");
        },
        kind: "secret",
        get help() {
          return t("monitorTypes.f.wordpress.passwordHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "cpanel",
    label: "cPanel / WHM",
    badge: "WHM",
    get desc() {
      return t("monitorTypes.types.cpanel.desc");
    },
    get about() {
      return t("monitorTypes.types.cpanel.about");
    },
    icon: "server",
    category: "system",
    keywords: "cpanel whm hosting barindirma servis service chkservd httpd exim named mysql panel",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.cpanel.url");
        },
        kind: "text",
        placeholder: "https://sunucu.ornek.com:2087",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.cpanel.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.cpanel.urlHelp");
        },
      },
      {
        key: "user",
        get label() {
          return t("monitorTypes.f.cpanel.user");
        },
        kind: "text",
        placeholder: "root",
        get help() {
          return t("monitorTypes.f.cpanel.userHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.cpanel.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.cpanel.tokenHelp");
        },
      },
      {
        key: "services",
        get label() {
          return t("monitorTypes.f.cpanel.services");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "httpd, exim, mysql",
        get help() {
          return t("monitorTypes.f.cpanel.servicesHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "plesk",
    label: "Plesk",
    badge: "PLSK",
    get desc() {
      return t("monitorTypes.types.plesk.desc");
    },
    get about() {
      return t("monitorTypes.types.plesk.about");
    },
    icon: "server",
    category: "system",
    keywords: "plesk hosting barindirma servis service xml api apache nginx postfix dovecot named mysql panel",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.plesk.url");
        },
        kind: "text",
        placeholder: "https://sunucu.ornek.com:8443",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.plesk.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.plesk.urlHelp");
        },
      },
      {
        key: "key",
        get label() {
          return t("monitorTypes.f.plesk.key");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.plesk.keyHelp");
        },
      },
      {
        key: "services",
        get label() {
          return t("monitorTypes.f.plesk.services");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "web, mail, dns",
        get help() {
          return t("monitorTypes.f.plesk.servicesHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "azure_agents",
    label: "Azure DevOps agent pool",
    badge: "AZDO",
    get desc() {
      return t("monitorTypes.types.azure_agents.desc");
    },
    get about() {
      return t("monitorTypes.types.azure_agents.about");
    },
    icon: "server",
    category: "system",
    keywords: "azure devops pipelines agent pool havuz ajan self-hosted calistirici ci cd tfs server",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.azure_agents.url");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        placeholder: "https://dev.azure.com/acme",
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.azure_agents.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.azure_agents.urlHelp");
        },
      },
      {
        key: "pool",
        get label() {
          return t("monitorTypes.f.azure_agents.pool");
        },
        kind: "text",
        required: true,
        placeholder: "Default",
        get help() {
          return t("monitorTypes.f.azure_agents.poolHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.azure_agents.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.azure_agents.tokenHelp");
        },
      },
      {
        key: "agents",
        get label() {
          return t("monitorTypes.f.azure_agents.agents");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "build-1, build-2",
        get help() {
          return t("monitorTypes.f.azure_agents.agentsHelp");
        },
      },
      {
        key: "min_online",
        get label() {
          return t("monitorTypes.f.azure_agents.minOnline");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.azure_agents.minOnlineHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) && !/^https:\/\/dev\.azure\.com/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "azure_pipeline",
    label: "Azure Pipelines",
    badge: "AZP",
    get desc() {
      return t("monitorTypes.types.azure_pipeline.desc");
    },
    get about() {
      return t("monitorTypes.types.azure_pipeline.about");
    },
    icon: "server",
    category: "system",
    keywords: "azure devops pipelines boru hatti derleme build sonuc result ci cd failed tfs server",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.azure_agents.url");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "https://dev.azure.com/acme",
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.azure_agents.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.azure_agents.urlHelp");
        },
      },
      {
        key: "project",
        get label() {
          return t("monitorTypes.f.azure_pipeline.project");
        },
        kind: "text",
        required: true,
        placeholder: "Web",
        get help() {
          return t("monitorTypes.f.azure_pipeline.projectHelp");
        },
      },
      {
        key: "pipeline",
        get label() {
          return t("monitorTypes.f.azure_pipeline.pipeline");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "web-ci",
        get help() {
          return t("monitorTypes.f.azure_pipeline.pipelineHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.github_workflow.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "main",
        get help() {
          return t("monitorTypes.f.azure_pipeline.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.azure_agents.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.azure_pipeline.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.jenkins_job.maxAgeHelp");
        },
      },
      {
        key: "partial_down",
        get label() {
          return t("monitorTypes.f.azure_pipeline.partialDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.azure_pipeline.partialDownHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.github_workflow.cancelledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.azure_pipeline.canceledDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) && !/^https:\/\/dev\.azure\.com/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "buildkite_agents",
    label: "Buildkite agents",
    badge: "BK",
    get desc() {
      return t("monitorTypes.types.buildkite_agents.desc");
    },
    get about() {
      return t("monitorTypes.types.buildkite_agents.about");
    },
    icon: "server",
    category: "system",
    keywords: "buildkite agent ajan ci cd pipeline queue kuyruk calistirici",
    fields: [
      {
        key: "org",
        get label() {
          return t("monitorTypes.f.buildkite_agents.org");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "acme",
        pattern: /^[A-Za-z0-9_-]{1,100}$/,
        get patternMsg() {
          return t("monitorTypes.f.buildkite_agents.orgMsg");
        },
        get help() {
          return t("monitorTypes.f.buildkite_agents.orgHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.buildkite_agents.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.buildkite_agents.tokenHelp");
        },
      },
      {
        key: "meta",
        get label() {
          return t("monitorTypes.f.buildkite_agents.meta");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "queue=deploy",
        get help() {
          return t("monitorTypes.f.buildkite_agents.metaHelp");
        },
      },
      {
        key: "agents",
        get label() {
          return t("monitorTypes.f.buildkite_agents.agents");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "builder-1, builder-2",
        get help() {
          return t("monitorTypes.f.buildkite_agents.agentsHelp");
        },
      },
      {
        key: "min_online",
        get label() {
          return t("monitorTypes.f.buildkite_agents.minOnline");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.buildkite_agents.minOnlineHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.buildkite_agents.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://api.buildkite.com",
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.buildkite_agents.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.buildkite_agents.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/^https:\/\/api\.buildkite\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "buildkite_build",
    label: "Buildkite build",
    badge: "BK",
    get desc() {
      return t("monitorTypes.types.buildkite_build.desc");
    },
    get about() {
      return t("monitorTypes.types.buildkite_build.about");
    },
    icon: "server",
    category: "system",
    keywords: "buildkite build derleme ci cd pipeline boru hatti sonuc result failed canceled",
    fields: [
      {
        key: "org",
        get label() {
          return t("monitorTypes.f.buildkite_agents.org");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "acme",
        pattern: /^[A-Za-z0-9_-]{1,100}$/,
        get patternMsg() {
          return t("monitorTypes.f.buildkite_agents.orgMsg");
        },
        get help() {
          return t("monitorTypes.f.buildkite_agents.orgHelp");
        },
      },
      {
        key: "pipeline",
        get label() {
          return t("monitorTypes.f.buildkite_build.pipeline");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "web-app",
        get help() {
          return t("monitorTypes.f.buildkite_build.pipelineHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.woodpecker_pipeline.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.buildkite_build.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.buildkite_agents.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.buildkite_build.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.buildkite_build.maxAgeHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.buildkite_build.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.buildkite_build.canceledDownHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.buildkite_agents.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://api.buildkite.com",
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.buildkite_agents.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.buildkite_agents.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/^https:\/\/api\.buildkite\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },  {
    key: "bitrise_build",
    label: "Bitrise build",
    badge: "BR",
    get desc() {
      return t("monitorTypes.types.bitrise_build.desc");
    },
    get about() {
      return t("monitorTypes.types.bitrise_build.about");
    },
    icon: "server",
    category: "system",
    keywords: "bitrise build derleme ci cd mobil mobile ios android workflow is akisi sonuc result failed aborted",
    fields: [
      {
        key: "app",
        get label() {
          return t("monitorTypes.f.bitrise_build.app");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "9a1b2c3d4e5f6a7b",
        get help() {
          return t("monitorTypes.f.bitrise_build.appHelp");
        },
      },
      {
        key: "workflow",
        get label() {
          return t("monitorTypes.f.bitrise_build.workflow");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "primary",
        get help() {
          return t("monitorTypes.f.bitrise_build.workflowHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.woodpecker_pipeline.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.bitrise_build.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.bitrise_build.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.bitrise_build.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.bitrise_build.maxAgeHelp");
        },
      },
      {
        key: "aborted_down",
        get label() {
          return t("monitorTypes.f.bitrise_build.abortedDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.bitrise_build.abortedDownHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.bitrise_build.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://api.bitrise.io",
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.bitrise_build.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.bitrise_build.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/^https:\/\/api\.bitrise\.io/i.test(String(v.api_url ?? "")) }),
    ],
  }, {
    key: "codemagic_build",
    label: "Codemagic build",
    badge: "CM",
    get desc() {
      return t("monitorTypes.types.codemagic_build.desc");
    },
    get about() {
      return t("monitorTypes.types.codemagic_build.about");
    },
    icon: "server",
    category: "system",
    keywords: "codemagic build derleme ci cd mobil mobile ios android flutter workflow is akisi sonuc result failed canceled timeout",
    fields: [
      {
        key: "app",
        get label() {
          return t("monitorTypes.f.codemagic_build.app");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "5f1a2b3c4d5e6f7a8b9c0d1e",
        get help() {
          return t("monitorTypes.f.codemagic_build.appHelp");
        },
      },
      {
        key: "workflow",
        get label() {
          return t("monitorTypes.f.codemagic_build.workflow");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "ios-release",
        get help() {
          return t("monitorTypes.f.codemagic_build.workflowHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.woodpecker_pipeline.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.codemagic_build.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.codemagic_build.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.codemagic_build.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.codemagic_build.maxAgeHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.codemagic_build.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.codemagic_build.canceledDownHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.codemagic_build.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://api.codemagic.io",
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.codemagic_build.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.codemagic_build.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/^https:\/\/api\.codemagic\.io/i.test(String(v.api_url ?? "")) }),
    ],
  }, {
    key: "bamboo_build",
    label: "Bamboo build",
    badge: "BB",
    get desc() {
      return t("monitorTypes.types.bamboo_build.desc");
    },
    get about() {
      return t("monitorTypes.types.bamboo_build.about");
    },
    icon: "server",
    category: "system",
    keywords: "bamboo atlassian build derleme plan ci cd data center server sonuc result failed",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.bamboo_build.url");
        },
        kind: "text",
        placeholder: "https://bamboo.example.com",
        required: true,
        wide: true,
        mono: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.bamboo_build.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.bamboo_build.urlHelp");
        },
      },
      {
        key: "plan",
        get label() {
          return t("monitorTypes.f.bamboo_build.plan");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "PROJ-PLAN",
        get help() {
          return t("monitorTypes.f.bamboo_build.planHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.woodpecker_pipeline.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.bamboo_build.branchHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.jenkins.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.bamboo_build.usernameHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.bamboo_build.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.bamboo_build.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.bamboo_build.maxAgeHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "buddy_pipeline",
    label: "Buddy.Works pipeline",
    badge: "BW",
    get desc() {
      return t("monitorTypes.types.buddy_pipeline.desc");
    },
    get about() {
      return t("monitorTypes.types.buddy_pipeline.about");
    },
    icon: "server",
    category: "system",
    keywords: "buddy buddy.works pipeline boru hattı execution çalıştırma ci cd derleme sonuc result failed",
    fields: [
      {
        key: "workspace",
        get label() {
          return t("monitorTypes.f.buddy_pipeline.workspace");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "acme",
        get help() {
          return t("monitorTypes.f.buddy_pipeline.workspaceHelp");
        },
      },
      {
        key: "project",
        get label() {
          return t("monitorTypes.f.buddy_pipeline.project");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "web-app",
        get help() {
          return t("monitorTypes.f.buddy_pipeline.projectHelp");
        },
      },
      {
        key: "pipeline",
        get label() {
          return t("monitorTypes.f.buddy_pipeline.pipeline");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "123",
        get help() {
          return t("monitorTypes.f.buddy_pipeline.pipelineHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.woodpecker_pipeline.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.buddy_pipeline.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.buddy_pipeline.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.buddy_pipeline.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.buddy_pipeline.maxAgeHelp");
        },
      },
      {
        key: "terminated_down",
        get label() {
          return t("monitorTypes.f.buddy_pipeline.terminatedDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.buddy_pipeline.terminatedDownHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.buddy_pipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://api.buddy.works",
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.buddy_pipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.buddy_pipeline.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/^https:\/\/api\.(eu\.)?buddy\.works/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_codepipeline",
    label: "AWS CodePipeline",
    badge: "CP",
    get desc() {
      return t("monitorTypes.types.aws_codepipeline.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_codepipeline.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon codepipeline code pipeline boru hattı execution yürütme ci cd derleme sonuc result failed",
    fields: [
      {
        key: "pipeline",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.pipeline");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "web-app",
        get help() {
          return t("monitorTypes.f.aws_codepipeline.pipelineHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_codepipeline.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.maxAgeHelp");
        },
      },
      {
        key: "stopped_down",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.stoppedDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_codepipeline.stoppedDownHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://codepipeline.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_codebuild",
    label: "AWS CodeBuild",
    badge: "CB",
    get desc() {
      return t("monitorTypes.types.aws_codebuild.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_codebuild.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon codebuild code build derleme build proje project ci cd sonuc result failed timed out",
    fields: [
      {
        key: "project",
        get label() {
          return t("monitorTypes.f.aws_codebuild.project");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "web-build",
        get help() {
          return t("monitorTypes.f.aws_codebuild.projectHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_codebuild.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.aws_codebuild.maxAgeHelp");
        },
      },
      {
        key: "stopped_down",
        get label() {
          return t("monitorTypes.f.aws_codebuild.stoppedDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_codebuild.stoppedDownHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://codebuild.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codebuild.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_codedeploy",
    label: "AWS CodeDeploy",
    badge: "CD",
    get desc() {
      return t("monitorTypes.types.aws_codedeploy.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_codedeploy.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon codedeploy code deploy dagitim deployment grup group uygulama application ci cd sonuc result failed stopped",
    fields: [
      {
        key: "application",
        get label() {
          return t("monitorTypes.f.aws_codedeploy.application");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "web-app",
        get help() {
          return t("monitorTypes.f.aws_codedeploy.applicationHelp");
        },
      },
      {
        key: "group",
        get label() {
          return t("monitorTypes.f.aws_codedeploy.group");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "prod",
        get help() {
          return t("monitorTypes.f.aws_codedeploy.groupHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_codedeploy.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.aws_codedeploy.maxAgeHelp");
        },
      },
      {
        key: "stopped_ok",
        get label() {
          return t("monitorTypes.f.aws_codedeploy.stoppedOk");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_codedeploy.stoppedOkHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://codedeploy.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codedeploy.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_beanstalk",
    label: "AWS Elastic Beanstalk",
    badge: "EB",
    get desc() {
      return t("monitorTypes.types.aws_beanstalk.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_beanstalk.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon elastic beanstalk eb ortam environment saglik health red yellow uygulama application",
    fields: [
      {
        key: "environment",
        get label() {
          return t("monitorTypes.f.aws_beanstalk.environment");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "web-prod",
        get help() {
          return t("monitorTypes.f.aws_beanstalk.environmentHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_beanstalk.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "application",
        get label() {
          return t("monitorTypes.f.aws_beanstalk.application");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_beanstalk.applicationHelp");
        },
      },
      {
        key: "yellow_down",
        get label() {
          return t("monitorTypes.f.aws_beanstalk.yellowDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_beanstalk.yellowDownHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://elasticbeanstalk.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_beanstalk.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_ecs",
    label: "AWS ECS",
    badge: "ECS",
    get desc() {
      return t("monitorTypes.types.aws_ecs.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_ecs.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon ecs fargate elastic container service hizmet service gorev task dagitim deployment rollout konteyner container",
    fields: [
      {
        key: "service",
        get label() {
          return t("monitorTypes.f.aws_ecs.service");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "web",
        get help() {
          return t("monitorTypes.f.aws_ecs.serviceHelp");
        },
      },
      {
        key: "cluster",
        get label() {
          return t("monitorTypes.f.aws_ecs.cluster");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "default",
        get help() {
          return t("monitorTypes.f.aws_ecs.clusterHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_ecs.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "rollout_max_min",
        get label() {
          return t("monitorTypes.f.aws_ecs.rolloutMax");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.aws_ecs.rolloutMaxHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://ecs.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_ecs.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_lambda",
    label: "AWS Lambda",
    badge: "LMD",
    get desc() {
      return t("monitorTypes.types.aws_lambda.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_lambda.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon lambda serverless sunucusuz islev function fonksiyon durum state guncelleme update",
    fields: [
      {
        key: "function",
        get label() {
          return t("monitorTypes.f.aws_lambda.function");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "odeme-isleyici",
        get help() {
          return t("monitorTypes.f.aws_lambda.functionHelp");
        },
      },
      {
        key: "qualifier",
        get label() {
          return t("monitorTypes.f.aws_lambda.qualifier");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "canli",
        pattern: /^(\$LATEST|[A-Za-z0-9_-]{1,128})$/,
        get patternMsg() {
          return t("monitorTypes.f.aws_lambda.qualifierMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_lambda.qualifierHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_lambda.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "inactive_ok",
        get label() {
          return t("monitorTypes.f.aws_lambda.inactiveOk");
        },
        kind: "bool",
        def: "false",
        get help() {
          return t("monitorTypes.f.aws_lambda.inactiveOkHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://lambda.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_lambda.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_cloudformation",
    label: "AWS CloudFormation",
    badge: "CF",
    get desc() {
      return t("monitorTypes.types.aws_cloudformation.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_cloudformation.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon cloudformation cfn stack yigin iac sablon template rollback geri alma drift sapma",
    fields: [
      {
        key: "stack",
        get label() {
          return t("monitorTypes.f.aws_cloudformation.stack");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "web-prod",
        get help() {
          return t("monitorTypes.f.aws_cloudformation.stackHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_cloudformation.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "rollback_down",
        get label() {
          return t("monitorTypes.f.aws_cloudformation.rollbackDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_cloudformation.rollbackDownHelp");
        },
      },
      {
        key: "drift_down",
        get label() {
          return t("monitorTypes.f.aws_cloudformation.driftDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_cloudformation.driftDownHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://cloudformation.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_cloudformation.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_cloudwatch",
    label: "AWS CloudWatch",
    badge: "CW",
    get desc() {
      return t("monitorTypes.types.aws_cloudwatch.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_cloudwatch.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon cloudwatch alarm alarmlar metric olcum composite bilesik insufficient data",
    fields: [
      {
        key: "alarms",
        get label() {
          return t("monitorTypes.f.aws_cloudwatch.alarms");
        },
        kind: "textarea",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "api-5xx\nprod-db-cpu",
        get help() {
          return t("monitorTypes.f.aws_cloudwatch.alarmsHelp");
        },
      },
      {
        key: "prefix",
        get label() {
          return t("monitorTypes.f.aws_cloudwatch.prefix");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "prod-",
        get help() {
          return t("monitorTypes.f.aws_cloudwatch.prefixHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_cloudwatch.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "insufficient_down",
        get label() {
          return t("monitorTypes.f.aws_cloudwatch.insufficientDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_cloudwatch.insufficientDownHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://monitoring.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_cloudwatch.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_rds",
    label: "AWS RDS",
    badge: "RDS",
    get desc() {
      return t("monitorTypes.types.aws_rds.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_rds.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon rds database veritabani db instance ornek postgres mysql mariadb aurora oracle sqlserver",
    fields: [
      {
        key: "instances",
        get label() {
          return t("monitorTypes.f.aws_rds.instances");
        },
        kind: "textarea",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "prod-db\norders-replica",
        get help() {
          return t("monitorTypes.f.aws_rds.instancesHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_rds.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "stopped_ok",
        get label() {
          return t("monitorTypes.f.aws_rds.stoppedOk");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_rds.stoppedOkHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://rds.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_rds.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_rds_cluster",
    label: "AWS RDS Aurora",
    badge: "Aurora",
    get desc() {
      return t("monitorTypes.types.aws_rds_cluster.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_rds_cluster.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon rds aurora cluster kume documentdb docdb neptune multi-az database veritabani writer yazici",
    fields: [
      {
        key: "clusters",
        get label() {
          return t("monitorTypes.f.aws_rds_cluster.clusters");
        },
        kind: "textarea",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "prod-aurora\nreports-docdb",
        get help() {
          return t("monitorTypes.f.aws_rds_cluster.clustersHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_rds_cluster.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "stopped_ok",
        get label() {
          return t("monitorTypes.f.aws_rds_cluster.stoppedOk");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_rds_cluster.stoppedOkHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://rds.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_rds_cluster.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_config",
    label: "AWS Config",
    badge: "Config",
    get desc() {
      return t("monitorTypes.types.aws_config.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_config.about");
    },
    icon: "shield",
    category: "system",
    keywords: "aws amazon config rule kural compliance uyum uyumsuz non-compliant conformance guvenlik denetim",
    fields: [
      {
        key: "rules",
        get label() {
          return t("monitorTypes.f.aws_config.rules");
        },
        kind: "textarea",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "s3-bucket-public-read-prohibited\nsecurityhub-*",
        get help() {
          return t("monitorTypes.f.aws_config.rulesHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_config.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "max_noncompliant",
        get label() {
          return t("monitorTypes.f.aws_config.maxNonCompliant");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 1000,
        placeholder: "0",
        get help() {
          return t("monitorTypes.f.aws_config.maxNonCompliantHelp");
        },
      },
      {
        key: "insufficient_down",
        get label() {
          return t("monitorTypes.f.aws_config.insufficientDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_config.insufficientDownHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://config.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_config.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },  {
    key: "aws_storage_gateway",
    label: "AWS Storage Gateway",
    badge: "SGW",
    get desc() {
      return t("monitorTypes.types.aws_storage_gateway.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_storage_gateway.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon storage gateway file tape volume s3 fsx nfs smb iscsi depolama gecit hibrit hybrid",
    fields: [
      {
        key: "gateways",
        get label() {
          return t("monitorTypes.f.aws_storage_gateway.gateways");
        },
        kind: "textarea",
        required: true,
        wide: true,
        mono: true,
        placeholder: "sgw-12A3456B\narn:aws:storagegateway:eu-central-1:123456789012:gateway/sgw-AABBCCDD",
        get help() {
          return t("monitorTypes.f.aws_storage_gateway.gatewaysHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_storage_gateway.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "shutdown_ok",
        get label() {
          return t("monitorTypes.f.aws_storage_gateway.shutdownOk");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_storage_gateway.shutdownOkHelp");
        },
      },
      {
        key: "end_days",
        get label() {
          return t("monitorTypes.f.aws_storage_gateway.endDays");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 3650,
        placeholder: "0",
        get help() {
          return t("monitorTypes.f.aws_storage_gateway.endDaysHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://storagegateway.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_storage_gateway.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },  {
    key: "aws_kms",
    label: "AWS KMS",
    badge: "KMS",
    get desc() {
      return t("monitorTypes.types.aws_kms.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_kms.about");
    },
    icon: "key",
    category: "system",
    keywords: "aws amazon kms key management anahtar sifreleme encryption cmk byok alias",
    fields: [
      {
        key: "keys",
        get label() {
          return t("monitorTypes.f.aws_kms.keys");
        },
        kind: "textarea",
        required: true,
        wide: true,
        mono: true,
        placeholder: "alias/prod\n1234abcd-12ab-34cd-56ef-1234567890ab",
        get help() {
          return t("monitorTypes.f.aws_kms.keysHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_kms.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "disabled_ok",
        get label() {
          return t("monitorTypes.f.aws_kms.disabledOk");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_kms.disabledOkHelp");
        },
      },
      {
        key: "valid_days",
        get label() {
          return t("monitorTypes.f.aws_kms.validDays");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 3650,
        placeholder: "0",
        get help() {
          return t("monitorTypes.f.aws_kms.validDaysHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://kms.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_kms.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },  {
    key: "aws_secrets",
    label: "AWS Secrets Manager",
    badge: "Secrets",
    get desc() {
      return t("monitorTypes.types.aws_secrets.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_secrets.about");
    },
    icon: "key",
    category: "system",
    keywords: "aws amazon secrets manager secret sir parola password rotation dondurme rotate credential kimlik",
    fields: [
      {
        key: "secrets",
        get label() {
          return t("monitorTypes.f.aws_secrets.secrets");
        },
        kind: "textarea",
        required: true,
        wide: true,
        mono: true,
        placeholder: "prod/db\narn:aws:secretsmanager:eu-central-1:123456789012:secret:api-AbCdEf",
        get help() {
          return t("monitorTypes.f.aws_secrets.secretsHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_secrets.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "require_rotation",
        get label() {
          return t("monitorTypes.f.aws_secrets.requireRotation");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_secrets.requireRotationHelp");
        },
      },
      {
        key: "max_age_d",
        get label() {
          return t("monitorTypes.f.aws_secrets.maxAge");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 3650,
        placeholder: "0",
        get help() {
          return t("monitorTypes.f.aws_secrets.maxAgeHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://secretsmanager.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_secrets.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_elasticache",
    label: "AWS ElastiCache",
    badge: "ElastiCache",
    get desc() {
      return t("monitorTypes.types.aws_elasticache.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_elasticache.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon elasticache redis valkey cache onbellek replication group cogaltma grubu shard parca",
    fields: [
      {
        key: "groups",
        get label() {
          return t("monitorTypes.f.aws_elasticache.groups");
        },
        kind: "textarea",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "cache-prod\nsessions",
        get help() {
          return t("monitorTypes.f.aws_elasticache.groupsHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_elasticache.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://elasticache.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_elasticache.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_ec2_status",
    label: "AWS EC2",
    badge: "EC2",
    get desc() {
      return t("monitorTypes.types.aws_ec2_status.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_ec2_status.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon ec2 instance ornek sanal makine vm status check durum denetimi impaired",
    fields: [
      {
        key: "instances",
        get label() {
          return t("monitorTypes.f.aws_ec2_status.instances");
        },
        kind: "textarea",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "i-0123456789abcdef0",
        get help() {
          return t("monitorTypes.f.aws_ec2_status.instancesHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_ec2_status.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "stopped_ok",
        get label() {
          return t("monitorTypes.f.aws_ec2_status.stoppedOk");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_ec2_status.stoppedOkHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://ec2.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_ec2_status.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_sqs",
    label: "AWS SQS",
    badge: "SQS",
    get desc() {
      return t("monitorTypes.types.aws_sqs.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_sqs.about");
    },
    icon: "layers",
    category: "system",
    keywords: "aws amazon sqs queue kuyruk mesaj ileti dead letter dlq olu mektup derinlik backlog",
    fields: [
      {
        key: "queue",
        get label() {
          return t("monitorTypes.f.aws_sqs.queue");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "https://sqs.eu-central-1.amazonaws.com/123456789012/isler",
        get help() {
          return t("monitorTypes.f.aws_sqs.queueHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_sqs.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "max_messages",
        get label() {
          return t("monitorTypes.f.aws_sqs.maxMessages");
        },
        kind: "number",
        optional: true,
        min: 0,
        get help() {
          return t("monitorTypes.f.aws_sqs.maxMessagesHelp");
        },
      },
      {
        key: "max_in_flight",
        get label() {
          return t("monitorTypes.f.aws_sqs.maxInFlight");
        },
        kind: "number",
        optional: true,
        min: 0,
        get help() {
          return t("monitorTypes.f.aws_sqs.maxInFlightHelp");
        },
      },
      {
        key: "dead_letter",
        get label() {
          return t("monitorTypes.f.aws_sqs.deadLetter");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_sqs.deadLetterHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://sqs.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_sqs.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_elb_targets",
    label: "AWS ELB",
    badge: "ELB",
    get desc() {
      return t("monitorTypes.types.aws_elb_targets.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_elb_targets.about");
    },
    icon: "layers",
    category: "system",
    keywords: "aws amazon elb alb nlb gwlb load balancer yuk dengeleyici target group hedef grubu saglik health",
    fields: [
      {
        key: "target_group",
        get label() {
          return t("monitorTypes.f.aws_elb_targets.targetGroup");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "arn:aws:elasticloadbalancing:eu-central-1:123456789012:targetgroup/web/0123456789abcdef",
        get help() {
          return t("monitorTypes.f.aws_elb_targets.targetGroupHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_elb_targets.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_elb_targets.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "min_healthy",
        get label() {
          return t("monitorTypes.f.aws_elb_targets.minHealthy");
        },
        kind: "number",
        optional: true,
        min: 0,
        get help() {
          return t("monitorTypes.f.aws_elb_targets.minHealthyHelp");
        },
      },
      {
        key: "unhealthy_ok",
        get label() {
          return t("monitorTypes.f.aws_elb_targets.unhealthyOk");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_elb_targets.unhealthyOkHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://elasticloadbalancing.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_elb_targets.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_route53_health",
    label: "AWS Route 53",
    badge: "R53",
    get desc() {
      return t("monitorTypes.types.aws_route53_health.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_route53_health.about");
    },
    icon: "globe",
    category: "system",
    keywords: "aws amazon route53 route 53 dns health check saglik denetimi failover yuk devretme",
    fields: [
      {
        key: "health_check",
        get label() {
          return t("monitorTypes.f.aws_route53_health.healthCheck");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "abcdef12-3456-7890-abcd-ef1234567890",
        get help() {
          return t("monitorTypes.f.aws_route53_health.healthCheckHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_route53_health.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "fail_pct",
        get label() {
          return t("monitorTypes.f.aws_route53_health.failPct");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 99,
        get help() {
          return t("monitorTypes.f.aws_route53_health.failPctHelp");
        },
      },
      {
        key: "name",
        get label() {
          return t("monitorTypes.f.aws_route53_health.name");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_route53_health.nameHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://route53.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_route53_health.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },  {
    key: "aws_acm",
    label: "AWS ACM",
    badge: "ACM",
    get desc() {
      return t("monitorTypes.types.aws_acm.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_acm.about");
    },
    icon: "certificate",
    category: "system",
    keywords: "aws amazon acm certificate manager ssl tls sertifika bitis yenileme renewal",
    fields: [
      {
        key: "certificate",
        get label() {
          return t("monitorTypes.f.aws_acm.certificate");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "arn:aws:acm:eu-central-1:123456789012:certificate/...",
        get help() {
          return t("monitorTypes.f.aws_acm.certificateHelp");
        },
      },
      {
        key: "account",
        get label() {
          return t("monitorTypes.f.aws_acm.account");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "123456789012",
        pattern: /^[0-9]{12}$/,
        get help() {
          return t("monitorTypes.f.aws_acm.accountHelp");
        },
        showIf: (v) => /console\.aws\.amazon\.com/i.test(String(v.certificate ?? "")),
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_acm.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "days",
        get label() {
          return t("monitorTypes.f.aws_acm.days");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 365,
        get help() {
          return t("monitorTypes.f.aws_acm.daysHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://acm.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_acm.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },  {
    key: "aws_ses",
    label: "AWS SES",
    badge: "SES",
    get desc() {
      return t("monitorTypes.types.aws_ses.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_ses.about");
    },
    icon: "mail",
    category: "system",
    keywords: "aws amazon ses simple email service eposta e-posta gonderim kota quota probation sandbox",
    fields: [
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_ses.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/,
        get help() {
          return t("monitorTypes.f.aws_ses.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_ses.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "quota_pct",
        get label() {
          return t("monitorTypes.f.aws_ses.quotaPct");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.aws_ses.quotaPctHelp");
        },
      },
      {
        key: "probation_ok",
        get label() {
          return t("monitorTypes.f.aws_ses.probationOk");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_ses.probationOkHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://email.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_ses.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_msk",
    label: "AWS MSK",
    badge: "MSK",
    get desc() {
      return t("monitorTypes.types.aws_msk.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_msk.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon msk managed streaming kafka kume cluster broker healing maintenance",
    fields: [
      {
        key: "cluster",
        get label() {
          return t("monitorTypes.f.aws_msk.cluster");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "arn:aws:kafka:eu-central-1:123456789012:cluster/ad/…",
        get help() {
          return t("monitorTypes.f.aws_msk.clusterHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_msk.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "transient_max_min",
        get label() {
          return t("monitorTypes.f.aws_msk.transientMax");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.aws_msk.transientMaxHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://kafka.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_msk.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_mq",
    label: "Amazon MQ",
    badge: "MQ",
    get desc() {
      return t("monitorTypes.types.aws_mq.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_mq.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon mq activemq rabbitmq broker araci kuyruk queue critical action reboot",
    fields: [
      {
        key: "broker",
        get label() {
          return t("monitorTypes.f.aws_mq.broker");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "b-1234abcd-56ef-78ab-90cd-1234567890ab",
        get help() {
          return t("monitorTypes.f.aws_mq.brokerHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_mq.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_mq.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "transient_max_min",
        get label() {
          return t("monitorTypes.f.aws_mq.transientMax");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.aws_mq.transientMaxHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://mq.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_mq.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_sagemaker",
    label: "Amazon SageMaker",
    badge: "SM",
    get desc() {
      return t("monitorTypes.types.aws_sagemaker.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_sagemaker.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon sagemaker endpoint uc nokta model inference cikarim ml yapay zeka machine learning variant",
    fields: [
      {
        key: "endpoint",
        get label() {
          return t("monitorTypes.f.aws_sagemaker.endpoint");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "siparis-tahmin",
        get help() {
          return t("monitorTypes.f.aws_sagemaker.endpointHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_sagemaker.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_sagemaker.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "transient_max_min",
        get label() {
          return t("monitorTypes.f.aws_sagemaker.transientMax");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.aws_sagemaker.transientMaxHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://api.sagemaker.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_sagemaker.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_emr",
    label: "Amazon EMR",
    badge: "EMR",
    get desc() {
      return t("monitorTypes.types.aws_emr.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_emr.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon emr elastic mapreduce hadoop spark hive kume cluster bootstrap big data buyuk veri",
    fields: [
      {
        key: "cluster",
        get label() {
          return t("monitorTypes.f.aws_emr.cluster");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "j-2AXXXXXXGAPLF",
        get help() {
          return t("monitorTypes.f.aws_emr.clusterHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_emr.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_emr.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "terminated_ok",
        get label() {
          return t("monitorTypes.f.aws_emr.terminatedOk");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_emr.terminatedOkHelp");
        },
      },
      {
        key: "transient_max_min",
        get label() {
          return t("monitorTypes.f.aws_emr.transientMax");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.aws_emr.transientMaxHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://elasticmapreduce.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_emr.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_fsx",
    label: "Amazon FSx",
    badge: "FSx",
    get desc() {
      return t("monitorTypes.types.aws_fsx.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_fsx.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon fsx dosya sistemi file system windows lustre ontap openzfs smb nfs paylasim share storage depolama",
    fields: [
      {
        key: "file_system",
        get label() {
          return t("monitorTypes.f.aws_fsx.fileSystem");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "fs-0123456789abcdef0",
        get help() {
          return t("monitorTypes.f.aws_fsx.fileSystemHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_fsx.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_fsx.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "transient_max_min",
        get label() {
          return t("monitorTypes.f.aws_fsx.transientMax");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.aws_fsx.transientMaxHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://fsx.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_fsx.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },  {
    key: "aws_efs",
    label: "Amazon EFS",
    badge: "EFS",
    get desc() {
      return t("monitorTypes.types.aws_efs.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_efs.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon efs elastic file system dosya sistemi nfs mount target baglama noktasi paylasim share storage depolama",
    fields: [
      {
        key: "file_system",
        get label() {
          return t("monitorTypes.f.aws_efs.fileSystem");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "fs-0123456789abcdef0",
        get help() {
          return t("monitorTypes.f.aws_efs.fileSystemHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_efs.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_efs.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "min_mount_targets",
        get label() {
          return t("monitorTypes.f.aws_efs.minMounts");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 50,
        get help() {
          return t("monitorTypes.f.aws_efs.minMountsHelp");
        },
      },
      {
        key: "transient_max_min",
        get label() {
          return t("monitorTypes.f.aws_efs.transientMax");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.aws_efs.transientMaxHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://elasticfilesystem.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_efs.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_firehose",
    label: "Amazon Data Firehose",
    badge: "FH",
    get desc() {
      return t("monitorTypes.types.aws_firehose.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_firehose.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon kinesis data firehose delivery stream teslim akisi akis veri aktarimi s3 redshift opensearch splunk streaming",
    fields: [
      {
        key: "stream",
        get label() {
          return t("monitorTypes.f.aws_firehose.stream");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "olay-akisi",
        get help() {
          return t("monitorTypes.f.aws_firehose.streamHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_firehose.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_firehose.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "transient_max_min",
        get label() {
          return t("monitorTypes.f.aws_firehose.transientMax");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.aws_firehose.transientMaxHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://firehose.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_firehose.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_network_firewall",
    label: "AWS Network Firewall",
    badge: "NF",
    get desc() {
      return t("monitorTypes.types.aws_network_firewall.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_network_firewall.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon network firewall guvenlik duvari vpc suricata ids ips trafik denetimi uc nokta endpoint firewall policy",
    fields: [
      {
        key: "firewall",
        get label() {
          return t("monitorTypes.f.aws_network_firewall.firewall");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "ana-guvenlik-duvari",
        get help() {
          return t("monitorTypes.f.aws_network_firewall.firewallHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_network_firewall.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_network_firewall.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "transient_max_min",
        get label() {
          return t("monitorTypes.f.aws_network_firewall.transientMax");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.aws_network_firewall.transientMaxHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://network-firewall.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_network_firewall.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_vpn",
    label: "AWS Site-to-Site VPN",
    badge: "VPN",
    get desc() {
      return t("monitorTypes.types.aws_vpn.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_vpn.about");
    },
    icon: "router",
    category: "system",
    keywords: "aws amazon vpn site-to-site ipsec tunel tunnel vgw transit gateway baglanti",
    fields: [
      {
        key: "connections",
        get label() {
          return t("monitorTypes.f.aws_vpn.connections");
        },
        kind: "textarea",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "vpn-0123456789abcdef0",
        get help() {
          return t("monitorTypes.f.aws_vpn.connectionsHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_vpn.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "min_tunnels",
        get label() {
          return t("monitorTypes.f.aws_vpn.minTunnels");
        },
        kind: "number",
        optional: true,
        min: 1,
        max: 2,
        get help() {
          return t("monitorTypes.f.aws_vpn.minTunnelsHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://ec2.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_vpn.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_tgw",
    label: "AWS Transit Gateway",
    badge: "TGW",
    get desc() {
      return t("monitorTypes.types.aws_tgw.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_tgw.about");
    },
    icon: "router",
    category: "system",
    keywords: "aws amazon transit gateway tgw attachment ek peering vpc agb ag gecidi",
    fields: [
      {
        key: "gateways",
        get label() {
          return t("monitorTypes.f.aws_tgw.gateways");
        },
        kind: "textarea",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "tgw-0123456789abcdef0",
        get help() {
          return t("monitorTypes.f.aws_tgw.gatewaysHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_tgw.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "pending_accept_down",
        get label() {
          return t("monitorTypes.f.aws_tgw.pendingAcceptDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_tgw.pendingAcceptDownHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://ec2.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_tgw.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_mwaa",
    label: "Amazon MWAA (Airflow)",
    badge: "MWAA",
    get desc() {
      return t("monitorTypes.types.aws_mwaa.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_mwaa.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon mwaa managed workflows apache airflow ortam environment dag scheduler zamanlayici is akisi",
    fields: [
      {
        key: "environment",
        get label() {
          return t("monitorTypes.f.aws_mwaa.environment");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "veri-akisi",
        get help() {
          return t("monitorTypes.f.aws_mwaa.environmentHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_mwaa.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_mwaa.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "last_update_ok",
        get label() {
          return t("monitorTypes.f.aws_mwaa.lastUpdateOk");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_mwaa.lastUpdateOkHelp");
        },
      },
      {
        key: "transient_max_min",
        get label() {
          return t("monitorTypes.f.aws_mwaa.transientMax");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.aws_mwaa.transientMaxHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://airflow.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_mwaa.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_transfer",
    label: "AWS Transfer Family",
    badge: "SFTP",
    get desc() {
      return t("monitorTypes.types.aws_transfer.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_transfer.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws transfer family sftp ftps ftp as2 dosya aktarim file server sunucu",
    fields: [
      {
        key: "server",
        get label() {
          return t("monitorTypes.f.aws_transfer.server");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "s-0123456789abcdef0",
        get help() {
          return t("monitorTypes.f.aws_transfer.serverHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_transfer.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_transfer.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "offline_ok",
        get label() {
          return t("monitorTypes.f.aws_transfer.offlineOk");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_transfer.offlineOkHelp");
        },
      },
      {
        key: "transient_max_min",
        get label() {
          return t("monitorTypes.f.aws_dms.transientMax");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.aws_transfer.transientMaxHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://transfer.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_transfer.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_workspaces",
    label: "Amazon WorkSpaces",
    badge: "VDI",
    get desc() {
      return t("monitorTypes.types.aws_workspaces.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_workspaces.about");
    },
    icon: "monitor",
    category: "system",
    keywords: "aws amazon workspaces vdi sanal masaustu virtual desktop daas",
    fields: [
      {
        key: "workspace",
        get label() {
          return t("monitorTypes.f.aws_workspaces.workspace");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "ws-0123abcde",
        get help() {
          return t("monitorTypes.f.aws_workspaces.workspaceHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_workspaces.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_workspaces.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "stopped_ok",
        get label() {
          return t("monitorTypes.f.aws_workspaces.stoppedOk");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_workspaces.stoppedOkHelp");
        },
      },
      {
        key: "transient_max_min",
        get label() {
          return t("monitorTypes.f.aws_dms.transientMax");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.aws_workspaces.transientMaxHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://workspaces.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_workspaces.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_dms",
    label: "AWS DMS",
    badge: "DMS",
    get desc() {
      return t("monitorTypes.types.aws_dms.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_dms.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws dms database migration service veritabani tasima goc cogaltma replication cdc gorev task",
    fields: [
      {
        key: "task",
        get label() {
          return t("monitorTypes.f.aws_dms.task");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "siparis-cdc",
        get help() {
          return t("monitorTypes.f.aws_dms.taskHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_dms.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_dms.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "stopped_ok",
        get label() {
          return t("monitorTypes.f.aws_dms.stoppedOk");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.aws_dms.stoppedOkHelp");
        },
      },
      {
        key: "transient_max_min",
        get label() {
          return t("monitorTypes.f.aws_dms.transientMax");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.aws_dms.transientMaxHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://dms.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_dms.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_backup",
    label: "AWS Backup",
    badge: "BAK",
    get desc() {
      return t("monitorTypes.types.aws_backup.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_backup.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon backup yedek yedekleme kasa vault snapshot anlik goruntu job is basarisiz failed",
    fields: [
      {
        key: "vault",
        get label() {
          return t("monitorTypes.f.aws_backup.vault");
        },
        kind: "text",
        optional: true,
        mono: true,
        suggestName: true,
        placeholder: "Default",
        get help() {
          return t("monitorTypes.f.aws_backup.vaultHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_backup.regionHelp");
        },
      },
      {
        key: "resource_type",
        get label() {
          return t("monitorTypes.f.aws_backup.resourceType");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "EC2",
        get help() {
          return t("monitorTypes.f.aws_backup.resourceTypeHelp");
        },
      },
      {
        key: "resource_arn",
        get label() {
          return t("monitorTypes.f.aws_backup.resourceArn");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "arn:aws:rds:eu-central-1:123456789012:db:veri",
        get help() {
          return t("monitorTypes.f.aws_backup.resourceArnHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_backup.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.aws_backup.maxAge");
        },
        kind: "number",
        def: 26,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.aws_backup.maxAgeHelp");
        },
      },
      {
        key: "partial_down",
        get label() {
          return t("monitorTypes.f.aws_backup.partialDown");
        },
        kind: "bool",
        def: "false",
        get help() {
          return t("monitorTypes.f.aws_backup.partialDownHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://backup.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_backup.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_stepfunctions",
    label: "AWS Step Functions",
    badge: "SFN",
    get desc() {
      return t("monitorTypes.types.aws_stepfunctions.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_stepfunctions.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon step functions states state machine durum makinesi workflow is akisi execution yurutme failed basarisiz",
    fields: [
      {
        key: "state_machine",
        get label() {
          return t("monitorTypes.f.aws_stepfunctions.stateMachine");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        placeholder: "arn:aws:states:eu-central-1:123456789012:stateMachine:Siparis",
        get help() {
          return t("monitorTypes.f.aws_stepfunctions.stateMachineHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_stepfunctions.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_stepfunctions.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.aws_stepfunctions.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.aws_stepfunctions.maxAgeHelp");
        },
      },
      {
        key: "aborted_ok",
        get label() {
          return t("monitorTypes.f.aws_stepfunctions.abortedOk");
        },
        kind: "bool",
        def: "false",
        get help() {
          return t("monitorTypes.f.aws_stepfunctions.abortedOkHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://states.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_stepfunctions.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_glue",
    label: "AWS Glue",
    badge: "GLUE",
    get desc() {
      return t("monitorTypes.types.aws_glue.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_glue.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon glue etl spark job is run calistirma failed basarisiz timeout veri",
    fields: [
      {
        key: "job",
        get label() {
          return t("monitorTypes.f.aws_glue.job");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        placeholder: "gece-etl",
        get help() {
          return t("monitorTypes.f.aws_glue.jobHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_glue.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_glue.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.aws_glue.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.aws_glue.maxAgeHelp");
        },
      },
      {
        key: "stopped_ok",
        get label() {
          return t("monitorTypes.f.aws_glue.stoppedOk");
        },
        kind: "bool",
        def: "false",
        get help() {
          return t("monitorTypes.f.aws_glue.stoppedOkHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://glue.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_glue.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_datasync",
    label: "AWS DataSync",
    badge: "DSYNC",
    get desc() {
      return t("monitorTypes.types.aws_datasync.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_datasync.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon datasync aktarim transfer gorev task execution yurutme error hata s3 efs fsx nfs smb agent araci",
    fields: [
      {
        key: "task",
        get label() {
          return t("monitorTypes.f.aws_datasync.task");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        placeholder: "arn:aws:datasync:eu-central-1:123456789012:task/task-0123456789abcdef0",
        get help() {
          return t("monitorTypes.f.aws_datasync.taskHelp");
        },
      },
      {
        key: "account",
        get label() {
          return t("monitorTypes.f.aws_datasync.account");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "123456789012",
        pattern: /^[0-9]{12}$/,
        get patternMsg() {
          return t("monitorTypes.f.aws_datasync.accountMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_datasync.accountHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_datasync.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_datasync.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.aws_datasync.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.aws_datasync.maxAgeHelp");
        },
      },
      {
        key: "cancel_ok",
        get label() {
          return t("monitorTypes.f.aws_datasync.cancelOk");
        },
        kind: "bool",
        def: "false",
        get help() {
          return t("monitorTypes.f.aws_datasync.cancelOkHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://datasync.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_datasync.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_eks",
    label: "AWS EKS",
    badge: "EKS",
    get desc() {
      return t("monitorTypes.types.aws_eks.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_eks.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon eks kubernetes k8s kume cluster nodegroup dugum grubu node group degraded health saglik",
    fields: [
      {
        key: "cluster",
        get label() {
          return t("monitorTypes.f.aws_eks.cluster");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "arn:aws:eks:eu-central-1:123456789012:cluster/uretim",
        get help() {
          return t("monitorTypes.f.aws_eks.clusterHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_eks.regionHelp");
        },
      },
      {
        key: "nodegroups",
        get label() {
          return t("monitorTypes.f.aws_eks.nodegroups");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "genel, gpu",
        get help() {
          return t("monitorTypes.f.aws_eks.nodegroupsHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_eks.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://eks.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_eks.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_dynamodb",
    label: "AWS DynamoDB",
    badge: "DDB",
    get desc() {
      return t("monitorTypes.types.aws_dynamodb.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_dynamodb.about");
    },
    icon: "database",
    category: "system",
    keywords: "aws amazon dynamodb dynamo nosql tablo table pitr yedek backup gsi dizin index kms",
    fields: [
      {
        key: "table",
        get label() {
          return t("monitorTypes.f.aws_dynamodb.table");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "arn:aws:dynamodb:eu-central-1:123456789012:table/siparisler",
        get help() {
          return t("monitorTypes.f.aws_dynamodb.tableHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_dynamodb.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_dynamodb.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "pitr",
        get label() {
          return t("monitorTypes.f.aws_dynamodb.pitr");
        },
        kind: "bool",
        def: "false",
        get help() {
          return t("monitorTypes.f.aws_dynamodb.pitrHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://dynamodb.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_dynamodb.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_apprunner",
    label: "AWS App Runner",
    badge: "AR",
    get desc() {
      return t("monitorTypes.types.aws_apprunner.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_apprunner.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon app runner apprunner konteyner container hizmet service dağıtım deploy deployment geri alma rollback",
    fields: [
      {
        key: "service",
        get label() {
          return t("monitorTypes.f.aws_apprunner.service");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "arn:aws:apprunner:eu-central-1:123456789012:service/web-api/0123…",
        get help() {
          return t("monitorTypes.f.aws_apprunner.serviceHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_apprunner.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "paused_ok",
        get label() {
          return t("monitorTypes.f.aws_apprunner.pausedOk");
        },
        kind: "bool",
        def: "false",
        get help() {
          return t("monitorTypes.f.aws_apprunner.pausedOkHelp");
        },
      },
      {
        key: "rollback_ok",
        get label() {
          return t("monitorTypes.f.aws_apprunner.rollbackOk");
        },
        kind: "bool",
        def: "false",
        get help() {
          return t("monitorTypes.f.aws_apprunner.rollbackOkHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://apprunner.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_apprunner.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_redshift",
    label: "AWS Redshift",
    badge: "RS",
    get desc() {
      return t("monitorTypes.types.aws_redshift.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_redshift.about");
    },
    icon: "database",
    category: "system",
    keywords: "aws amazon redshift veri ambarı data warehouse küme cluster dwh analitik",
    fields: [
      {
        key: "cluster",
        get label() {
          return t("monitorTypes.f.aws_redshift.cluster");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "arn:aws:redshift:eu-central-1:123456789012:cluster:dwh-prod",
        get help() {
          return t("monitorTypes.f.aws_redshift.clusterHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_redshift.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_redshift.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "paused_ok",
        get label() {
          return t("monitorTypes.f.aws_redshift.pausedOk");
        },
        kind: "bool",
        def: "false",
        get help() {
          return t("monitorTypes.f.aws_redshift.pausedOkHelp");
        },
      },
      {
        key: "transient_max_min",
        get label() {
          return t("monitorTypes.f.aws_redshift.transientMax");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.aws_redshift.transientMaxHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://redshift.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_redshift.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_autoscaling",
    label: "AWS Auto Scaling",
    badge: "AS",
    get desc() {
      return t("monitorTypes.types.aws_autoscaling.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_autoscaling.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon ec2 auto scaling asg otomatik ölçekleme grup örnek instance kapasite capacity",
    fields: [
      {
        key: "group",
        get label() {
          return t("monitorTypes.f.aws_autoscaling.group");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "web-asg",
        get help() {
          return t("monitorTypes.f.aws_autoscaling.groupHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_autoscaling.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_autoscaling.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "min_healthy",
        get label() {
          return t("monitorTypes.f.aws_autoscaling.minHealthy");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.aws_autoscaling.minHealthyHelp");
        },
      },
      {
        key: "failed_ok",
        get label() {
          return t("monitorTypes.f.aws_autoscaling.failedOk");
        },
        kind: "bool",
        def: "false",
        get help() {
          return t("monitorTypes.f.aws_autoscaling.failedOkHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.aws_autoscaling.maxAge");
        },
        kind: "number",
        optional: true,
        min: 1,
        max: 720,
        placeholder: "24",
        get help() {
          return t("monitorTypes.f.aws_autoscaling.maxAgeHelp");
        },
      },
      {
        key: "transient_max_min",
        get label() {
          return t("monitorTypes.f.aws_autoscaling.transientMax");
        },
        kind: "number",
        optional: true,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.aws_autoscaling.transientMaxHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://autoscaling.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_autoscaling.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "aws_batch",
    label: "AWS Batch",
    badge: "BATCH",
    get desc() {
      return t("monitorTypes.types.aws_batch.desc");
    },
    get about() {
      return t("monitorTypes.types.aws_batch.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon batch job queue is kuyruk failed basarisiz hpc toplu",
    fields: [
      {
        key: "job_queue",
        get label() {
          return t("monitorTypes.f.aws_batch.jobQueue");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        placeholder: "gece-kuyruk",
        get help() {
          return t("monitorTypes.f.aws_batch.jobQueueHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_batch.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.aws_batch.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "window_h",
        get label() {
          return t("monitorTypes.f.aws_batch.window");
        },
        kind: "number",
        def: 24,
        min: 1,
        max: 168,
        get help() {
          return t("monitorTypes.f.aws_batch.windowHelp");
        },
      },
      {
        key: "job_name",
        get label() {
          return t("monitorTypes.f.aws_batch.jobName");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "rapor-*",
        pattern: /^[A-Za-z0-9_-]{1,128}\*?$/,
        get patternMsg() {
          return t("monitorTypes.f.aws_batch.jobNameMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_batch.jobNameHelp");
        },
      },
      {
        key: "disabled_ok",
        get label() {
          return t("monitorTypes.f.aws_batch.disabledOk");
        },
        kind: "bool",
        def: "false",
        get help() {
          return t("monitorTypes.f.aws_batch.disabledOkHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://batch.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_batch.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "gcp_cloudbuild",
    label: "Google Cloud Build",
    badge: "GCB",
    get desc() {
      return t("monitorTypes.types.gcp_cloudbuild.desc");
    },
    get about() {
      return t("monitorTypes.types.gcp_cloudbuild.about");
    },
    icon: "server",
    category: "system",
    keywords: "google gcp cloud build cloudbuild trigger tetikleyici derleme build ci cd sonuc result failed",
    fields: [
      {
        key: "credentials",
        get label() {
          return t("monitorTypes.f.gcp_cloudbuild.credentials");
        },
        kind: "textarea",
        secret: true,
        required: true,
        mono: true,
        placeholder: '{"type": "service_account", ...}',
        get help() {
          return t("monitorTypes.f.gcp_cloudbuild.credentialsHelp");
        },
      },
      {
        key: "project",
        get label() {
          return t("monitorTypes.f.gcp_cloudbuild.project");
        },
        kind: "text",
        optional: true,
        mono: true,
        suggestName: true,
        placeholder: "web-uretim-123",
        pattern: /^(https?:\/\/\S+|([a-z0-9.-]+:)?[a-z][a-z0-9-]{4,28}[a-z0-9])$/,
        get patternMsg() {
          return t("monitorTypes.f.gcp_cloudbuild.projectMsg");
        },
        get help() {
          return t("monitorTypes.f.gcp_cloudbuild.projectHelp");
        },
      },
      {
        key: "location",
        get label() {
          return t("monitorTypes.f.gcp_cloudbuild.location");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "global",
        get help() {
          return t("monitorTypes.f.gcp_cloudbuild.locationHelp");
        },
      },
      {
        key: "trigger",
        get label() {
          return t("monitorTypes.f.gcp_cloudbuild.trigger");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "0f1e2d3c-4b5a-...",
        get help() {
          return t("monitorTypes.f.gcp_cloudbuild.triggerHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.gcp_cloudbuild.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "main",
        get help() {
          return t("monitorTypes.f.gcp_cloudbuild.branchHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.gcp_cloudbuild.maxAgeHelp");
        },
      },
      {
        key: "cancelled_down",
        get label() {
          return t("monitorTypes.f.gcp_cloudbuild.cancelledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.gcp_cloudbuild.cancelledDownHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.gcp_cloudbuild.apiUrl");
        },
        kind: "text",
        optional: true,
        advanced: true,
        wide: true,
        mono: true,
        placeholder: "https://cloudbuild.googleapis.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.gcp_cloudbuild.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.gcp_cloudbuild.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/googleapis\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "gcp_cloudrun",
    label: "Google Cloud Run",
    badge: "GCR",
    get desc() {
      return t("monitorTypes.types.gcp_cloudrun.desc");
    },
    get about() {
      return t("monitorTypes.types.gcp_cloudrun.about");
    },
    icon: "server",
    category: "system",
    keywords: "google gcp cloud run cloudrun service hizmet revision surum ready hazir serverless container",
    fields: [
      {
        key: "credentials",
        get label() {
          return t("monitorTypes.f.gcp_cloudbuild.credentials");
        },
        kind: "textarea",
        secret: true,
        required: true,
        mono: true,
        placeholder: '{"type": "service_account", ...}',
        get help() {
          return t("monitorTypes.f.gcp_cloudrun.credentialsHelp");
        },
      },
      {
        key: "service",
        get label() {
          return t("monitorTypes.f.gcp_cloudrun.service");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "web-api",
        pattern: /^(https?:\/\/\S+|[a-z]([-a-z0-9]{0,47}[a-z0-9])?)$/,
        get patternMsg() {
          return t("monitorTypes.f.gcp_cloudrun.serviceMsg");
        },
        get help() {
          return t("monitorTypes.f.gcp_cloudrun.serviceHelp");
        },
      },
      {
        key: "location",
        get label() {
          return t("monitorTypes.f.gcp_cloudrun.location");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "europe-west1",
        get help() {
          return t("monitorTypes.f.gcp_cloudrun.locationHelp");
        },
      },
      {
        key: "project",
        get label() {
          return t("monitorTypes.f.gcp_cloudbuild.project");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "web-uretim-123",
        pattern: /^([a-z0-9.-]+:)?[a-z][a-z0-9-]{4,28}[a-z0-9]$/,
        get patternMsg() {
          return t("monitorTypes.f.gcp_cloudbuild.projectMsg");
        },
        get help() {
          return t("monitorTypes.f.gcp_cloudrun.projectHelp");
        },
      },
      {
        key: "revision_down",
        get label() {
          return t("monitorTypes.f.gcp_cloudrun.revisionDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.gcp_cloudrun.revisionDownHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.gcp_cloudbuild.apiUrl");
        },
        kind: "text",
        optional: true,
        advanced: true,
        wide: true,
        mono: true,
        placeholder: "https://run.googleapis.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.gcp_cloudbuild.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.gcp_cloudrun.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/googleapis\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "github_runners",
    label: "GitHub Actions runner",
    badge: "GHAR",
    get desc() {
      return t("monitorTypes.types.github_runners.desc");
    },
    get about() {
      return t("monitorTypes.types.github_runners.about");
    },
    icon: "server",
    category: "system",
    keywords: "github actions runner self-hosted calistirici ci cd pipeline workflow ghes enterprise",
    fields: [
      {
        key: "owner",
        get label() {
          return t("monitorTypes.f.github_runners.owner");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "acme",
        pattern: /^(?:https?:\/\/\S+|[A-Za-z0-9._-]{1,100}(?:\/[A-Za-z0-9._-]{1,100})?\/?)$/,
        get patternMsg() {
          return t("monitorTypes.f.github_runners.nameMsg");
        },
        get help() {
          return t("monitorTypes.f.github_runners.ownerHelp");
        },
      },
      {
        key: "repo",
        get label() {
          return t("monitorTypes.f.github_runners.repo");
        },
        kind: "text",
        optional: true,
        mono: true,
        pattern: /^(?:https?:\/\/\S+|[A-Za-z0-9._-]{1,100}(?:\/[A-Za-z0-9._-]{1,100})?\/?)$/,
        get patternMsg() {
          return t("monitorTypes.f.github_runners.nameMsg");
        },
        get help() {
          return t("monitorTypes.f.github_runners.repoHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.github_runners.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.github_runners.tokenHelp");
        },
      },
      {
        key: "runners",
        get label() {
          return t("monitorTypes.f.github_runners.runners");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "build-1, build-2",
        get help() {
          return t("monitorTypes.f.github_runners.runnersHelp");
        },
      },
      {
        key: "min_online",
        get label() {
          return t("monitorTypes.f.github_runners.minOnline");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.github_runners.minOnlineHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.github_runners.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://api.github.com",
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.github_runners.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.github_runners.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/^https:\/\/api\.github\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "github_workflow",
    label: "GitHub Actions workflow",
    badge: "GHWF",
    get desc() {
      return t("monitorTypes.types.github_workflow.desc");
    },
    get about() {
      return t("monitorTypes.types.github_workflow.about");
    },
    icon: "server",
    category: "system",
    keywords: "github actions workflow is akisi ci cd pipeline build derleme run sonuc ghes enterprise",
    fields: [
      {
        key: "owner",
        get label() {
          return t("monitorTypes.f.github_runners.owner");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "acme",
        pattern: /^(?:https?:\/\/\S+|[A-Za-z0-9._-]{1,100}(?:\/[A-Za-z0-9._-]{1,100})?\/?)$/,
        get patternMsg() {
          return t("monitorTypes.f.github_runners.nameMsg");
        },
      },
      {
        key: "repo",
        get label() {
          return t("monitorTypes.f.github_runners.repo");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "web",
        pattern: /^(?:https?:\/\/\S+|[A-Za-z0-9._-]{1,100}(?:\/[A-Za-z0-9._-]{1,100})?\/?)$/,
        get patternMsg() {
          return t("monitorTypes.f.github_runners.nameMsg");
        },
      },
      {
        key: "workflow",
        get label() {
          return t("monitorTypes.f.github_workflow.workflow");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "ci.yml",
        pattern: /^(?:[^\s]*\/)?(?:[A-Za-z0-9._-]{1,200}\.ya?ml|\d{1,20})(?:[?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.github_workflow.workflowMsg");
        },
        get help() {
          return t("monitorTypes.f.github_workflow.workflowHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.github_workflow.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "main",
        get help() {
          return t("monitorTypes.f.github_workflow.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.github_runners.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.github_workflow.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.github_workflow.maxAgeHelp");
        },
      },
      {
        key: "cancelled_down",
        get label() {
          return t("monitorTypes.f.github_workflow.cancelledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.github_workflow.cancelledDownHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.github_runners.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://api.github.com",
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.github_runners.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.github_runners.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/^https:\/\/api\.github\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "github_queue",
    label: "GitHub Actions queue",
    badge: "GHQ",
    get desc() {
      return t("monitorTypes.types.github_queue.desc");
    },
    get about() {
      return t("monitorTypes.types.github_queue.about");
    },
    icon: "server",
    category: "system",
    keywords: "github actions queue kuyruk bekleme queued runner calistirici ci cd ghes enterprise",
    fields: [
      {
        key: "owner",
        get label() {
          return t("monitorTypes.f.github_runners.owner");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "acme",
        pattern: /^(?:https?:\/\/\S+|[A-Za-z0-9._-]{1,100}(?:\/[A-Za-z0-9._-]{1,100})?\/?)$/,
        get patternMsg() {
          return t("monitorTypes.f.github_runners.nameMsg");
        },
      },
      {
        key: "repo",
        get label() {
          return t("monitorTypes.f.github_runners.repo");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "web",
        pattern: /^(?:https?:\/\/\S+|[A-Za-z0-9._-]{1,100}(?:\/[A-Za-z0-9._-]{1,100})?\/?)$/,
        get patternMsg() {
          return t("monitorTypes.f.github_runners.nameMsg");
        },
      },
      {
        key: "workflow",
        get label() {
          return t("monitorTypes.f.github_workflow.workflow");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "ci.yml",
        pattern: /^(?:[^\s]*\/)?(?:[A-Za-z0-9._-]{1,200}\.ya?ml|\d{1,20})(?:[?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.github_workflow.workflowMsg");
        },
        get help() {
          return t("monitorTypes.f.github_queue.workflowHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.github_workflow.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "main",
        get help() {
          return t("monitorTypes.f.github_queue.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.github_runners.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.github_workflow.tokenHelp");
        },
      },
      {
        key: "max_wait_min",
        get label() {
          return t("monitorTypes.f.github_queue.maxWait");
        },
        kind: "number",
        def: 15,
        min: 1,
        max: 10080,
        get help() {
          return t("monitorTypes.f.github_queue.maxWaitHelp");
        },
      },
      {
        key: "max_queued",
        get label() {
          return t("monitorTypes.f.github_queue.maxQueued");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.github_queue.maxQueuedHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.github_runners.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://api.github.com",
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.github_runners.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.github_runners.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/^https:\/\/api\.github\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "gitea_actions",
    label: "Gitea / Forgejo Actions",
    badge: "GTEA",
    get desc() {
      return t("monitorTypes.types.gitea_actions.desc");
    },
    get about() {
      return t("monitorTypes.types.gitea_actions.about");
    },
    icon: "server",
    category: "system",
    keywords: "gitea forgejo codeberg actions workflow is akisi ci cd pipeline build derleme run sonuc",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.gitea.url");
        },
        kind: "text",
        placeholder: "https://git.ornek.com",
        required: true,
        wide: true,
        mono: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.gitea.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.gitea.urlHelp");
        },
      },
      {
        key: "owner",
        get label() {
          return t("monitorTypes.f.github_runners.owner");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "acme",
        pattern: /^[A-Za-z0-9._-]{1,100}$/,
        get patternMsg() {
          return t("monitorTypes.f.github_runners.nameMsg");
        },
      },
      {
        key: "repo",
        get label() {
          return t("monitorTypes.f.github_runners.repo");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "web",
        pattern: /^[A-Za-z0-9._-]{1,100}$/,
        get patternMsg() {
          return t("monitorTypes.f.github_runners.nameMsg");
        },
      },
      {
        key: "workflow",
        get label() {
          return t("monitorTypes.f.github_workflow.workflow");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "ci.yml",
        pattern: /^(?:[^\s]*\/)?[A-Za-z0-9._-]{1,200}\.ya?ml$/i,
        get patternMsg() {
          return t("monitorTypes.f.gitea_actions.workflowMsg");
        },
        get help() {
          return t("monitorTypes.f.gitea_actions.workflowHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.github_workflow.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "main",
        get help() {
          return t("monitorTypes.f.github_workflow.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.github_runners.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.gitea_actions.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.github_workflow.maxAgeHelp");
        },
      },
      {
        key: "cancelled_down",
        get label() {
          return t("monitorTypes.f.github_workflow.cancelledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.github_workflow.cancelledDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "gitlab_runners",
    label: "GitLab runner",
    badge: "GLR",
    get desc() {
      return t("monitorTypes.types.gitlab_runners.desc");
    },
    get about() {
      return t("monitorTypes.types.gitlab_runners.about");
    },
    icon: "server",
    category: "system",
    keywords: "gitlab runner calistirici ci cd pipeline boru hatti self-managed",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.gitlab_runners.url");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        suggestName: true,
        placeholder: "https://gitlab.com",
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.gitlab_runners.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.gitlab_runners.urlHelp");
        },
      },
      {
        key: "scope",
        get label() {
          return t("monitorTypes.f.gitlab_runners.scope");
        },
        kind: "select",
        def: "group",
        options: [
          opt("group", "monitorTypes.f.gitlab_runners.scopeGroup"),
          opt("project", "monitorTypes.f.gitlab_runners.scopeProject"),
          opt("instance", "monitorTypes.f.gitlab_runners.scopeInstance"),
        ],
        get help() {
          return t("monitorTypes.f.gitlab_runners.scopeHelp");
        },
      },
      {
        key: "id",
        get label() {
          return t("monitorTypes.f.gitlab_runners.id");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "acme/altyapi",
        pattern: /^[A-Za-z0-9._-]+(\/[A-Za-z0-9._-]+)*$/,
        get patternMsg() {
          return t("monitorTypes.f.gitlab_runners.idMsg");
        },
        get help() {
          return t("monitorTypes.f.gitlab_runners.idHelp");
        },
        showIf: (v) => (v.scope ?? "group") !== "instance",
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.gitlab_runners.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.gitlab_runners.tokenHelp");
        },
      },
      {
        key: "runners",
        get label() {
          return t("monitorTypes.f.gitlab_runners.runners");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "build-1, build-2",
        get help() {
          return t("monitorTypes.f.gitlab_runners.runnersHelp");
        },
      },
      {
        key: "tags",
        get label() {
          return t("monitorTypes.f.gitlab_runners.tags");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "docker, linux",
        get help() {
          return t("monitorTypes.f.gitlab_runners.tagsHelp");
        },
      },
      {
        key: "min_online",
        get label() {
          return t("monitorTypes.f.gitlab_runners.minOnline");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.gitlab_runners.minOnlineHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) && !/^https:\/\/gitlab\.com/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "gitlab_pipeline",
    label: "GitLab pipeline",
    badge: "GLP",
    get desc() {
      return t("monitorTypes.types.gitlab_pipeline.desc");
    },
    get about() {
      return t("monitorTypes.types.gitlab_pipeline.about");
    },
    icon: "server",
    category: "system",
    keywords: "gitlab pipeline boru hatti ci cd build derleme sonuc self-managed",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.gitlab_runners.url");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://gitlab.com",
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.gitlab_runners.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.gitlab_runners.urlHelp");
        },
      },
      {
        key: "project",
        get label() {
          return t("monitorTypes.f.gitlab_pipeline.project");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "acme/web",
        pattern: /^(https?:\/\/[^\s/?#@]+\/\S+|[A-Za-z0-9._-]+(\/[A-Za-z0-9._-]+)*)$/i,
        get patternMsg() {
          return t("monitorTypes.f.gitlab_runners.idMsg");
        },
        get help() {
          return t("monitorTypes.f.gitlab_pipeline.projectHelp");
        },
      },
      {
        key: "ref",
        get label() {
          return t("monitorTypes.f.gitlab_pipeline.ref");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "main",
        get help() {
          return t("monitorTypes.f.gitlab_pipeline.refHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.gitlab_runners.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.gitlab_pipeline.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.gitlab_pipeline.maxAgeHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.gitlab_pipeline.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.gitlab_pipeline.canceledDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) && !/^https:\/\/gitlab\.com/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "directadmin",
    label: "DirectAdmin",
    badge: "DA",
    get desc() {
      return t("monitorTypes.types.directadmin.desc");
    },
    get about() {
      return t("monitorTypes.types.directadmin.about");
    },
    icon: "server",
    category: "system",
    keywords: "directadmin da hosting barindirma servis service api httpd apache nginx exim dovecot named mysqld panel",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.directadmin.url");
        },
        kind: "text",
        placeholder: "https://sunucu.ornek.com:2222",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.directadmin.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.directadmin.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.directadmin.username");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "admin",
        get help() {
          return t("monitorTypes.f.directadmin.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.directadmin.password");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.directadmin.passwordHelp");
        },
      },
      {
        key: "services",
        get label() {
          return t("monitorTypes.f.directadmin.services");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "httpd, exim, named",
        get help() {
          return t("monitorTypes.f.directadmin.servicesHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "hestia",
    label: "HestiaCP",
    badge: "HSTA",
    get desc() {
      return t("monitorTypes.types.hestia.desc");
    },
    get about() {
      return t("monitorTypes.types.hestia.about");
    },
    icon: "server",
    category: "system",
    keywords: "hestia hestiacp vesta vestacp hosting barindirma servis service api nginx apache exim dovecot bind mariadb panel",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.hestia.url");
        },
        kind: "text",
        placeholder: "https://sunucu.ornek.com:8083",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.hestia.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.hestia.urlHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.hestia.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.hestia.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.hestia.secretKey");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.hestia.secretKeyHelp");
        },
      },
      {
        key: "services",
        get label() {
          return t("monitorTypes.f.hestia.services");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "nginx, exim4, mariadb",
        get help() {
          return t("monitorTypes.f.hestia.servicesHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "flaresolverr",
    label: "FlareSolverr",
    badge: "FSR",
    get desc() {
      return t("monitorTypes.types.flaresolverr.desc");
    },
    get about() {
      return t("monitorTypes.types.flaresolverr.about");
    },
    icon: "server",
    category: "system",
    keywords: "flaresolverr cloudflare proxy prowlarr jackett captcha",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.flaresolverr.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8191",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.flaresolverr.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.flaresolverr.urlHelp");
        },
      },
      {
        key: "max_sessions",
        get label() {
          return t("monitorTypes.f.flaresolverr.maxSessions");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.flaresolverr.maxSessionsHelp");
        },
      },
      {
        key: "browser_test",
        get label() {
          return t("monitorTypes.f.flaresolverr.browserTest");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.flaresolverr.browserTestHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "mosquitto",
    label: "Mosquitto",
    badge: "MOSQ",
    get desc() {
      return t("monitorTypes.types.mosquitto.desc");
    },
    get about() {
      return t("monitorTypes.types.mosquitto.about");
    },
    icon: "rss",
    category: "network",
    keywords: "mosquitto mqtt broker iot $sys eclipse",
    fields: [
      {
        key: "broker_url",
        get label() {
          return t("monitorTypes.f.mqtt.broker");
        },
        kind: "text",
        placeholder: "tcp://10.0.0.5:1883",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^(tcp|ssl|tls|ws|wss):\/\/[^\s/?#@]+\S*$/i,
        get patternMsg() {
          return t("monitorTypes.f.mqtt.brokerMsg");
        },
        get help() {
          return t("monitorTypes.f.mosquitto.brokerHelp");
        },
      },
      username({ optional: true }),
      password({ optional: true }),
      {
        key: "min_clients",
        get label() {
          return t("monitorTypes.f.mosquitto.minClients");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000,
        get help() {
          return t("monitorTypes.f.mosquitto.minClientsHelp");
        },
      },
      {
        key: "max_clients",
        get label() {
          return t("monitorTypes.f.mosquitto.maxClients");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000,
        get help() {
          return t("monitorTypes.f.mosquitto.maxClientsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^(ssl|tls|wss):/i.test(String(v.broker_url ?? "")) }),
    ],
  },
  {
    key: "aria2",
    label: "aria2",
    badge: "AR2",
    get desc() {
      return t("monitorTypes.types.aria2.desc");
    },
    get about() {
      return t("monitorTypes.types.aria2.about");
    },
    icon: "server",
    category: "system",
    keywords: "aria2 indirme download torrent jsonrpc rpc",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.aria2.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:6800",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aria2.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.aria2.urlHelp");
        },
      },
      {
        key: "secret",
        get label() {
          return t("monitorTypes.f.aria2.secret");
        },
        kind: "secret",
        get help() {
          return t("monitorTypes.f.aria2.secretHelp");
        },
      },
      {
        key: "max_errors",
        get label() {
          return t("monitorTypes.f.aria2.maxErrors");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.aria2.maxErrorsHelp");
        },
      },
      {
        key: "last_n",
        get label() {
          return t("monitorTypes.f.aria2.lastN");
        },
        kind: "number",
        def: 100,
        min: 1,
        max: 1000,
        get help() {
          return t("monitorTypes.f.aria2.lastNHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "deluge",
    label: "Deluge",
    badge: "DLG",
    get desc() {
      return t("monitorTypes.types.deluge.desc");
    },
    get about() {
      return t("monitorTypes.types.deluge.about");
    },
    icon: "server",
    category: "system",
    keywords: "deluge torrent bittorrent indirme download jsonrpc",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.deluge.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8112",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.deluge.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.deluge.urlHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.deluge.password");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.deluge.passwordHelp");
        },
      },
      {
        key: "max_errors",
        get label() {
          return t("monitorTypes.f.deluge.maxErrors");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.deluge.maxErrorsHelp");
        },
      },
      {
        key: "min_free_mb",
        get label() {
          return t("monitorTypes.f.deluge.minFreeMb");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000000,
        get help() {
          return t("monitorTypes.f.deluge.minFreeMbHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "bazarr",
    label: "Bazarr",
    badge: "BZR",
    get desc() {
      return t("monitorTypes.types.bazarr.desc");
    },
    get about() {
      return t("monitorTypes.types.bazarr.about");
    },
    icon: "server",
    category: "system",
    keywords: "bazarr altyazı subtitle sonarr radarr arr health sağlık",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.bazarr.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:6767",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.bazarr.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.bazarr.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.bazarr.apiKey");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.bazarr.apiKeyHelp");
        },
      },
      {
        key: "max_issues",
        get label() {
          return t("monitorTypes.f.bazarr.maxIssues");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.bazarr.maxIssuesHelp");
        },
      },
      {
        key: "ignore",
        get label() {
          return t("monitorTypes.f.bazarr.ignore");
        },
        kind: "text",
        placeholder: "OpenSubtitles, Addic7ed",
        get help() {
          return t("monitorTypes.f.bazarr.ignoreHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "watchtower",
    label: "Watchtower",
    badge: "WTW",
    get desc() {
      return t("monitorTypes.types.watchtower.desc");
    },
    get about() {
      return t("monitorTypes.types.watchtower.about");
    },
    icon: "server",
    category: "system",
    keywords: "watchtower docker container konteyner güncelleme update image imaj metrics",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.watchtower.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.watchtower.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.watchtower.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.watchtower.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.watchtower.tokenHelp");
        },
      },
      {
        key: "max_failed",
        get label() {
          return t("monitorTypes.f.watchtower.maxFailed");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.watchtower.maxFailedHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.watchtower.maxAgeH");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.watchtower.maxAgeHHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "speedtest",
    label: "Speedtest Tracker",
    badge: "SPD",
    get desc() {
      return t("monitorTypes.types.speedtest.desc");
    },
    get about() {
      return t("monitorTypes.types.speedtest.about");
    },
    icon: "server",
    category: "system",
    keywords: "speedtest tracker hız internet bant genişliği indirme yükleme ping isp bandwidth",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.speedtest.url");
        },
        kind: "text",
        placeholder: "http://hiz.ornek.lan:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.speedtest.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.speedtest.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.speedtest.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.speedtest.tokenHelp");
        },
      },
      {
        key: "min_download_mbps",
        get label() {
          return t("monitorTypes.f.speedtest.minDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.speedtest.minDownHelp");
        },
      },
      {
        key: "min_upload_mbps",
        get label() {
          return t("monitorTypes.f.speedtest.minUp");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.speedtest.minUpHelp");
        },
      },
      {
        key: "max_ping_ms",
        get label() {
          return t("monitorTypes.f.speedtest.maxPing");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 60000,
        get help() {
          return t("monitorTypes.f.speedtest.maxPingHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.speedtest.maxAge");
        },
        kind: "number",
        def: 24,
        min: 1,
        max: 8760,
        get help() {
          return t("monitorTypes.f.speedtest.maxAgeHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "urbackup",
    label: "UrBackup",
    badge: "URB",
    get desc() {
      return t("monitorTypes.types.urbackup.desc");
    },
    get about() {
      return t("monitorTypes.types.urbackup.about");
    },
    icon: "server",
    category: "system",
    keywords: "urbackup yedek backup istemci image görüntü tazelik",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.urbackup.url");
        },
        kind: "text",
        placeholder: "http://yedek.ornek.com:55414",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.urbackup.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.urbackup.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.urbackup.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.urbackup.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.urbackup.password");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.urbackup.passwordHelp");
        },
      },
      {
        key: "clients",
        get label() {
          return t("monitorTypes.f.urbackup.clients");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.urbackup.clientsHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.urbackup.maxAge");
        },
        kind: "number",
        def: 26,
        min: 1,
        max: 8760,
        get help() {
          return t("monitorTypes.f.urbackup.maxAgeHelp");
        },
      },
      {
        key: "max_stale",
        get label() {
          return t("monitorTypes.f.urbackup.maxStale");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.urbackup.maxStaleHelp");
        },
      },
      {
        key: "check_images",
        get label() {
          return t("monitorTypes.f.urbackup.checkImages");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.urbackup.checkImagesHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "clickhouse",
    label: "ClickHouse",
    badge: "CH",
    get desc() {
      return t("monitorTypes.types.clickhouse.desc");
    },
    get about() {
      return t("monitorTypes.types.clickhouse.about");
    },
    icon: "database",
    category: "database",
    keywords: "clickhouse olap analitik analytics replika replica keeper zookeeper ping replicas_status gecikme delay",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.clickhouse.url");
        },
        kind: "text",
        placeholder: "http://ch.example.com:8123",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.clickhouse.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.clickhouse.urlHelp");
        },
      },
      {
        key: "replica_check",
        get label() {
          return t("monitorTypes.f.clickhouse.replica");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.clickhouse.replicaHelp");
        },
      },
      username({ optional: true, showIf: (v) => !!v.replica_check }),
      { ...password({ optional: true }), showIf: (v) => !!v.replica_check },
      {
        key: "max_replica_delay_sec",
        get label() {
          return t("monitorTypes.f.clickhouse.maxDelay");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 86400,
        showIf: (v) => !!v.replica_check,
        get help() {
          return t("monitorTypes.f.clickhouse.maxDelayHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "pushgateway",
    label: "Prometheus Pushgateway",
    badge: "PGW",
    get desc() {
      return t("monitorTypes.types.pushgateway.desc");
    },
    get about() {
      return t("monitorTypes.types.pushgateway.about");
    },
    icon: "server",
    category: "system",
    keywords: "prometheus pushgateway push itme batch toplu iş cron job yedek backup push_time_seconds metrik",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.pushgateway.url");
        },
        kind: "text",
        placeholder: "http://127.0.0.1:9091",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.pushgateway.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.pushgateway.urlHelp");
        },
      },
      {
        key: "max_age_min",
        get label() {
          return t("monitorTypes.f.pushgateway.maxAge");
        },
        kind: "number",
        def: 60,
        min: 0,
        max: 525600,
        get help() {
          return t("monitorTypes.f.pushgateway.maxAgeHelp");
        },
      },
      {
        key: "jobs",
        get label() {
          return t("monitorTypes.f.pushgateway.jobs");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "yedek,gece_raporu",
        get help() {
          return t("monitorTypes.f.pushgateway.jobsHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.pushgateway.username");
        },
        kind: "text",
        optional: true,
        advanced: true,
        get help() {
          return t("monitorTypes.f.pushgateway.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.pushgateway.password");
        },
        kind: "secret",
        optional: true,
        advanced: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "prom_targets",
    label: "Prometheus hedefleri",
    badge: "PRM",
    get desc() {
      return t("monitorTypes.types.prom_targets.desc");
    },
    get about() {
      return t("monitorTypes.types.prom_targets.about");
    },
    icon: "server",
    category: "system",
    keywords: "prometheus targets hedef scrape kazıma exporter node_exporter victoriametrics mimir thanos job iş",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.prom_targets.url");
        },
        kind: "text",
        placeholder: "http://prometheus.example.com:9090",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.prom_targets.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.prom_targets.urlHelp");
        },
      },
      {
        key: "jobs",
        get label() {
          return t("monitorTypes.f.prom_targets.jobs");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "node,api",
        get help() {
          return t("monitorTypes.f.prom_targets.jobsHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.prom_targets.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.prom_targets.maxDownHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.prom_targets.username");
        },
        kind: "text",
        optional: true,
        showIf: (v) => String(v.token ?? "").trim() === "",
        get help() {
          return t("monitorTypes.f.prom_targets.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.prom_targets.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.prom_targets.token");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() === "",
        get help() {
          return t("monitorTypes.f.prom_targets.tokenHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "bind",
    label: "BIND",
    badge: "BND",
    get desc() {
      return t("monitorTypes.types.bind.desc");
    },
    get about() {
      return t("monitorTypes.types.bind.about");
    },
    icon: "server",
    category: "system",
    keywords: "bind named bind9 isc dns statistics-channels istatistik servfail",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.bind.url");
        },
        kind: "text",
        placeholder: "http://ns1.example.com:8053",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.bind.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.bind.urlHelp");
        },
      },
      {
        key: "max_servfail_pct",
        get label() {
          return t("monitorTypes.f.bind.maxServfail");
        },
        kind: "number",
        def: 5,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.bind.maxServfailHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "unbound",
    label: "Unbound",
    badge: "UBD",
    get desc() {
      return t("monitorTypes.types.unbound.desc");
    },
    get about() {
      return t("monitorTypes.types.unbound.about");
    },
    icon: "server",
    category: "system",
    keywords: "unbound dns resolver çözümleyici unbound-control remote-control servfail requestlist",
    fields: [
      host(() => t("monitorTypes.ph.unboundHost")),
      port(8953),
      {
        key: "max_servfail_pct",
        get label() {
          return t("monitorTypes.f.bind.maxServfail");
        },
        kind: "number",
        def: 5,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.unbound.maxServfailHelp");
        },
      },
      {
        key: "check_exceeded",
        get label() {
          return t("monitorTypes.f.unbound.exceeded");
        },
        kind: "bool",
        def: "true",
        get help() {
          return t("monitorTypes.f.unbound.exceededHelp");
        },
      },
      {
        key: "max_recursion_ms",
        get label() {
          return t("monitorTypes.f.unbound.maxRecursion");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 600000,
        advanced: true,
        get help() {
          return t("monitorTypes.f.unbound.maxRecursionHelp");
        },
      },
    ],
  },
  {
    key: "caddy",
    label: "Caddy",
    badge: "CDY",
    get desc() {
      return t("monitorTypes.types.caddy.desc");
    },
    get about() {
      return t("monitorTypes.types.caddy.about");
    },
    icon: "server",
    category: "system",
    keywords: "caddy reverse proxy ters vekil upstream admin yönetim api load balancer yük dengeleyici fails hata",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.caddy.url");
        },
        kind: "text",
        placeholder: "http://caddy.example.com:2019",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.caddy.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.caddy.urlHelp");
        },
      },
      {
        key: "upstreams",
        get label() {
          return t("monitorTypes.f.caddy.upstreams");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "app1:8080,app2:8080",
        get help() {
          return t("monitorTypes.f.caddy.upstreamsHelp");
        },
      },
      {
        key: "max_failing",
        get label() {
          return t("monitorTypes.f.caddy.maxFailing");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.caddy.maxFailingHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "logstash",
    label: "Logstash",
    badge: "LGS",
    get desc() {
      return t("monitorTypes.types.logstash.desc");
    },
    get about() {
      return t("monitorTypes.types.logstash.about");
    },
    icon: "server",
    category: "system",
    keywords: "logstash elastic elk pipeline kuyruk queue persisted reload beats günlük log",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.logstash.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:9600",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.logstash.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.logstash.urlHelp");
        },
      },
      {
        key: "pipelines",
        get label() {
          return t("monitorTypes.f.logstash.pipelines");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "main",
        get help() {
          return t("monitorTypes.f.logstash.pipelinesHelp");
        },
      },
      {
        key: "max_queue_pct",
        get label() {
          return t("monitorTypes.f.logstash.maxQueue");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.logstash.maxQueueHelp");
        },
      },
      {
        key: "fail_yellow",
        get label() {
          return t("monitorTypes.f.logstash.failYellow");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.logstash.failYellowHelp");
        },
      },
      {
        key: "check_reloads",
        get label() {
          return t("monitorTypes.f.logstash.checkReloads");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.logstash.checkReloadsHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.logstash.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.logstash.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.logstash.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "spark",
    label: "Apache Spark",
    badge: "SPK",
    get desc() {
      return t("monitorTypes.types.spark.desc");
    },
    get about() {
      return t("monitorTypes.types.spark.about");
    },
    icon: "server",
    category: "system",
    keywords: "spark apache standalone master worker işçi application uygulama alive standby dead",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.spark.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.spark.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.spark.urlHelp");
        },
      },
      {
        key: "apps",
        get label() {
          return t("monitorTypes.f.spark.apps");
        },
        kind: "text",
        optional: true,
        wide: true,
        placeholder: "gece-etl",
        get help() {
          return t("monitorTypes.f.spark.appsHelp");
        },
      },
      {
        key: "min_workers",
        get label() {
          return t("monitorTypes.f.spark.minWorkers");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.spark.minWorkersHelp");
        },
      },
      {
        key: "check_dead",
        get label() {
          return t("monitorTypes.f.spark.checkDead");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.spark.checkDeadHelp");
        },
      },
      {
        key: "max_dead",
        get label() {
          return t("monitorTypes.f.spark.maxDead");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        showIf: (v) => v.check_dead === "true",
        get help() {
          return t("monitorTypes.f.spark.maxDeadHelp");
        },
      },
      {
        key: "allow_standby",
        get label() {
          return t("monitorTypes.f.spark.allowStandby");
        },
        kind: "bool",
        advanced: true,
        get help() {
          return t("monitorTypes.f.spark.allowStandbyHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.spark.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.spark.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.spark.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "celery",
    label: "Celery",
    badge: "CEL",
    get desc() {
      return t("monitorTypes.types.celery.desc");
    },
    get about() {
      return t("monitorTypes.types.celery.about");
    },
    icon: "server",
    category: "system",
    keywords: "celery flower python işçi worker kuyruk queue görev task redis rabbitmq 5555",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.celery.url");
        },
        kind: "text",
        placeholder: "http://127.0.0.1:5555",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.celery.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.celery.urlHelp");
        },
      },
      {
        key: "workers",
        get label() {
          return t("monitorTypes.f.celery.workers");
        },
        kind: "text",
        optional: true,
        wide: true,
        placeholder: "celery@web1, worker2",
        get help() {
          return t("monitorTypes.f.celery.workersHelp");
        },
      },
      {
        key: "max_offline",
        get label() {
          return t("monitorTypes.f.celery.maxOffline");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.celery.maxOfflineHelp");
        },
      },
      {
        key: "min_online",
        get label() {
          return t("monitorTypes.f.celery.minOnline");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.celery.minOnlineHelp");
        },
      },
      {
        key: "max_queue",
        get label() {
          return t("monitorTypes.f.celery.maxQueue");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000000,
        get help() {
          return t("monitorTypes.f.celery.maxQueueHelp");
        },
      },
      {
        key: "queues",
        get label() {
          return t("monitorTypes.f.celery.queues");
        },
        kind: "text",
        optional: true,
        wide: true,
        placeholder: "celery, mail",
        showIf: (v) => Number(v.max_queue ?? 0) > 0,
        get help() {
          return t("monitorTypes.f.celery.queuesHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.celery.username");
        },
        kind: "text",
        optional: true,
        advanced: true,
        get help() {
          return t("monitorTypes.f.celery.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.celery.password");
        },
        kind: "secret",
        optional: true,
        advanced: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "scylla",
    label: "ScyllaDB",
    badge: "SCY",
    get desc() {
      return t("monitorTypes.types.scylla.desc");
    },
    get about() {
      return t("monitorTypes.types.scylla.about");
    },
    icon: "database",
    category: "database",
    keywords: "scylla scylladb cassandra nosql gossip düğüm node operation_mode rest api 10000",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.scylla.url");
        },
        kind: "text",
        placeholder: "http://127.0.0.1:10000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.scylla.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.scylla.urlHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.scylla.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.scylla.maxDownHelp");
        },
      },
      {
        key: "min_live",
        get label() {
          return t("monitorTypes.f.scylla.minLive");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.scylla.minLiveHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.scylla.username");
        },
        kind: "text",
        optional: true,
        advanced: true,
        get help() {
          return t("monitorTypes.f.scylla.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.scylla.password");
        },
        kind: "secret",
        optional: true,
        advanced: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "trino",
    label: "Trino / Presto",
    badge: "TRN",
    get desc() {
      return t("monitorTypes.types.trino.desc");
    },
    get about() {
      return t("monitorTypes.types.trino.about");
    },
    icon: "database",
    category: "database",
    keywords: "trino presto starburst sql query engine koordinatör coordinator worker işçi sorgu",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.trino.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.trino.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.trino.urlHelp");
        },
      },
      {
        key: "min_workers",
        get label() {
          return t("monitorTypes.f.trino.minWorkers");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.trino.minWorkersHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.trino.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.trino.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.trino.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "nifi",
    label: "Apache NiFi",
    badge: "NIF",
    get desc() {
      return t("monitorTypes.types.nifi.desc");
    },
    get about() {
      return t("monitorTypes.types.nifi.about");
    },
    icon: "server",
    category: "system",
    keywords: "nifi apache flowfile akış flow processor işlemci küme cluster düğüm 8443",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.nifi.url");
        },
        kind: "text",
        placeholder: "https://10.0.0.5:8443",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.nifi.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.nifi.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.nifi.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.nifi.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.nifi.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.nifi.token");
        },
        kind: "secret",
        optional: true,
        advanced: true,
        showIf: (v) => String(v.username ?? "").trim() === "",
        get help() {
          return t("monitorTypes.f.nifi.tokenHelp");
        },
      },
      {
        key: "max_disconnected",
        get label() {
          return t("monitorTypes.f.nifi.maxDisconnected");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.nifi.maxDisconnectedHelp");
        },
      },
      {
        key: "max_invalid",
        get label() {
          return t("monitorTypes.f.nifi.maxInvalid");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000,
        get help() {
          return t("monitorTypes.f.nifi.maxInvalidHelp");
        },
      },
      {
        key: "max_stopped",
        get label() {
          return t("monitorTypes.f.nifi.maxStopped");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000,
        get help() {
          return t("monitorTypes.f.nifi.maxStoppedHelp");
        },
      },
      {
        key: "max_queued",
        get label() {
          return t("monitorTypes.f.nifi.maxQueued");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000000000,
        get help() {
          return t("monitorTypes.f.nifi.maxQueuedHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "fluentd",
    label: "Fluentd",
    badge: "FLD",
    get desc() {
      return t("monitorTypes.types.fluentd.desc");
    },
    get about() {
      return t("monitorTypes.types.fluentd.about");
    },
    icon: "server",
    category: "system",
    keywords: "fluentd td-agent fluent log günlük monitor_agent buffer arabellek retry output 24220",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.fluentd.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:24220",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.fluentd.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.fluentd.urlHelp");
        },
      },
      {
        key: "plugins",
        get label() {
          return t("monitorTypes.f.fluentd.plugins");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "es_out,s3",
        get help() {
          return t("monitorTypes.f.fluentd.pluginsHelp");
        },
      },
      {
        key: "max_retry",
        get label() {
          return t("monitorTypes.f.fluentd.maxRetry");
        },
        kind: "number",
        def: 5,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.fluentd.maxRetryHelp");
        },
      },
      {
        key: "max_queue",
        get label() {
          return t("monitorTypes.f.fluentd.maxQueue");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000,
        get help() {
          return t("monitorTypes.f.fluentd.maxQueueHelp");
        },
      },
      {
        key: "min_free_pct",
        get label() {
          return t("monitorTypes.f.fluentd.minFreePct");
        },
        kind: "number",
        def: 10,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.fluentd.minFreePctHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.fluentd.username");
        },
        kind: "text",
        optional: true,
        advanced: true,
        get help() {
          return t("monitorTypes.f.fluentd.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.fluentd.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "dgraph",
    label: "Dgraph",
    badge: "DGR",
    get desc() {
      return t("monitorTypes.types.dgraph.desc");
    },
    get about() {
      return t("monitorTypes.types.dgraph.about");
    },
    icon: "database",
    category: "database",
    keywords: "dgraph graph graphql alpha zero raft grup group 8080 6080",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.dgraph.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.dgraph.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.dgraph.urlHelp");
        },
      },
      {
        key: "zero_url",
        get label() {
          return t("monitorTypes.f.dgraph.zeroUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "http://10.0.0.5:6080",
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.dgraph.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.dgraph.zeroUrlHelp");
        },
      },
      {
        key: "min_alphas",
        get label() {
          return t("monitorTypes.f.dgraph.minAlphas");
        },
        kind: "number",
        def: 1,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.dgraph.minAlphasHelp");
        },
      },
      {
        key: "max_unhealthy",
        get label() {
          return t("monitorTypes.f.dgraph.maxUnhealthy");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.dgraph.maxUnhealthyHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.dgraph.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.dgraph.tokenHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) || /^https:/i.test(String(v.zero_url ?? "")) }),
    ],
  },
  {
    key: "centrifugo",
    label: "Centrifugo",
    badge: "CFG",
    get desc() {
      return t("monitorTypes.types.centrifugo.desc");
    },
    get about() {
      return t("monitorTypes.types.centrifugo.about");
    },
    icon: "layers",
    category: "network",
    keywords: "centrifugo websocket realtime gerçek zamanlı pubsub sse 8000 api info",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.centrifugo.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.centrifugo.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.centrifugo.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.centrifugo.apiKey");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.centrifugo.apiKeyHelp");
        },
      },
      {
        key: "min_nodes",
        get label() {
          return t("monitorTypes.f.centrifugo.minNodes");
        },
        kind: "number",
        def: 1,
        min: 0,
        max: 10000,
        showIf: (v) => String(v.api_key ?? "") !== "",
        get help() {
          return t("monitorTypes.f.centrifugo.minNodesHelp");
        },
      },
      {
        key: "max_clients",
        get label() {
          return t("monitorTypes.f.centrifugo.maxClients");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000000,
        showIf: (v) => String(v.api_key ?? "") !== "",
        get help() {
          return t("monitorTypes.f.centrifugo.maxClientsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "vmalert",
    label: "VictoriaMetrics vmalert",
    badge: "VMA",
    get desc() {
      return t("monitorTypes.types.vmalert.desc");
    },
    get about() {
      return t("monitorTypes.types.vmalert.about");
    },
    icon: "server",
    category: "system",
    keywords: "vmalert victoriametrics victoria metrics alert uyarı rule kural recording alerting prometheus 8880",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.vmalert.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8880",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.vmalert.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.vmalert.urlHelp");
        },
      },
      {
        key: "groups",
        get label() {
          return t("monitorTypes.f.vmalert.groups");
        },
        kind: "text",
        optional: true,
        wide: true,
        placeholder: "node, app",
        get help() {
          return t("monitorTypes.f.vmalert.groupsHelp");
        },
      },
      {
        key: "max_errors",
        get label() {
          return t("monitorTypes.f.vmalert.maxErrors");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.vmalert.maxErrorsHelp");
        },
      },
      {
        key: "max_firing",
        get label() {
          return t("monitorTypes.f.vmalert.maxFiring");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.vmalert.maxFiringHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.vmalert.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.vmalert.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.vmalert.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "tempo",
    label: "Grafana Tempo",
    badge: "TMP",
    get desc() {
      return t("monitorTypes.types.tempo.desc");
    },
    get about() {
      return t("monitorTypes.types.tempo.about");
    },
    icon: "server",
    category: "system",
    keywords: "tempo grafana tracing iz trace otel opentelemetry ready status services 3200",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.tempo.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:3200",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.tempo.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.tempo.urlHelp");
        },
      },
      {
        key: "services",
        get label() {
          return t("monitorTypes.f.tempo.services");
        },
        kind: "text",
        optional: true,
        wide: true,
        placeholder: "distributor, live-store, querier",
        get help() {
          return t("monitorTypes.f.tempo.servicesHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.tempo.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.tempo.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.tempo.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "doris",
    label: "Apache Doris",
    badge: "DRS",
    get desc() {
      return t("monitorTypes.types.doris.desc");
    },
    get about() {
      return t("monitorTypes.types.doris.about");
    },
    icon: "database",
    category: "database",
    keywords: "doris apache doris olap analytics analitik fe be backend frontend mpp 8030 starrocks",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.doris.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8030",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.doris.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.doris.urlHelp");
        },
      },
      {
        key: "min_backends",
        get label() {
          return t("monitorTypes.f.doris.minBackends");
        },
        kind: "number",
        def: 1,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.doris.minBackendsHelp");
        },
      },
      {
        key: "max_offline",
        get label() {
          return t("monitorTypes.f.doris.maxOffline");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.doris.maxOfflineHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.doris.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.doris.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.doris.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      {
        key: "check_frontends",
        get label() {
          return t("monitorTypes.f.doris.checkFrontends");
        },
        kind: "bool",
        showIf: (v) => String(v.username ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.doris.checkFrontendsHelp");
        },
      },
      {
        key: "max_fe_down",
        get label() {
          return t("monitorTypes.f.doris.maxFeDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        showIf: (v) => !!v.check_frontends && String(v.username ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.doris.maxFeDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "manticore",
    label: "Manticore Search",
    badge: "MNT",
    get desc() {
      return t("monitorTypes.types.manticore.desc");
    },
    get about() {
      return t("monitorTypes.types.manticore.about");
    },
    icon: "database",
    category: "database",
    keywords: "manticore manticoresearch sphinx search arama full-text galera cluster küme 9308 searchd",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.manticore.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:9308",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.manticore.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.manticore.urlHelp");
        },
      },
      {
        key: "cluster",
        get label() {
          return t("monitorTypes.f.manticore.cluster");
        },
        kind: "text",
        optional: true,
        placeholder: "posts_cluster",
        get help() {
          return t("monitorTypes.f.manticore.clusterHelp");
        },
      },
      {
        key: "min_size",
        get label() {
          return t("monitorTypes.f.manticore.minSize");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.manticore.minSizeHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "pinot",
    label: "Apache Pinot",
    badge: "PNT",
    get desc() {
      return t("monitorTypes.types.pinot.desc");
    },
    get about() {
      return t("monitorTypes.types.pinot.about");
    },
    icon: "database",
    category: "database",
    keywords: "pinot apache pinot olap analytics analitik controller segment externalview 9000 realtime",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.pinot.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:9000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.pinot.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.pinot.urlHelp");
        },
      },
      {
        key: "tables",
        get label() {
          return t("monitorTypes.f.pinot.tables");
        },
        kind: "text",
        optional: true,
        wide: true,
        placeholder: "orders, events_REALTIME",
        get help() {
          return t("monitorTypes.f.pinot.tablesHelp");
        },
      },
      {
        key: "max_bad_segments",
        get label() {
          return t("monitorTypes.f.pinot.maxBad");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000,
        showIf: (v) => String(v.tables ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.pinot.maxBadHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.pinot.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.pinot.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.pinot.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "vespa",
    label: "Vespa",
    badge: "VS",
    get desc() {
      return t("monitorTypes.types.vespa.desc");
    },
    get about() {
      return t("monitorTypes.types.vespa.about");
    },
    icon: "database",
    category: "database",
    keywords: "vespa search arama ranking sıralama vector vektör state health config 8080 19071",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.vespa.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.vespa.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.vespa.urlHelp");
        },
      },
      {
        key: "config_url",
        get label() {
          return t("monitorTypes.f.vespa.configUrl");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:19071",
        optional: true,
        wide: true,
        mono: true,
        pattern: /^(https?:\/\/[^\s/?#@]+(\/\S*)?)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.vespa.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.vespa.configUrlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.vespa.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.vespa.tokenHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) || /^https:/i.test(String(v.config_url ?? "")) }),
    ],
  },
  {
    key: "quickwit",
    label: "Quickwit",
    badge: "QW",
    get desc() {
      return t("monitorTypes.types.quickwit.desc");
    },
    get about() {
      return t("monitorTypes.types.quickwit.about");
    },
    icon: "database",
    category: "database",
    keywords: "quickwit search arama log tantivy readyz cluster küme 7280",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.quickwit.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:7280",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.quickwit.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.quickwit.urlHelp");
        },
      },
      {
        key: "check_cluster",
        get label() {
          return t("monitorTypes.f.quickwit.checkCluster");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.quickwit.checkClusterHelp");
        },
      },
      {
        key: "min_ready_nodes",
        get label() {
          return t("monitorTypes.f.quickwit.minReady");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        showIf: (v) => !!v.check_cluster,
        get help() {
          return t("monitorTypes.f.quickwit.minReadyHelp");
        },
      },
      {
        key: "max_dead_nodes",
        get label() {
          return t("monitorTypes.f.quickwit.maxDead");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        showIf: (v) => !!v.check_cluster,
        get help() {
          return t("monitorTypes.f.quickwit.maxDeadHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.quickwit.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.quickwit.tokenHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "ksqldb",
    label: "ksqlDB",
    badge: "KSQ",
    get desc() {
      return t("monitorTypes.types.ksqldb.desc");
    },
    get about() {
      return t("monitorTypes.types.ksqldb.about");
    },
    icon: "database",
    category: "database",
    keywords: "ksqldb ksql confluent kafka streams stream processing akış sorgu query healthcheck 8088",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.ksqldb.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8088",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.ksqldb.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.ksqldb.urlHelp");
        },
      },
      {
        key: "check_queries",
        get label() {
          return t("monitorTypes.f.ksqldb.checkQueries");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.ksqldb.checkQueriesHelp");
        },
      },
      {
        key: "max_failed_queries",
        get label() {
          return t("monitorTypes.f.ksqldb.maxFailed");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        showIf: (v) => !!v.check_queries,
        get help() {
          return t("monitorTypes.f.ksqldb.maxFailedHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.ksqldb.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.ksqldb.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.ksqldb.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "milvus",
    label: "Milvus",
    badge: "MLV",
    get desc() {
      return t("monitorTypes.types.milvus.desc");
    },
    get about() {
      return t("monitorTypes.types.milvus.about");
    },
    icon: "database",
    category: "database",
    keywords: "milvus vector vektör veritabanı embedding healthz component bileşen rootcoord querynode datanode 9091",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.milvus.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:9091",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.milvus.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.milvus.urlHelp");
        },
      },
      {
        key: "components",
        get label() {
          return t("monitorTypes.f.milvus.components");
        },
        kind: "text",
        optional: true,
        wide: true,
        placeholder: "rootcoord, querynode",
        get help() {
          return t("monitorTypes.f.milvus.componentsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "weaviate",
    label: "Weaviate",
    badge: "WVT",
    get desc() {
      return t("monitorTypes.types.weaviate.desc");
    },
    get about() {
      return t("monitorTypes.types.weaviate.about");
    },
    icon: "database",
    category: "database",
    keywords: "weaviate vector vektör veritabanı embedding nodes düğüm shard parça readonly ready 8080",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.weaviate.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.weaviate.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.weaviate.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.weaviate.apiKey");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.weaviate.apiKeyHelp");
        },
      },
      {
        key: "min_nodes",
        get label() {
          return t("monitorTypes.f.weaviate.minNodes");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.weaviate.minNodesHelp");
        },
      },
      {
        key: "max_unhealthy",
        get label() {
          return t("monitorTypes.f.weaviate.maxUnhealthy");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.weaviate.maxUnhealthyHelp");
        },
      },
      {
        key: "check_shards",
        get label() {
          return t("monitorTypes.f.weaviate.checkShards");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.weaviate.checkShardsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "qdrant",
    label: "Qdrant",
    badge: "QDR",
    get desc() {
      return t("monitorTypes.types.qdrant.desc");
    },
    get about() {
      return t("monitorTypes.types.qdrant.about");
    },
    icon: "database",
    category: "database",
    keywords: "qdrant vector vektör veritabanı embedding raft cluster küme collection koleksiyon readyz 6333",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.qdrant.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:6333",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.qdrant.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.qdrant.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.qdrant.apiKey");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.qdrant.apiKeyHelp");
        },
      },
      {
        key: "collections",
        get label() {
          return t("monitorTypes.f.qdrant.collections");
        },
        kind: "text",
        optional: true,
        wide: true,
        placeholder: "belgeler, urunler",
        get help() {
          return t("monitorTypes.f.qdrant.collectionsHelp");
        },
      },
      {
        key: "min_peers",
        get label() {
          return t("monitorTypes.f.qdrant.minPeers");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.qdrant.minPeersHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "storm",
    label: "Apache Storm",
    badge: "STM",
    get desc() {
      return t("monitorTypes.types.storm.desc");
    },
    get about() {
      return t("monitorTypes.types.storm.about");
    },
    icon: "server",
    category: "system",
    keywords: "storm apache nimbus supervisor topology topoloji slot yuva stream akış 8080",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.storm.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.storm.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.storm.urlHelp");
        },
      },
      {
        key: "min_supervisors",
        get label() {
          return t("monitorTypes.f.storm.minSupervisors");
        },
        kind: "number",
        def: 1,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.storm.minSupervisorsHelp");
        },
      },
      {
        key: "min_free_slots",
        get label() {
          return t("monitorTypes.f.storm.minFreeSlots");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000,
        get help() {
          return t("monitorTypes.f.storm.minFreeSlotsHelp");
        },
      },
      {
        key: "topologies",
        get label() {
          return t("monitorTypes.f.storm.topologies");
        },
        kind: "text",
        optional: true,
        wide: true,
        placeholder: "wordcount, etl",
        get help() {
          return t("monitorTypes.f.storm.topologiesHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.storm.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.storm.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.storm.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "yarn",
    label: "Hadoop YARN",
    badge: "YRN",
    get desc() {
      return t("monitorTypes.types.yarn.desc");
    },
    get about() {
      return t("monitorTypes.types.yarn.about");
    },
    icon: "server",
    category: "system",
    keywords: "yarn hadoop resourcemanager nodemanager rm cluster küme düğüm unhealthy lost 8088",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.yarn.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8088",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.yarn.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.yarn.urlHelp");
        },
      },
      {
        key: "max_unhealthy",
        get label() {
          return t("monitorTypes.f.yarn.maxUnhealthy");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.yarn.maxUnhealthyHelp");
        },
      },
      {
        key: "max_lost",
        get label() {
          return t("monitorTypes.f.yarn.maxLost");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.yarn.maxLostHelp");
        },
      },
      {
        key: "min_active",
        get label() {
          return t("monitorTypes.f.yarn.minActive");
        },
        kind: "number",
        def: 1,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.yarn.minActiveHelp");
        },
      },
      {
        key: "allow_standby",
        get label() {
          return t("monitorTypes.f.yarn.allowStandby");
        },
        kind: "bool",
        advanced: true,
        get help() {
          return t("monitorTypes.f.yarn.allowStandbyHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.yarn.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.yarn.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.yarn.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "hdfs",
    label: "Hadoop HDFS",
    badge: "HDF",
    get desc() {
      return t("monitorTypes.types.hdfs.desc");
    },
    get about() {
      return t("monitorTypes.types.hdfs.about");
    },
    icon: "server",
    category: "system",
    keywords: "hdfs hadoop namenode datanode jmx safemode güvenli kip blok missing block kapasite",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.hdfs.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:9870",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.hdfs.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.hdfs.urlHelp");
        },
      },
      {
        key: "max_dead",
        get label() {
          return t("monitorTypes.f.hdfs.maxDead");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.hdfs.maxDeadHelp");
        },
      },
      {
        key: "max_missing",
        get label() {
          return t("monitorTypes.f.hdfs.maxMissing");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000000,
        get help() {
          return t("monitorTypes.f.hdfs.maxMissingHelp");
        },
      },
      {
        key: "min_live",
        get label() {
          return t("monitorTypes.f.hdfs.minLive");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.hdfs.minLiveHelp");
        },
      },
      {
        key: "max_used_pct",
        get label() {
          return t("monitorTypes.f.hdfs.maxUsedPct");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.hdfs.maxUsedPctHelp");
        },
      },
      {
        key: "allow_standby",
        get label() {
          return t("monitorTypes.f.hdfs.allowStandby");
        },
        kind: "bool",
        advanced: true,
        get help() {
          return t("monitorTypes.f.hdfs.allowStandbyHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.hdfs.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.hdfs.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.hdfs.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "flink",
    label: "Apache Flink",
    badge: "FLK",
    get desc() {
      return t("monitorTypes.types.flink.desc");
    },
    get about() {
      return t("monitorTypes.types.flink.about");
    },
    icon: "server",
    category: "system",
    keywords: "flink apache stream akış job iş taskmanager jobmanager failed restarting",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.flink.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8081",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.flink.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.flink.urlHelp");
        },
      },
      {
        key: "jobs",
        get label() {
          return t("monitorTypes.f.flink.jobs");
        },
        kind: "text",
        optional: true,
        wide: true,
        placeholder: "siparis-akisi",
        get help() {
          return t("monitorTypes.f.flink.jobsHelp");
        },
      },
      {
        key: "max_failed",
        get label() {
          return t("monitorTypes.f.flink.maxFailed");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.flink.maxFailedHelp");
        },
      },
      {
        key: "min_taskmanagers",
        get label() {
          return t("monitorTypes.f.flink.minTm");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.flink.minTmHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.flink.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.flink.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.flink.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "nexus",
    label: "Sonatype Nexus",
    badge: "NXS",
    get desc() {
      return t("monitorTypes.types.nexus.desc");
    },
    get about() {
      return t("monitorTypes.types.nexus.about");
    },
    icon: "server",
    category: "system",
    keywords: "nexus sonatype repository depo maven npm docker artifact blob store salt okunur read-only",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.nexus.url");
        },
        kind: "text",
        placeholder: "https://nexus.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.nexus.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.nexus.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.nexus.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.nexus.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("common.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      {
        key: "exclude",
        get label() {
          return t("monitorTypes.f.nexus.exclude");
        },
        kind: "text",
        optional: true,
        wide: true,
        placeholder: "Available CPUs",
        showIf: (v) => String(v.username ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.nexus.excludeHelp");
        },
      },
      {
        key: "advisory_down",
        get label() {
          return t("monitorTypes.f.nexus.advisory");
        },
        kind: "bool",
        showIf: (v) => String(v.username ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.nexus.advisoryHelp");
        },
      },
      {
        key: "check_writable",
        get label() {
          return t("monitorTypes.f.nexus.writable");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.nexus.writableHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "tomcat",
    label: "Apache Tomcat",
    badge: "TC",
    get desc() {
      return t("monitorTypes.types.tomcat.desc");
    },
    get about() {
      return t("monitorTypes.types.tomcat.about");
    },
    icon: "server",
    category: "system",
    keywords: "tomcat apache java servlet manager thread iş parçacığı connector bağlayıcı heap yığın jvm",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.tomcat.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.tomcat.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.tomcat.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.tomcat.username");
        },
        kind: "text",
        required: true,
        get help() {
          return t("monitorTypes.f.tomcat.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("common.password");
        },
        kind: "secret",
        optional: true,
      },
      {
        key: "max_busy_pct",
        get label() {
          return t("monitorTypes.f.tomcat.maxBusy");
        },
        kind: "number",
        def: 90,
        min: 1,
        max: 100,
        get help() {
          return t("monitorTypes.f.tomcat.maxBusyHelp");
        },
      },
      {
        key: "max_heap_pct",
        get label() {
          return t("monitorTypes.f.tomcat.maxHeap");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.tomcat.maxHeapHelp");
        },
      },
      {
        key: "connectors",
        get label() {
          return t("monitorTypes.f.tomcat.connectors");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "http-nio-8080",
        get help() {
          return t("monitorTypes.f.tomcat.connectorsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "gitlab",
    label: "GitLab",
    badge: "GL",
    get desc() {
      return t("monitorTypes.types.gitlab.desc");
    },
    get about() {
      return t("monitorTypes.types.gitlab.about");
    },
    icon: "server",
    category: "system",
    keywords: "gitlab git readiness liveness gitaly sidekiq health sağlık",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.gitlab.url");
        },
        kind: "text",
        placeholder: "https://gitlab.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.gitlab.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.gitlab.urlHelp");
        },
      },
      {
        key: "mode",
        get label() {
          return t("monitorTypes.f.gitlab.mode");
        },
        kind: "select",
        def: "readiness",
        options: [
          opt("readiness", "monitorTypes.f.gitlab.modeReadiness"),
          opt("liveness", "monitorTypes.f.gitlab.modeLiveness"),
        ],
        get help() {
          return t("monitorTypes.f.gitlab.modeHelp");
        },
      },
      {
        key: "exclude",
        get label() {
          return t("monitorTypes.f.gitlab.exclude");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "queues",
        showIf: (v) => (v.mode ?? "readiness") === "readiness",
        get help() {
          return t("monitorTypes.f.gitlab.excludeHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "keycloak",
    label: "Keycloak",
    badge: "KC",
    get desc() {
      return t("monitorTypes.types.keycloak.desc");
    },
    get about() {
      return t("monitorTypes.types.keycloak.about");
    },
    icon: "server",
    category: "system",
    keywords: "keycloak sso oidc kimlik identity health ready sağlık quarkus",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.keycloak.url");
        },
        kind: "text",
        placeholder: "http://keycloak.example.com:9000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.keycloak.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.keycloak.urlHelp");
        },
      },
      {
        key: "mode",
        get label() {
          return t("monitorTypes.f.keycloak.mode");
        },
        kind: "select",
        def: "ready",
        options: [
          opt("ready", "monitorTypes.f.keycloak.modeReady"),
          opt("live", "monitorTypes.f.keycloak.modeLive"),
          opt("started", "monitorTypes.f.keycloak.modeStarted"),
        ],
        get help() {
          return t("monitorTypes.f.keycloak.modeHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "jitsi",
    label: "Jitsi Videobridge",
    badge: "JVB",
    get desc() {
      return t("monitorTypes.types.jitsi.desc");
    },
    get about() {
      return t("monitorTypes.types.jitsi.about");
    },
    icon: "server",
    category: "system",
    keywords: "jitsi jvb videobridge video köprü meet colibri stress yük jicofo prosody xmpp konferans conference webrtc",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.jitsi.url");
        },
        kind: "text",
        placeholder: "http://127.0.0.1:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.jitsi.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.jitsi.urlHelp");
        },
      },
      {
        key: "max_stress",
        get label() {
          return t("monitorTypes.f.jitsi.maxStress");
        },
        kind: "number",
        def: 0.8,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.jitsi.maxStressHelp");
        },
      },
      {
        key: "drain_down",
        get label() {
          return t("monitorTypes.f.jitsi.drainDown");
        },
        kind: "bool",
        advanced: true,
        get help() {
          return t("monitorTypes.f.jitsi.drainDownHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.jitsi.username");
        },
        kind: "text",
        optional: true,
        advanced: true,
        get help() {
          return t("monitorTypes.f.jitsi.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.jitsi.password");
        },
        kind: "secret",
        optional: true,
        advanced: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "seaweedfs",
    label: "SeaweedFS",
    badge: "SWF",
    get desc() {
      return t("monitorTypes.types.seaweedfs.desc");
    },
    get about() {
      return t("monitorTypes.types.seaweedfs.about");
    },
    icon: "server",
    category: "system",
    keywords: "seaweedfs seaweed weed master volume birim yuva slot filer nesne depolama object storage raft leader lider",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.seaweedfs.url");
        },
        kind: "text",
        placeholder: "http://127.0.0.1:9333",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.seaweedfs.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.seaweedfs.urlHelp");
        },
      },
      {
        key: "min_free",
        get label() {
          return t("monitorTypes.f.seaweedfs.minFree");
        },
        kind: "number",
        def: 1,
        min: 0,
        max: 1000000,
        get help() {
          return t("monitorTypes.f.seaweedfs.minFreeHelp");
        },
      },
      {
        key: "min_nodes",
        get label() {
          return t("monitorTypes.f.seaweedfs.minNodes");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.seaweedfs.minNodesHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.seaweedfs.username");
        },
        kind: "text",
        optional: true,
        advanced: true,
        get help() {
          return t("monitorTypes.f.seaweedfs.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.seaweedfs.password");
        },
        kind: "secret",
        optional: true,
        advanced: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "apisix",
    label: "Apache APISIX",
    badge: "APX",
    get desc() {
      return t("monitorTypes.types.apisix.desc");
    },
    get about() {
      return t("monitorTypes.types.apisix.about");
    },
    icon: "server",
    category: "system",
    keywords: "apisix apache api gateway ağ geçidi upstream healthcheck sağlık denetimi control api 9090 düğüm node",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.apisix.url");
        },
        kind: "text",
        placeholder: "http://127.0.0.1:9090",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.apisix.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.apisix.urlHelp");
        },
      },
      {
        key: "upstreams",
        get label() {
          return t("monitorTypes.f.apisix.upstreams");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "1,/apisix/routes/7",
        get help() {
          return t("monitorTypes.f.apisix.upstreamsHelp");
        },
      },
      {
        key: "max_unhealthy",
        get label() {
          return t("monitorTypes.f.apisix.maxUnhealthy");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.apisix.maxUnhealthyHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "woodpecker",
    label: "Woodpecker CI",
    badge: "WPK",
    get desc() {
      return t("monitorTypes.types.woodpecker.desc");
    },
    get about() {
      return t("monitorTypes.types.woodpecker.about");
    },
    icon: "server",
    category: "system",
    keywords: "woodpecker ci cd sürekli tümleştirme pipeline kuyruk queue işçi worker ajan agent healthz 8000",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.woodpecker.url");
        },
        kind: "text",
        placeholder: "https://ci.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.woodpecker.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.woodpecker.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.woodpecker.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.woodpecker.tokenHelp");
        },
      },
      {
        key: "max_pending",
        get label() {
          return t("monitorTypes.f.woodpecker.maxPending");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        showIf: (v) => String(v.token ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.woodpecker.maxPendingHelp");
        },
      },
      {
        key: "min_workers",
        get label() {
          return t("monitorTypes.f.woodpecker.minWorkers");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        showIf: (v) => String(v.token ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.woodpecker.minWorkersHelp");
        },
      },
      {
        key: "paused_ok",
        get label() {
          return t("monitorTypes.f.woodpecker.pausedOk");
        },
        kind: "bool",
        showIf: (v) => String(v.token ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.woodpecker.pausedOkHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "teamcity",
    label: "TeamCity",
    badge: "TCY",
    get desc() {
      return t("monitorTypes.types.teamcity.desc");
    },
    get about() {
      return t("monitorTypes.types.teamcity.about");
    },
    icon: "server",
    category: "system",
    keywords: "teamcity jetbrains ci cd sürekli tümleştirme build derleme kuyruk queue ajan agent 8111",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.teamcity.url");
        },
        kind: "text",
        placeholder: "https://teamcity.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.teamcity.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.teamcity.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.teamcity.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.teamcity.tokenHelp");
        },
      },
      {
        key: "check_agents",
        get label() {
          return t("monitorTypes.f.teamcity.checkAgents");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.teamcity.checkAgentsHelp");
        },
      },
      {
        key: "max_disconnected",
        get label() {
          return t("monitorTypes.f.teamcity.maxDisconnected");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        showIf: (v) => !!v.check_agents,
        get help() {
          return t("monitorTypes.f.teamcity.maxDisconnectedHelp");
        },
      },
      {
        key: "min_connected",
        get label() {
          return t("monitorTypes.f.teamcity.minConnected");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        showIf: (v) => !!v.check_agents,
        get help() {
          return t("monitorTypes.f.teamcity.minConnectedHelp");
        },
      },
      {
        key: "max_queue",
        get label() {
          return t("monitorTypes.f.teamcity.maxQueue");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.teamcity.maxQueueHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "n8n",
    label: "n8n",
    badge: "N8N",
    get desc() {
      return t("monitorTypes.types.n8n.desc");
    },
    get about() {
      return t("monitorTypes.types.n8n.about");
    },
    icon: "server",
    category: "system",
    keywords: "n8n workflow iş akışı otomasyon automation execution yürütme hata error healthz readiness 5678",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.n8n.url");
        },
        kind: "text",
        placeholder: "https://n8n.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.n8n.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.n8n.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.n8n.apiKey");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.n8n.apiKeyHelp");
        },
      },
      {
        key: "workflows",
        get label() {
          return t("monitorTypes.f.n8n.workflows");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "Xk3fPq9aBcD1,7",
        showIf: (v) => String(v.api_key ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.n8n.workflowsHelp");
        },
      },
      {
        key: "max_failed",
        get label() {
          return t("monitorTypes.f.n8n.maxFailed");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        showIf: (v) => String(v.api_key ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.n8n.maxFailedHelp");
        },
      },
      {
        key: "window_min",
        get label() {
          return t("monitorTypes.f.n8n.windowMin");
        },
        kind: "number",
        def: 60,
        min: 5,
        max: 1440,
        showIf: (v) => String(v.api_key ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.n8n.windowMinHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "prefect",
    label: "Prefect",
    badge: "PFT",
    get desc() {
      return t("monitorTypes.types.prefect.desc");
    },
    get about() {
      return t("monitorTypes.types.prefect.about");
    },
    icon: "server",
    category: "system",
    keywords: "prefect akış flow orkestrasyon orchestration iş havuzu work pool worker işçi late gecikme python 4200",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.prefect.url");
        },
        kind: "text",
        placeholder: "http://127.0.0.1:4200/api",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.prefect.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.prefect.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.prefect.apiKey");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.prefect.apiKeyHelp");
        },
      },
      {
        key: "auth_string",
        get label() {
          return t("monitorTypes.f.prefect.authString");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.api_key ?? "").trim() === "",
        get help() {
          return t("monitorTypes.f.prefect.authStringHelp");
        },
      },
      {
        key: "check_pools",
        get label() {
          return t("monitorTypes.f.prefect.checkPools");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.prefect.checkPoolsHelp");
        },
      },
      {
        key: "pools",
        get label() {
          return t("monitorTypes.f.prefect.pools");
        },
        kind: "text",
        optional: true,
        wide: true,
        placeholder: "default, k8s-pool",
        showIf: (v) => !!v.check_pools,
        get help() {
          return t("monitorTypes.f.prefect.poolsHelp");
        },
      },
      {
        key: "max_not_ready",
        get label() {
          return t("monitorTypes.f.prefect.maxNotReady");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        showIf: (v) => !!v.check_pools,
        get help() {
          return t("monitorTypes.f.prefect.maxNotReadyHelp");
        },
      },
      {
        key: "check_late",
        get label() {
          return t("monitorTypes.f.prefect.checkLate");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.prefect.checkLateHelp");
        },
      },
      {
        key: "max_late",
        get label() {
          return t("monitorTypes.f.prefect.maxLate");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000,
        showIf: (v) => !!v.check_late,
        get help() {
          return t("monitorTypes.f.prefect.maxLateHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "sonarqube",
    label: "SonarQube",
    badge: "SNQ",
    get desc() {
      return t("monitorTypes.types.sonarqube.desc");
    },
    get about() {
      return t("monitorTypes.types.sonarqube.about");
    },
    icon: "server",
    category: "system",
    keywords: "sonarqube sonar kod kalitesi code quality analiz analysis health sağlık passcode 9000",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.sonarqube.url");
        },
        kind: "text",
        placeholder: "https://sonar.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.sonarqube.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.sonarqube.urlHelp");
        },
      },
      {
        key: "passcode",
        get label() {
          return t("monitorTypes.f.sonarqube.passcode");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.sonarqube.passcodeHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.sonarqube.token");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.passcode ?? "").trim() === "",
        get help() {
          return t("monitorTypes.f.sonarqube.tokenHelp");
        },
      },
      {
        key: "yellow_down",
        get label() {
          return t("monitorTypes.f.sonarqube.yellowDown");
        },
        kind: "bool",
        showIf: (v) => String(v.passcode ?? "").trim() !== "" || String(v.token ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.sonarqube.yellowDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "garage",
    label: "Garage",
    badge: "GRG",
    get desc() {
      return t("monitorTypes.types.garage.desc");
    },
    get about() {
      return t("monitorTypes.types.garage.about");
    },
    icon: "server",
    category: "system",
    keywords: "garage s3 nesne deposu object storage deuxfleurs küme cluster düğüm node admin api 3903",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.garage.url");
        },
        kind: "text",
        placeholder: "http://127.0.0.1:3903",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.garage.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.garage.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.garage.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.garage.tokenHelp");
        },
      },
      {
        key: "min_connected",
        get label() {
          return t("monitorTypes.f.garage.minConnected");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        showIf: (v) => String(v.token ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.garage.minConnectedHelp");
        },
      },
      {
        key: "degraded_ok",
        get label() {
          return t("monitorTypes.f.garage.degradedOk");
        },
        kind: "bool",
        showIf: (v) => String(v.token ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.garage.degradedOkHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "minio",
    label: "MinIO",
    badge: "MIO",
    get desc() {
      return t("monitorTypes.types.minio.desc");
    },
    get about() {
      return t("monitorTypes.types.minio.about");
    },
    icon: "server",
    category: "system",
    keywords: "minio s3 nesne depolama object storage quorum çoğunluk küme cluster erasure",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.minio.url");
        },
        kind: "text",
        placeholder: "https://minio.example.com:9000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.minio.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.minio.urlHelp");
        },
      },
      {
        key: "mode",
        get label() {
          return t("monitorTypes.f.minio.mode");
        },
        kind: "select",
        def: "cluster",
        options: [
          opt("cluster", "monitorTypes.f.minio.modeCluster"),
          opt("read", "monitorTypes.f.minio.modeRead"),
          opt("live", "monitorTypes.f.minio.modeLive"),
        ],
        get help() {
          return t("monitorTypes.f.minio.modeHelp");
        },
      },
      {
        key: "maintenance",
        get label() {
          return t("monitorTypes.f.minio.maintenance");
        },
        kind: "bool",
        showIf: (v) => String(v.mode ?? "cluster") === "cluster",
        get help() {
          return t("monitorTypes.f.minio.maintenanceHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "harbor",
    label: "Harbor",
    badge: "HBR",
    get desc() {
      return t("monitorTypes.types.harbor.desc");
    },
    get about() {
      return t("monitorTypes.types.harbor.about");
    },
    icon: "server",
    category: "system",
    keywords: "harbor registry kayıt deposu container image imaj docker oci trivy jobservice core",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.harbor.url");
        },
        kind: "text",
        placeholder: "https://harbor.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.harbor.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.harbor.urlHelp");
        },
      },
      {
        key: "components",
        get label() {
          return t("monitorTypes.f.harbor.components");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "core,database,registry",
        get help() {
          return t("monitorTypes.f.harbor.componentsHelp");
        },
      },
      {
        key: "exclude",
        get label() {
          return t("monitorTypes.f.harbor.exclude");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "trivy",
        get help() {
          return t("monitorTypes.f.harbor.excludeHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "airflow",
    label: "Apache Airflow",
    badge: "AFL",
    get desc() {
      return t("monitorTypes.types.airflow.desc");
    },
    get about() {
      return t("monitorTypes.types.airflow.about");
    },
    icon: "server",
    category: "system",
    keywords: "airflow apache dag scheduler zamanlayıcı triggerer dag_processor metadatabase kalp atışı heartbeat iş akışı workflow",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.airflow.url");
        },
        kind: "text",
        placeholder: "https://airflow.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.airflow.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.airflow.urlHelp");
        },
      },
      {
        key: "components",
        get label() {
          return t("monitorTypes.f.airflow.components");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "scheduler,triggerer",
        get help() {
          return t("monitorTypes.f.airflow.componentsHelp");
        },
      },
      {
        key: "max_heartbeat_sec",
        get label() {
          return t("monitorTypes.f.airflow.maxHeartbeat");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 86400,
        get help() {
          return t("monitorTypes.f.airflow.maxHeartbeatHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "jenkins",
    label: "Jenkins",
    badge: "JNK",
    get desc() {
      return t("monitorTypes.types.jenkins.desc");
    },
    get about() {
      return t("monitorTypes.types.jenkins.about");
    },
    icon: "server",
    category: "system",
    keywords: "jenkins ci cd derleme build ajan agent düğüm node executor çevrimdışı offline kuyruk queue",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.jenkins.url");
        },
        kind: "text",
        placeholder: "https://ci.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.jenkins.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.jenkins.urlHelp");
        },
      },
      {
        key: "nodes",
        get label() {
          return t("monitorTypes.f.jenkins.nodes");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "linux-1,windows-1",
        get help() {
          return t("monitorTypes.f.jenkins.nodesHelp");
        },
      },
      {
        key: "max_offline",
        get label() {
          return t("monitorTypes.f.jenkins.maxOffline");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.jenkins.maxOfflineHelp");
        },
      },
      {
        key: "count_temp_offline",
        get label() {
          return t("monitorTypes.f.jenkins.countTemp");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.jenkins.countTempHelp");
        },
      },
      {
        key: "max_queue",
        get label() {
          return t("monitorTypes.f.jenkins.maxQueue");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.jenkins.maxQueueHelp");
        },
      },
      {
        key: "max_wait_min",
        get label() {
          return t("monitorTypes.f.jenkins.maxWait");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.jenkins.maxWaitHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.jenkins.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.jenkins.usernameHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.jenkins.token");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.jenkins.tokenHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "woodpecker_pipeline",
    label: "Woodpecker pipeline",
    badge: "WPP",
    get desc() {
      return t("monitorTypes.types.woodpecker_pipeline.desc");
    },
    get about() {
      return t("monitorTypes.types.woodpecker_pipeline.about");
    },
    icon: "server",
    category: "system",
    keywords: "woodpecker ci cd pipeline boru hatti sonuc result derleme build failure error killed",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.woodpecker.url");
        },
        kind: "text",
        placeholder: "https://ci.example.com",
        required: true,
        wide: true,
        mono: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.woodpecker.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.woodpecker.urlHelp");
        },
      },
      {
        key: "repo",
        get label() {
          return t("monitorTypes.f.woodpecker_pipeline.repo");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "ekip/web",
        get help() {
          return t("monitorTypes.f.woodpecker_pipeline.repoHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.woodpecker_pipeline.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.woodpecker_pipeline.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.teamcity.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.woodpecker_pipeline.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.woodpecker_pipeline.maxAgeHelp");
        },
      },
      {
        key: "killed_down",
        get label() {
          return t("monitorTypes.f.woodpecker_pipeline.killedDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.woodpecker_pipeline.killedDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "drone_build",
    label: "Drone build",
    badge: "DRB",
    get desc() {
      return t("monitorTypes.types.drone_build.desc");
    },
    get about() {
      return t("monitorTypes.types.drone_build.about");
    },
    icon: "server",
    category: "system",
    keywords: "drone ci cd harness build derleme sonuc result pipeline boru hatti failure error killed",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.drone_build.url");
        },
        kind: "text",
        placeholder: "https://ci.example.com",
        required: true,
        wide: true,
        mono: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.drone_build.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.drone_build.urlHelp");
        },
      },
      {
        key: "repo",
        get label() {
          return t("monitorTypes.f.woodpecker_pipeline.repo");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "ekip/web",
        get help() {
          return t("monitorTypes.f.drone_build.repoHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.woodpecker_pipeline.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.drone_build.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.teamcity.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.drone_build.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.drone_build.maxAgeHelp");
        },
      },
      {
        key: "killed_down",
        get label() {
          return t("monitorTypes.f.woodpecker_pipeline.killedDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.woodpecker_pipeline.killedDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "travis_build",
    label: "Travis CI",
    badge: "TRV",
    get desc() {
      return t("monitorTypes.types.travis_build.desc");
    },
    get about() {
      return t("monitorTypes.types.travis_build.about");
    },
    icon: "server",
    category: "system",
    keywords: "travis ci cd build derleme sonuc result failed errored canceled iptal",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.travis_build.url");
        },
        kind: "text",
        placeholder: "https://api.travis-ci.com",
        optional: true,
        wide: true,
        mono: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.travis_build.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.travis_build.urlHelp");
        },
      },
      {
        key: "repo",
        get label() {
          return t("monitorTypes.f.woodpecker_pipeline.repo");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "ekip/web",
        get help() {
          return t("monitorTypes.f.travis_build.repoHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.woodpecker_pipeline.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.travis_build.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.travis_build.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.travis_build.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.travis_build.maxAgeHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.travis_build.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.travis_build.canceledDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },  {
    key: "appveyor_build",
    label: "AppVeyor",
    badge: "AVY",
    get desc() {
      return t("monitorTypes.types.appveyor_build.desc");
    },
    get about() {
      return t("monitorTypes.types.appveyor_build.about");
    },
    icon: "server",
    category: "system",
    keywords: "appveyor ci cd build derleme sonuc result failed cancelled iptal windows",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.appveyor_build.url");
        },
        kind: "text",
        placeholder: "https://ci.appveyor.com",
        optional: true,
        wide: true,
        mono: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.appveyor_build.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.appveyor_build.urlHelp");
        },
      },
      {
        key: "project",
        get label() {
          return t("monitorTypes.f.appveyor_build.project");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "ekip/web",
        get help() {
          return t("monitorTypes.f.appveyor_build.projectHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.woodpecker_pipeline.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.appveyor_build.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.appveyor_build.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.appveyor_build.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.appveyor_build.maxAgeHelp");
        },
      },
      {
        key: "cancelled_down",
        get label() {
          return t("monitorTypes.f.appveyor_build.cancelledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.appveyor_build.cancelledDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "semaphore_pipeline",
    label: "Semaphore CI",
    badge: "SEM",
    get desc() {
      return t("monitorTypes.types.semaphore_pipeline.desc");
    },
    get about() {
      return t("monitorTypes.types.semaphore_pipeline.about");
    },
    icon: "server",
    category: "system",
    keywords: "semaphore semaphoreci ci cd pipeline boru hatti sonuc result failed stopped",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.semaphore_pipeline.url");
        },
        kind: "text",
        required: true,
        placeholder: "https://ekip.semaphoreci.com",
        wide: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.semaphore_pipeline.urlHelp");
        },
      },
      {
        key: "project",
        get label() {
          return t("monitorTypes.f.semaphore_pipeline.project");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "web",
        get help() {
          return t("monitorTypes.f.semaphore_pipeline.projectHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.woodpecker_pipeline.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.semaphore_pipeline.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.semaphore_pipeline.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.semaphore_pipeline.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.semaphore_pipeline.maxAgeHelp");
        },
      },
      {
        key: "stopped_down",
        get label() {
          return t("monitorTypes.f.semaphore_pipeline.stoppedDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.semaphore_pipeline.stoppedDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "concourse_job",
    label: "Concourse",
    badge: "CNC",
    get desc() {
      return t("monitorTypes.types.concourse_job.desc");
    },
    get about() {
      return t("monitorTypes.types.concourse_job.about");
    },
    icon: "server",
    category: "system",
    keywords: "concourse ci cd pipeline boru hatti job is build derleme sonuc result failed errored aborted fly",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.concourse_job.url");
        },
        kind: "text",
        placeholder: "https://ci.example.com",
        required: true,
        wide: true,
        mono: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.jenkins.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.concourse_job.urlHelp");
        },
      },
      {
        key: "team",
        get label() {
          return t("monitorTypes.f.concourse_job.team");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "main",
        pattern: /^[A-Za-z0-9_.-]{1,255}$/,
        get patternMsg() {
          return t("monitorTypes.f.concourse_job.nameMsg");
        },
        get help() {
          return t("monitorTypes.f.concourse_job.teamHelp");
        },
      },
      {
        key: "pipeline",
        get label() {
          return t("monitorTypes.f.concourse_job.pipeline");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "web",
        pattern: /^[A-Za-z0-9_.-]{1,255}$/,
        get patternMsg() {
          return t("monitorTypes.f.concourse_job.nameMsg");
        },
        get help() {
          return t("monitorTypes.f.concourse_job.pipelineHelp");
        },
      },
      {
        key: "job",
        get label() {
          return t("monitorTypes.f.concourse_job.job");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "derle",
        pattern: /^[A-Za-z0-9_.-]{1,255}$/,
        get patternMsg() {
          return t("monitorTypes.f.concourse_job.nameMsg");
        },
        get help() {
          return t("monitorTypes.f.concourse_job.jobHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.concourse_job.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.concourse_job.usernameHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.concourse_job.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.concourse_job.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.concourse_job.maxAgeHelp");
        },
      },
      {
        key: "aborted_down",
        get label() {
          return t("monitorTypes.f.concourse_job.abortedDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.concourse_job.abortedDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "argo_workflows",
    label: "Argo Workflows",
    badge: "AWF",
    get desc() {
      return t("monitorTypes.types.argo_workflows.desc");
    },
    get about() {
      return t("monitorTypes.types.argo_workflows.about");
    },
    icon: "server",
    category: "system",
    keywords: "argo workflows argoproj kubernetes k8s workflow is akisi cron cronworkflow template sablon failed error ci cd",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.argo_workflows.url");
        },
        kind: "text",
        placeholder: "https://argo.example.com",
        required: true,
        wide: true,
        mono: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.jenkins.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.argo_workflows.urlHelp");
        },
      },
      {
        key: "namespace",
        get label() {
          return t("monitorTypes.f.argo_workflows.namespace");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "argo",
        pattern: /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/,
        get patternMsg() {
          return t("monitorTypes.f.argo_workflows.namespaceMsg");
        },
        get help() {
          return t("monitorTypes.f.argo_workflows.namespaceHelp");
        },
      },
      {
        key: "template",
        get label() {
          return t("monitorTypes.f.argo_workflows.template");
        },
        kind: "text",
        optional: true,
        mono: true,
        suggestName: true,
        placeholder: "gece-yedek",
        pattern: /^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$/,
        get patternMsg() {
          return t("monitorTypes.f.argo_workflows.nameMsg");
        },
        get help() {
          return t("monitorTypes.f.argo_workflows.templateHelp");
        },
      },
      {
        key: "cron_workflow",
        get label() {
          return t("monitorTypes.f.argo_workflows.cronWorkflow");
        },
        kind: "text",
        optional: true,
        mono: true,
        pattern: /^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$/,
        get patternMsg() {
          return t("monitorTypes.f.argo_workflows.nameMsg");
        },
        get help() {
          return t("monitorTypes.f.argo_workflows.cronWorkflowHelp");
        },
      },
      {
        key: "labels",
        get label() {
          return t("monitorTypes.f.argo_workflows.labels");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "ekip=veri",
        get help() {
          return t("monitorTypes.f.argo_workflows.labelsHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.argo_workflows.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.argo_workflows.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.argo_workflows.maxAgeHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "spinnaker_pipeline",
    label: "Spinnaker",
    badge: "SPN",
    get desc() {
      return t("monitorTypes.types.spinnaker_pipeline.desc");
    },
    get about() {
      return t("monitorTypes.types.spinnaker_pipeline.about");
    },
    icon: "server",
    category: "system",
    keywords: "spinnaker gate deck netflix pipeline boru hatti cd deploy dagitim execution yurutme terminal canceled sonuc result",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.spinnaker_pipeline.url");
        },
        kind: "text",
        placeholder: "https://spinnaker.example.com/gate",
        required: true,
        wide: true,
        mono: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?(#\/?applications\/[^\s]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.spinnaker_pipeline.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.spinnaker_pipeline.urlHelp");
        },
      },
      {
        key: "application",
        get label() {
          return t("monitorTypes.f.spinnaker_pipeline.application");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "odeme",
        pattern: /^[A-Za-z0-9_.-]{1,255}$/,
        get patternMsg() {
          return t("monitorTypes.f.spinnaker_pipeline.applicationMsg");
        },
        get help() {
          return t("monitorTypes.f.spinnaker_pipeline.applicationHelp");
        },
      },
      {
        key: "pipeline",
        get label() {
          return t("monitorTypes.f.spinnaker_pipeline.pipeline");
        },
        kind: "text",
        optional: true,
        placeholder: "Deploy to Production",
        get help() {
          return t("monitorTypes.f.spinnaker_pipeline.pipelineHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.spinnaker_pipeline.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.spinnaker_pipeline.usernameHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.spinnaker_pipeline.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.spinnaker_pipeline.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.spinnaker_pipeline.maxAgeHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.spinnaker_pipeline.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.spinnaker_pipeline.canceledDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },  {
    key: "harness_pipeline",
    label: "Harness",
    badge: "HRN",
    get desc() {
      return t("monitorTypes.types.harness_pipeline.desc");
    },
    get about() {
      return t("monitorTypes.types.harness_pipeline.about");
    },
    icon: "server",
    category: "system",
    keywords: "harness ci cd pipeline boru hatti execution yurutme build derleme failed aborted sonuc result",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.harness_pipeline.url");
        },
        kind: "text",
        placeholder: "https://app.harness.io",
        optional: true,
        wide: true,
        mono: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.harness_pipeline.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.harness_pipeline.urlHelp");
        },
      },
      {
        key: "account",
        get label() {
          return t("monitorTypes.f.harness_pipeline.account");
        },
        kind: "text",
        optional: true,
        mono: true,
        pattern: /^[A-Za-z0-9_-]{1,64}$/,
        get patternMsg() {
          return t("monitorTypes.f.harness_pipeline.idMsg");
        },
        get help() {
          return t("monitorTypes.f.harness_pipeline.accountHelp");
        },
      },
      {
        key: "org",
        get label() {
          return t("monitorTypes.f.harness_pipeline.org");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "default",
        pattern: /^[A-Za-z0-9_$]{1,128}$/,
        get patternMsg() {
          return t("monitorTypes.f.harness_pipeline.idMsg");
        },
        get help() {
          return t("monitorTypes.f.harness_pipeline.orgHelp");
        },
      },
      {
        key: "project",
        get label() {
          return t("monitorTypes.f.harness_pipeline.project");
        },
        kind: "text",
        optional: true,
        mono: true,
        suggestName: true,
        pattern: /^[A-Za-z0-9_$]{1,128}$/,
        get patternMsg() {
          return t("monitorTypes.f.harness_pipeline.idMsg");
        },
        get help() {
          return t("monitorTypes.f.harness_pipeline.projectHelp");
        },
      },
      {
        key: "pipeline",
        get label() {
          return t("monitorTypes.f.harness_pipeline.pipeline");
        },
        kind: "text",
        optional: true,
        mono: true,
        pattern: /^[A-Za-z0-9_$]{1,128}$/,
        get patternMsg() {
          return t("monitorTypes.f.harness_pipeline.idMsg");
        },
        get help() {
          return t("monitorTypes.f.harness_pipeline.pipelineHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.harness_pipeline.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "main",
        get help() {
          return t("monitorTypes.f.harness_pipeline.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.harness_pipeline.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.harness_pipeline.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.harness_pipeline.maxAgeHelp");
        },
      },
      {
        key: "aborted_down",
        get label() {
          return t("monitorTypes.f.harness_pipeline.abortedDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.harness_pipeline.abortedDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },

  {
    key: "vercel_deployment",
    label: "Vercel",
    badge: "VCL",
    get desc() {
      return t("monitorTypes.types.vercel_deployment.desc");
    },
    get about() {
      return t("monitorTypes.types.vercel_deployment.about");
    },
    icon: "server",
    category: "system",
    keywords: "vercel deploy deployment dagitim yayin production preview onizleme build derleme failed error sonuc result next nextjs",
    fields: [
      {
        key: "project",
        get label() {
          return t("monitorTypes.f.vercel_deployment.project");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        placeholder: "https://vercel.com/ekip/proje",
        pattern: /^(https?:\/\/(www\.)?vercel\.com\/[^\s]+|[A-Za-z0-9_.-]{1,100})$/i,
        get patternMsg() {
          return t("monitorTypes.f.vercel_deployment.projectMsg");
        },
        get help() {
          return t("monitorTypes.f.vercel_deployment.projectHelp");
        },
      },
      {
        key: "team",
        get label() {
          return t("monitorTypes.f.vercel_deployment.team");
        },
        kind: "text",
        optional: true,
        mono: true,
        pattern: /^[A-Za-z0-9_.-]{1,100}$/,
        get help() {
          return t("monitorTypes.f.vercel_deployment.teamHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.vercel_deployment.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "main",
        get help() {
          return t("monitorTypes.f.vercel_deployment.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.vercel_deployment.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.vercel_deployment.tokenHelp");
        },
      },
      {
        key: "preview",
        get label() {
          return t("monitorTypes.f.vercel_deployment.preview");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.vercel_deployment.previewHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.vercel_deployment.maxAgeHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.vercel_deployment.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.vercel_deployment.canceledDownHelp");
        },
      },
    ],
  },
  {
    key: "render_deploy",
    label: "Render",
    badge: "RND",
    get desc() {
      return t("monitorTypes.types.render_deploy.desc");
    },
    get about() {
      return t("monitorTypes.types.render_deploy.about");
    },
    icon: "server",
    category: "system",
    keywords: "render render.com deploy deployment dagitim yayin build derleme failed hata sonuc result paas web service cron",
    fields: [
      {
        key: "service",
        get label() {
          return t("monitorTypes.f.render_deploy.service");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        placeholder: "srv-d0abc123def456ghi789",
        pattern: /^(https?:\/\/[^\s]+|(srv|crn)-[a-z0-9]{8,40})$/i,
        get patternMsg() {
          return t("monitorTypes.f.render_deploy.serviceMsg");
        },
        get help() {
          return t("monitorTypes.f.render_deploy.serviceHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.render_deploy.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.render_deploy.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.render_deploy.maxAgeHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.render_deploy.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.render_deploy.canceledDownHelp");
        },
      },
    ],
  },
  {
    key: "heroku_release",
    label: "Heroku",
    badge: "HRK",
    get desc() {
      return t("monitorTypes.types.heroku_release.desc");
    },
    get about() {
      return t("monitorTypes.types.heroku_release.about");
    },
    icon: "server",
    category: "system",
    keywords: "heroku release surum deploy deployment dagitim yayin release phase failed hata sonuc result paas dyno",
    fields: [
      {
        key: "app",
        get label() {
          return t("monitorTypes.f.heroku_release.app");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        placeholder: "benim-uygulama",
        pattern: /^(https?:\/\/[^\s]+|[a-z][a-z0-9-]{1,28}[a-z0-9]|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/i,
        get patternMsg() {
          return t("monitorTypes.f.heroku_release.appMsg");
        },
        get help() {
          return t("monitorTypes.f.heroku_release.appHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.heroku_release.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.heroku_release.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.heroku_release.maxAgeHelp");
        },
      },
    ],
  },
  {
    key: "railway_deploy",
    label: "Railway",
    badge: "RWY",
    get desc() {
      return t("monitorTypes.types.railway_deploy.desc");
    },
    get about() {
      return t("monitorTypes.types.railway_deploy.about");
    },
    icon: "server",
    category: "system",
    keywords: "railway deploy deployment dagitim yayin build crashed cokme failed hata sonuc result paas",
    fields: [
      {
        key: "service",
        get label() {
          return t("monitorTypes.f.railway_deploy.service");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "https://railway.com/project/.../service/...?environmentId=...",
        pattern: /^(https?:\/\/[^\s]+|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/i,
        get patternMsg() {
          return t("monitorTypes.f.railway_deploy.serviceMsg");
        },
        get help() {
          return t("monitorTypes.f.railway_deploy.serviceHelp");
        },
      },
      {
        key: "environment",
        get label() {
          return t("monitorTypes.f.railway_deploy.environment");
        },
        kind: "text",
        mono: true,
        pattern: /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i,
        get patternMsg() {
          return t("monitorTypes.f.railway_deploy.environmentMsg");
        },
        get help() {
          return t("monitorTypes.f.railway_deploy.environmentHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.railway_deploy.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.railway_deploy.tokenHelp");
        },
      },
      {
        key: "token_type",
        get label() {
          return t("monitorTypes.f.railway_deploy.tokenType");
        },
        kind: "select",
        def: "project",
        options: [
          opt("project", "monitorTypes.f.railway_deploy.tokenProject"),
          opt("account", "monitorTypes.f.railway_deploy.tokenAccount"),
        ],
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.railway_deploy.maxAgeHelp");
        },
      },
    ],
  },
  {
    key: "koyeb_deploy",
    label: "Koyeb",
    badge: "KYB",
    get desc() {
      return t("monitorTypes.types.koyeb_deploy.desc");
    },
    get about() {
      return t("monitorTypes.types.koyeb_deploy.about");
    },
    icon: "server",
    category: "system",
    keywords: "koyeb deploy deployment dagitim yayin build unhealthy saglik failed hata sonuc result paas",
    fields: [
      {
        key: "service",
        get label() {
          return t("monitorTypes.f.koyeb_deploy.service");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "https://app.koyeb.com/services/...",
        pattern: /^(https?:\/\/[^\s]+|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/i,
        get patternMsg() {
          return t("monitorTypes.f.koyeb_deploy.serviceMsg");
        },
        get help() {
          return t("monitorTypes.f.koyeb_deploy.serviceHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.koyeb_deploy.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.koyeb_deploy.tokenHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.koyeb_deploy.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.koyeb_deploy.canceledDownHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.koyeb_deploy.maxAgeHelp");
        },
      },
    ],
  },
  {
    key: "dokploy_deploy",
    label: "Dokploy",
    badge: "DKPL",
    get desc() {
      return t("monitorTypes.types.dokploy_deploy.desc");
    },
    get about() {
      return t("monitorTypes.types.dokploy_deploy.about");
    },
    icon: "server",
    category: "system",
    keywords: "dokploy deploy deployment dagitim yayin build compose failed hata sonuc result paas self-hosted",
    fields: [
      {
        key: "service",
        get label() {
          return t("monitorTypes.f.dokploy_deploy.service");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "https://dokploy.ornek.com/dashboard/project/.../services/application/...",
        pattern: /^(https?:\/\/[^\s]+|[A-Za-z0-9_-]{1,64})$/,
        get patternMsg() {
          return t("monitorTypes.f.dokploy_deploy.serviceMsg");
        },
        get help() {
          return t("monitorTypes.f.dokploy_deploy.serviceHelp");
        },
      },
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.dokploy_deploy.url");
        },
        kind: "text",
        placeholder: "https://dokploy.ornek.com",
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.dokploy_deploy.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.dokploy_deploy.urlHelp");
        },
      },
      {
        key: "kind",
        get label() {
          return t("monitorTypes.f.dokploy_deploy.kind");
        },
        kind: "select",
        def: "application",
        options: [
          opt("application", "monitorTypes.f.dokploy_deploy.kindApp"),
          opt("compose", "monitorTypes.f.dokploy_deploy.kindCompose"),
        ],
        get help() {
          return t("monitorTypes.f.dokploy_deploy.kindHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.dokploy_deploy.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.dokploy_deploy.tokenHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.dokploy_deploy.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.dokploy_deploy.canceledDownHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.dokploy_deploy.maxAgeHelp");
        },
      },
    ],
  },
  {
    key: "scalingo_deploy",
    label: "Scalingo",
    badge: "SCLG",
    get desc() {
      return t("monitorTypes.types.scalingo_deploy.desc");
    },
    get about() {
      return t("monitorTypes.types.scalingo_deploy.about");
    },
    icon: "server",
    category: "system",
    keywords: "scalingo deploy deployment dagitim yayin build failed hata sonuc result paas osc-fr1",
    fields: [
      {
        key: "app",
        get label() {
          return t("monitorTypes.f.scalingo_deploy.app");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        placeholder: "https://dashboard.scalingo.com/apps/osc-fr1/uygulamam",
        pattern: /^(https?:\/\/[^\s]+|[A-Za-z0-9][A-Za-z0-9-]{0,62})$/,
        get patternMsg() {
          return t("monitorTypes.f.scalingo_deploy.appMsg");
        },
        get help() {
          return t("monitorTypes.f.scalingo_deploy.appHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.scalingo_deploy.region");
        },
        kind: "select",
        def: "osc-fr1",
        options: [
          { v: "osc-fr1", l: "osc-fr1" },
          { v: "osc-secnum-fr1", l: "osc-secnum-fr1" },
        ],
        get help() {
          return t("monitorTypes.f.scalingo_deploy.regionHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.scalingo_deploy.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.scalingo_deploy.tokenHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.scalingo_deploy.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.scalingo_deploy.canceledDownHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.scalingo_deploy.maxAgeHelp");
        },
      },
    ],
  },
  {
    key: "upsun_activity",
    label: "Upsun",
    badge: "UPSN",
    get desc() {
      return t("monitorTypes.types.upsun_activity.desc");
    },
    get about() {
      return t("monitorTypes.types.upsun_activity.about");
    },
    icon: "server",
    category: "system",
    keywords: "upsun platform.sh platformsh activity etkinlik deploy deployment dagitim push redeploy failed hata sonuc result paas",
    fields: [
      {
        key: "project",
        get label() {
          return t("monitorTypes.f.upsun_activity.project");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        placeholder: "https://console.upsun.com/kurulus/abcdefgh12345/main",
        pattern: /^(https?:\/\/[^\s]+|[A-Za-z0-9]{6,32})$/,
        get patternMsg() {
          return t("monitorTypes.f.upsun_activity.projectMsg");
        },
        get help() {
          return t("monitorTypes.f.upsun_activity.projectHelp");
        },
      },
      {
        key: "environment",
        get label() {
          return t("monitorTypes.f.upsun_activity.environment");
        },
        kind: "text",
        mono: true,
        def: "main",
        placeholder: "main",
        get help() {
          return t("monitorTypes.f.upsun_activity.environmentHelp");
        },
      },
      {
        key: "vendor",
        get label() {
          return t("monitorTypes.f.upsun_activity.vendor");
        },
        kind: "select",
        def: "upsun",
        options: [
          { v: "upsun", l: "Upsun" },
          { v: "platformsh", l: "Platform.sh" },
        ],
        get help() {
          return t("monitorTypes.f.upsun_activity.vendorHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.upsun_activity.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.upsun_activity.tokenHelp");
        },
      },
      {
        key: "crons_down",
        get label() {
          return t("monitorTypes.f.upsun_activity.cronsDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.upsun_activity.cronsDownHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.upsun_activity.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.upsun_activity.canceledDownHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.upsun_activity.maxAgeHelp");
        },
      },
    ],
  },
  {
    key: "northflank_build",
    label: "Northflank build",
    badge: "NFB",
    get desc() {
      return t("monitorTypes.types.northflank_build.desc");
    },
    get about() {
      return t("monitorTypes.types.northflank_build.about");
    },
    icon: "server",
    category: "system",
    keywords: "northflank build derleme deploy dagitim failed hata sonuc result paas",
    fields: [
      {
        key: "service",
        get label() {
          return t("monitorTypes.f.northflank_build.service");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        placeholder: "https://app.northflank.com/t/ekip/project/proje/services/servis",
        pattern: /^(https?:\/\/[^\s]+|[a-z0-9][a-z0-9-]{0,62})$/,
        get patternMsg() {
          return t("monitorTypes.f.northflank_build.serviceMsg");
        },
        get help() {
          return t("monitorTypes.f.northflank_build.serviceHelp");
        },
      },
      {
        key: "project",
        get label() {
          return t("monitorTypes.f.northflank_build.project");
        },
        kind: "text",
        mono: true,
        placeholder: "proje",
        pattern: /^[a-z0-9][a-z0-9-]{0,62}$/,
        get patternMsg() {
          return t("monitorTypes.f.northflank_build.projectMsg");
        },
        get help() {
          return t("monitorTypes.f.northflank_build.projectHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.northflank_build.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.northflank_build.tokenHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.northflank_build.branch");
        },
        kind: "text",
        mono: true,
        placeholder: "main",
        get help() {
          return t("monitorTypes.f.northflank_build.branchHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.northflank_build.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.northflank_build.canceledDownHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.northflank_build.maxAgeHelp");
        },
      },
    ],
  },
  {
    key: "coolify_deploy",
    label: "Coolify deploy",
    badge: "CLFD",
    get desc() {
      return t("monitorTypes.types.coolify_deploy.desc");
    },
    get about() {
      return t("monitorTypes.types.coolify_deploy.about");
    },
    icon: "server",
    category: "system",
    keywords: "coolify deploy deployment dagitim yayin build failed hata sonuc result paas self-hosted",
    fields: [
      {
        key: "app",
        get label() {
          return t("monitorTypes.f.coolify_deploy.app");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        placeholder: "https://coolify.ornek.com/project/.../application/...",
        pattern: /^(https?:\/\/[^\s]+|[A-Za-z0-9-]{4,64})$/,
        get patternMsg() {
          return t("monitorTypes.f.coolify_deploy.appMsg");
        },
        get help() {
          return t("monitorTypes.f.coolify_deploy.appHelp");
        },
      },
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.coolify_deploy.url");
        },
        kind: "text",
        placeholder: "https://coolify.ornek.com",
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.coolify_deploy.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.coolify_deploy.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.coolify_deploy.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.coolify_deploy.tokenHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.coolify_deploy.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.coolify_deploy.canceledDownHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.coolify_deploy.maxAgeHelp");
        },
      },
      ignoreTls(),
    ],
  },
  {
    key: "amplify_job",
    label: "AWS Amplify",
    badge: "AMP",
    get desc() {
      return t("monitorTypes.types.amplify_job.desc");
    },
    get about() {
      return t("monitorTypes.types.amplify_job.about");
    },
    icon: "server",
    category: "system",
    keywords: "aws amazon amplify hosting job is deploy dagitim yayin build derleme failed hata sonuc result",
    fields: [
      {
        key: "app",
        get label() {
          return t("monitorTypes.f.amplify_job.app");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        placeholder: "https://eu-central-1.console.aws.amazon.com/amplify/apps/...",
        pattern: /^(https?:\/\/[^\s]+|d[a-z0-9]{1,20})$/i,
        get patternMsg() {
          return t("monitorTypes.f.amplify_job.appMsg");
        },
        get help() {
          return t("monitorTypes.f.amplify_job.appHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.amplify_job.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "main",
        get help() {
          return t("monitorTypes.f.amplify_job.branchHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "eu-central-1",
        pattern: /^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.regionMsg");
        },
        get help() {
          return t("monitorTypes.f.aws_codepipeline.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.accessKey");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "AKIA...",
        get help() {
          return t("monitorTypes.f.amplify_job.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "session_token",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.sessionToken");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.aws_codepipeline.sessionTokenHelp");
        },
      },
      {
        key: "cancelled_down",
        get label() {
          return t("monitorTypes.f.amplify_job.cancelledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.amplify_job.cancelledDownHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.amplify_job.maxAgeHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.aws_codepipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://amplify.eu-central-1.amazonaws.com",
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.aws_codepipeline.apiUrlMsg");
        },
        get help() {
          return t("monitorTypes.f.amplify_job.apiUrlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.api_url ?? "")) && !/amazonaws\.com/i.test(String(v.api_url ?? "")) }),
    ],
  },
  {
    key: "flyio_machines",
    label: "Fly.io",
    badge: "FLY",
    get desc() {
      return t("monitorTypes.types.flyio_machines.desc");
    },
    get about() {
      return t("monitorTypes.types.flyio_machines.about");
    },
    icon: "server",
    category: "system",
    keywords: "fly flyio fly.io machines makine vm autostop health check saglik denetimi bolge region process group surec grubu paas",
    fields: [
      {
        key: "app",
        get label() {
          return t("monitorTypes.f.flyio_machines.app");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        placeholder: "benim-uygulama",
        pattern: /^(https?:\/\/[^\s]+|[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)$/i,
        get patternMsg() {
          return t("monitorTypes.f.flyio_machines.appMsg");
        },
        get help() {
          return t("monitorTypes.f.flyio_machines.appHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.flyio_machines.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.flyio_machines.tokenHelp");
        },
      },
      {
        key: "allow_stopped",
        get label() {
          return t("monitorTypes.f.flyio_machines.allowStopped");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.flyio_machines.allowStoppedHelp");
        },
      },
      {
        key: "min_started",
        get label() {
          return t("monitorTypes.f.flyio_machines.minStarted");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.flyio_machines.minStartedHelp");
        },
      },
      {
        key: "process_group",
        get label() {
          return t("monitorTypes.f.flyio_machines.group");
        },
        kind: "text",
        optional: true,
        advanced: true,
        mono: true,
        placeholder: "app",
        pattern: /^[A-Za-z0-9_-]{1,63}$/,
        get help() {
          return t("monitorTypes.f.flyio_machines.groupHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.flyio_machines.region");
        },
        kind: "text",
        optional: true,
        advanced: true,
        mono: true,
        placeholder: "ams",
        pattern: /^[A-Za-z]{3}$/,
        get help() {
          return t("monitorTypes.f.flyio_machines.regionHelp");
        },
      },
    ],
  },
  {
    key: "doapp_deploy",
    label: "DigitalOcean App Platform",
    badge: "DOA",
    get desc() {
      return t("monitorTypes.types.doapp_deploy.desc");
    },
    get about() {
      return t("monitorTypes.types.doapp_deploy.about");
    },
    icon: "server",
    category: "system",
    keywords: "digitalocean digital ocean do app platform apps deploy deployment dagitim yayin build derleme failed hata sonuc result paas",
    fields: [
      {
        key: "app",
        get label() {
          return t("monitorTypes.f.doapp_deploy.app");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        placeholder: "0e2a4c6e-1b3d-4f5a-8b7c-9d0e1f2a3b4c",
        pattern: /^(https?:\/\/[^\s]+|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/i,
        get patternMsg() {
          return t("monitorTypes.f.doapp_deploy.appMsg");
        },
        get help() {
          return t("monitorTypes.f.doapp_deploy.appHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.doapp_deploy.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.doapp_deploy.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.doapp_deploy.maxAgeHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.doapp_deploy.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.doapp_deploy.canceledDownHelp");
        },
      },
    ],
  },
  {
    key: "netlify_deploy",
    label: "Netlify",
    badge: "NTL",
    get desc() {
      return t("monitorTypes.types.netlify_deploy.desc");
    },
    get about() {
      return t("monitorTypes.types.netlify_deploy.about");
    },
    icon: "server",
    category: "system",
    keywords: "netlify deploy deployment dagitim yayin production preview onizleme branch build derleme failed error sonuc result jamstack",
    fields: [
      {
        key: "site",
        get label() {
          return t("monitorTypes.f.netlify_deploy.site");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        placeholder: "sitem.netlify.app",
        pattern: /^(https?:\/\/[^\s]+|[A-Za-z0-9][A-Za-z0-9.-]{0,252})$/i,
        get patternMsg() {
          return t("monitorTypes.f.netlify_deploy.siteMsg");
        },
        get help() {
          return t("monitorTypes.f.netlify_deploy.siteHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.netlify_deploy.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "main",
        get help() {
          return t("monitorTypes.f.netlify_deploy.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.netlify_deploy.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.netlify_deploy.tokenHelp");
        },
      },
      {
        key: "preview",
        get label() {
          return t("monitorTypes.f.netlify_deploy.preview");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.netlify_deploy.previewHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.netlify_deploy.maxAgeHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.netlify_deploy.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.netlify_deploy.canceledDownHelp");
        },
      },
    ],
  },
  {
    key: "cfpages_deploy",
    label: "Cloudflare Pages",
    badge: "CFP",
    get desc() {
      return t("monitorTypes.types.cfpages_deploy.desc");
    },
    get about() {
      return t("monitorTypes.types.cfpages_deploy.about");
    },
    icon: "server",
    category: "system",
    keywords: "cloudflare pages cf deploy deployment dagitim yayin production preview onizleme branch build derleme failed failure sonuc result jamstack",
    fields: [
      {
        key: "account",
        get label() {
          return t("monitorTypes.f.cfpages_deploy.account");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "0123456789abcdef0123456789abcdef",
        pattern: /^[0-9a-fA-F]{32}$/,
        get patternMsg() {
          return t("monitorTypes.f.cfpages_deploy.accountMsg");
        },
        get help() {
          return t("monitorTypes.f.cfpages_deploy.accountHelp");
        },
      },
      {
        key: "project",
        get label() {
          return t("monitorTypes.f.cfpages_deploy.project");
        },
        kind: "text",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        placeholder: "sitem",
        pattern: /^(https?:\/\/[^\s]+|[A-Za-z0-9][A-Za-z0-9-]{0,57})$/i,
        get patternMsg() {
          return t("monitorTypes.f.cfpages_deploy.projectMsg");
        },
        get help() {
          return t("monitorTypes.f.cfpages_deploy.projectHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.netlify_deploy.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "main",
        get help() {
          return t("monitorTypes.f.netlify_deploy.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.cfpages_deploy.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.cfpages_deploy.tokenHelp");
        },
      },
      {
        key: "preview",
        get label() {
          return t("monitorTypes.f.cfpages_deploy.preview");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.cfpages_deploy.previewHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.netlify_deploy.maxAgeHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.netlify_deploy.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.netlify_deploy.canceledDownHelp");
        },
      },
    ],
  },

  {
    key: "gocd_pipeline",
    label: "GoCD",
    badge: "GCD",
    get desc() {
      return t("monitorTypes.types.gocd_pipeline.desc");
    },
    get about() {
      return t("monitorTypes.types.gocd_pipeline.about");
    },
    icon: "server",
    category: "system",
    keywords: "gocd go cd thoughtworks pipeline boru hatti ci cd build derleme sonuc result stage asama failed cancelled",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.gocd_pipeline.url");
        },
        kind: "text",
        placeholder: "https://gocd.example.com",
        required: true,
        wide: true,
        mono: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.jenkins.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.gocd_pipeline.urlHelp");
        },
      },
      {
        key: "pipeline",
        get label() {
          return t("monitorTypes.f.gocd_pipeline.pipeline");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "web-derleme",
        pattern: /^[A-Za-z0-9_.-]{1,255}$/,
        get patternMsg() {
          return t("monitorTypes.f.gocd_pipeline.pipelineMsg");
        },
        get help() {
          return t("monitorTypes.f.gocd_pipeline.pipelineHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.gocd_pipeline.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.gocd_pipeline.usernameHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.gocd_pipeline.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.gocd_pipeline.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.gocd_pipeline.maxAgeHelp");
        },
      },
      {
        key: "cancelled_down",
        get label() {
          return t("monitorTypes.f.gocd_pipeline.cancelledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.gocd_pipeline.cancelledDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "bitbucket_pipeline",
    label: "Bitbucket Pipelines",
    badge: "BBP",
    get desc() {
      return t("monitorTypes.types.bitbucket_pipeline.desc");
    },
    get about() {
      return t("monitorTypes.types.bitbucket_pipeline.about");
    },
    icon: "server",
    category: "system",
    keywords: "bitbucket atlassian pipelines ci cd build derleme sonuc result boru hatti failed error stopped",
    fields: [
      {
        key: "repo",
        get label() {
          return t("monitorTypes.f.bitbucket_pipeline.repo");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "ekip/web",
        get help() {
          return t("monitorTypes.f.bitbucket_pipeline.repoHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.woodpecker_pipeline.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.bitbucket_pipeline.branchHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.bitbucket_pipeline.username");
        },
        kind: "text",
        optional: true,
        placeholder: "ad@ornek.com",
        get help() {
          return t("monitorTypes.f.bitbucket_pipeline.usernameHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.bitbucket_pipeline.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.bitbucket_pipeline.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.bitbucket_pipeline.maxAgeHelp");
        },
      },
      {
        key: "stopped_down",
        get label() {
          return t("monitorTypes.f.bitbucket_pipeline.stoppedDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.bitbucket_pipeline.stoppedDownHelp");
        },
      },
      {
        key: "api_url",
        get label() {
          return t("monitorTypes.f.bitbucket_pipeline.apiUrl");
        },
        kind: "text",
        optional: true,
        advanced: true,
        mono: true,
        placeholder: "https://api.bitbucket.org",
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.drone_build.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.bitbucket_pipeline.apiUrlHelp");
        },
      },
    ],
  },
  {
    key: "circleci_pipeline",
    label: "CircleCI pipeline",
    badge: "CCI",
    get desc() {
      return t("monitorTypes.types.circleci_pipeline.desc");
    },
    get about() {
      return t("monitorTypes.types.circleci_pipeline.about");
    },
    icon: "server",
    category: "system",
    keywords: "circleci circle ci cd pipeline workflow boru hatti is akisi sonuc result derleme build failed error failing canceled",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.circleci_pipeline.url");
        },
        kind: "text",
        def: "https://circleci.com",
        placeholder: "https://circleci.com",
        required: true,
        wide: true,
        mono: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.woodpecker.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.circleci_pipeline.urlHelp");
        },
      },
      {
        key: "project",
        get label() {
          return t("monitorTypes.f.circleci_pipeline.project");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "gh/ekip/web",
        get help() {
          return t("monitorTypes.f.circleci_pipeline.projectHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.circleci_pipeline.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.circleci_pipeline.branchHelp");
        },
      },
      {
        key: "workflow",
        get label() {
          return t("monitorTypes.f.circleci_pipeline.workflow");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.circleci_pipeline.workflowHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.circleci_pipeline.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.circleci_pipeline.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.circleci_pipeline.maxAgeHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.circleci_pipeline.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.circleci_pipeline.canceledDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "teamcity_build",
    label: "TeamCity build",
    badge: "TCB",
    get desc() {
      return t("monitorTypes.types.teamcity_build.desc");
    },
    get about() {
      return t("monitorTypes.types.teamcity_build.about");
    },
    icon: "server",
    category: "system",
    keywords: "teamcity jetbrains build derleme sonuc result yapilandirma configuration ci cd failure error",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.teamcity.url");
        },
        kind: "text",
        placeholder: "https://teamcity.example.com",
        required: true,
        wide: true,
        mono: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.teamcity.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.teamcity.urlHelp");
        },
      },
      {
        key: "build_type",
        get label() {
          return t("monitorTypes.f.teamcity_build.buildType");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "Web_Derle",
        get help() {
          return t("monitorTypes.f.teamcity_build.buildTypeHelp");
        },
      },
      {
        key: "branch",
        get label() {
          return t("monitorTypes.f.teamcity_build.branch");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.teamcity_build.branchHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.teamcity.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.teamcity_build.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.teamcity_build.maxAgeHelp");
        },
      },
      {
        key: "canceled_down",
        get label() {
          return t("monitorTypes.f.teamcity_build.canceledDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.teamcity_build.canceledDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "jenkins_job",
    label: "Jenkins job",
    badge: "JNJ",
    get desc() {
      return t("monitorTypes.types.jenkins_job.desc");
    },
    get about() {
      return t("monitorTypes.types.jenkins_job.about");
    },
    icon: "server",
    category: "system",
    keywords: "jenkins job is derleme build sonuc result pipeline boru hatti ci cd failure unstable",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.jenkins.url");
        },
        kind: "text",
        placeholder: "https://ci.example.com",
        required: true,
        wide: true,
        mono: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.jenkins.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.jenkins.urlHelp");
        },
      },
      {
        key: "job",
        get label() {
          return t("monitorTypes.f.jenkins_job.job");
        },
        kind: "text",
        required: true,
        mono: true,
        suggestName: true,
        placeholder: "ekip/web",
        get help() {
          return t("monitorTypes.f.jenkins_job.jobHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.jenkins.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.jenkins.usernameHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.jenkins.token");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.jenkins.tokenHelp");
        },
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.github_workflow.maxAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.jenkins_job.maxAgeHelp");
        },
      },
      {
        key: "unstable_down",
        get label() {
          return t("monitorTypes.f.jenkins_job.unstableDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.jenkins_job.unstableDownHelp");
        },
      },
      {
        key: "aborted_down",
        get label() {
          return t("monitorTypes.f.jenkins_job.abortedDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.jenkins_job.abortedDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "rundeck",
    label: "Rundeck",
    badge: "RDK",
    get desc() {
      return t("monitorTypes.types.rundeck.desc");
    },
    get about() {
      return t("monitorTypes.types.rundeck.about");
    },
    icon: "server",
    category: "system",
    keywords: "rundeck pagerduty process automation iş job zamanlayıcı scheduler yürütme execution runbook 4440",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.rundeck.url");
        },
        kind: "text",
        placeholder: "https://10.0.0.5:4440",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.rundeck.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.rundeck.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.rundeck.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.rundeck.tokenHelp");
        },
      },
      {
        key: "window_min",
        get label() {
          return t("monitorTypes.f.rundeck.windowMin");
        },
        kind: "number",
        def: 60,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.rundeck.windowMinHelp");
        },
      },
      {
        key: "max_failed",
        get label() {
          return t("monitorTypes.f.rundeck.maxFailed");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        showIf: (v) => Number(v.window_min ?? 0) > 0,
        get help() {
          return t("monitorTypes.f.rundeck.maxFailedHelp");
        },
      },
      {
        key: "projects",
        get label() {
          return t("monitorTypes.f.rundeck.projects");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "ops,yedekleme",
        showIf: (v) => Number(v.window_min ?? 0) > 0,
        get help() {
          return t("monitorTypes.f.rundeck.projectsHelp");
        },
      },
      {
        key: "passive_ok",
        get label() {
          return t("monitorTypes.f.rundeck.passiveOk");
        },
        kind: "bool",
        advanced: true,
        get help() {
          return t("monitorTypes.f.rundeck.passiveOkHelp");
        },
      },
      {
        key: "api_version",
        get label() {
          return t("monitorTypes.f.rundeck.apiVersion");
        },
        kind: "number",
        def: 41,
        min: 14,
        max: 99,
        advanced: true,
        get help() {
          return t("monitorTypes.f.rundeck.apiVersionHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "zeebe",
    label: "Camunda 8 / Zeebe",
    badge: "ZBE",
    get desc() {
      return t("monitorTypes.types.zeebe.desc");
    },
    get about() {
      return t("monitorTypes.types.zeebe.about");
    },
    icon: "server",
    category: "system",
    keywords: "zeebe camunda camunda8 bpmn iş akışı workflow broker bölüm partition topology gateway 8080 26500",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.zeebe.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.zeebe.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.zeebe.urlHelp");
        },
      },
      {
        key: "min_brokers",
        get label() {
          return t("monitorTypes.f.zeebe.minBrokers");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.zeebe.minBrokersHelp");
        },
      },
      {
        key: "max_unhealthy",
        get label() {
          return t("monitorTypes.f.zeebe.maxUnhealthy");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.zeebe.maxUnhealthyHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.zeebe.token");
        },
        kind: "secret",
        optional: true,
        advanced: true,
        get help() {
          return t("monitorTypes.f.zeebe.tokenHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.zeebe.username");
        },
        kind: "text",
        optional: true,
        advanced: true,
        get help() {
          return t("monitorTypes.f.zeebe.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.zeebe.password");
        },
        kind: "secret",
        optional: true,
        advanced: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.zeebe.passwordHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "portainer",
    label: "Portainer",
    badge: "PTR",
    get desc() {
      return t("monitorTypes.types.portainer.desc");
    },
    get about() {
      return t("monitorTypes.types.portainer.about");
    },
    icon: "server",
    category: "system",
    keywords: "portainer docker kubernetes swarm edge ortam environment endpoint konteyner container 9443 9000",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.portainer.url");
        },
        kind: "text",
        placeholder: "https://10.0.0.5:9443",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.portainer.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.portainer.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.portainer.apiKey");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.portainer.apiKeyHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.portainer.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        showIf: (v) => String(v.api_key ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.portainer.maxDownHelp");
        },
      },
      {
        key: "environments",
        get label() {
          return t("monitorTypes.f.portainer.environments");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "local,uzak-sunucu",
        showIf: (v) => String(v.api_key ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.portainer.environmentsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "redpanda",
    label: "Redpanda",
    badge: "RPD",
    get desc() {
      return t("monitorTypes.types.redpanda.desc");
    },
    get about() {
      return t("monitorTypes.types.redpanda.about");
    },
    icon: "server",
    category: "network",
    keywords: "redpanda kafka akış stream broker bölüm partition lider leader replika küme cluster 9644",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.redpanda.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:9644",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.redpanda.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.redpanda.urlHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.redpanda.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.redpanda.maxDownHelp");
        },
      },
      {
        key: "max_leaderless",
        get label() {
          return t("monitorTypes.f.redpanda.maxLeaderless");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000,
        get help() {
          return t("monitorTypes.f.redpanda.maxLeaderlessHelp");
        },
      },
      {
        key: "max_under_replicated",
        get label() {
          return t("monitorTypes.f.redpanda.maxUnderReplicated");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000,
        get help() {
          return t("monitorTypes.f.redpanda.maxUnderReplicatedHelp");
        },
      },
      {
        key: "min_nodes",
        get label() {
          return t("monitorTypes.f.redpanda.minNodes");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.redpanda.minNodesHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.redpanda.username");
        },
        kind: "text",
        optional: true,
        advanced: true,
        get help() {
          return t("monitorTypes.f.redpanda.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.redpanda.password");
        },
        kind: "secret",
        optional: true,
        advanced: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "kafka_connect",
    label: "Kafka Connect",
    badge: "KCN",
    get desc() {
      return t("monitorTypes.types.kafka_connect.desc");
    },
    get about() {
      return t("monitorTypes.types.kafka_connect.about");
    },
    icon: "server",
    category: "network",
    keywords: "kafka connect bağlayıcı connector task görev debezium cdc sink source kaynak failed başarısız rest 8083",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.kafka_connect.url");
        },
        kind: "text",
        placeholder: "http://connect.example.com:8083",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.kafka_connect.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.kafka_connect.urlHelp");
        },
      },
      {
        key: "connectors",
        get label() {
          return t("monitorTypes.f.kafka_connect.connectors");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "pg-cdc,s3-sink",
        get help() {
          return t("monitorTypes.f.kafka_connect.connectorsHelp");
        },
      },
      {
        key: "max_failed",
        get label() {
          return t("monitorTypes.f.kafka_connect.maxFailed");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.kafka_connect.maxFailedHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.kafka_connect.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.kafka_connect.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.kafka_connect.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "syncthing",
    label: "Syncthing",
    badge: "SYN",
    get desc() {
      return t("monitorTypes.types.syncthing.desc");
    },
    get about() {
      return t("monitorTypes.types.syncthing.about");
    },
    icon: "server",
    category: "system",
    keywords: "syncthing sync eşitleme senkron dosya file folder klasör device cihaz backup yedek",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.syncthing.url");
        },
        kind: "text",
        placeholder: "http://127.0.0.1:8384",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s?#@]+$/i,
        get patternMsg() {
          return t("monitorTypes.f.syncthing.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.syncthing.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.syncthing.apiKey");
        },
        kind: "secret",
        required: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.syncthing.apiKeyHelp");
        },
      },
      {
        key: "check_devices",
        get label() {
          return t("monitorTypes.f.syncthing.checkDevices");
        },
        kind: "bool",
        def: "true",
        get help() {
          return t("monitorTypes.f.syncthing.checkDevicesHelp");
        },
      },
      {
        key: "devices",
        get label() {
          return t("monitorTypes.f.syncthing.devices");
        },
        kind: "text",
        optional: true,
        placeholder: "nas,ABCDEF1",
        showIf: (v) => v.check_devices === "true",
        get help() {
          return t("monitorTypes.f.syncthing.devicesHelp");
        },
      },
      {
        key: "max_disconnected",
        get label() {
          return t("monitorTypes.f.syncthing.maxDisconnected");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        showIf: (v) => v.check_devices === "true",
        get help() {
          return t("monitorTypes.f.syncthing.maxDisconnectedHelp");
        },
      },
      {
        key: "check_folders",
        get label() {
          return t("monitorTypes.f.syncthing.checkFolders");
        },
        kind: "bool",
        def: "true",
        get help() {
          return t("monitorTypes.f.syncthing.checkFoldersHelp");
        },
      },
      {
        key: "folders",
        get label() {
          return t("monitorTypes.f.syncthing.folders");
        },
        kind: "text",
        optional: true,
        placeholder: "belgeler,abcd-1234",
        showIf: (v) => v.check_folders === "true",
        get help() {
          return t("monitorTypes.f.syncthing.foldersHelp");
        },
      },
      {
        key: "max_folder_errors",
        get label() {
          return t("monitorTypes.f.syncthing.maxFolderErrors");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000,
        showIf: (v) => v.check_folders === "true",
        get help() {
          return t("monitorTypes.f.syncthing.maxFolderErrorsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "dnsfilter",
    label: "AdGuard Home / Pi-hole",
    badge: "ADB",
    get desc() {
      return t("monitorTypes.types.dnsfilter.desc");
    },
    get about() {
      return t("monitorTypes.types.dnsfilter.about");
    },
    icon: "server",
    category: "system",
    keywords: "adguard pihole pi-hole dns engelleme reklam ad block blocking filter süzgeç gravity",
    fields: [
      {
        key: "product",
        get label() {
          return t("monitorTypes.f.dnsfilter.product");
        },
        kind: "select",
        def: "adguard",
        options: [
          { v: "adguard", l: "AdGuard Home" },
          { v: "pihole", l: "Pi-hole (v6+)" },
        ],
      },
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.dnsfilter.url");
        },
        kind: "text",
        placeholder: "http://192.168.1.2",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s?#@]+$/i,
        get patternMsg() {
          return t("monitorTypes.f.dnsfilter.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.dnsfilter.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.dnsfilter.username");
        },
        kind: "text",
        optional: true,
        showIf: (v) => (v.product ?? "adguard") === "adguard",
        get help() {
          return t("monitorTypes.f.dnsfilter.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.dnsfilter.password");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.dnsfilter.passwordHelp");
        },
      },
      {
        key: "check_lists",
        get label() {
          return t("monitorTypes.f.dnsfilter.checkLists");
        },
        kind: "bool",
        def: "true",
        get help() {
          return t("monitorTypes.f.dnsfilter.checkListsHelp");
        },
      },
      {
        key: "max_list_age_h",
        get label() {
          return t("monitorTypes.f.dnsfilter.maxListAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        showIf: (v) => v.check_lists === "true",
        get help() {
          return t("monitorTypes.f.dnsfilter.maxListAgeHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "kong",
    label: "Kong Gateway",
    badge: "KNG",
    get desc() {
      return t("monitorTypes.types.kong.desc");
    },
    get about() {
      return t("monitorTypes.types.kong.about");
    },
    icon: "server",
    category: "system",
    keywords: "kong gateway api ağ geçidi proxy vekil upstream target hedef admin yönetim status durum database veritabanı ready hazır connections bağlantı",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.kong.url");
        },
        kind: "text",
        placeholder: "http://kong.example.com:8001",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.kong.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.kong.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.kong.token");
        },
        kind: "secret",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.kong.tokenHelp");
        },
      },
      {
        key: "upstreams",
        get label() {
          return t("monitorTypes.f.kong.upstreams");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "service_a,service_b",
        get help() {
          return t("monitorTypes.f.kong.upstreamsHelp");
        },
      },
      {
        key: "max_unhealthy",
        get label() {
          return t("monitorTypes.f.kong.maxUnhealthy");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        showIf: (v) => String(v.upstreams ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.kong.maxUnhealthyHelp");
        },
      },
      {
        key: "max_connections",
        get label() {
          return t("monitorTypes.f.kong.maxConnections");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000000,
        get help() {
          return t("monitorTypes.f.kong.maxConnectionsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "envoy",
    label: "Envoy",
    badge: "ENV",
    get desc() {
      return t("monitorTypes.types.envoy.desc");
    },
    get about() {
      return t("monitorTypes.types.envoy.about");
    },
    icon: "server",
    category: "system",
    keywords: "envoy proxy vekil service mesh istio cluster küme upstream host uç admin yönetim health sağlık outlier load balancer yük dengeleyici",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.envoy.url");
        },
        kind: "text",
        placeholder: "http://envoy.example.com:2019",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.envoy.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.envoy.urlHelp");
        },
      },
      {
        key: "clusters",
        get label() {
          return t("monitorTypes.f.envoy.clusters");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "service_a,service_b",
        get help() {
          return t("monitorTypes.f.envoy.clustersHelp");
        },
      },
      {
        key: "max_unhealthy",
        get label() {
          return t("monitorTypes.f.envoy.maxUnhealthy");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.envoy.maxUnhealthyHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "traefik",
    label: "Traefik",
    badge: "TRF",
    get desc() {
      return t("monitorTypes.types.traefik.desc");
    },
    get about() {
      return t("monitorTypes.types.traefik.about");
    },
    icon: "server",
    category: "system",
    keywords: "traefik proxy vekil ingress router yönlendirici service middleware ping dashboard api overview",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.traefik.url");
        },
        kind: "text",
        placeholder: "http://traefik.example.com:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.traefik.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.traefik.urlHelp");
        },
      },
      {
        key: "mode",
        get label() {
          return t("monitorTypes.f.traefik.mode");
        },
        kind: "select",
        def: "api",
        wide: true,
        options: [
          opt("api", "monitorTypes.f.traefik.modeApi"),
          opt("api_ping", "monitorTypes.f.traefik.modeApiPing"),
          opt("ping", "monitorTypes.f.traefik.modePing"),
        ],
        get help() {
          return t("monitorTypes.f.traefik.modeHelp");
        },
      },
      {
        key: "max_errors",
        get label() {
          return t("monitorTypes.f.traefik.maxErrors");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        showIf: (v) => (v.mode ?? "api") !== "ping",
        get help() {
          return t("monitorTypes.f.traefik.maxErrorsHelp");
        },
      },
      {
        key: "count_warnings",
        get label() {
          return t("monitorTypes.f.traefik.countWarnings");
        },
        kind: "bool",
        showIf: (v) => (v.mode ?? "api") !== "ping",
        get help() {
          return t("monitorTypes.f.traefik.countWarningsHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.traefik.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.traefik.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.traefik.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "powerdns",
    label: "PowerDNS",
    badge: "PDNS",
    get desc() {
      return t("monitorTypes.types.powerdns.desc");
    },
    get about() {
      return t("monitorTypes.types.powerdns.about");
    },
    icon: "server",
    category: "system",
    keywords: "powerdns pdns dns authoritative recursor servfail latency gecikme statistics istatistik api",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.powerdns.url");
        },
        kind: "text",
        placeholder: "http://ns1.example.com:8081",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.powerdns.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.powerdns.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.powerdns.apiKey");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.powerdns.apiKeyHelp");
        },
      },
      {
        key: "server_id",
        get label() {
          return t("monitorTypes.f.powerdns.serverId");
        },
        kind: "text",
        placeholder: "localhost",
        optional: true,
        get help() {
          return t("monitorTypes.f.powerdns.serverIdHelp");
        },
      },
      {
        key: "max_servfail_pct",
        get label() {
          return t("monitorTypes.f.powerdns.maxServfail");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.powerdns.maxServfailHelp");
        },
      },
      {
        key: "max_latency_ms",
        get label() {
          return t("monitorTypes.f.powerdns.maxLatency");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 60000,
        get help() {
          return t("monitorTypes.f.powerdns.maxLatencyHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "cockroach",
    label: "CockroachDB",
    badge: "CRDB",
    get desc() {
      return t("monitorTypes.types.cockroach.desc");
    },
    get about() {
      return t("monitorTypes.types.cockroach.about");
    },
    icon: "database",
    category: "database",
    keywords: "cockroach cockroachdb crdb distributed sql dağıtık node düğüm liveness canlılık dead ölü draining",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.cockroach.url");
        },
        kind: "text",
        placeholder: "https://crdb1.example.com:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.cockroach.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.cockroach.urlHelp");
        },
      },
      {
        key: "check_nodes",
        get label() {
          return t("monitorTypes.f.cockroach.checkNodes");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.cockroach.checkNodesHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("common.username");
        },
        kind: "text",
        optional: true,
        showIf: (v) => !!v.check_nodes,
        get help() {
          return t("monitorTypes.f.cockroach.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("common.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => !!v.check_nodes && String(v.username ?? "").trim() !== "",
      },
      {
        key: "max_dead",
        get label() {
          return t("monitorTypes.f.cockroach.maxDead");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        showIf: (v) => !!v.check_nodes,
        get help() {
          return t("monitorTypes.f.cockroach.maxDeadHelp");
        },
      },
      {
        key: "count_draining",
        get label() {
          return t("monitorTypes.f.cockroach.countDraining");
        },
        kind: "bool",
        showIf: (v) => !!v.check_nodes,
        get help() {
          return t("monitorTypes.f.cockroach.countDrainingHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "patroni",
    label: "Patroni",
    badge: "PTR",
    get desc() {
      return t("monitorTypes.types.patroni.desc");
    },
    get about() {
      return t("monitorTypes.types.patroni.about");
    },
    icon: "database",
    category: "database",
    keywords: "patroni postgresql postgres ha high availability yüksek erişilebilirlik leader lider replica replika lag gecikme failover",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.patroni.url");
        },
        kind: "text",
        placeholder: "http://pg1.example.com:8008",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.patroni.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.patroni.urlHelp");
        },
      },
      {
        key: "max_unhealthy",
        get label() {
          return t("monitorTypes.f.patroni.maxUnhealthy");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.patroni.maxUnhealthyHelp");
        },
      },
      {
        key: "min_members",
        get label() {
          return t("monitorTypes.f.patroni.minMembers");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.patroni.minMembersHelp");
        },
      },
      {
        key: "max_lag_mb",
        get label() {
          return t("monitorTypes.f.patroni.maxLag");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000,
        get help() {
          return t("monitorTypes.f.patroni.maxLagHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.patroni.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.patroni.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.patroni.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "s3",
    label: "S3",
    badge: "S3",
    get desc() {
      return t("monitorTypes.types.s3.desc");
    },
    get about() {
      return t("monitorTypes.types.s3.about");
    },
    icon: "archive",
    category: "system",
    keywords: "s3 yedek backup tazelik freshness r2 minio b2 wasabi bucket kova nesne object storage depo",
    fields: [
      {
        key: "endpoint",
        get label() {
          return t("monitorTypes.f.s3.endpoint");
        },
        kind: "text",
        placeholder: "https://s3.eu-central-1.amazonaws.com",
        required: true,
        wide: true,
        mono: true,
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.s3.endpointMsg");
        },
        get help() {
          return t("monitorTypes.f.s3.endpointHelp");
        },
      },
      {
        key: "bucket",
        get label() {
          return t("monitorTypes.f.s3.bucket");
        },
        kind: "text",
        placeholder: "yedekler",
        required: true,
        mono: true,
        suggestName: true,
      },
      {
        key: "prefix",
        get label() {
          return t("monitorTypes.f.s3.prefix");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "veritabani/",
        get help() {
          return t("monitorTypes.f.s3.prefixHelp");
        },
      },
      {
        key: "region",
        get label() {
          return t("monitorTypes.f.s3.region");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "us-east-1",
        get help() {
          return t("monitorTypes.f.s3.regionHelp");
        },
      },
      {
        key: "access_key",
        get label() {
          return t("monitorTypes.f.s3.accessKey");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.s3.accessKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.s3.secretKey");
        },
        kind: "secret",
        optional: true,
      },
      {
        key: "max_age_h",
        get label() {
          return t("monitorTypes.f.s3.maxAge");
        },
        kind: "number",
        def: 26,
        min: 1,
        max: 8760,
        pattern: /^\d{1,4}$/,
        get help() {
          return t("monitorTypes.f.s3.maxAgeHelp");
        },
      },
      {
        key: "min_size_kb",
        get label() {
          return t("monitorTypes.f.s3.minSize");
        },
        kind: "number",
        def: 0,
        min: 0,
        pattern: /^\d{1,10}$/,
        get help() {
          return t("monitorTypes.f.s3.minSizeHelp");
        },
      },
      {
        key: "path_style",
        get label() {
          return t("monitorTypes.f.s3.pathStyle");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.s3.pathStyleHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.endpoint ?? "")) }),
    ],
  },
  {
    key: "haproxy",
    label: "HAProxy",
    badge: "HAP",
    get desc() {
      return t("monitorTypes.types.haproxy.desc");
    },
    get about() {
      return t("monitorTypes.types.haproxy.about");
    },
    icon: "layers",
    category: "web",
    keywords: "haproxy yük dengeleyici load balancer backend arka uç stats csv",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.haproxy.url");
        },
        kind: "text",
        placeholder: "http://lb.example.com:8404/stats",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s?#@]+$/i,
        get patternMsg() {
          return t("monitorTypes.f.haproxy.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.haproxy.urlHelp");
        },
      },
      username({ optional: true }),
      password({ optional: true }),
      {
        key: "backends",
        get label() {
          return t("monitorTypes.f.haproxy.backends");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "web,api",
        get help() {
          return t("monitorTypes.f.haproxy.backendsHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.haproxy.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        pattern: /^\d{1,4}$/,
        get help() {
          return t("monitorTypes.f.haproxy.maxDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "proxmox",
    label: "Proxmox VE",
    badge: "PVE",
    get desc() {
      return t("monitorTypes.types.proxmox.desc");
    },
    get about() {
      return t("monitorTypes.types.proxmox.about");
    },
    icon: "server",
    category: "system",
    keywords: "proxmox pve sanallaştırma virtualization hypervisor vm lxc ct düğüm node depolama storage",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.proxmox.url");
        },
        kind: "text",
        placeholder: "https://pve.example.com:8006",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.proxmox.urlMsg");
        },
      },
      {
        key: "token_id",
        get label() {
          return t("monitorTypes.f.proxmox.tokenId");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "bekci@pve!izle",
        pattern: /^[^\s!@]+@[A-Za-z0-9._-]+![A-Za-z][A-Za-z0-9._-]*$/,
        get patternMsg() {
          return t("monitorTypes.f.proxmox.tokenIdMsg");
        },
        get help() {
          return t("monitorTypes.f.proxmox.tokenIdHelp");
        },
      },
      {
        key: "token_secret",
        get label() {
          return t("monitorTypes.f.proxmox.tokenSecret");
        },
        kind: "secret",
        required: true,
        mono: true,
      },
      {
        key: "nodes",
        get label() {
          return t("monitorTypes.f.proxmox.nodes");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "pve1,pve2",
        get help() {
          return t("monitorTypes.f.proxmox.nodesHelp");
        },
      },
      {
        key: "vmids",
        get label() {
          return t("monitorTypes.f.proxmox.vmids");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "100,101,205",
        pattern: /^[\d,\s]*$/,
        get help() {
          return t("monitorTypes.f.proxmox.vmidsHelp");
        },
      },
      {
        key: "max_storage_pct",
        get label() {
          return t("monitorTypes.f.proxmox.maxStorage");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        pattern: /^\d{1,3}$/,
        get help() {
          return t("monitorTypes.f.proxmox.maxStorageHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "kafka",
    label: "Kafka",
    badge: "KAFKA",
    get desc() {
      return t("monitorTypes.types.kafka.desc");
    },
    get about() {
      return t("monitorTypes.types.kafka.about");
    },
    icon: "layers",
    category: "network",
    keywords: "kafka redpanda broker topic konu partition bolum stream",
    fields: [
      {
        key: "brokers",
        get label() {
          return t("monitorTypes.f.kafka.brokers");
        },
        kind: "text",
        placeholder: "kafka1:9092, kafka2:9092",
        required: true,
        mono: true,
        suggestName: true,
        get help() {
          return t("monitorTypes.f.kafka.brokersHelp");
        },
      },
      {
        key: "topic",
        get label() {
          return t("monitorTypes.f.kafka.topic");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.kafka.topicHelp");
        },
      },
      {
        key: "tls",
        get label() {
          return t("monitorTypes.f.kafka.tls");
        },
        kind: "bool",
      },
      ignoreTls({ showIf: (v) => !!v.tls && String(v.tls) !== "false" }),
      {
        key: "sasl",
        get label() {
          return t("monitorTypes.f.kafka.sasl");
        },
        kind: "select",
        def: "",
        options: [
          {
            v: "",
            get l() {
              return t("monitorTypes.f.kafka.saslNone");
            },
          },
          { v: "plain", l: "SASL/PLAIN" },
          { v: "scram-sha-256", l: "SCRAM-SHA-256" },
          { v: "scram-sha-512", l: "SCRAM-SHA-512" },
        ],
      },
      {
        key: "produce",
        get label() {
          return t("monitorTypes.f.kafka.produce");
        },
        get help() {
          return t("monitorTypes.f.kafka.produceHelp");
        },
        kind: "bool",
        showIf: (v) => !!String(v.topic ?? "").trim(),
      },
      {
        key: "group",
        get label() {
          return t("monitorTypes.f.kafka.group");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "siparis-isleyici",
        get help() {
          return t("monitorTypes.f.kafka.groupHelp");
        },
        showIf: (v) => !!String(v.topic ?? "").trim(),
      },
      {
        key: "max_lag",
        get label() {
          return t("monitorTypes.f.kafka.maxLag");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000000000000,
        pattern: /^\d{1,16}$/,
        get patternMsg() {
          return t("monitorTypes.f.kafka.maxLagMsg");
        },
        get help() {
          return t("monitorTypes.f.kafka.maxLagHelp");
        },
        showIf: (v) => !!String(v.topic ?? "").trim() && !!String(v.group ?? "").trim(),
      },
      username({ required: true, showIf: (v) => !!v.sasl }),
      { ...password(), showIf: (v) => !!v.sasl },
    ],
  },
  {
    key: "mqtt",
    label: "MQTT",
    badge: "MQTT",
    get desc() {
      return t("monitorTypes.types.mqtt.desc");
    },
    get about() {
      return t("monitorTypes.types.mqtt.about");
    },
    icon: "rss",
    category: "network",
    keywords: "mosquitto iot broker",
    fields: [
      {
        key: "broker_url",
        get label() {
          return t("monitorTypes.f.mqtt.broker");
        },
        kind: "text",
        get placeholder() {
          return t("monitorTypes.ph.mqttBroker");
        },
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        // Sunucu yalnızca bu şemaları kabul eder (mqtt:// ve mqtts:// değil); adreste sunucu adı olmalı.
        pattern: /^(tcp|ssl|tls|ws|wss):\/\/[^\s/?#]+\S*$/i,
        get patternMsg() {
          return t("monitorTypes.f.mqtt.brokerMsg");
        },
        get help() {
          return t("monitorTypes.f.mqtt.brokerHelp");
        },
      },
      username({ optional: true }),
      password({ optional: true }),
      {
        key: "topic",
        get label() {
          return t("monitorTypes.f.mqtt.topic");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        get placeholder() {
          return t("monitorTypes.ph.mqttTopic");
        },
        advanced: true,
        get section() {
          return t("monitorTypes.f.mqtt.section");
        },
        get sectionHelp() {
          return t("monitorTypes.f.mqtt.sectionHelp");
        },
      },
      {
        key: "keyword",
        get label() {
          return t("monitorTypes.f.expectedKeyword");
        },
        kind: "text",
        optional: true,
        wide: true,
        advanced: true,
        showIf: hasTopic,
        get help() {
          return t("monitorTypes.f.mqtt.keywordHelp");
        },
      },
      {
        key: "json_path",
        get label() {
          return t("monitorTypes.f.mqtt.jsonPath");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "data.status",
        advanced: true,
        showIf: hasTopic,
      },
      {
        key: "json_op",
        get label() {
          return t("monitorTypes.f.mqtt.compare");
        },
        kind: "select",
        def: "==",
        options: cmpOps(),
        advanced: true,
        showIf: (v) => hasTopic(v) && !!v.json_path?.trim(),
      },
      {
        key: "json_expected",
        get label() {
          return t("monitorTypes.f.expectedValue");
        },
        kind: "text",
        optional: true,
        advanced: true,
        showIf: (v) => hasTopic(v) && !!v.json_path?.trim(),
      },
      ignoreTls(),
    ],
  },
  {
    key: "snmp",
    label: "SNMP",
    badge: "SNMP",
    get desc() {
      return t("monitorTypes.types.snmp.desc");
    },
    get about() {
      return t("monitorTypes.types.snmp.about");
    },
    icon: "router",
    category: "network",
    keywords: "switch router oid mib",
    fields: [
      host(() => "10.0.0.1"),
      port(161),
      {
        key: "version",
        get label() {
          return t("monitorTypes.f.snmp.version");
        },
        kind: "select",
        def: "v2c",
        options: [
          { v: "v1", l: "v1" },
          { v: "v2c", l: "v2c" },
          opt("v3", "monitorTypes.f.snmp.v3"),
        ],
      },
      {
        key: "community",
        label: "Community",
        kind: "secret",
        placeholder: "public",
        get help() {
          return t("monitorTypes.f.snmp.communityHelp");
        },
        showIf: (v) => !isV3(v),
      },
      {
        key: "oid",
        label: "OID",
        kind: "text",
        placeholder: "1.3.6.1.2.1.1.3.0",
        required: true,
        mono: true,
        pattern: /^\.?\d+(\.\d+)+$/,
        get patternMsg() {
          return t("monitorTypes.f.snmp.oidMsg");
        },
        wide: true,
      },
      username({
        required: true,
        showIf: isV3,
        section: "monitorTypes.f.snmp.v3Section",
      }),
      {
        key: "auth_protocol",
        get label() {
          return t("monitorTypes.f.snmp.authProtocol");
        },
        kind: "select",
        def: "none",
        showIf: isV3,
        options: [
          {
            v: "none",
            get l() {
              return `${t("common.none")} (noAuthNoPriv)`;
            },
          },
          { v: "md5", l: "MD5" },
          { v: "sha", l: "SHA" },
          { v: "sha224", l: "SHA-224" },
          { v: "sha256", l: "SHA-256" },
          { v: "sha384", l: "SHA-384" },
          { v: "sha512", l: "SHA-512" },
        ],
      },
      {
        key: "auth_password",
        get label() {
          return t("monitorTypes.f.snmp.authPassword");
        },
        kind: "secret",
        required: true,
        showIf: (v) => isV3(v) && v.auth_protocol !== "none",
      },
      {
        key: "priv_protocol",
        get label() {
          return t("monitorTypes.f.snmp.privProtocol");
        },
        kind: "select",
        def: "none",
        showIf: (v) => isV3(v) && v.auth_protocol !== "none",
        options: [
          {
            v: "none",
            get l() {
              return `${t("common.none")} (authNoPriv)`;
            },
          },
          { v: "des", l: "DES" },
          { v: "aes", l: "AES-128" },
          { v: "aes192", l: "AES-192" },
          { v: "aes256", l: "AES-256" },
        ],
      },
      {
        key: "priv_password",
        get label() {
          return t("monitorTypes.f.snmp.privPassword");
        },
        kind: "secret",
        required: true,
        showIf: (v) =>
          isV3(v) && v.auth_protocol !== "none" && v.priv_protocol !== "none",
      },
      {
        key: "condition",
        get label() {
          return t("monitorTypes.f.snmp.condition");
        },
        kind: "select",
        def: "",
        advanced: true,
        get section() {
          return t("monitorTypes.f.snmp.valueSection");
        },
        get sectionHelp() {
          return t("monitorTypes.f.snmp.valueSectionHelp");
        },
        options: [
          opt("", "monitorTypes.f.snmp.condNone"),
          ...cmpOps().filter((o) => o.v !== "contains"),
          opt("contains", "monitorTypes.ops.contains"),
        ],
      },
      {
        key: "expected",
        get label() {
          return t("monitorTypes.f.expectedValue");
        },
        kind: "text",
        required: true,
        advanced: true,
        showIf: (v) => !!v.condition,
      },
    ],
  },

  // Veritabanı
  {
    key: "mysql",
    label: "MySQL / MariaDB",
    badge: "MYSQL",
    get desc() {
      return t("monitorTypes.types.sql.desc");
    },
    icon: "database",
    category: "database",
    keywords: "mariadb sql replica replikasyon galera wsrep percona xtradb küme cluster",
    fields: [
      ...sqlFields(3306, {
        key: "tls",
        label: "TLS",
        kind: "select",
        def: "false",
        advanced: true,
        options: [
          opt("false", "common.off"),
          opt("true", "monitorTypes.f.mysql.tlsTrue"),
          opt("skip-verify", "monitorTypes.f.mysql.tlsSkip"),
        ],
      }),
      {
        key: "replica_check",
        get label() {
          return t("monitorTypes.f.mysql.replicaCheck");
        },
        kind: "bool",
        advanced: true,
        get help() {
          return t("monitorTypes.f.mysql.replicaCheckHelp");
        },
      },
      {
        key: "replica_max_lag_sec",
        get label() {
          return t("monitorTypes.f.mysql.replicaLag");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 86400,
        pattern: /^\d{1,5}$/,
        get patternMsg() {
          return t("monitorTypes.f.mysql.replicaLagMsg");
        },
        advanced: true,
        get help() {
          return t("monitorTypes.f.mysql.replicaLagHelp");
        },
      },
      {
        key: "galera_check",
        get label() {
          return t("monitorTypes.f.mysql.galeraCheck");
        },
        kind: "bool",
        advanced: true,
        get help() {
          return t("monitorTypes.f.mysql.galeraCheckHelp");
        },
      },
      {
        key: "galera_min_size",
        get label() {
          return t("monitorTypes.f.mysql.galeraMin");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        pattern: /^\d{1,3}$/,
        get patternMsg() {
          return t("monitorTypes.f.mysql.galeraMinMsg");
        },
        advanced: true,
        get help() {
          return t("monitorTypes.f.mysql.galeraMinHelp");
        },
      },
    ],
  },
  {
    key: "postgres",
    label: "PostgreSQL",
    badge: "POSTGRES",
    get desc() {
      return t("monitorTypes.types.sql.desc");
    },
    icon: "elephant",
    category: "database",
    keywords: "postgresql psql sql replica replikasyon",
    fields: [
      ...sqlFields(5432, {
        key: "sslmode",
        get label() {
          return t("monitorTypes.f.postgres.sslmode");
        },
        kind: "select",
        def: "prefer",
        advanced: true,
        get help() {
          return t("monitorTypes.f.postgres.sslmodeHelp");
        },
        options: [
          { v: "prefer", l: "prefer" },
          { v: "disable", l: "disable" },
          { v: "require", l: "require" },
          { v: "verify-full", l: "verify-full" },
        ],
      }),
      {
        key: "replica_max_lag_sec",
        get label() {
          return t("monitorTypes.f.postgres.replicaLag");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 86400,
        pattern: /^\d{1,5}$/,
        get patternMsg() {
          return t("monitorTypes.f.postgres.replicaLagMsg");
        },
        advanced: true,
        get help() {
          return t("monitorTypes.f.postgres.replicaLagHelp");
        },
      },
      {
        key: "primary_min_replicas",
        get label() {
          return t("monitorTypes.f.postgres.minReplicas");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        pattern: /^\d{1,3}$/,
        get patternMsg() {
          return t("monitorTypes.f.postgres.minReplicasMsg");
        },
        advanced: true,
        get help() {
          return t("monitorTypes.f.postgres.minReplicasHelp");
        },
      },
      {
        key: "max_conn_pct",
        get label() {
          return t("monitorTypes.f.postgres.maxConnPct");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        pattern: /^\d{1,3}$/,
        get patternMsg() {
          return t("monitorTypes.f.postgres.maxConnPctMsg");
        },
        advanced: true,
        get help() {
          return t("monitorTypes.f.postgres.maxConnPctHelp");
        },
      },
      {
        key: "max_xact_sec",
        get label() {
          return t("monitorTypes.f.postgres.maxXact");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 86400,
        pattern: /^\d{1,5}$/,
        get patternMsg() {
          return t("monitorTypes.f.postgres.replicaLagMsg");
        },
        advanced: true,
        get help() {
          return t("monitorTypes.f.postgres.maxXactHelp");
        },
      },
      {
        key: "max_xid_age_pct",
        get label() {
          return t("monitorTypes.f.postgres.maxXidAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        pattern: /^\d{1,3}$/,
        get patternMsg() {
          return t("monitorTypes.f.postgres.maxConnPctMsg");
        },
        advanced: true,
        get help() {
          return t("monitorTypes.f.postgres.maxXidAgeHelp");
        },
      },
    ],
  },
  {
    key: "proxysql",
    label: "ProxySQL",
    badge: "PXS",
    get desc() {
      return t("monitorTypes.types.proxysql.desc");
    },
    get about() {
      return t("monitorTypes.types.proxysql.about");
    },
    icon: "database",
    category: "database",
    keywords: "proxysql mysql mariadb proxy vekil hostgroup backend arka uç shunned connection pool havuz",
    fields: [
      host(),
      port(6032),
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.proxysql.username");
        },
        kind: "text",
        required: true,
        placeholder: "bekci",
        get help() {
          return t("monitorTypes.f.proxysql.usernameHelp");
        },
      },
      password(),
      {
        key: "hostgroups",
        get label() {
          return t("monitorTypes.f.proxysql.hostgroups");
        },
        kind: "text",
        optional: true,
        mono: true,
        wide: true,
        placeholder: "10,20",
        get help() {
          return t("monitorTypes.f.proxysql.hostgroupsHelp");
        },
      },
      {
        key: "max_unhealthy",
        get label() {
          return t("monitorTypes.f.proxysql.maxUnhealthy");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.proxysql.maxUnhealthyHelp");
        },
      },
      {
        key: "count_offline_soft",
        get label() {
          return t("monitorTypes.f.proxysql.offlineSoft");
        },
        kind: "bool",
        advanced: true,
        get help() {
          return t("monitorTypes.f.proxysql.offlineSoftHelp");
        },
      },
    ],
  },
  {
    key: "pgbouncer",
    label: "PgBouncer",
    badge: "PGB",
    get desc() {
      return t("monitorTypes.types.pgbouncer.desc");
    },
    get about() {
      return t("monitorTypes.types.pgbouncer.about");
    },
    icon: "elephant",
    category: "database",
    keywords: "pgbouncer postgresql postgres pool havuz bağlantı havuzu connection pooler show pools cl_waiting maxwait",
    fields: [
      host(),
      port(6432),
      username({ required: true, placeholder: "monitorTypes.ph.pgbUser" }),
      password(),
      {
        key: "pools",
        get label() {
          return t("monitorTypes.f.pgbouncer.pools");
        },
        kind: "text",
        optional: true,
        mono: true,
        wide: true,
        placeholder: "app,web",
        get help() {
          return t("monitorTypes.f.pgbouncer.poolsHelp");
        },
      },
      {
        key: "max_waiting",
        get label() {
          return t("monitorTypes.f.pgbouncer.maxWaiting");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.pgbouncer.maxWaitingHelp");
        },
      },
      {
        key: "max_wait_sec",
        get label() {
          return t("monitorTypes.f.pgbouncer.maxWait");
        },
        kind: "number",
        def: 5,
        min: 0,
        max: 86400,
        get help() {
          return t("monitorTypes.f.pgbouncer.maxWaitHelp");
        },
      },
      {
        key: "sslmode",
        get label() {
          return t("monitorTypes.f.postgres.sslmode");
        },
        kind: "select",
        def: "prefer",
        advanced: true,
        get help() {
          return t("monitorTypes.f.postgres.sslmodeHelp");
        },
        options: [
          { v: "prefer", l: "prefer" },
          { v: "disable", l: "disable" },
          { v: "require", l: "require" },
          { v: "verify-full", l: "verify-full" },
        ],
      },
    ],
  },
  {
    key: "maxscale",
    label: "MariaDB MaxScale",
    badge: "MXS",
    get desc() {
      return t("monitorTypes.types.maxscale.desc");
    },
    get about() {
      return t("monitorTypes.types.maxscale.about");
    },
    icon: "database",
    category: "database",
    keywords: "maxscale mariadb mysql proxy vekil router yönlendirici master slave galera rest 8989",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.maxscale.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8989",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.maxscale.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.maxscale.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.maxscale.username");
        },
        kind: "text",
        def: "admin",
        optional: true,
        get help() {
          return t("monitorTypes.f.maxscale.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.maxscale.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.maxscale.passwordHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.maxscale.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.maxscale.maxDownHelp");
        },
      },
      {
        key: "servers",
        get label() {
          return t("monitorTypes.f.maxscale.servers");
        },
        kind: "text",
        optional: true,
        advanced: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.maxscale.serversHelp");
        },
      },
      {
        key: "master_optional",
        get label() {
          return t("monitorTypes.f.maxscale.masterOptional");
        },
        kind: "bool",
        advanced: true,
        get help() {
          return t("monitorTypes.f.maxscale.masterOptionalHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "yugabyte",
    label: "YugabyteDB",
    badge: "YB",
    get desc() {
      return t("monitorTypes.types.yugabyte.desc");
    },
    get about() {
      return t("monitorTypes.types.yugabyte.about");
    },
    icon: "database",
    category: "database",
    keywords: "yugabyte yugabytedb yb-master tablet ysql ycql distributed sql dağıtık veritabanı 7000",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.yugabyte.url");
        },
        kind: "text",
        placeholder: "http://127.0.0.1:7000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.yugabyte.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.yugabyte.urlHelp");
        },
      },
      {
        key: "max_dead",
        get label() {
          return t("monitorTypes.f.yugabyte.maxDead");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.yugabyte.maxDeadHelp");
        },
      },
      {
        key: "max_under_replicated",
        get label() {
          return t("monitorTypes.f.yugabyte.maxUnder");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000,
        get help() {
          return t("monitorTypes.f.yugabyte.maxUnderHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "ollama",
    label: "Ollama",
    badge: "OL",
    get desc() {
      return t("monitorTypes.types.ollama.desc");
    },
    get about() {
      return t("monitorTypes.types.ollama.about");
    },
    icon: "server",
    category: "system",
    keywords: "ollama llm yapay zeka ai model gguf llama qwen yerel local 11434",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.ollama.url");
        },
        kind: "text",
        placeholder: "http://127.0.0.1:11434",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.ollama.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.ollama.urlHelp");
        },
      },
      {
        key: "models",
        get label() {
          return t("monitorTypes.f.ollama.models");
        },
        kind: "text",
        placeholder: "llama3.2, qwen2.5-coder:7b",
        optional: true,
        wide: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.ollama.modelsHelp");
        },
      },
      {
        key: "require_loaded",
        get label() {
          return t("monitorTypes.f.ollama.requireLoaded");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.ollama.requireLoadedHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.ollama.token");
        },
        kind: "secret",
        optional: true,
        advanced: true,
        get help() {
          return t("monitorTypes.f.ollama.tokenHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "vllm",
    label: "vLLM",
    badge: "VLLM",
    get desc() {
      return t("monitorTypes.types.vllm.desc");
    },
    get about() {
      return t("monitorTypes.types.vllm.about");
    },
    icon: "server",
    category: "system",
    keywords: "vllm llm yapay zeka ai model openai inference çıkarım gpu kuyruk queue 8000",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.vllm.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.vllm.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.vllm.urlHelp");
        },
      },
      {
        key: "model",
        get label() {
          return t("monitorTypes.f.vllm.model");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.vllm.modelHelp");
        },
      },
      {
        key: "max_waiting",
        get label() {
          return t("monitorTypes.f.vllm.maxWaiting");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.vllm.maxWaitingHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.vllm.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.vllm.tokenHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "triton",
    label: "NVIDIA Triton",
    badge: "TRT",
    get desc() {
      return t("monitorTypes.types.triton.desc");
    },
    get about() {
      return t("monitorTypes.types.triton.about");
    },
    icon: "server",
    category: "system",
    keywords: "triton nvidia tritonserver inference çıkarım llm yapay zeka ai model gpu kserve tensorrt onnx 8000",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.triton.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.triton.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.triton.urlHelp");
        },
      },
      {
        key: "model",
        get label() {
          return t("monitorTypes.f.triton.model");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.triton.modelHelp");
        },
      },
      {
        key: "version",
        get label() {
          return t("monitorTypes.f.triton.version");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "1",
        pattern: /^[0-9]{1,9}$/,
        get help() {
          return t("monitorTypes.f.triton.versionHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.triton.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.triton.tokenHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "litellm",
    label: "LiteLLM",
    badge: "LLM",
    get desc() {
      return t("monitorTypes.types.litellm.desc");
    },
    get about() {
      return t("monitorTypes.types.litellm.about");
    },
    icon: "server",
    category: "system",
    keywords: "litellm llm proxy gateway vekil yapay zeka ai openai model router 4000",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.litellm.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:4000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.litellm.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.litellm.urlHelp");
        },
      },
      {
        key: "require_db",
        get label() {
          return t("monitorTypes.f.litellm.requireDb");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.litellm.requireDbHelp");
        },
      },
      {
        key: "check_models",
        get label() {
          return t("monitorTypes.f.litellm.checkModels");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.litellm.checkModelsHelp");
        },
      },
      {
        key: "max_unhealthy",
        get label() {
          return t("monitorTypes.f.litellm.maxUnhealthy");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        showIf: (v) => v.check_models === "true",
        get help() {
          return t("monitorTypes.f.litellm.maxUnhealthyHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.litellm.token");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => v.check_models === "true",
        get help() {
          return t("monitorTypes.f.litellm.tokenHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "langfuse",
    label: "Langfuse",
    badge: "LF",
    get desc() {
      return t("monitorTypes.types.langfuse.desc");
    },
    get about() {
      return t("monitorTypes.types.langfuse.about");
    },
    icon: "server",
    category: "system",
    keywords: "langfuse llm observability gözlemleme izleme trace yapay zeka ai 3000",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.langfuse.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:3000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.langfuse.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.langfuse.urlHelp");
        },
      },
      {
        key: "require_db",
        get label() {
          return t("monitorTypes.f.langfuse.requireDb");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.langfuse.requireDbHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "openfga",
    label: "OpenFGA",
    badge: "FG",
    get desc() {
      return t("monitorTypes.types.openfga.desc");
    },
    get about() {
      return t("monitorTypes.types.openfga.about");
    },
    icon: "server",
    category: "system",
    keywords: "openfga fga authorization yetkilendirme zanzibar rebac 8080",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.openfga.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.openfga.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.openfga.urlHelp");
        },
      },
      {
        key: "store_id",
        get label() {
          return t("monitorTypes.f.openfga.store");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "01HVMMBCMGZNT3SED4Z17ECXCA",
        pattern: /^[0-9A-Za-z]{1,64}$/,
        get patternMsg() {
          return t("monitorTypes.f.openfga.storeMsg");
        },
        get help() {
          return t("monitorTypes.f.openfga.storeHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.openfga.token");
        },
        kind: "secret",
        optional: true,
        mono: true,
        showIf: (v) => String(v.store_id ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.openfga.tokenHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "hasura",
    label: "Hasura",
    badge: "HS",
    get desc() {
      return t("monitorTypes.types.hasura.desc");
    },
    get about() {
      return t("monitorTypes.types.hasura.about");
    },
    icon: "server",
    category: "system",
    keywords: "hasura graphql engine metadata meta veri 8080",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.hasura.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.hasura.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.hasura.urlHelp");
        },
      },
      {
        key: "strict",
        get label() {
          return t("monitorTypes.f.hasura.strict");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.hasura.strictHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "paperless",
    label: "Paperless-ngx",
    badge: "PL",
    get desc() {
      return t("monitorTypes.types.paperless.desc");
    },
    get about() {
      return t("monitorTypes.types.paperless.about");
    },
    icon: "server",
    category: "system",
    keywords: "paperless ngx document management belge arşiv 8000",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.paperless.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.paperless.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.paperless.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.paperless.token");
        },
        kind: "secret",
        required: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.paperless.tokenHelp");
        },
      },
      {
        key: "warn_down",
        get label() {
          return t("monitorTypes.f.paperless.warnDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.paperless.warnDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "supabase",
    label: "Supabase",
    badge: "SB",
    get desc() {
      return t("monitorTypes.types.supabase.desc");
    },
    get about() {
      return t("monitorTypes.types.supabase.about");
    },
    icon: "server",
    category: "system",
    keywords: "supabase postgrest gotrue storage kong baas 8000",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.supabase.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.supabase.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.supabase.urlHelp");
        },
      },
      {
        key: "anon_key",
        get label() {
          return t("monitorTypes.f.supabase.anonKey");
        },
        kind: "secret",
        required: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.supabase.anonKeyHelp");
        },
      },
      {
        key: "components",
        get label() {
          return t("monitorTypes.f.supabase.components");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "auth,rest,storage",
        get help() {
          return t("monitorTypes.f.supabase.componentsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "listmonk",
    label: "Listmonk",
    badge: "LM",
    get desc() {
      return t("monitorTypes.types.listmonk.desc");
    },
    get about() {
      return t("monitorTypes.types.listmonk.about");
    },
    icon: "server",
    category: "system",
    keywords: "listmonk newsletter bülten mailing liste e-posta kampanya 9000",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.listmonk.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:9000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.listmonk.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.listmonk.urlHelp");
        },
      },
      {
        key: "api_user",
        get label() {
          return t("monitorTypes.f.listmonk.apiUser");
        },
        kind: "text",
        optional: true,
        mono: true,
        pattern: /^[^:\s]{1,256}$/,
        get patternMsg() {
          return t("monitorTypes.f.listmonk.apiUserMsg");
        },
        get help() {
          return t("monitorTypes.f.listmonk.apiUserHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.listmonk.token");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.api_user ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "bookstack",
    label: "BookStack",
    badge: "BS",
    get desc() {
      return t("monitorTypes.types.bookstack.desc");
    },
    get about() {
      return t("monitorTypes.types.bookstack.about");
    },
    icon: "server",
    category: "system",
    keywords: "bookstack wiki belge dokuman docs",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.bookstack.url");
        },
        kind: "text",
        placeholder: "https://wiki.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.bookstack.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.bookstack.urlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },  {
    key: "openproject",
    label: "OpenProject",
    badge: "OP",
    get desc() {
      return t("monitorTypes.types.openproject.desc");
    },
    get about() {
      return t("monitorTypes.types.openproject.about");
    },
    icon: "server",
    category: "system",
    keywords: "openproject proje yönetimi project management okcomputer",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.openproject.url");
        },
        kind: "text",
        placeholder: "https://openproject.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.openproject.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.openproject.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.openproject.username");
        },
        kind: "text",
        optional: true,
        mono: true,
        pattern: /^[^:\s]{1,256}$/,
        get patternMsg() {
          return t("monitorTypes.f.openproject.usernameMsg");
        },
        get help() {
          return t("monitorTypes.f.openproject.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.openproject.password");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.openproject.passwordHelp");
        },
      },
      {
        key: "warn_down",
        get label() {
          return t("monitorTypes.f.openproject.warnDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.openproject.warnDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },  {
    key: "plausible",
    label: "Plausible CE",
    badge: "PL",
    get desc() {
      return t("monitorTypes.types.plausible.desc");
    },
    get about() {
      return t("monitorTypes.types.plausible.about");
    },
    icon: "server",
    category: "system",
    keywords: "plausible analitik analytics ziyaretci clickhouse",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.plausible.url");
        },
        kind: "text",
        placeholder: "https://plausible.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.plausible.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.plausible.urlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "routeros",
    label: "MikroTik RouterOS",
    badge: "MT",
    get desc() {
      return t("monitorTypes.types.routeros.desc");
    },
    get about() {
      return t("monitorTypes.types.routeros.about");
    },
    icon: "server",
    category: "network",
    keywords: "mikrotik routeros router yönlendirici rest api cpu bellek memory interface arayüz ether sfp",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.routeros.url");
        },
        kind: "text",
        placeholder: "https://192.168.88.1",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.routeros.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.routeros.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.routeros.username");
        },
        kind: "text",
        required: true,
        mono: true,
        pattern: /^[^:\s]{1,256}$/,
        get patternMsg() {
          return t("monitorTypes.f.routeros.usernameMsg");
        },
        get help() {
          return t("monitorTypes.f.routeros.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.routeros.password");
        },
        kind: "secret",
        optional: true,
      },
      {
        key: "max_cpu",
        get label() {
          return t("monitorTypes.f.routeros.maxCpu");
        },
        kind: "number",
        def: 90,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.routeros.maxCpuHelp");
        },
      },
      {
        key: "min_free_mem_pct",
        get label() {
          return t("monitorTypes.f.routeros.minFreeMem");
        },
        kind: "number",
        def: 10,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.routeros.minFreeMemHelp");
        },
      },
      {
        key: "interfaces",
        get label() {
          return t("monitorTypes.f.routeros.interfaces");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "ether1,sfp-sfpplus*",
        get help() {
          return t("monitorTypes.f.routeros.interfacesHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },  {
    key: "openwrt",
    label: "OpenWrt",
    badge: "OW",
    get desc() {
      return t("monitorTypes.types.openwrt.desc");
    },
    get about() {
      return t("monitorTypes.types.openwrt.about");
    },
    icon: "server",
    category: "network",
    keywords: "openwrt luci ubus rpcd router yönlendirici modem access point wan bellek memory yük load interface arayüz",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.openwrt.url");
        },
        kind: "text",
        placeholder: "https://192.168.1.1",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.openwrt.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.openwrt.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.openwrt.username");
        },
        kind: "text",
        required: true,
        mono: true,
        def: "root",
        pattern: /^\S{1,256}$/,
        get patternMsg() {
          return t("monitorTypes.f.openwrt.usernameMsg");
        },
        get help() {
          return t("monitorTypes.f.openwrt.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.openwrt.password");
        },
        kind: "secret",
        optional: true,
      },
      {
        key: "max_load",
        get label() {
          return t("monitorTypes.f.openwrt.maxLoad");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.openwrt.maxLoadHelp");
        },
      },
      {
        key: "min_free_mem_pct",
        get label() {
          return t("monitorTypes.f.openwrt.minFreeMem");
        },
        kind: "number",
        def: 10,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.openwrt.minFreeMemHelp");
        },
      },
      {
        key: "interfaces",
        get label() {
          return t("monitorTypes.f.openwrt.interfaces");
        },
        kind: "text",
        def: "wan",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "wan, wan6, wg*",
        get help() {
          return t("monitorTypes.f.openwrt.interfacesHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },  {
    key: "vcenter",
    label: "VMware vCenter",
    badge: "VC",
    get desc() {
      return t("monitorTypes.types.vcenter.desc");
    },
    get about() {
      return t("monitorTypes.types.vcenter.about");
    },
    icon: "server",
    category: "system",
    keywords: "vmware vcenter vsphere esxi sanallaştırma virtualization host ana makine hipervizör hypervisor appliance",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.vcenter.url");
        },
        kind: "text",
        placeholder: "https://vcenter.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.vcenter.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.vcenter.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.vcenter.username");
        },
        kind: "text",
        required: true,
        mono: true,
        pattern: /^[^:\s]{1,256}$/,
        get patternMsg() {
          return t("monitorTypes.f.vcenter.usernameMsg");
        },
        get help() {
          return t("monitorTypes.f.vcenter.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.vcenter.password");
        },
        kind: "secret",
        optional: true,
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.vcenter.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.vcenter.maxDownHelp");
        },
      },
      {
        key: "yellow_down",
        get label() {
          return t("monitorTypes.f.vcenter.yellowDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.vcenter.yellowDownHelp");
        },
      },
      {
        key: "hosts",
        get label() {
          return t("monitorTypes.f.vcenter.hosts");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "esx01.example.com,esx-prod*",
        get help() {
          return t("monitorTypes.f.vcenter.hostsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },

  {
    key: "rancher",
    label: "Rancher",
    badge: "RA",
    get desc() {
      return t("monitorTypes.types.rancher.desc");
    },
    get about() {
      return t("monitorTypes.types.rancher.about");
    },
    icon: "server",
    category: "system",
    keywords: "rancher suse kubernetes k8s rke rke2 k3s cluster küme downstream",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.rancher.url");
        },
        kind: "text",
        placeholder: "https://rancher.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.rancher.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.rancher.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.rancher.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.rancher.tokenHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.rancher.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.rancher.maxDownHelp");
        },
      },
      {
        key: "clusters",
        get label() {
          return t("monitorTypes.f.rancher.clusters");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "prod-*,edge01",
        get help() {
          return t("monitorTypes.f.rancher.clustersHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },  {
    key: "truenas",
    label: "TrueNAS",
    badge: "TN",
    get desc() {
      return t("monitorTypes.types.truenas.desc");
    },
    get about() {
      return t("monitorTypes.types.truenas.about");
    },
    icon: "server",
    category: "system",
    keywords: "truenas freenas ixsystems nas zfs pool havuz depolama storage scale core",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.truenas.url");
        },
        kind: "text",
        placeholder: "https://nas.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.truenas.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.truenas.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.truenas.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.truenas.tokenHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.truenas.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.truenas.maxDownHelp");
        },
      },
      {
        key: "max_alerts",
        get label() {
          return t("monitorTypes.f.truenas.maxAlerts");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.truenas.maxAlertsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "opnsense",
    label: "OPNsense",
    badge: "OP",
    get desc() {
      return t("monitorTypes.types.opnsense.desc");
    },
    get about() {
      return t("monitorTypes.types.opnsense.about");
    },
    icon: "server",
    category: "system",
    keywords: "opnsense firewall güvenlik duvarı gateway ağ geçidi wan router yönlendirici firmware",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.opnsense.url");
        },
        kind: "text",
        placeholder: "https://fw.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.opnsense.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.opnsense.urlHelp");
        },
      },
      {
        key: "key",
        get label() {
          return t("monitorTypes.f.opnsense.key");
        },
        kind: "text",
        required: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.opnsense.keyHelp");
        },
      },
      {
        key: "secret",
        get label() {
          return t("monitorTypes.f.opnsense.secret");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.opnsense.secretHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.opnsense.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.opnsense.maxDownHelp");
        },
      },
      {
        key: "gateways",
        get label() {
          return t("monitorTypes.f.opnsense.gateways");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "WAN*,VPN_GW",
        get help() {
          return t("monitorTypes.f.opnsense.gatewaysHelp");
        },
      },
      {
        key: "upgrade_down",
        get label() {
          return t("monitorTypes.f.opnsense.upgradeDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.opnsense.upgradeDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "prtg",
    label: "PRTG",
    badge: "PR",
    get desc() {
      return t("monitorTypes.types.prtg.desc");
    },
    get about() {
      return t("monitorTypes.types.prtg.about");
    },
    icon: "server",
    category: "system",
    keywords: "prtg paessler network monitor sensor sensör ağ izleme down warning",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.prtg.url");
        },
        kind: "text",
        placeholder: "https://prtg.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.prtg.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.prtg.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.prtg.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.prtg.tokenHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.prtg.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.prtg.maxDownHelp");
        },
      },
      {
        key: "warn_down",
        get label() {
          return t("monitorTypes.f.prtg.warnDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.prtg.warnDownHelp");
        },
      },
      {
        key: "devices",
        get label() {
          return t("monitorTypes.f.prtg.devices");
        },
        kind: "text",
        wide: true,
        optional: true,
        mono: true,
        placeholder: "web1, db*",
        get help() {
          return t("monitorTypes.f.prtg.devicesHelp");
        },
      },
      {
        key: "groups",
        get label() {
          return t("monitorTypes.f.prtg.groups");
        },
        kind: "text",
        wide: true,
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.prtg.groupsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "nagiosxi",
    label: "Nagios XI",
    badge: "NX",
    get desc() {
      return t("monitorTypes.types.nagiosxi.desc");
    },
    get about() {
      return t("monitorTypes.types.nagiosxi.about");
    },
    icon: "server",
    category: "system",
    keywords: "nagios xi nagiosxi icinga checkmk host service servis ana makine critical warning",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.nagiosxi.url");
        },
        kind: "text",
        placeholder: "https://nagios.ornek.com/nagiosxi",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.nagiosxi.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.nagiosxi.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.nagiosxi.apiKey");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.nagiosxi.apiKeyHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.nagiosxi.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.nagiosxi.maxDownHelp");
        },
      },
      {
        key: "warn_down",
        get label() {
          return t("monitorTypes.f.nagiosxi.warnDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.nagiosxi.warnDownHelp");
        },
      },
      {
        key: "include_handled",
        get label() {
          return t("monitorTypes.f.nagiosxi.includeHandled");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.nagiosxi.includeHandledHelp");
        },
      },
      {
        key: "hosts",
        get label() {
          return t("monitorTypes.f.nagiosxi.hosts");
        },
        kind: "text",
        wide: true,
        optional: true,
        mono: true,
        placeholder: "web1, db*",
        get help() {
          return t("monitorTypes.f.nagiosxi.hostsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "zabbix",
    label: "Zabbix",
    badge: "ZB",
    get desc() {
      return t("monitorTypes.types.zabbix.desc");
    },
    get about() {
      return t("monitorTypes.types.zabbix.about");
    },
    icon: "server",
    category: "system",
    keywords: "zabbix problem trigger sorun tetikleyici severity önem high disaster",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.zabbix.url");
        },
        kind: "text",
        placeholder: "https://zabbix.ornek.com/zabbix",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.zabbix.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.zabbix.urlHelp");
        },
      },
      {
        key: "api_token",
        get label() {
          return t("monitorTypes.f.zabbix.apiToken");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.zabbix.apiTokenHelp");
        },
      },
      {
        key: "min_severity",
        get label() {
          return t("monitorTypes.f.zabbix.minSeverity");
        },
        kind: "number",
        def: 3,
        min: 0,
        max: 5,
        get help() {
          return t("monitorTypes.f.zabbix.minSeverityHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.zabbix.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.zabbix.maxDownHelp");
        },
      },
      {
        key: "include_handled",
        get label() {
          return t("monitorTypes.f.zabbix.includeHandled");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.zabbix.includeHandledHelp");
        },
      },
      {
        key: "groups",
        get label() {
          return t("monitorTypes.f.zabbix.groups");
        },
        kind: "text",
        wide: true,
        optional: true,
        mono: true,
        placeholder: "Linux servers, Web*",
        get help() {
          return t("monitorTypes.f.zabbix.groupsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "icinga2",
    label: "Icinga 2",
    badge: "I2",
    get desc() {
      return t("monitorTypes.types.icinga2.desc");
    },
    get about() {
      return t("monitorTypes.types.icinga2.about");
    },
    icon: "server",
    category: "system",
    keywords: "icinga icinga2 nagios host service servis ana makine critical warning api 5665",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.icinga2.url");
        },
        kind: "text",
        placeholder: "https://icinga.ornek.com:5665",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.icinga2.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.icinga2.urlHelp");
        },
      },
      username({ required: true }),
      password(),
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.icinga2.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.icinga2.maxDownHelp");
        },
      },
      {
        key: "warn_down",
        get label() {
          return t("monitorTypes.f.icinga2.warnDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.icinga2.warnDownHelp");
        },
      },
      {
        key: "include_handled",
        get label() {
          return t("monitorTypes.f.icinga2.includeHandled");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.icinga2.includeHandledHelp");
        },
      },
      {
        key: "hosts",
        get label() {
          return t("monitorTypes.f.icinga2.hosts");
        },
        kind: "text",
        wide: true,
        optional: true,
        mono: true,
        placeholder: "web1, db*",
        get help() {
          return t("monitorTypes.f.icinga2.hostsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "checkmk",
    label: "Checkmk",
    badge: "CK",
    get desc() {
      return t("monitorTypes.types.checkmk.desc");
    },
    get about() {
      return t("monitorTypes.types.checkmk.about");
    },
    icon: "server",
    category: "system",
    keywords: "checkmk check_mk cmk nagios host service servis ana makine crit warn rest api otomasyon automation",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.checkmk.url");
        },
        kind: "text",
        placeholder: "https://checkmk.ornek.com/mysite",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+\/[^\s/?#]+(\/\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.checkmk.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.checkmk.urlHelp");
        },
      },
      username({ required: true }),
      password(),
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.checkmk.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.checkmk.maxDownHelp");
        },
      },
      {
        key: "warn_down",
        get label() {
          return t("monitorTypes.f.checkmk.warnDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.checkmk.warnDownHelp");
        },
      },
      {
        key: "include_handled",
        get label() {
          return t("monitorTypes.f.checkmk.includeHandled");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.checkmk.includeHandledHelp");
        },
      },
      {
        key: "hosts",
        get label() {
          return t("monitorTypes.f.checkmk.hosts");
        },
        kind: "text",
        wide: true,
        optional: true,
        mono: true,
        placeholder: "web1, db*",
        get help() {
          return t("monitorTypes.f.checkmk.hostsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "openmediavault",
    label: "OpenMediaVault",
    badge: "OMV",
    get desc() {
      return t("monitorTypes.types.openmediavault.desc");
    },
    get about() {
      return t("monitorTypes.types.openmediavault.about");
    },
    icon: "server",
    category: "system",
    keywords: "openmediavault omv nas raid smart disk dosya sistemi filesystem depolama storage",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.openmediavault.url");
        },
        kind: "text",
        placeholder: "https://nas.local",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.openmediavault.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.openmediavault.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.openmediavault.username");
        },
        kind: "text",
        required: true,
        mono: true,
        def: "admin",
        pattern: /^\S{1,256}$/,
        get patternMsg() {
          return t("monitorTypes.f.openmediavault.usernameMsg");
        },
        get help() {
          return t("monitorTypes.f.openmediavault.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.openmediavault.password");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "max_used_pct",
        get label() {
          return t("monitorTypes.f.openmediavault.maxUsedPct");
        },
        kind: "number",
        def: 90,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.openmediavault.maxUsedPctHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },  {
    key: "fortigate",
    label: "FortiGate",
    badge: "FGT",
    get desc() {
      return t("monitorTypes.types.fortigate.desc");
    },
    get about() {
      return t("monitorTypes.types.fortigate.about");
    },
    icon: "server",
    category: "network",
    keywords: "fortigate fortinet fortios firewall güvenlik duvarı ha küme cluster cpu bellek memory utm",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.fortigate.url");
        },
        kind: "text",
        placeholder: "https://fw.example.com:4443",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.fortigate.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.fortigate.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.fortigate.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.fortigate.tokenHelp");
        },
      },
      {
        key: "max_cpu_pct",
        get label() {
          return t("monitorTypes.f.fortigate.maxCpuPct");
        },
        kind: "number",
        def: 90,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.fortigate.maxCpuPctHelp");
        },
      },
      {
        key: "max_mem_pct",
        get label() {
          return t("monitorTypes.f.fortigate.maxMemPct");
        },
        kind: "number",
        def: 90,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.fortigate.maxMemPctHelp");
        },
      },
      {
        key: "min_ha_peers",
        get label() {
          return t("monitorTypes.f.fortigate.minHaPeers");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 16,
        get help() {
          return t("monitorTypes.f.fortigate.minHaPeersHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "artifactory",
    label: "JFrog Artifactory",
    badge: "ART",
    get desc() {
      return t("monitorTypes.types.artifactory.desc");
    },
    get about() {
      return t("monitorTypes.types.artifactory.about");
    },
    icon: "server",
    category: "system",
    keywords: "artifactory jfrog maven npm docker registry depo repository artefakt artifact depolama storage",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.artifactory.url");
        },
        kind: "text",
        placeholder: "https://art.example.com/artifactory",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.artifactory.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.artifactory.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.artifactory.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.artifactory.tokenHelp");
        },
      },
      {
        key: "max_used_pct",
        get label() {
          return t("monitorTypes.f.artifactory.maxUsedPct");
        },
        kind: "number",
        def: 90,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.artifactory.maxUsedPctHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "synology",
    label: "Synology DSM",
    badge: "DSM",
    get desc() {
      return t("monitorTypes.types.synology.desc");
    },
    get about() {
      return t("monitorTypes.types.synology.about");
    },
    icon: "server",
    category: "system",
    keywords: "synology dsm nas raid smart disk birim volume havuz pool depolama storage",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.synology.url");
        },
        kind: "text",
        placeholder: "https://nas.local:5001",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.synology.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.synology.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.synology.username");
        },
        kind: "text",
        required: true,
        mono: true,
                get help() {
          return t("monitorTypes.f.synology.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.synology.password");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "max_used_pct",
        get label() {
          return t("monitorTypes.f.synology.maxUsedPct");
        },
        kind: "number",
        def: 90,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.synology.maxUsedPctHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "unraid",
    label: "Unraid",
    badge: "UR",
    get desc() {
      return t("monitorTypes.types.unraid.desc");
    },
    get about() {
      return t("monitorTypes.types.unraid.about");
    },
    icon: "server",
    category: "system",
    keywords: "unraid nas array dizi disk parity parite depolama storage graphql",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.unraid.url");
        },
        kind: "text",
        placeholder: "https://tower.local",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.unraid.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.unraid.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.unraid.apiKey");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.unraid.apiKeyHelp");
        },
      },
      {
        key: "max_bad",
        get label() {
          return t("monitorTypes.f.unraid.maxBad");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.unraid.maxBadHelp");
        },
      },
      {
        key: "max_temp",
        get label() {
          return t("monitorTypes.f.unraid.maxTemp");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 120,
        get help() {
          return t("monitorTypes.f.unraid.maxTempHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "homeassistant",
    label: "Home Assistant",
    badge: "HA",
    get desc() {
      return t("monitorTypes.types.homeassistant.desc");
    },
    get about() {
      return t("monitorTypes.types.homeassistant.about");
    },
    icon: "server",
    category: "system",
    keywords: "home assistant homeassistant hass akıllı ev smart home entity varlık unavailable kullanılamaz sensor sensör",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.homeassistant.url");
        },
        kind: "text",
        placeholder: "http://homeassistant.local:8123",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.homeassistant.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.homeassistant.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.homeassistant.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.homeassistant.tokenHelp");
        },
      },
      {
        key: "max_unavailable",
        get label() {
          return t("monitorTypes.f.homeassistant.maxUnavailable");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.homeassistant.maxUnavailableHelp");
        },
      },
      {
        key: "include_unknown",
        get label() {
          return t("monitorTypes.f.homeassistant.includeUnknown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.homeassistant.includeUnknownHelp");
        },
      },
      {
        key: "entities",
        get label() {
          return t("monitorTypes.f.homeassistant.entities");
        },
        kind: "text",
        wide: true,
        optional: true,
        mono: true,
        placeholder: "sensor.*, light.salon",
        get help() {
          return t("monitorTypes.f.homeassistant.entitiesHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "unifi",
    label: "UniFi Network",
    badge: "UN",
    get desc() {
      return t("monitorTypes.types.unifi.desc");
    },
    get about() {
      return t("monitorTypes.types.unifi.about");
    },
    icon: "server",
    category: "system",
    keywords: "unifi ubiquiti network ag ağ switch anahtar access point erişim noktası ap gateway udm cloud key wifi",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.unifi.url");
        },
        kind: "text",
        placeholder: "https://192.168.1.1",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.unifi.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.unifi.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.unifi.apiKey");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.unifi.apiKeyHelp");
        },
      },
      {
        key: "max_offline",
        get label() {
          return t("monitorTypes.f.unifi.maxOffline");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.unifi.maxOfflineHelp");
        },
      },
      {
        key: "sites",
        get label() {
          return t("monitorTypes.f.unifi.sites");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "default",
        get help() {
          return t("monitorTypes.f.unifi.sitesHelp");
        },
      },
      {
        key: "devices",
        get label() {
          return t("monitorTypes.f.unifi.devices");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "USW*,AP-Ofis",
        get help() {
          return t("monitorTypes.f.unifi.devicesHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "veeam",
    label: "Veeam Backup & Replication",
    badge: "VB",
    get desc() {
      return t("monitorTypes.types.veeam.desc");
    },
    get about() {
      return t("monitorTypes.types.veeam.about");
    },
    icon: "server",
    category: "system",
    keywords: "veeam vbr backup replication yedek yedekleme job iş rest",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.veeam.url");
        },
        kind: "text",
        placeholder: "https://vbr.ornek.com:9419",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.veeam.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.veeam.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.veeam.username");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "ALAN\\izleme",
        get help() {
          return t("monitorTypes.f.veeam.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.veeam.password");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "max_failed",
        get label() {
          return t("monitorTypes.f.veeam.maxFailed");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.veeam.maxFailedHelp");
        },
      },
      {
        key: "jobs",
        get label() {
          return t("monitorTypes.f.veeam.jobs");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "SQL-*,Dosya sunucusu",
        get help() {
          return t("monitorTypes.f.veeam.jobsHelp");
        },
      },
      {
        key: "warn_down",
        get label() {
          return t("monitorTypes.f.veeam.warnDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.veeam.warnDownHelp");
        },
      },
      {
        key: "api_version",
        get label() {
          return t("monitorTypes.f.veeam.apiVersion");
        },
        kind: "text",
        optional: true,
        advanced: true,
        mono: true,
        placeholder: "1.1-rev0",
        pattern: /^\d{1,2}\.\d{1,2}-rev\d{1,2}$/,
        get patternMsg() {
          return t("monitorTypes.f.veeam.apiVersionMsg");
        },
        get help() {
          return t("monitorTypes.f.veeam.apiVersionHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "ovirt",
    label: "oVirt / OLVM",
    badge: "OV",
    get desc() {
      return t("monitorTypes.types.ovirt.desc");
    },
    get about() {
      return t("monitorTypes.types.ovirt.about");
    },
    icon: "server",
    category: "system",
    keywords: "ovirt olvm oracle linux virtualization manager rhv red hat sanallaştırma virtualization kvm host ana makine hipervizör hypervisor engine",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.ovirt.url");
        },
        kind: "text",
        placeholder: "https://engine.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.ovirt.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.ovirt.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.ovirt.username");
        },
        kind: "text",
        required: true,
        mono: true,
        pattern: /^[^:\s]{1,256}$/,
        get patternMsg() {
          return t("monitorTypes.f.ovirt.usernameMsg");
        },
        get help() {
          return t("monitorTypes.f.ovirt.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.ovirt.password");
        },
        kind: "secret",
        optional: true,
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.ovirt.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.ovirt.maxDownHelp");
        },
      },
      {
        key: "hosts",
        get label() {
          return t("monitorTypes.f.ovirt.hosts");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "kvm01.ornek.com,kvm-prod*",
        get help() {
          return t("monitorTypes.f.ovirt.hostsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },

  {
    key: "awx",
    label: "AWX / Ansible Automation Platform",
    badge: "AX",
    get desc() {
      return t("monitorTypes.types.awx.desc");
    },
    get about() {
      return t("monitorTypes.types.awx.about");
    },
    icon: "server",
    category: "system",
    keywords: "awx ansible automation platform tower aap controller red hat otomasyon automation playbook job template iş",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.awx.url");
        },
        kind: "text",
        placeholder: "https://awx.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.awx.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.awx.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.awx.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.awx.tokenHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.awx.username");
        },
        kind: "text",
        optional: true,
        mono: true,
        pattern: /^[^:\s]{1,256}$/,
        get patternMsg() {
          return t("monitorTypes.f.awx.usernameMsg");
        },
        get help() {
          return t("monitorTypes.f.awx.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.awx.password");
        },
        kind: "secret",
        optional: true,
      },
      {
        key: "window_min",
        get label() {
          return t("monitorTypes.f.awx.windowMin");
        },
        kind: "number",
        def: 60,
        min: 5,
        max: 10080,
        get help() {
          return t("monitorTypes.f.awx.windowMinHelp");
        },
      },
      {
        key: "max_failed",
        get label() {
          return t("monitorTypes.f.awx.maxFailed");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.awx.maxFailedHelp");
        },
      },
      {
        key: "jobs",
        get label() {
          return t("monitorTypes.f.awx.jobs");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "Yedek al,Yama*",
        get help() {
          return t("monitorTypes.f.awx.jobsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },

  {
    key: "gotenberg",
    label: "Gotenberg",
    badge: "GB",
    get desc() {
      return t("monitorTypes.types.gotenberg.desc");
    },
    get about() {
      return t("monitorTypes.types.gotenberg.about");
    },
    icon: "server",
    category: "system",
    keywords: "gotenberg pdf chromium libreoffice dönüştürme convert belge document",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.gotenberg.url");
        },
        kind: "text",
        placeholder: "http://gotenberg:3000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.gotenberg.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.gotenberg.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.gotenberg.username");
        },
        kind: "text",
        optional: true,
        mono: true,
        pattern: /^[^:\s]{1,256}$/,
        get patternMsg() {
          return t("monitorTypes.f.gotenberg.usernameMsg");
        },
        get help() {
          return t("monitorTypes.f.gotenberg.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.gotenberg.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
{
    key: "gotify",
    label: "Gotify",
    badge: "GF",
    get desc() {
      return t("monitorTypes.types.gotify.desc");
    },
    get about() {
      return t("monitorTypes.types.gotify.about");
    },
    icon: "server",
    category: "system",
    keywords: "gotify bildirim notification push mesaj",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.gotify.url");
        },
        kind: "text",
        placeholder: "https://gotify.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.gotify.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.gotify.urlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "gitea",
    label: "Gitea / Forgejo",
    badge: "GT",
    get desc() {
      return t("monitorTypes.types.gitea.desc");
    },
    get about() {
      return t("monitorTypes.types.gitea.about");
    },
    icon: "server",
    category: "system",
    keywords: "gitea forgejo git depo repository codeberg",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.gitea.url");
        },
        kind: "text",
        placeholder: "https://git.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.gitea.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.gitea.urlHelp");
        },
      },
      {
        key: "warn_down",
        get label() {
          return t("monitorTypes.f.gitea.warnDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.gitea.warnDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "argocd",
    label: "Argo CD",
    badge: "ARGO",
    get desc() {
      return t("monitorTypes.types.argocd.desc");
    },
    get about() {
      return t("monitorTypes.types.argocd.about");
    },
    icon: "server",
    category: "system",
    keywords: "argo argocd gitops kubernetes k8s deploy dağıtım helm kustomize",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.argocd.url");
        },
        kind: "text",
        placeholder: "https://argocd.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.argocd.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.argocd.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.argocd.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.argocd.tokenHelp");
        },
      },
      {
        key: "projects",
        get label() {
          return t("monitorTypes.f.argocd.projects");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.argocd.projectsHelp");
        },
      },
      {
        key: "names",
        get label() {
          return t("monitorTypes.f.argocd.names");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.argocd.namesHelp");
        },
      },
      {
        key: "max_unhealthy",
        get label() {
          return t("monitorTypes.f.argocd.maxUnhealthy");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.argocd.maxUnhealthyHelp");
        },
      },
      {
        key: "sync_down",
        get label() {
          return t("monitorTypes.f.argocd.syncDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.argocd.syncDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "librenms",
    label: "LibreNMS",
    badge: "LNMS",
    get desc() {
      return t("monitorTypes.types.librenms.desc");
    },
    get about() {
      return t("monitorTypes.types.librenms.about");
    },
    icon: "router",
    category: "network",
    keywords: "librenms observium snmp ağ network cihaz device switch router nms",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.librenms.url");
        },
        kind: "text",
        placeholder: "https://librenms.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.librenms.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.librenms.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.librenms.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.librenms.tokenHelp");
        },
      },
      {
        key: "names",
        get label() {
          return t("monitorTypes.f.librenms.names");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.librenms.namesHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.librenms.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.librenms.maxDownHelp");
        },
      },
      {
        key: "alerts_down",
        get label() {
          return t("monitorTypes.f.librenms.alertsDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.librenms.alertsDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "octopus",
    label: "Octopus Deploy",
    badge: "OCTO",
    get desc() {
      return t("monitorTypes.types.octopus.desc");
    },
    get about() {
      return t("monitorTypes.types.octopus.about");
    },
    icon: "server",
    category: "system",
    keywords: "octopus deploy dağıtım deployment target hedef tentacle ci cd release sürüm",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.octopus.url");
        },
        kind: "text",
        placeholder: "https://octopus.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.octopus.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.octopus.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.octopus.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.octopus.tokenHelp");
        },
      },
      {
        key: "space",
        get label() {
          return t("monitorTypes.f.octopus.space");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "Spaces-1",
        pattern: /^Spaces-[0-9]{1,9}$/,
        get patternMsg() {
          return t("monitorTypes.f.octopus.spaceMsg");
        },
        get help() {
          return t("monitorTypes.f.octopus.spaceHelp");
        },
      },
      {
        key: "names",
        get label() {
          return t("monitorTypes.f.octopus.names");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.octopus.namesHelp");
        },
      },
      {
        key: "max_unhealthy",
        get label() {
          return t("monitorTypes.f.octopus.maxUnhealthy");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.octopus.maxUnhealthyHelp");
        },
      },
      {
        key: "warn_down",
        get label() {
          return t("monitorTypes.f.octopus.warnDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.octopus.warnDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "headscale",
    label: "Headscale",
    badge: "HSCL",
    get desc() {
      return t("monitorTypes.types.headscale.desc");
    },
    get about() {
      return t("monitorTypes.types.headscale.about");
    },
    icon: "server",
    category: "system",
    keywords: "headscale tailscale wireguard vpn mesh tailnet düğüm node",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.headscale.url");
        },
        kind: "text",
        placeholder: "https://hs.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.headscale.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.headscale.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.headscale.apiKey");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.headscale.apiKeyHelp");
        },
      },
      {
        key: "names",
        get label() {
          return t("monitorTypes.f.headscale.names");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.headscale.namesHelp");
        },
      },
      {
        key: "users",
        get label() {
          return t("monitorTypes.f.headscale.users");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.headscale.usersHelp");
        },
      },
      {
        key: "max_offline",
        get label() {
          return t("monitorTypes.f.headscale.maxOffline");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.headscale.maxOfflineHelp");
        },
      },
      {
        key: "expired_down",
        get label() {
          return t("monitorTypes.f.headscale.expiredDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.headscale.expiredDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "tailscale",
    label: "Tailscale",
    badge: "TSCL",
    get desc() {
      return t("monitorTypes.types.tailscale.desc");
    },
    get about() {
      return t("monitorTypes.types.tailscale.about");
    },
    icon: "server",
    category: "system",
    keywords: "tailscale tailnet wireguard vpn mesh cihaz device anahtar key",
    fields: [
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.tailscale.apiKey");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.tailscale.apiKeyHelp");
        },
      },
      {
        key: "tailnet",
        get label() {
          return t("monitorTypes.f.tailscale.tailnet");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "-",
        get help() {
          return t("monitorTypes.f.tailscale.tailnetHelp");
        },
      },
      {
        key: "names",
        get label() {
          return t("monitorTypes.f.tailscale.names");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.tailscale.namesHelp");
        },
      },
      {
        key: "tags",
        get label() {
          return t("monitorTypes.f.tailscale.tags");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "tag:server",
        get help() {
          return t("monitorTypes.f.tailscale.tagsHelp");
        },
      },
      {
        key: "max_offline",
        get label() {
          return t("monitorTypes.f.tailscale.maxOffline");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.tailscale.maxOfflineHelp");
        },
      },
      {
        key: "max_offline_min",
        get label() {
          return t("monitorTypes.f.tailscale.maxOfflineMin");
        },
        kind: "number",
        def: 10,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.tailscale.maxOfflineMinHelp");
        },
      },
      {
        key: "min_key_days",
        get label() {
          return t("monitorTypes.f.tailscale.minKeyDays");
        },
        kind: "number",
        def: 7,
        min: 0,
        max: 365,
        get help() {
          return t("monitorTypes.f.tailscale.minKeyDaysHelp");
        },
      },
      {
        key: "key_down",
        get label() {
          return t("monitorTypes.f.tailscale.keyDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.tailscale.keyDownHelp");
        },
      },
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.tailscale.url");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "https://api.tailscale.com",
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.tailscale.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.tailscale.urlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "wazuh",
    label: "Wazuh",
    badge: "WAZH",
    get desc() {
      return t("monitorTypes.types.wazuh.desc");
    },
    get about() {
      return t("monitorTypes.types.wazuh.about");
    },
    icon: "server",
    category: "system",
    keywords: "wazuh siem xdr ossec ajan agent güvenlik security manager",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.wazuh.url");
        },
        kind: "text",
        placeholder: "https://wazuh.ornek.com:55000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.wazuh.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.wazuh.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.wazuh.username");
        },
        kind: "text",
        required: true,
        get help() {
          return t("monitorTypes.f.wazuh.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.wazuh.password");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.wazuh.passwordHelp");
        },
      },
      {
        key: "names",
        get label() {
          return t("monitorTypes.f.wazuh.names");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.wazuh.namesHelp");
        },
      },
      {
        key: "max_disconnected",
        get label() {
          return t("monitorTypes.f.wazuh.maxDisconnected");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.wazuh.maxDisconnectedHelp");
        },
      },
      {
        key: "ignore_never",
        get label() {
          return t("monitorTypes.f.wazuh.ignoreNever");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.wazuh.ignoreNeverHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "npm",
    label: "Nginx Proxy Manager",
    badge: "NPM",
    get desc() {
      return t("monitorTypes.types.npm.desc");
    },
    get about() {
      return t("monitorTypes.types.npm.about");
    },
    icon: "server",
    category: "system",
    keywords: "nginx proxy manager npm reverse proxy vekil ssl sertifika certificate letsencrypt",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.npm.url");
        },
        kind: "text",
        placeholder: "https://npm.ornek.com:55000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.npm.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.npm.urlHelp");
        },
      },
      {
        key: "email",
        get label() {
          return t("monitorTypes.f.npm.email");
        },
        kind: "text",
        required: true,
        get help() {
          return t("monitorTypes.f.npm.emailHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.npm.password");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.npm.passwordHelp");
        },
      },
      {
        key: "names",
        get label() {
          return t("monitorTypes.f.npm.names");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.npm.namesHelp");
        },
      },
      {
        key: "max_offline",
        get label() {
          return t("monitorTypes.f.npm.maxOffline");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.npm.maxOfflineHelp");
        },
      },
      {
        key: "min_cert_days",
        get label() {
          return t("monitorTypes.f.npm.minCertDays");
        },
        kind: "number",
        def: 7,
        min: 0,
        max: 365,
        get help() {
          return t("monitorTypes.f.npm.minCertDaysHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "jellyfin",
    label: "Jellyfin",
    badge: "JLFN",
    get desc() {
      return t("monitorTypes.types.jellyfin.desc");
    },
    get about() {
      return t("monitorTypes.types.jellyfin.about");
    },
    icon: "server",
    category: "system",
    keywords: "jellyfin medya media film movie dizi tv emby görev task tarama scan kütüphane library",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.jellyfin.url");
        },
        kind: "text",
        placeholder: "https://medya.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.jellyfin.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.jellyfin.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.jellyfin.apiKey");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.jellyfin.apiKeyHelp");
        },
      },
      {
        key: "tasks",
        get label() {
          return t("monitorTypes.f.jellyfin.tasks");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.jellyfin.tasksHelp");
        },
      },
      {
        key: "max_failed",
        get label() {
          return t("monitorTypes.f.jellyfin.maxFailed");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.jellyfin.maxFailedHelp");
        },
      },
      {
        key: "restart_down",
        get label() {
          return t("monitorTypes.f.jellyfin.restartDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.jellyfin.restartDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "emby",
    label: "Emby",
    badge: "EMBY",
    get desc() {
      return t("monitorTypes.types.emby.desc");
    },
    get about() {
      return t("monitorTypes.types.emby.about");
    },
    icon: "server",
    category: "system",
    keywords: "emby medya media film movie dizi tv jellyfin görev task tarama scan kütüphane library",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.emby.url");
        },
        kind: "text",
        placeholder: "https://medya.ornek.com:8096",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.emby.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.emby.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.emby.apiKey");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.emby.apiKeyHelp");
        },
      },
      {
        key: "tasks",
        get label() {
          return t("monitorTypes.f.emby.tasks");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.emby.tasksHelp");
        },
      },
      {
        key: "max_failed",
        get label() {
          return t("monitorTypes.f.emby.maxFailed");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.emby.maxFailedHelp");
        },
      },
      {
        key: "restart_down",
        get label() {
          return t("monitorTypes.f.emby.restartDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.emby.restartDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "plex",
    label: "Plex",
    badge: "PLEX",
    get desc() {
      return t("monitorTypes.types.plex.desc");
    },
    get about() {
      return t("monitorTypes.types.plex.about");
    },
    icon: "server",
    category: "system",
    keywords: "plex medya media film movie dizi tv akış stream transcode dönüştürme güncelleme update",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.plex.url");
        },
        kind: "text",
        placeholder: "http://medya.ornek.com:32400",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.plex.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.plex.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.plex.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.plex.tokenHelp");
        },
      },
      {
        key: "max_sessions",
        get label() {
          return t("monitorTypes.f.plex.maxSessions");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.plex.maxSessionsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "authentik",
    label: "authentik",
    badge: "AUTK",
    get desc() {
      return t("monitorTypes.types.authentik.desc");
    },
    get about() {
      return t("monitorTypes.types.authentik.about");
    },
    icon: "server",
    category: "system",
    keywords: "authentik sso kimlik identity idp oidc saml ldap outpost proxy worker işçi giriş login",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.authentik.url");
        },
        kind: "text",
        placeholder: "https://sso.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.authentik.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.authentik.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.authentik.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.authentik.tokenHelp");
        },
      },
      {
        key: "outposts",
        get label() {
          return t("monitorTypes.f.authentik.outposts");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.authentik.outpostsHelp");
        },
      },
      {
        key: "max_outpost_age_min",
        get label() {
          return t("monitorTypes.f.authentik.maxAge");
        },
        kind: "number",
        def: 5,
        min: 1,
        max: 1440,
        get help() {
          return t("monitorTypes.f.authentik.maxAgeHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.authentik.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.authentik.maxDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "immich",
    label: "Immich",
    badge: "IMCH",
    get desc() {
      return t("monitorTypes.types.immich.desc");
    },
    get about() {
      return t("monitorTypes.types.immich.about");
    },
    icon: "server",
    category: "system",
    keywords: "immich foto fotoğraf photo galeri gallery job iş kuyruk queue",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.immich.url");
        },
        kind: "text",
        placeholder: "https://foto.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.immich.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.immich.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.immich.apiKey");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.immich.apiKeyHelp");
        },
      },
      {
        key: "queues",
        get label() {
          return t("monitorTypes.f.immich.queues");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.immich.queuesHelp");
        },
      },
      {
        key: "max_failed",
        get label() {
          return t("monitorTypes.f.immich.maxFailed");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000,
        get help() {
          return t("monitorTypes.f.immich.maxFailedHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "emqx",
    label: "EMQX",
    badge: "EMQX",
    get desc() {
      return t("monitorTypes.types.emqx.desc");
    },
    get about() {
      return t("monitorTypes.types.emqx.about");
    },
    icon: "rss",
    category: "network",
    keywords: "emqx mqtt broker aracı küme cluster node düğüm bağlantı connection iot",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.emqx.url");
        },
        kind: "text",
        placeholder: "http://emqx:18083",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.emqx.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.emqx.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.emqx.apiKey");
        },
        kind: "text",
        required: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.emqx.apiKeyHelp");
        },
      },
      {
        key: "secret_key",
        get label() {
          return t("monitorTypes.f.emqx.secretKey");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "max_stopped",
        get label() {
          return t("monitorTypes.f.emqx.maxStopped");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.emqx.maxStoppedHelp");
        },
      },
      {
        key: "max_connections",
        get label() {
          return t("monitorTypes.f.emqx.maxConnections");
        },
        kind: "number",
        def: 0,
        min: 0,
        get help() {
          return t("monitorTypes.f.emqx.maxConnectionsHelp");
        },
      },
      {
        key: "max_conn_pct",
        get label() {
          return t("monitorTypes.f.emqx.maxConnPct");
        },
        kind: "number",
        def: 90,
        min: 0,
        max: 100,
        showIf: (v) => Number(v.max_connections ?? 0) > 0,
        get help() {
          return t("monitorTypes.f.emqx.maxConnPctHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "technitium",
    label: "Technitium DNS",
    badge: "TDNS",
    get desc() {
      return t("monitorTypes.types.technitium.desc");
    },
    get about() {
      return t("monitorTypes.types.technitium.about");
    },
    icon: "globe",
    category: "network",
    keywords: "technitium dns sunucu server servfail hata failure blok engel block list reklam ad blocker",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.technitium.url");
        },
        kind: "text",
        placeholder: "http://dns:5380",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.technitium.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.technitium.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.technitium.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.technitium.tokenHelp");
        },
      },
      {
        key: "max_fail_pct",
        get label() {
          return t("monitorTypes.f.technitium.maxFailPct");
        },
        kind: "number",
        def: 5,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.technitium.maxFailPctHelp");
        },
      },
      {
        key: "max_blocklist_age_h",
        get label() {
          return t("monitorTypes.f.technitium.maxBlocklistAge");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 8760,
        get help() {
          return t("monitorTypes.f.technitium.maxBlocklistAgeHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "xenorchestra",
    label: "Xen Orchestra",
    badge: "XO",
    get desc() {
      return t("monitorTypes.types.xenorchestra.desc");
    },
    get about() {
      return t("monitorTypes.types.xenorchestra.about");
    },
    icon: "server",
    category: "system",
    keywords: "xen orchestra xo xcp-ng xcpng xenserver citrix hypervisor sanallaştırma virtualization vm host",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.xenorchestra.url");
        },
        kind: "text",
        placeholder: "https://xo.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.xenorchestra.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.xenorchestra.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.xenorchestra.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.xenorchestra.tokenHelp");
        },
      },
      {
        key: "hosts",
        get label() {
          return t("monitorTypes.f.xenorchestra.hosts");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.xenorchestra.hostsHelp");
        },
      },
      {
        key: "vms",
        get label() {
          return t("monitorTypes.f.xenorchestra.vms");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.xenorchestra.vmsHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.xenorchestra.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.xenorchestra.maxDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "omada",
    label: "TP-Link Omada",
    badge: "OM",
    get desc() {
      return t("monitorTypes.types.omada.desc");
    },
    get about() {
      return t("monitorTypes.types.omada.about");
    },
    icon: "server",
    category: "system",
    keywords: "tp-link tplink omada sdn controller denetleyici erişim noktası access point switch gateway eap wifi kablosuz",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.omada.url");
        },
        kind: "text",
        placeholder: "https://omada.ornek.com:8043",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.omada.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.omada.urlHelp");
        },
      },
      {
        key: "client_id",
        get label() {
          return t("monitorTypes.f.omada.clientId");
        },
        kind: "text",
        required: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.omada.clientIdHelp");
        },
      },
      {
        key: "client_secret",
        get label() {
          return t("monitorTypes.f.omada.clientSecret");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.omada.clientSecretHelp");
        },
      },
      {
        key: "omadac_id",
        get label() {
          return t("monitorTypes.f.omada.omadacId");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.omada.omadacIdHelp");
        },
      },
      {
        key: "sites",
        get label() {
          return t("monitorTypes.f.omada.sites");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.omada.sitesHelp");
        },
      },
      {
        key: "devices",
        get label() {
          return t("monitorTypes.f.omada.devices");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.omada.devicesHelp");
        },
      },
      {
        key: "max_offline",
        get label() {
          return t("monitorTypes.f.omada.maxOffline");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.omada.maxOfflineHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "sentry",
    label: "Sentry",
    badge: "SNTR",
    get desc() {
      return t("monitorTypes.types.sentry.desc");
    },
    get about() {
      return t("monitorTypes.types.sentry.about");
    },
    icon: "alert",
    category: "system",
    keywords: "sentry hata error izleme tracking self-hosted kendi barındırılan sağlık health celery işçi worker",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.sentry.url");
        },
        kind: "text",
        placeholder: "https://sentry.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.sentry.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.sentry.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.sentry.token");
        },
        kind: "secret",
        get help() {
          return t("monitorTypes.f.sentry.tokenHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "mailcow",
    label: "mailcow",
    badge: "MCOW",
    get desc() {
      return t("monitorTypes.types.mailcow.desc");
    },
    get about() {
      return t("monitorTypes.types.mailcow.about");
    },
    icon: "mail",
    category: "network",
    keywords: "mailcow posta e-posta mail sunucu server kapsayıcı container docker kuyruk queue postfix dovecot",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.mailcow.url");
        },
        kind: "text",
        placeholder: "https://mail.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.mailcow.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.mailcow.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.mailcow.apiKey");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.mailcow.apiKeyHelp");
        },
      },
      {
        key: "max_stopped",
        get label() {
          return t("monitorTypes.f.mailcow.maxStopped");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.mailcow.maxStoppedHelp");
        },
      },
      {
        key: "max_queue",
        get label() {
          return t("monitorTypes.f.mailcow.maxQueue");
        },
        kind: "number",
        def: 100,
        min: 0,
        max: 1000000,
        get help() {
          return t("monitorTypes.f.mailcow.maxQueueHelp");
        },
      },
      {
        key: "ignore",
        get label() {
          return t("monitorTypes.f.mailcow.ignore");
        },
        kind: "text",
        wide: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.mailcow.ignoreHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "loki",
    label: "Grafana Loki",
    badge: "LOKI",
    get desc() {
      return t("monitorTypes.types.loki.desc");
    },
    get about() {
      return t("monitorTypes.types.loki.about");
    },
    icon: "server",
    category: "system",
    keywords: "loki grafana log günlük ingester distributor ring halka promtail alloy",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.loki.url");
        },
        kind: "text",
        placeholder: "http://loki:3100",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.loki.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.loki.urlHelp");
        },
      },
      {
        key: "ring",
        get label() {
          return t("monitorTypes.f.loki.ring");
        },
        kind: "select",
        def: "",
        options: [
          opt("", "monitorTypes.f.loki.ringNone"),
          { v: "ingester", l: "ingester" },
          { v: "distributor", l: "distributor" },
          { v: "compactor", l: "compactor" },
          { v: "scheduler", l: "scheduler" },
          { v: "ruler", l: "ruler" },
          { v: "index_gateway", l: "index-gateway" },
        ],
        get help() {
          return t("monitorTypes.f.loki.ringHelp");
        },
      },
      {
        key: "max_unhealthy",
        get label() {
          return t("monitorTypes.f.loki.maxUnhealthy");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        showIf: (v) => String(v.ring ?? "") !== "",
        get help() {
          return t("monitorTypes.f.loki.maxUnhealthyHelp");
        },
      },
      {
        key: "tenant",
        get label() {
          return t("monitorTypes.f.loki.tenant");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.loki.tenantHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.loki.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.loki.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.loki.password");
        },
        kind: "secret",
        optional: true,
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "grafana",
    label: "Grafana",
    badge: "GRFN",
    get desc() {
      return t("monitorTypes.types.grafana.desc");
    },
    get about() {
      return t("monitorTypes.types.grafana.about");
    },
    icon: "server",
    category: "system",
    keywords: "grafana alerting uyarı alert kural rule dashboard pano health",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.grafana.url");
        },
        kind: "text",
        placeholder: "https://grafana.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.grafana.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.grafana.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.grafana.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.grafana.tokenHelp");
        },
      },
      {
        key: "rules",
        get label() {
          return t("monitorTypes.f.grafana.rules");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.grafana.rulesHelp");
        },
      },
      {
        key: "max_firing",
        get label() {
          return t("monitorTypes.f.grafana.maxFiring");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.grafana.maxFiringHelp");
        },
      },
      {
        key: "error_down",
        get label() {
          return t("monitorTypes.f.grafana.errorDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.grafana.errorDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "coolify",
    label: "Coolify",
    badge: "CLFY",
    get desc() {
      return t("monitorTypes.types.coolify.desc");
    },
    get about() {
      return t("monitorTypes.types.coolify.about");
    },
    icon: "server",
    category: "system",
    keywords: "coolify paas self-hosted heroku vercel deploy dağıtım docker uygulama",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.coolify.url");
        },
        kind: "text",
        placeholder: "https://coolify.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.coolify.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.coolify.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.coolify.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.coolify.tokenHelp");
        },
      },
      {
        key: "names",
        get label() {
          return t("monitorTypes.f.coolify.names");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.coolify.namesHelp");
        },
      },
      {
        key: "max_unhealthy",
        get label() {
          return t("monitorTypes.f.coolify.maxUnhealthy");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.coolify.maxUnhealthyHelp");
        },
      },
      {
        key: "ignore_exited",
        get label() {
          return t("monitorTypes.f.coolify.ignoreExited");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.coolify.ignoreExitedHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "cloudflared",
    label: "Cloudflare Tunnel",
    badge: "CF",
    get desc() {
      return t("monitorTypes.types.cloudflared.desc");
    },
    get about() {
      return t("monitorTypes.types.cloudflared.about");
    },
    icon: "server",
    category: "system",
    keywords: "cloudflare cloudflared tunnel tünel argo zero trust bağlayıcı connector",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.cloudflared.url");
        },
        kind: "text",
        placeholder: "http://127.0.0.1:2000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.cloudflared.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.cloudflared.urlHelp");
        },
      },
      {
        key: "min_connections",
        get label() {
          return t("monitorTypes.f.cloudflared.min");
        },
        kind: "number",
        def: 1,
        min: 1,
        max: 16,
        get help() {
          return t("monitorTypes.f.cloudflared.minHelp");
        },
      },
      {
        key: "ha_connections",
        get label() {
          return t("monitorTypes.f.cloudflared.ha");
        },
        kind: "number",
        def: 4,
        min: 1,
        max: 16,
        get help() {
          return t("monitorTypes.f.cloudflared.haHelp");
        },
      },
      {
        key: "partial_down",
        get label() {
          return t("monitorTypes.f.cloudflared.partialDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.cloudflared.partialDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "changedetection",
    label: "changedetection.io",
    badge: "CD",
    get desc() {
      return t("monitorTypes.types.changedetection.desc");
    },
    get about() {
      return t("monitorTypes.types.changedetection.about");
    },
    icon: "server",
    category: "system",
    keywords: "changedetection changedetection.io web sayfa değişiklik değişim izleme watch scrape 5000",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.changedetection.url");
        },
        kind: "text",
        placeholder: "http://cd:5000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.changedetection.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.changedetection.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.changedetection.apiKey");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.changedetection.apiKeyHelp");
        },
      },
      {
        key: "tag",
        get label() {
          return t("monitorTypes.f.changedetection.tag");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.changedetection.tagHelp");
        },
      },
      {
        key: "max_errors",
        get label() {
          return t("monitorTypes.f.changedetection.maxErrors");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.changedetection.maxErrorsHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "beszel",
    label: "Beszel",
    badge: "BSZL",
    get desc() {
      return t("monitorTypes.types.beszel.desc");
    },
    get about() {
      return t("monitorTypes.types.beszel.about");
    },
    icon: "server",
    category: "system",
    keywords: "beszel sunucu izleme hub agent sistem server monitoring pocketbase",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.beszel.url");
        },
        kind: "text",
        placeholder: "https://beszel.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.beszel.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.beszel.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.beszel.username");
        },
        kind: "text",
        required: true,
        get help() {
          return t("monitorTypes.f.beszel.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.beszel.password");
        },
        kind: "secret",
        required: true,
      },
      {
        key: "names",
        get label() {
          return t("monitorTypes.f.beszel.names");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.beszel.namesHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.beszel.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.beszel.maxDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "pbs",
    label: "Proxmox Backup Server",
    badge: "PBS",
    get desc() {
      return t("monitorTypes.types.pbs.desc");
    },
    get about() {
      return t("monitorTypes.types.pbs.about");
    },
    icon: "server",
    category: "system",
    keywords: "proxmox backup server pbs yedek yedekleme backup datastore görev task 8007",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.pbs.url");
        },
        kind: "text",
        placeholder: "https://pbs.example.com:8007",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+\/?$/i,
        get patternMsg() {
          return t("monitorTypes.f.pbs.urlMsg");
        },
      },
      {
        key: "token_id",
        get label() {
          return t("monitorTypes.f.pbs.tokenId");
        },
        kind: "text",
        required: true,
        mono: true,
        placeholder: "bekci@pbs!izle",
        pattern: /^[^\s!@]+@[A-Za-z0-9._-]+![A-Za-z][A-Za-z0-9._-]*$/,
        get patternMsg() {
          return t("monitorTypes.f.pbs.tokenIdMsg");
        },
        get help() {
          return t("monitorTypes.f.pbs.tokenIdHelp");
        },
      },
      {
        key: "token_secret",
        get label() {
          return t("monitorTypes.f.pbs.tokenSecret");
        },
        kind: "secret",
        required: true,
        mono: true,
      },
      {
        key: "datastores",
        get label() {
          return t("monitorTypes.f.pbs.datastores");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "ds1,ds2",
        get help() {
          return t("monitorTypes.f.pbs.datastoresHelp");
        },
      },
      {
        key: "max_used_pct",
        get label() {
          return t("monitorTypes.f.pbs.maxUsed");
        },
        kind: "number",
        def: 90,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.pbs.maxUsedHelp");
        },
      },
      {
        key: "failed_hours",
        get label() {
          return t("monitorTypes.f.pbs.failedHours");
        },
        kind: "number",
        def: 24,
        min: 0,
        max: 720,
        get help() {
          return t("monitorTypes.f.pbs.failedHoursHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "sabnzbd",
    label: "SABnzbd",
    badge: "SB",
    get desc() {
      return t("monitorTypes.types.sabnzbd.desc");
    },
    get about() {
      return t("monitorTypes.types.sabnzbd.about");
    },
    icon: "server",
    category: "system",
    keywords: "sabnzbd sab usenet nzb indirme download kuyruk queue disk 8080",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.sabnzbd.url");
        },
        kind: "text",
        placeholder: "http://sab:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.sabnzbd.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.sabnzbd.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.sabnzbd.apiKey");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.sabnzbd.apiKeyHelp");
        },
      },
      {
        key: "min_free_gb",
        get label() {
          return t("monitorTypes.f.sabnzbd.minFree");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000,
        get help() {
          return t("monitorTypes.f.sabnzbd.minFreeHelp");
        },
      },
      {
        key: "paused_down",
        get label() {
          return t("monitorTypes.f.sabnzbd.pausedDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.sabnzbd.pausedDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "scrutiny",
    label: "Scrutiny",
    badge: "SC",
    get desc() {
      return t("monitorTypes.types.scrutiny.desc");
    },
    get about() {
      return t("monitorTypes.types.scrutiny.about");
    },
    icon: "server",
    category: "system",
    keywords: "scrutiny smart s.m.a.r.t. disk sağlık hdd ssd nvme sıcaklık nas",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.scrutiny.url");
        },
        kind: "text",
        placeholder: "http://nas:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.scrutiny.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.scrutiny.urlHelp");
        },
      },
      {
        key: "devices",
        get label() {
          return t("monitorTypes.f.scrutiny.devices");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "sda, nvme*",
        get help() {
          return t("monitorTypes.f.scrutiny.devicesHelp");
        },
      },
      {
        key: "max_failed",
        get label() {
          return t("monitorTypes.f.scrutiny.maxFailed");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.scrutiny.maxFailedHelp");
        },
      },
      {
        key: "max_temp",
        get label() {
          return t("monitorTypes.f.scrutiny.maxTemp");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 150,
        get help() {
          return t("monitorTypes.f.scrutiny.maxTempHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "glances",
    label: "Glances",
    badge: "GL",
    get desc() {
      return t("monitorTypes.types.glances.desc");
    },
    get about() {
      return t("monitorTypes.types.glances.about");
    },
    icon: "server",
    category: "system",
    keywords: "glances alert uyarı sistem cpu bellek disk load ajan",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.glances.url");
        },
        kind: "text",
        placeholder: "http://sunucu:61208",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.glances.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.glances.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.glances.username");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "glances",
        pattern: /^[^:\s]{1,200}$/,
        get help() {
          return t("monitorTypes.f.glances.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.glances.password");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.glances.passwordHelp");
        },
      },
      {
        key: "types",
        get label() {
          return t("monitorTypes.f.glances.types");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "MEM, FS, LOAD",
        get help() {
          return t("monitorTypes.f.glances.typesHelp");
        },
      },
      {
        key: "warn_down",
        get label() {
          return t("monitorTypes.f.glances.warnDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.glances.warnDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "netdata",
    label: "Netdata",
    badge: "ND",
    get desc() {
      return t("monitorTypes.types.netdata.desc");
    },
    get about() {
      return t("monitorTypes.types.netdata.about");
    },
    icon: "server",
    category: "system",
    keywords: "netdata alarm uyarı health sağlık metrik ajan",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.netdata.url");
        },
        kind: "text",
        placeholder: "http://sunucu:19999",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.netdata.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.netdata.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.netdata.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.netdata.tokenHelp");
        },
      },
      {
        key: "names",
        get label() {
          return t("monitorTypes.f.netdata.names");
        },
        kind: "text",
        optional: true,
        wide: true,
        mono: true,
        placeholder: "disk_*, ram_in_use",
        get help() {
          return t("monitorTypes.f.netdata.namesHelp");
        },
      },
      {
        key: "warn_down",
        get label() {
          return t("monitorTypes.f.netdata.warnDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.netdata.warnDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },{
    key: "graylog",
    label: "Graylog",
    badge: "GL",
    get desc() {
      return t("monitorTypes.types.graylog.desc");
    },
    get about() {
      return t("monitorTypes.types.graylog.about");
    },
    icon: "server",
    category: "system",
    keywords: "graylog log günlük opensearch elasticsearch indexer",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.graylog.url");
        },
        kind: "text",
        placeholder: "https://graylog.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.graylog.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.graylog.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.graylog.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.graylog.tokenHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.graylog.username");
        },
        kind: "text",
        optional: true,
        mono: true,
        showIf: (v) => String(v.token ?? "").trim() === "",
        pattern: /^[^:\s]{1,256}$/,
        get patternMsg() {
          return t("monitorTypes.f.graylog.usernameMsg");
        },
        get help() {
          return t("monitorTypes.f.graylog.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.graylog.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.token ?? "").trim() === "" && String(v.username ?? "").trim() !== "",
      },
      {
        key: "yellow_down",
        get label() {
          return t("monitorTypes.f.graylog.yellowDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.graylog.yellowDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "chatwoot",
    label: "Chatwoot",
    badge: "CW",
    get desc() {
      return t("monitorTypes.types.chatwoot.desc");
    },
    get about() {
      return t("monitorTypes.types.chatwoot.about");
    },
    icon: "server",
    category: "system",
    keywords: "chatwoot destek musteri canli sohbet support chat helpdesk",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.chatwoot.url");
        },
        kind: "text",
        placeholder: "https://destek.ornek.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.chatwoot.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.chatwoot.urlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "arr",
    label: "Sonarr / Radarr (*arr)",
    badge: "ARR",
    get desc() {
      return t("monitorTypes.types.arr.desc");
    },
    get about() {
      return t("monitorTypes.types.arr.about");
    },
    icon: "server",
    category: "system",
    keywords: "arr sonarr radarr lidarr readarr prowlarr servarr health sağlık medya 8989 7878 9696",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.arr.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8989",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.arr.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.arr.urlHelp");
        },
      },
      {
        key: "app",
        get label() {
          return t("monitorTypes.f.arr.app");
        },
        kind: "select",
        def: "sonarr",
        options: [
          { v: "sonarr", l: "Sonarr" },
          { v: "radarr", l: "Radarr" },
          { v: "lidarr", l: "Lidarr" },
          { v: "readarr", l: "Readarr" },
          { v: "prowlarr", l: "Prowlarr" },
        ],
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.arr.apiKey");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.arr.apiKeyHelp");
        },
      },
      {
        key: "ignore_sources",
        get label() {
          return t("monitorTypes.f.arr.ignoreSources");
        },
        kind: "text",
        optional: true,
        wide: true,
        placeholder: "UpdateCheck",
        get help() {
          return t("monitorTypes.f.arr.ignoreSourcesHelp");
        },
      },
      {
        key: "warn_down",
        get label() {
          return t("monitorTypes.f.arr.warnDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.arr.warnDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "gatus",
    label: "Gatus",
    badge: "GTS",
    get desc() {
      return t("monitorTypes.types.gatus.desc");
    },
    get about() {
      return t("monitorTypes.types.gatus.about");
    },
    icon: "server",
    category: "system",
    keywords: "gatus status durum sayfası endpoint uç health sağlık 8080",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.gatus.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.gatus.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.gatus.urlHelp");
        },
      },
      {
        key: "groups",
        get label() {
          return t("monitorTypes.f.gatus.groups");
        },
        kind: "text",
        optional: true,
        wide: true,
        placeholder: "core, web",
        get help() {
          return t("monitorTypes.f.gatus.groupsHelp");
        },
      },
      {
        key: "max_failed",
        get label() {
          return t("monitorTypes.f.gatus.maxFailed");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.gatus.maxFailedHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.gatus.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.gatus.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.gatus.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "frigate",
    label: "Frigate NVR",
    badge: "FRG",
    get desc() {
      return t("monitorTypes.types.frigate.desc");
    },
    get about() {
      return t("monitorTypes.types.frigate.about");
    },
    icon: "server",
    category: "system",
    keywords: "frigate nvr kamera camera cctv güvenlik video coral dedektör detector 5000",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.frigate.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:5000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.frigate.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.frigate.urlHelp");
        },
      },
      {
        key: "cameras",
        get label() {
          return t("monitorTypes.f.frigate.cameras");
        },
        kind: "text",
        optional: true,
        wide: true,
        placeholder: "kapi, bahce",
        get help() {
          return t("monitorTypes.f.frigate.camerasHelp");
        },
      },
      {
        key: "max_inference_ms",
        get label() {
          return t("monitorTypes.f.frigate.maxInference");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.frigate.maxInferenceHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },  {
    key: "kratos",
    label: "Ory Kratos",
    badge: "KR",
    get desc() {
      return t("monitorTypes.types.kratos.desc");
    },
    get about() {
      return t("monitorTypes.types.kratos.about");
    },
    icon: "server",
    category: "system",
    keywords: "ory kratos identity kimlik auth 4433 4434",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.kratos.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:4434",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.kratos.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.kratos.urlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "directus",
    label: "Directus",
    badge: "DI",
    get desc() {
      return t("monitorTypes.types.directus.desc");
    },
    get about() {
      return t("monitorTypes.types.directus.about");
    },
    icon: "server",
    category: "system",
    keywords: "directus headless cms 8055",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.directus.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8055",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.directus.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.directus.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.directus.token");
        },
        kind: "secret",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.directus.tokenHelp");
        },
      },
      {
        key: "warn_down",
        get label() {
          return t("monitorTypes.f.directus.warnDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.directus.warnDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "pocketbase",
    label: "PocketBase",
    badge: "PB",
    get desc() {
      return t("monitorTypes.types.pocketbase.desc");
    },
    get about() {
      return t("monitorTypes.types.pocketbase.about");
    },
    icon: "server",
    category: "system",
    keywords: "pocketbase backend sqlite 8090",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.pocketbase.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8090",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.pocketbase.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.pocketbase.urlHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "mlflow",
    label: "MLflow",
    badge: "ML",
    get desc() {
      return t("monitorTypes.types.mlflow.desc");
    },
    get about() {
      return t("monitorTypes.types.mlflow.about");
    },
    icon: "server",
    category: "system",
    keywords: "mlflow tracking model registry experiment deney 5000",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.mlflow.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:5000",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.mlflow.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.mlflow.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.mlflow.username");
        },
        kind: "text",
        optional: true,
        mono: true,
        pattern: /^[^:\s]{1,256}$/,
        get patternMsg() {
          return t("monitorTypes.f.mlflow.usernameMsg");
        },
        get help() {
          return t("monitorTypes.f.mlflow.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.mlflow.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "unleash",
    label: "Unleash",
    badge: "UL",
    get desc() {
      return t("monitorTypes.types.unleash.desc");
    },
    get about() {
      return t("monitorTypes.types.unleash.about");
    },
    icon: "server",
    category: "system",
    keywords: "unleash edge feature flag özellik bayrağı toggle 4242 3063",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.unleash.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:4242",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.unleash.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.unleash.urlHelp");
        },
      },
      {
        key: "edge",
        get label() {
          return t("monitorTypes.f.unleash.edge");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.unleash.edgeHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "tgi",
    label: "Hugging Face TGI",
    badge: "TGI",
    get desc() {
      return t("monitorTypes.types.tgi.desc");
    },
    get about() {
      return t("monitorTypes.types.tgi.about");
    },
    icon: "server",
    category: "system",
    keywords: "tgi text generation inference hugging face huggingface llm yapay zeka ai model gpu 8080",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.tgi.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.tgi.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.tgi.urlHelp");
        },
      },
      {
        key: "model",
        get label() {
          return t("monitorTypes.f.tgi.model");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.tgi.modelHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.tgi.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.tgi.tokenHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "tyk",
    label: "Tyk Gateway",
    badge: "TYK",
    get desc() {
      return t("monitorTypes.types.tyk.desc");
    },
    get about() {
      return t("monitorTypes.types.tyk.about");
    },
    icon: "server",
    category: "system",
    keywords: "tyk gateway api ağ geçidi apigateway hello redis dashboard rpc 8080",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.tyk.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8080",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.tyk.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.tyk.urlHelp");
        },
      },
      {
        key: "path",
        get label() {
          return t("monitorTypes.f.tyk.path");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "/hello",
        pattern: /^\/?[A-Za-z0-9._~\-/]{0,200}$/,
        get help() {
          return t("monitorTypes.f.tyk.pathHelp");
        },
      },
      {
        key: "warn_down",
        get label() {
          return t("monitorTypes.f.tyk.warnDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.tyk.warnDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "mattermost",
    label: "Mattermost",
    badge: "MM",
    get desc() {
      return t("monitorTypes.types.mattermost.desc");
    },
    get about() {
      return t("monitorTypes.types.mattermost.about");
    },
    icon: "server",
    category: "system",
    keywords: "mattermost chat sohbet mesajlaşma messaging slack team ekip 8065",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.mattermost.url");
        },
        kind: "text",
        placeholder: "https://chat.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.mattermost.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.mattermost.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.mattermost.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.mattermost.tokenHelp");
        },
      },
      {
        key: "ignore_filestore",
        get label() {
          return t("monitorTypes.f.mattermost.ignoreFilestore");
        },
        kind: "bool",
        advanced: true,
        get help() {
          return t("monitorTypes.f.mattermost.ignoreFilestoreHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "zammad",
    label: "Zammad",
    badge: "ZMD",
    get desc() {
      return t("monitorTypes.types.zammad.desc");
    },
    get about() {
      return t("monitorTypes.types.zammad.about");
    },
    icon: "server",
    category: "system",
    keywords: "zammad helpdesk destek ticket bilet health_check monitoring izleme",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.zammad.url");
        },
        kind: "text",
        placeholder: "https://destek.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.zammad.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.zammad.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.zammad.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.zammad.tokenHelp");
        },
      },
      {
        key: "ignore_issues",
        get label() {
          return t("monitorTypes.f.zammad.ignoreIssues");
        },
        kind: "text",
        optional: true,
        advanced: true,
        wide: true,
        get help() {
          return t("monitorTypes.f.zammad.ignoreIssuesHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "arangodb",
    label: "ArangoDB",
    badge: "ADB",
    get desc() {
      return t("monitorTypes.types.arangodb.desc");
    },
    get about() {
      return t("monitorTypes.types.arangodb.about");
    },
    icon: "database",
    category: "database",
    keywords: "arangodb arango graph çizge belge document cluster küme koordinatör coordinator dbserver agent jwt 8529",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.arangodb.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8529",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.arangodb.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.arangodb.urlHelp");
        },
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.arangodb.username");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.arangodb.usernameHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("monitorTypes.f.arangodb.password");
        },
        kind: "secret",
        optional: true,
        showIf: (v) => String(v.username ?? "").trim() !== "",
        get help() {
          return t("monitorTypes.f.arangodb.passwordHelp");
        },
      },
      {
        key: "cluster",
        get label() {
          return t("monitorTypes.f.arangodb.cluster");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.arangodb.clusterHelp");
        },
      },
      {
        key: "max_bad",
        get label() {
          return t("monitorTypes.f.arangodb.maxBad");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        showIf: (v) => !!v.cluster,
        get help() {
          return t("monitorTypes.f.arangodb.maxBadHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.arangodb.token");
        },
        kind: "secret",
        optional: true,
        advanced: true,
        get help() {
          return t("monitorTypes.f.arangodb.tokenHelp");
        },
      },
      {
        key: "readonly_ok",
        get label() {
          return t("monitorTypes.f.arangodb.readonlyOk");
        },
        kind: "bool",
        advanced: true,
        get help() {
          return t("monitorTypes.f.arangodb.readonlyOkHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "pgpool",
    label: "Pgpool-II",
    badge: "PGP",
    get desc() {
      return t("monitorTypes.types.pgpool.desc");
    },
    get about() {
      return t("monitorTypes.types.pgpool.about");
    },
    icon: "elephant",
    category: "database",
    keywords: "pgpool pgpool-ii postgresql postgres pool havuz yük dengeleme load balancer failover show pool_nodes primary standby birincil replika",
    fields: [
      host(),
      port(9999),
      username({ required: true, placeholder: "monitorTypes.ph.dbUser" }),
      password(),
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.pgpool.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000,
        get help() {
          return t("monitorTypes.f.pgpool.maxDownHelp");
        },
      },
      {
        key: "max_delay_mb",
        get label() {
          return t("monitorTypes.f.pgpool.maxDelay");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000,
        get help() {
          return t("monitorTypes.f.pgpool.maxDelayHelp");
        },
      },
      {
        key: "database",
        get label() {
          return t("monitorTypes.f.database");
        },
        kind: "text",
        def: "postgres",
        advanced: true,
      },
      {
        key: "check_pg_status",
        get label() {
          return t("monitorTypes.f.pgpool.pgStatus");
        },
        kind: "bool",
        advanced: true,
        get help() {
          return t("monitorTypes.f.pgpool.pgStatusHelp");
        },
      },
      {
        key: "sslmode",
        get label() {
          return t("monitorTypes.f.postgres.sslmode");
        },
        kind: "select",
        def: "prefer",
        advanced: true,
        get help() {
          return t("monitorTypes.f.postgres.sslmodeHelp");
        },
        options: [
          { v: "prefer", l: "prefer" },
          { v: "disable", l: "disable" },
          { v: "require", l: "require" },
          { v: "verify-full", l: "verify-full" },
        ],
      },
    ],
  },
  {
    key: "mssql",
    label: "Microsoft SQL Server",
    badge: "MSSQL",
    get desc() {
      return t("monitorTypes.types.sql.desc");
    },
    icon: "table",
    category: "database",
    keywords: "sql server azure",
    fields: sqlFields(1433, {
      key: "encrypt",
      get label() {
        return t("monitorTypes.f.mssql.encrypt");
      },
      kind: "bool",
      advanced: true,
      get help() {
        return t("monitorTypes.f.mssql.encryptHelp");
      },
    }),
  },
  {
    key: "redis",
    label: "Redis",
    badge: "REDIS",
    get desc() {
      return t("monitorTypes.types.redis.desc");
    },
    icon: "memory",
    category: "database",
    keywords: "valkey keydb cache replica replikasyon kuyruk queue llen stream",
    fields: [
      host(() => t("monitorTypes.ph.redisHost")),
      port(6379),
      password({ optional: true }),
      {
        key: "tls",
        get label() {
          return t("monitorTypes.f.useTls");
        },
        kind: "bool",
      },
      {
        key: "username",
        get label() {
          return t("monitorTypes.f.redis.username");
        },
        kind: "text",
        advanced: true,
        get section() {
          return t("monitorTypes.f.redis.connection");
        },
      },
      {
        key: "db",
        get label() {
          return t("monitorTypes.f.redis.db");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 15,
        pattern: /^\d{1,2}$/,
        get patternMsg() {
          return t("monitorTypes.f.redis.dbMsg");
        },
        advanced: true,
      },
      {
        key: "role",
        get label() {
          return t("monitorTypes.f.redis.role");
        },
        kind: "select",
        def: "",
        advanced: true,
        options: [
          opt("", "monitorTypes.f.redis.roleAny"),
          opt("master", "monitorTypes.f.redis.roleMaster"),
          opt("replica", "monitorTypes.f.redis.roleReplica"),
        ],
        get section() {
          return t("monitorTypes.f.redis.infoSection");
        },
        get sectionHelp() {
          return t("monitorTypes.f.redis.infoSectionHelp");
        },
        get help() {
          return t("monitorTypes.f.redis.roleHelp");
        },
      },
      {
        key: "max_memory_pct",
        get label() {
          return t("monitorTypes.f.redis.maxMem");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        pattern: /^\d{1,3}$/,
        get patternMsg() {
          return t("monitorTypes.f.redis.maxMemMsg");
        },
        advanced: true,
        get help() {
          return t("monitorTypes.f.redis.maxMemHelp");
        },
      },
      {
        key: "sentinel_master",
        get label() {
          return t("monitorTypes.f.redis.sentinel");
        },
        kind: "text",
        optional: true,
        mono: true,
        advanced: true,
        get section() {
          return t("monitorTypes.f.redis.haSection");
        },
        get sectionHelp() {
          return t("monitorTypes.f.redis.haSectionHelp");
        },
        get help() {
          return t("monitorTypes.f.redis.sentinelHelp");
        },
      },
      {
        key: "cluster_check",
        get label() {
          return t("monitorTypes.f.redis.cluster");
        },
        kind: "bool",
        advanced: true,
        showIf: (v) => !v.sentinel_master?.trim(),
        get help() {
          return t("monitorTypes.f.redis.clusterHelp");
        },
      },
      {
        key: "key",
        get label() {
          return t("monitorTypes.f.redis.key");
        },
        kind: "text",
        optional: true,
        mono: true,
        advanced: true,
        get section() {
          return t("monitorTypes.f.redis.keySection");
        },
        get sectionHelp() {
          return t("monitorTypes.f.redis.keySectionHelp");
        },
      },
      {
        key: "expected",
        get label() {
          return t("monitorTypes.f.expectedValue");
        },
        kind: "text",
        optional: true,
        advanced: true,
        showIf: (v) => !!v.key?.trim() && !(Number(v.max_len) > 0),
        get help() {
          return t("monitorTypes.f.redis.expectedHelp");
        },
      },
      {
        key: "max_len",
        get label() {
          return t("monitorTypes.f.redis.maxLen");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000000,
        pattern: /^\d{1,10}$/,
        get patternMsg() {
          return t("monitorTypes.f.redis.maxLenMsg");
        },
        advanced: true,
        showIf: (v) => !!v.key?.trim(),
        get help() {
          return t("monitorTypes.f.redis.maxLenHelp");
        },
      },
    ],
  },
  {
    key: "memcached",
    label: "Memcached",
    badge: "MEMC",
    get desc() {
      return t("monitorTypes.types.memcached.desc");
    },
    get about() {
      return t("monitorTypes.types.memcached.about");
    },
    icon: "memory",
    category: "database",
    keywords: "memcached cache önbellek stats evictions isabet hit",
    fields: [
      host(() => t("monitorTypes.ph.memcachedHost")),
      port(11211),
      {
        key: "min_hit_pct",
        get label() {
          return t("monitorTypes.f.memcached.minHit");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        pattern: /^\d{1,3}$/,
        advanced: true,
        get help() {
          return t("monitorTypes.f.memcached.minHitHelp");
        },
      },
      {
        key: "max_evictions_per_min",
        get label() {
          return t("monitorTypes.f.memcached.maxEvict");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000000,
        pattern: /^\d{1,8}$/,
        advanced: true,
        get help() {
          return t("monitorTypes.f.memcached.maxEvictHelp");
        },
      },
      {
        key: "max_conn_pct",
        get label() {
          return t("monitorTypes.f.memcached.maxConn");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        pattern: /^\d{1,3}$/,
        advanced: true,
        get help() {
          return t("monitorTypes.f.memcached.maxConnHelp");
        },
      },
    ],
  },
  {
    key: "clamav",
    label: "ClamAV",
    badge: "CLAM",
    get desc() {
      return t("monitorTypes.types.clamav.desc");
    },
    get about() {
      return t("monitorTypes.types.clamav.about");
    },
    icon: "shield",
    category: "network",
    keywords: "clamav clamd antivirus antivirüs virüs virus freshclam imza signature eicar mail posta tarama scan",
    fields: [
      host(() => t("monitorTypes.ph.clamavHost")),
      port(3310),
      {
        key: "max_sig_age_h",
        get label() {
          return t("monitorTypes.f.clamav.maxAge");
        },
        kind: "number",
        def: 48,
        min: 0,
        max: 8760,
        pattern: /^\d{1,4}$/,
        get help() {
          return t("monitorTypes.f.clamav.maxAgeHelp");
        },
      },
      {
        key: "scan_test",
        get label() {
          return t("monitorTypes.f.clamav.scanTest");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.clamav.scanTestHelp");
        },
      },
    ],
  },
  {
    key: "redash",
    label: "Redash",
    badge: "RDSH",
    get desc() {
      return t("monitorTypes.types.redash.desc");
    },
    get about() {
      return t("monitorTypes.types.redash.about");
    },
    icon: "server",
    category: "system",
    keywords: "redash dashboard sorgu query bi rapor rq worker çalışan kuyruk",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.redash.url");
        },
        kind: "text",
        placeholder: "https://redash.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.redash.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.redash.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.redash.apiKey");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.redash.apiKeyHelp");
        },
      },
      {
        key: "workers",
        get label() {
          return t("monitorTypes.f.redash.workers");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.redash.workersHelp");
        },
      },
      {
        key: "min_workers",
        get label() {
          return t("monitorTypes.f.redash.minWorkers");
        },
        kind: "number",
        def: 1,
        min: 0,
        max: 1000,
        showIf: (v) => String(v.workers) === "true",
        get help() {
          return t("monitorTypes.f.redash.minWorkersHelp");
        },
      },
      {
        key: "max_queue",
        get label() {
          return t("monitorTypes.f.redash.maxQueue");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000000,
        get help() {
          return t("monitorTypes.f.redash.maxQueueHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "healthchecks",
    label: "Healthchecks.io",
    badge: "HCIO",
    get desc() {
      return t("monitorTypes.types.healthchecks.desc");
    },
    get about() {
      return t("monitorTypes.types.healthchecks.about");
    },
    icon: "server",
    category: "system",
    keywords: "healthchecks healthchecks.io cron heartbeat dead man switch zamanlanmış iş sinyal",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.healthchecks.url");
        },
        kind: "text",
        placeholder: "https://healthchecks.io",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.healthchecks.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.healthchecks.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.healthchecks.apiKey");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.healthchecks.apiKeyHelp");
        },
      },
      {
        key: "names",
        get label() {
          return t("monitorTypes.f.healthchecks.names");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.healthchecks.namesHelp");
        },
      },
      {
        key: "tags",
        get label() {
          return t("monitorTypes.f.healthchecks.tags");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.healthchecks.tagsHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.healthchecks.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.healthchecks.maxDownHelp");
        },
      },
      {
        key: "grace_down",
        get label() {
          return t("monitorTypes.f.healthchecks.graceDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.healthchecks.graceDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "coder",
    label: "Coder",
    badge: "CDR",
    get desc() {
      return t("monitorTypes.types.coder.desc");
    },
    get about() {
      return t("monitorTypes.types.coder.about");
    },
    icon: "server",
    category: "system",
    keywords: "coder workspace geliştirme ortamı devcontainer cde remote development",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.coder.url");
        },
        kind: "text",
        placeholder: "https://coder.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+([/?#]\S*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.coder.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.coder.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.coder.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.coder.tokenHelp");
        },
      },
      {
        key: "ignore_sections",
        get label() {
          return t("monitorTypes.f.coder.ignore");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "workspace_proxy",
        get help() {
          return t("monitorTypes.f.coder.ignoreHelp");
        },
      },
      {
        key: "warn_down",
        get label() {
          return t("monitorTypes.f.coder.warnDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.coder.warnDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "netbird",
    label: "NetBird",
    badge: "NBRD",
    get desc() {
      return t("monitorTypes.types.netbird.desc");
    },
    get about() {
      return t("monitorTypes.types.netbird.about");
    },
    icon: "router",
    category: "network",
    keywords: "netbird wireguard vpn mesh peer eş overlay zero trust",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.netbird.url");
        },
        kind: "text",
        placeholder: "https://api.netbird.io",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.netbird.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.netbird.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.netbird.token");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.netbird.tokenHelp");
        },
      },
      {
        key: "peers",
        get label() {
          return t("monitorTypes.f.netbird.peers");
        },
        kind: "text",
        optional: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.netbird.peersHelp");
        },
      },
      {
        key: "group",
        get label() {
          return t("monitorTypes.f.netbird.group");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.netbird.groupHelp");
        },
      },
      {
        key: "max_offline",
        get label() {
          return t("monitorTypes.f.netbird.maxOffline");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.netbird.maxOfflineHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "dnsdist",
    label: "dnsdist",
    badge: "DDST",
    get desc() {
      return t("monitorTypes.types.dnsdist.desc");
    },
    get about() {
      return t("monitorTypes.types.dnsdist.about");
    },
    icon: "router",
    category: "network",
    keywords: "dnsdist dns load balancer yük dengeleyici powerdns pdns backend pool havuz 8083",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.dnsdist.url");
        },
        kind: "text",
        placeholder: "http://10.0.0.5:8083",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i,
        get patternMsg() {
          return t("monitorTypes.f.dnsdist.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.dnsdist.urlHelp");
        },
      },
      {
        key: "api_key",
        get label() {
          return t("monitorTypes.f.dnsdist.apiKey");
        },
        kind: "secret",
        required: true,
        get help() {
          return t("monitorTypes.f.dnsdist.apiKeyHelp");
        },
      },
      {
        key: "pool",
        get label() {
          return t("monitorTypes.f.dnsdist.pool");
        },
        kind: "text",
        optional: true,
        get help() {
          return t("monitorTypes.f.dnsdist.poolHelp");
        },
      },
      {
        key: "max_down",
        get label() {
          return t("monitorTypes.f.dnsdist.maxDown");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000,
        get help() {
          return t("monitorTypes.f.dnsdist.maxDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "rspamd",
    label: "Rspamd",
    badge: "RSPD",
    get desc() {
      return t("monitorTypes.types.rspamd.desc");
    },
    get about() {
      return t("monitorTypes.types.rspamd.about");
    },
    icon: "shield",
    category: "network",
    keywords: "rspamd spam antispam istenmeyen posta mail controller denetleyici reject reddedilen",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.rspamd.url");
        },
        kind: "text",
        placeholder: "http://mail.example.com:11334",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s?#@]+$/i,
        get patternMsg() {
          return t("monitorTypes.f.rspamd.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.rspamd.urlHelp");
        },
      },
      {
        key: "password",
        get label() {
          return t("common.password");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.rspamd.passwordHelp");
        },
      },
      {
        key: "max_reject_pct",
        get label() {
          return t("monitorTypes.f.rspamd.maxReject");
        },
        kind: "number",
        def: 50,
        min: 0,
        max: 100,
        get help() {
          return t("monitorTypes.f.rspamd.maxRejectHelp");
        },
      },
      {
        key: "min_scanned",
        get label() {
          return t("monitorTypes.f.rspamd.minScanned");
        },
        kind: "number",
        def: 20,
        min: 0,
        max: 1000000,
        get help() {
          return t("monitorTypes.f.rspamd.minScannedHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "nextcloud",
    label: "Nextcloud",
    badge: "NC",
    get desc() {
      return t("monitorTypes.types.nextcloud.desc");
    },
    get about() {
      return t("monitorTypes.types.nextcloud.about");
    },
    icon: "server",
    category: "system",
    keywords: "nextcloud owncloud bulut cloud dosya status.php serverinfo bakım maintenance disk güncelleme update",
    fields: [
      {
        key: "url",
        get label() {
          return t("monitorTypes.f.nextcloud.url");
        },
        kind: "text",
        placeholder: "https://bulut.example.com",
        required: true,
        wide: true,
        mono: true,
        suggestName: true,
        pattern: /^https?:\/\/[^\s?#@]+$/i,
        get patternMsg() {
          return t("monitorTypes.f.nextcloud.urlMsg");
        },
        get help() {
          return t("monitorTypes.f.nextcloud.urlHelp");
        },
      },
      {
        key: "token",
        get label() {
          return t("monitorTypes.f.nextcloud.token");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.nextcloud.tokenHelp");
        },
      },
      {
        key: "min_free_gb",
        get label() {
          return t("monitorTypes.f.nextcloud.minFree");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000,
        get help() {
          return t("monitorTypes.f.nextcloud.minFreeHelp");
        },
      },
      {
        key: "updates_down",
        get label() {
          return t("monitorTypes.f.nextcloud.updatesDown");
        },
        kind: "bool",
        get help() {
          return t("monitorTypes.f.nextcloud.updatesDownHelp");
        },
      },
      ignoreTls({ showIf: (v) => /^https:/i.test(String(v.url ?? "")) }),
    ],
  },
  {
    key: "openvpn",
    label: "OpenVPN",
    badge: "OVPN",
    get desc() {
      return t("monitorTypes.types.openvpn.desc");
    },
    get about() {
      return t("monitorTypes.types.openvpn.about");
    },
    icon: "shield",
    category: "network",
    keywords: "openvpn vpn tünel tunnel management yönetim client istemci bağlı connected",
    fields: [
      host(() => t("monitorTypes.ph.openvpnHost")),
      port(7505),
      {
        key: "password",
        get label() {
          return t("common.password");
        },
        kind: "secret",
        optional: true,
        get help() {
          return t("monitorTypes.f.openvpn.passwordHelp");
        },
      },
      {
        key: "min_clients",
        get label() {
          return t("monitorTypes.f.openvpn.min");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.openvpn.minHelp");
        },
      },
      {
        key: "max_clients",
        get label() {
          return t("monitorTypes.f.openvpn.max");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100000,
        get help() {
          return t("monitorTypes.f.openvpn.maxHelp");
        },
      },
      {
        key: "clients",
        get label() {
          return t("monitorTypes.f.openvpn.clients");
        },
        kind: "text",
        optional: true,
        mono: true,
        wide: true,
        placeholder: "ofis-router,depo",
        get help() {
          return t("monitorTypes.f.openvpn.clientsHelp");
        },
      },
    ],
  },
  {
    key: "beanstalkd",
    label: "Beanstalkd",
    badge: "BSTK",
    get desc() {
      return t("monitorTypes.types.beanstalkd.desc");
    },
    get about() {
      return t("monitorTypes.types.beanstalkd.about");
    },
    icon: "layers",
    category: "network",
    keywords: "beanstalkd beanstalk kuyruk queue job iş tube tüp buried gömülü ready hazır worker",
    fields: [
      host(() => t("monitorTypes.ph.beanstalkdHost")),
      port(11300),
      {
        key: "tubes",
        get label() {
          return t("monitorTypes.f.beanstalkd.tubes");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "default,mail",
        get help() {
          return t("monitorTypes.f.beanstalkd.tubesHelp");
        },
      },
      {
        key: "ready_limit",
        get label() {
          return t("monitorTypes.f.beanstalkd.ready");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000000,
        pattern: /^\d{1,10}$/,
        get help() {
          return t("monitorTypes.f.beanstalkd.readyHelp");
        },
      },
      {
        key: "buried_limit",
        get label() {
          return t("monitorTypes.f.beanstalkd.buried");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000000,
        pattern: /^\d{1,10}$/,
        get help() {
          return t("monitorTypes.f.beanstalkd.buriedHelp");
        },
      },
    ],
  },
  {
    key: "gearman",
    label: "Gearman",
    badge: "GMAN",
    get desc() {
      return t("monitorTypes.types.gearman.desc");
    },
    get about() {
      return t("monitorTypes.types.gearman.about");
    },
    icon: "layers",
    category: "network",
    keywords: "gearman gearmand kuyruk queue job iş function işlev worker işçi",
    fields: [
      host(() => t("monitorTypes.ph.gearmanHost")),
      port(4730),
      {
        key: "functions",
        get label() {
          return t("monitorTypes.f.gearman.functions");
        },
        kind: "text",
        optional: true,
        mono: true,
        placeholder: "resize,send_mail",
        get help() {
          return t("monitorTypes.f.gearman.functionsHelp");
        },
      },
      {
        key: "min_workers",
        get label() {
          return t("monitorTypes.f.gearman.workers");
        },
        kind: "number",
        def: 1,
        min: 0,
        max: 100000,
        pattern: /^\d{1,6}$/,
        get help() {
          return t("monitorTypes.f.gearman.workersHelp");
        },
      },
      {
        key: "queue_limit",
        get label() {
          return t("monitorTypes.f.gearman.queue");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 1000000000,
        pattern: /^\d{1,10}$/,
        get help() {
          return t("monitorTypes.f.gearman.queueHelp");
        },
      },
    ],
  },
  {
    key: "zookeeper",
    label: "ZooKeeper",
    badge: "ZK",
    get desc() {
      return t("monitorTypes.types.zookeeper.desc");
    },
    get about() {
      return t("monitorTypes.types.zookeeper.about");
    },
    icon: "memory",
    category: "database",
    keywords: "zookeeper zk kafka mntr srvr ruok quorum leader follower lider takipçi",
    fields: [
      host(() => t("monitorTypes.ph.zookeeperHost")),
      port(2181),
      {
        key: "mode",
        get label() {
          return t("monitorTypes.f.zookeeper.mode");
        },
        kind: "select",
        def: "",
        advanced: true,
        options: [
          opt("", "monitorTypes.f.zookeeper.modeAny"),
          { v: "leader", l: "leader" },
          { v: "follower", l: "follower" },
          { v: "standalone", l: "standalone" },
        ],
        get help() {
          return t("monitorTypes.f.zookeeper.modeHelp");
        },
      },
      {
        key: "max_outstanding",
        get label() {
          return t("monitorTypes.f.zookeeper.maxOut");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10000000,
        pattern: /^\d{1,8}$/,
        advanced: true,
        get help() {
          return t("monitorTypes.f.zookeeper.maxOutHelp");
        },
      },
      {
        key: "min_followers",
        get label() {
          return t("monitorTypes.f.zookeeper.minFol");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 100,
        pattern: /^\d{1,3}$/,
        advanced: true,
        get help() {
          return t("monitorTypes.f.zookeeper.minFolHelp");
        },
      },
    ],
  },
  {
    key: "mongodb",
    label: "MongoDB",
    badge: "MONGO",
    get desc() {
      return t("monitorTypes.types.mongodb.desc");
    },
    icon: "leaf",
    category: "database",
    keywords: "mongo nosql atlas",
    fields: [
      {
        key: "uri",
        get label() {
          return t("monitorTypes.f.mongo.uri");
        },
        kind: "secret",
        get placeholder() {
          return t("monitorTypes.ph.mongoUri");
        },
        required: true,
        wide: true,
        pattern: /^mongodb(\+srv)?:\/\/\S+$/,
        get patternMsg() {
          return t("monitorTypes.f.mongo.uriMsg");
        },
        get help() {
          return t("monitorTypes.f.mongo.uriHelp");
        },
      },
      {
        key: "database",
        get label() {
          return t("monitorTypes.f.database");
        },
        kind: "text",
        placeholder: "admin",
        advanced: true,
        get help() {
          return t("monitorTypes.f.mongo.dbHelp");
        },
      },
      {
        key: "role",
        get label() {
          return t("monitorTypes.f.mongo.role");
        },
        kind: "select",
        def: "",
        advanced: true,
        options: [
          opt("", "monitorTypes.f.mongo.roleAny"),
          opt("primary", "monitorTypes.f.mongo.rolePrimary"),
          opt("secondary", "monitorTypes.f.mongo.roleSecondary"),
        ],
        get section() {
          return t("monitorTypes.f.mongo.rsSection");
        },
        get sectionHelp() {
          return t("monitorTypes.f.mongo.rsSectionHelp");
        },
        get help() {
          return t("monitorTypes.f.mongo.roleHelp");
        },
      },
      {
        key: "replset_check",
        get label() {
          return t("monitorTypes.f.mongo.rsCheck");
        },
        kind: "bool",
        advanced: true,
        get help() {
          return t("monitorTypes.f.mongo.rsCheckHelp");
        },
      },
      {
        key: "max_unhealthy",
        get label() {
          return t("monitorTypes.f.mongo.maxUnhealthy");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 50,
        pattern: /^\d{1,2}$/,
        get patternMsg() {
          return t("monitorTypes.f.mongo.maxUnhealthyMsg");
        },
        advanced: true,
        get help() {
          return t("monitorTypes.f.mongo.maxUnhealthyHelp");
        },
      },
      {
        key: "max_lag_sec",
        get label() {
          return t("monitorTypes.f.mongo.maxLag");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 86400,
        pattern: /^\d{1,5}$/,
        get patternMsg() {
          return t("monitorTypes.f.mongo.maxLagMsg");
        },
        advanced: true,
        get help() {
          return t("monitorTypes.f.mongo.maxLagHelp");
        },
      },
    ],
  },

  // Sistem ve sinyaller
  {
    key: "docker",
    get label() {
      return t("monitorTypes.types.docker.label");
    },
    badge: "DOCKER",
    get desc() {
      return t("monitorTypes.types.docker.desc");
    },
    icon: "box",
    category: "system",
    keywords: "container konteyner compose",
    fields: [
      {
        key: "container",
        get label() {
          return t("monitorTypes.f.docker.container");
        },
        kind: "text",
        placeholder: "web-1",
        required: true,
        mono: true,
        wide: true,
        suggestName: true,
      },
      {
        key: "endpoint",
        get label() {
          return t("monitorTypes.f.docker.endpoint");
        },
        kind: "text",
        def: "unix:///var/run/docker.sock",
        mono: true,
        wide: true,
        get help() {
          return t("monitorTypes.f.docker.endpointHelp");
        },
      },
    ],
  },
  {
    key: "push",
    label: "Push",
    badge: "PUSH",
    get desc() {
      return t("monitorTypes.types.push.desc");
    },
    icon: "inbox",
    category: "system",
    keywords: "heartbeat cron sinyal",
    timeout: false,
    upsideDown: false, // sinyal gelmemesi zaten kesintidir; ters mod anlamsız
    remote: false,
  },
  {
    key: "incoming",
    get label() {
      return t("monitorTypes.types.incoming.label");
    },
    badge: "ALERT",
    get desc() {
      return t("monitorTypes.types.incoming.desc");
    },
    get about() {
      return t("monitorTypes.types.incoming.about");
    },
    icon: "inbox",
    category: "system",
    keywords:
      "alertmanager grafana prometheus webhook gelen uyarı incoming alert",
    timeout: false,
    upsideDown: false,
    remote: false,
    fields: [
      {
        key: "down_severities",
        get label() {
          return t("monitorTypes.f.incoming.severities");
        },
        kind: "text",
        def: "critical, error, page",
        mono: true,
        wide: true,
        get help() {
          return t("monitorTypes.f.incoming.severitiesHelp");
        },
      },
      {
        key: "auto_resolve_min",
        get label() {
          return t("monitorTypes.f.incoming.autoResolve");
        },
        kind: "number",
        def: 0,
        min: 0,
        max: 10080,
        get help() {
          return t("monitorTypes.f.incoming.autoResolveHelp");
        },
      },
      {
        key: "allow_ips",
        get label() {
          return t("monitorTypes.f.incoming.allowIps");
        },
        kind: "textarea",
        optional: true,
        advanced: true,
        mono: true,
        placeholder: "10.0.0.0/8",
        get help() {
          return t("monitorTypes.f.incoming.allowIpsHelp");
        },
      },
      {
        key: "server_label",
        get label() {
          return t("monitorTypes.f.incoming.serverLabel");
        },
        kind: "text",
        def: "instance",
        optional: true,
        advanced: true,
        mono: true,
        get help() {
          return t("monitorTypes.f.incoming.serverLabelHelp");
        },
      },
      {
        key: "map_alerts",
        get label() {
          return t("monitorTypes.f.incoming.mapAlerts");
        },
        kind: "text",
        optional: true,
        advanced: true,
        mono: true,
        placeholder: "data.alerts",
        get help() {
          return t("monitorTypes.f.incoming.mapAlertsHelp");
        },
      },
      {
        key: "map_status",
        get label() {
          return t("monitorTypes.f.incoming.mapStatus");
        },
        kind: "text",
        optional: true,
        advanced: true,
        mono: true,
        placeholder: "event.status",
        get help() {
          return t("monitorTypes.f.incoming.mapStatusHelp");
        },
      },
      {
        key: "map_resolved",
        get label() {
          return t("monitorTypes.f.incoming.mapResolved");
        },
        kind: "text",
        optional: true,
        advanced: true,
        mono: true,
        placeholder: "resolved, ok, 0",
        get help() {
          return t("monitorTypes.f.incoming.mapResolvedHelp");
        },
      },
      {
        key: "map_title",
        get label() {
          return t("monitorTypes.f.incoming.mapTitle");
        },
        kind: "text",
        optional: true,
        advanced: true,
        mono: true,
        placeholder: "trigger.name",
        get help() {
          return t("monitorTypes.f.incoming.mapTitleHelp");
        },
      },
      {
        key: "map_message",
        get label() {
          return t("monitorTypes.f.incoming.mapMessage");
        },
        kind: "text",
        optional: true,
        advanced: true,
        mono: true,
        placeholder: "trigger.description",
        get help() {
          return t("monitorTypes.f.incoming.mapMessageHelp");
        },
      },
      {
        key: "map_fingerprint",
        get label() {
          return t("monitorTypes.f.incoming.mapFingerprint");
        },
        kind: "text",
        optional: true,
        advanced: true,
        mono: true,
        placeholder: "event.id",
        get help() {
          return t("monitorTypes.f.incoming.mapFingerprintHelp");
        },
      },
      {
        key: "map_severity",
        get label() {
          return t("monitorTypes.f.incoming.mapSeverity");
        },
        kind: "text",
        optional: true,
        advanced: true,
        mono: true,
        placeholder: "event.severity",
        get help() {
          return t("monitorTypes.f.incoming.mapSeverityHelp");
        },
      },
      {
        key: "map_url",
        get label() {
          return t("monitorTypes.f.incoming.mapUrl");
        },
        kind: "text",
        optional: true,
        advanced: true,
        mono: true,
        placeholder: "event.url",
        get help() {
          return t("monitorTypes.f.incoming.mapUrlHelp");
        },
      },
    ],
  },
  {
    key: "manual",
    get label() {
      return t("monitorTypes.types.manual.label");
    },
    get badge() {
      return t("monitorTypes.types.manual.badge");
    },
    get desc() {
      return t("monitorTypes.types.manual.desc");
    },
    get about() {
      return t("monitorTypes.types.manual.about");
    },
    icon: "edit",
    category: "system",
    keywords: "manual elle el ile durum status",
    timeout: false,
    upsideDown: false,
    remote: false,
  },
  {
    key: "group",
    get label() {
      return t("monitorTypes.types.group.label");
    },
    get badge() {
      return t("monitorTypes.types.group.badge");
    },
    get desc() {
      return t("monitorTypes.types.group.desc");
    },
    icon: "layers",
    category: "system",
    keywords: "group grup",
    timeout: false,
    upsideDown: false,
    remote: false,
  },
];

const whenProxy = (v: Record<string, string>) => !!v.proxy_url?.trim();
const whenOAuth = (v: Record<string, string>) => !!v.oauth_token_url?.trim();

/** HTTP monitörünün gelişmiş bölümündeki ek alanlar (proxy, mTLS, OAuth2). */
export const HTTP_EXTRA_FIELDS: CfgField[] = [
  {
    key: "proxy_url",
    get label() {
      return t("monitorTypes.f.http.proxyUrl");
    },
    kind: "text",
    placeholder: "socks5://10.0.0.5:1080",
    mono: true,
    wide: true,
    section: "Proxy",
    get help() {
      return t("monitorTypes.f.http.proxyHelp");
    },
    pattern: /^(https?|socks5h?):\/\/\S+$/i,
    get patternMsg() {
      return t("monitorTypes.f.http.proxyMsg");
    },
  },
  {
    key: "proxy_user",
    get label() {
      return t("monitorTypes.f.http.proxyUser");
    },
    kind: "text",
    showIf: whenProxy,
  },
  {
    key: "proxy_pass",
    get label() {
      return t("monitorTypes.f.http.proxyPass");
    },
    kind: "secret",
    showIf: whenProxy,
  },
  {
    key: "tls_cert",
    get label() {
      return t("monitorTypes.f.http.tlsCert");
    },
    kind: "pem",
    placeholder: "-----BEGIN CERTIFICATE-----",
    get section() {
      return t("monitorTypes.f.http.mtlsSection");
    },
    get sectionHelp() {
      return t("monitorTypes.f.http.mtlsHelp");
    },
  },
  {
    key: "tls_key",
    get label() {
      return t("monitorTypes.f.http.tlsKey");
    },
    kind: "pem",
    secret: true,
    placeholder: "-----BEGIN PRIVATE KEY-----",
  },
  {
    key: "tls_ca",
    get label() {
      return t("monitorTypes.f.http.tlsCa");
    },
    kind: "pem",
    placeholder: "-----BEGIN CERTIFICATE-----",
    get help() {
      return t("monitorTypes.f.http.tlsCaHelp");
    },
  },
  {
    key: "oauth_token_url",
    get label() {
      return t("monitorTypes.f.http.tokenUrl");
    },
    kind: "url",
    get placeholder() {
      return t("monitorTypes.ph.oauthTokenUrl");
    },
    wide: true,
    get section() {
      return t("monitorTypes.f.http.oauthSection");
    },
    get sectionHelp() {
      return t("monitorTypes.f.http.oauthHelp");
    },
  },
  {
    key: "oauth_client_id",
    get label() {
      return t("monitorTypes.f.http.clientId");
    },
    kind: "text",
    showIf: whenOAuth,
  },
  {
    key: "oauth_client_secret",
    get label() {
      return t("monitorTypes.f.http.clientSecret");
    },
    kind: "secret",
    showIf: whenOAuth,
  },
  {
    key: "oauth_scopes",
    get label() {
      return t("monitorTypes.f.http.scopes");
    },
    kind: "text",
    get placeholder() {
      return t("monitorTypes.ph.oauthScopes");
    },
    optional: true,
    showIf: whenOAuth,
  },
  {
    key: "oauth_auth_style",
    get label() {
      return t("monitorTypes.f.http.authStyle");
    },
    kind: "select",
    def: "header",
    showIf: whenOAuth,
    options: [
      opt("header", "monitorTypes.f.http.authHeader"),
      opt("body", "monitorTypes.f.http.authBody"),
    ],
  },
];

const BY_KEY = new Map<string, MonitorTypeDef>(
  MONITOR_TYPES.map((d) => [d.key, d]),
);

export function typeDef(key: string): MonitorTypeDef | undefined {
  return BY_KEY.get(key);
}

/** Rozet metni; bilinmeyen (sonradan eklenmiş) tiplerde tip adının büyük harfi. */
export function typeLabel(key: string): string {
  return BY_KEY.get(key)?.badge ?? key.toLocaleUpperCase("tr");
}

/** Tip seçicideki tam ad. */
export function typeName(key: string): string {
  return BY_KEY.get(key)?.label ?? key;
}

export const hasTimeout = (key: string) => BY_KEY.get(key)?.timeout !== false;
export const hasUpsideDown = (key: string) =>
  BY_KEY.get(key)?.upsideDown !== false;
/** Kontrol noktalarında çalıştırılabilir mi (push ve grup hayır). */
export const isRemoteCapable = (key: string) =>
  BY_KEY.get(key)?.remote !== false;

/** Adresi tarayıcıda açılabilen tipler (hedef bağlantı olarak gösterilir). */
export const isWebTarget = (key: string) => key === "http";

export type GroupMode = "any_down" | "all_down" | "percent_down";
export const GROUP_MODES: { v: GroupMode; l: string }[] = [
  {
    v: "any_down",
    get l() {
      return t("monitorTypes.groupModes.anyDown");
    },
  },
  {
    v: "all_down",
    get l() {
      return t("monitorTypes.groupModes.allDown");
    },
  },
  {
    v: "percent_down",
    get l() {
      return t("monitorTypes.groupModes.percentDown");
    },
  },
];

/**
 * Hedef metni gösterim için: sunucu bazı tiplerde (ör. MongoDB) hedefi maskeli
 * ayardan ürettiğinde maske URL-kodlu gelir; okunaklı maskeye çevrilir.
 */
export const displayTarget = (target: string) =>
  target.replace(/(%E2%80%A2)+/gi, "••••••");

/**
 * Grup monitörünün hedefi: sunucu "3 monitör" diye saklar; geçerli dilde alt
 * monitör sayısı olarak yazılır (izleyicide ayar gizliyse hedefteki sayıdan).
 */
export function groupTarget(
  config: Record<string, unknown> | undefined,
  target: string,
): string {
  const ids = config?.monitor_ids;
  const n = Array.isArray(ids)
    ? ids.length
    : Number(/^(\d+)\b/.exec(target)?.[1] ?? NaN);
  return Number.isFinite(n)
    ? t("monitorTypes.childCount", { count: n })
    : target;
}

/** Listede gösterilecek kısa hedef: web adreslerinde alan adı, diğerlerinde hedefin kendisi. */
export function shortTarget(
  type: string,
  target: string,
  config?: Record<string, unknown>,
): string {
  if (!target) return "";
  if (type === "group") return groupTarget(config, target);
  if (isWebTarget(type)) {
    try {
      return new URL(target).host;
    } catch {
      /* ayrıştırılamazsa olduğu gibi */
    }
  }
  return displayTarget(target);
}

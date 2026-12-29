// Go sunucusunun REST API'si için tipler ve küçük bir fetch sarmalayıcısı.

import { i18n, t, type Locale } from "./i18n";

export const MASK = "••••••";

export const STATUS_DOWN = 0;
export const STATUS_UP = 1;
export const STATUS_PENDING = 2;
export const STATUS_MAINTENANCE = 3;

/** Bilinen tipler; yeni tip eklenirken monitorTypes.ts'teki kayıt defterine de eklenir. */
export type MonitorType =
  | "http"
  | "tcp"
  | "ping"
  | "dns"
  | "tlscert"
  | "smtp"
  | "rbl"
  | "mailauth"
  | "snds"
  | "statuspage"
  | "ct"
  | "ntp"
  | "udp"
  | "sip"
  | "radius"
  | "ldap"
  | "gameserver"
  | "mailrt"
  | "sftp"
  | "ssh"
  | "ftp"
  | "imap"
  | "pop3"
  | "rabbitmq"
  | "elasticsearch"
  | "haproxy"
  | "proxmox"
  | "s3"
  | "http_steps"
  | "kafka"
  | "websocket"
  | "grpc"
  | "mqtt"
  | "snmp"
  | "mysql"
  | "postgres"
  | "mssql"
  | "redis"
  | "memcached"
  | "zookeeper"
  | "beanstalkd"
  | "gearman"
  | "clamav"
  | "rspamd"
  | "openvpn"
  | "unbound"
  | "nextcloud"
  | "vault"
  | "consul"
  | "nomad"
  | "syncthing"
  | "dnsfilter"
  | "couchdb"
  | "couchbase"
  | "alertmanager"
  | "patroni"
  | "prom_targets"
  | "traefik"
  | "caddy"
  | "envoy"
  | "kong"
  | "kafka_connect"
  | "jenkins"
  | "logstash"
  | "flink"
  | "spark"
  | "hdfs"
  | "trino"
  | "scylla"
  | "celery"
  | "airflow"
  | "minio"
  | "seaweedfs"
  | "garage"
  | "apisix"
  | "woodpecker"
  | "teamcity"
  | "redpanda"
  | "portainer"
  | "rundeck"
  | "zeebe"
  | "n8n"
  | "sonarqube"
  | "prefect"
  | "jitsi"
  | "pushgateway"
  | "keycloak"
  | "gitlab"
  | "tomcat"
  | "proxysql"
  | "maxscale"
  | "arangodb"
  | "mattermost"
  | "zammad"
  | "ksqldb"
  | "quickwit"
  | "vespa"
  | "dnsdist"
  | "netbird"
  | "homeassistant"
  | "unraid"
  | "openmediavault"
  | "synology"
  | "artifactory"
  | "fortigate"
  | "coder"
  | "healthchecks"
  | "redash"
  | "ollama"
  | "vllm"
  | "triton"
  | "litellm"
  | "tyk"
  | "tgi"
  | "langfuse"
  | "unleash"
  | "openfga"
  | "mlflow"
  | "hasura"
  | "pocketbase"
  | "directus"
  | "paperless"
  | "kratos"
  | "bookstack"
  | "plausible"
  | "gotify"
  | "gotenberg"
  | "routeros"
  | "vcenter"
  | "gitea"
  | "graylog"
  | "netdata"
  | "glances"
  | "scrutiny"
  | "changedetection"
  | "sabnzbd"
  | "pbs"
  | "beszel"
  | "coolify"
  | "headscale"
  | "tailscale"
  | "grafana"
  | "loki"
  | "emqx"
  | "technitium"
  | "mailcow"
  | "sentry"
  | "xenorchestra"
  | "influxdb"
  | "kapacitor"
  | "kopia"
  | "duplicati"
  | "speedtest"
  | "traccar"
  | "qbittorrent"
  | "transmission"
  | "watchtower"
  | "nzbget"
  | "bazarr"
  | "synapse"
  | "deluge"
  | "flaresolverr"
  | "mosquitto"
  | "wordpress"
  | "cpanel"
  | "plesk"
  | "hestia"
  | "directadmin"
  | "github_runners"
  | "azure_agents"
  | "azure_pipeline"
  | "buildkite_agents"
  | "buildkite_build"
  | "bitrise_build"
  | "codemagic_build"
  | "bamboo_build"
  | "buddy_pipeline"
  | "aws_codepipeline"
  | "aws_codebuild"
  | "aws_codedeploy"
  | "aws_beanstalk"
  | "aws_cloudformation"
  | "aws_ecs"
  | "aws_lambda"
  | "aws_cloudwatch"
  | "aws_rds"
  | "aws_rds_cluster"
  | "aws_config"
  | "aws_secrets"
  | "aws_kms"
  | "aws_storage_gateway"
  | "aws_elasticache"
  | "aws_ec2_status"
  | "aws_sqs"
  | "aws_backup"
  | "aws_stepfunctions"
  | "aws_glue"
  | "aws_batch"
  | "aws_elb_targets"
  | "aws_route53_health"
  | "aws_acm"
  | "aws_ses"
  | "aws_msk"
  | "aws_mq"
  | "aws_sagemaker"
  | "aws_emr"
  | "aws_fsx"
  | "aws_efs"
  | "aws_firehose"
  | "aws_network_firewall"
  | "aws_vpn"
  | "aws_tgw"
  | "aws_mwaa"
  | "aws_dms"
  | "aws_transfer"
  | "aws_workspaces"
  | "aws_datasync"
  | "aws_eks"
  | "aws_dynamodb"
  | "aws_apprunner"
  | "aws_redshift"
  | "aws_autoscaling"
  | "gcp_cloudbuild"
  | "gcp_cloudrun"
  | "spinnaker_pipeline"
  | "harness_pipeline"
  | "vercel_deployment"
  | "netlify_deploy"
  | "render_deploy"
  | "heroku_release"
  | "railway_deploy"
  | "koyeb_deploy"
  | "dokploy_deploy"
  | "scalingo_deploy"
  | "upsun_activity"
  | "coolify_deploy"
  | "northflank_build"
  | "amplify_job"
  | "flyio_machines"
  | "doapp_deploy"
  | "cfpages_deploy"
  | "github_workflow"
  | "github_queue"
  | "gitea_actions"
  | "gitlab_runners"
  | "gitlab_pipeline"
  | "jenkins_job"
  | "teamcity_build"
  | "woodpecker_pipeline"
  | "drone_build"
  | "travis_build"
  | "appveyor_build"
  | "semaphore_pipeline"
  | "bitbucket_pipeline"
  | "concourse_job"
  | "gocd_pipeline"
  | "argo_workflows"
  | "circleci_pipeline"
  | "aria2"
  | "urbackup"
  | "omada"
  | "immich"
  | "jellyfin"
  | "emby"
  | "plex"
  | "authentik"
  | "wazuh"
  | "npm"
  | "librenms"
  | "octopus"
  | "ovirt"
  | "rancher"
  | "truenas"
  | "prtg"
  | "nagiosxi"
  | "zabbix"
  | "icinga2"
  | "checkmk"
  | "openwrt"
  | "opnsense"
  | "unifi"
  | "veeam"
  | "awx"
  | "cloudflared"
  | "kuma_status"
  | "argocd"
  | "openproject"
  | "chatwoot"
  | "frigate"
  | "gatus"
  | "arr"
  | "supabase"
  | "listmonk"
  | "yugabyte"
  | "yarn"
  | "storm"
  | "dgraph"
  | "centrifugo"
  | "tempo"
  | "vmalert"
  | "qdrant"
  | "weaviate"
  | "milvus"
  | "doris"
  | "pinot"
  | "manticore"
  | "nifi"
  | "fluentd"
  | "pgpool"
  | "nexus"
  | "cockroach"
  | "harbor"
  | "solr"
  | "bind"
  | "powerdns"
  | "etcd"
  | "nats"
  | "clickhouse"
  | "pgbouncer"
  | "mongodb"
  | "docker"
  | "push"
  | "incoming"
  | "manual"
  | "group";

export interface IncomingTokenState {
  exists: boolean;
  created_at?: number;
  last_used_at?: number;
  token?: string;
}

export interface IncomingAlert {
  monitor_id: number;
  fingerprint: string;
  incident_id?: number;
  status: string;
  severity: string;
  first_seen: number;
  last_seen: number;
  title?: string;
}

export type Role = "admin" | "editor" | "viewer";

/** Bekleyen kullanıcı daveti (ÜRÜN-79). */
export interface UserInvite {
  id: number;
  email: string;
  role: Role;
  display_name: string;
  invited_by: string;
  created_at: number;
  expires_at: number;
}

export interface User {
  id: number;
  username: string;
  display_name: string;
  role: Role;
  must_change_password: boolean;
  all_monitors: boolean;
  two_factor_enabled: boolean;
  /** 2FA zorunlu ve hesapta kapalı (ÜRÜN-54): yalnız 2FA kurulum ekranı açılır. */
  two_factor_required?: boolean;
  /** Sunucular ekranı açık mı (kısıtlı izleyicide kendisine sunucu atanmışsa). Eski sunucuda gelmez. */
  servers?: boolean;
  /** Arayüz dili tercihi; "" = tarayıcı dili. Eski sunucuda gelmez. */
  lang?: "" | Locale;
  /** Pro müşteri kapsamında (rol/izinler müşteriden gelir). Eski sunucuda gelmez. */
  scoped?: boolean;
  /** İsteğe bağlı e-posta (şifre sıfırlama); eski sunucuda gelmez. */
  email?: string;
  /** Hesap bir OIDC/SSO sağlayıcısına bağlı. */
  oidc?: boolean;
  /** Arayüz teması tercihi: "" (sistem) | light | dark. */
  theme?: "" | "light" | "dark";
}

/** Kullanıcılar sayfasındaki kayıt (yalnızca yönetici). */
export interface UserRecord extends User {
  disabled: boolean;
  /** Görebildiği monitörler (açık seçim + etiket kuralları). */
  monitor_ids: number[] | null;
  /** Açık seçim ve etiket kuralları (eski sunucuda gelmez → monitor_ids / yok). */
  picked_monitor_ids?: number[] | null;
  tag_rules?: TagRule[] | null;
  server_ids?: number[] | null;
  last_login_at: number;
  created_at: number;
}

export interface UserInput {
  display_name: string;
  /** Yok = değişmez; "" = kaldır. */
  email?: string;
  role: Role;
  disabled: boolean;
  all_monitors: boolean;
  monitor_ids: number[];
  server_ids: number[];
  /** Etiket kuralları (açık seçime ek). */
  tag_rules?: TagRule[];
}

export interface UserCreateInput extends UserInput {
  username: string;
  password: string;
}

/** İşlem kaydı süzgeçleri (boş alanlar süzmez). */
export interface AuditQuery {
  before?: number;
  limit?: number;
  user?: string;
  /** Tam eylem kodu ("monitor.delete") ya da nokta ile biten alan öneki ("monitor."). */
  action?: string;
  from?: number;
  to?: number;
  q?: string;
}

export interface AuditFacets {
  users: string[];
  actions: string[];
}

export interface AuditEntry {
  id: number;
  time: number;
  user_id: number;
  username: string;
  action: string;
  target_type: string;
  target_id: number;
  target_name: string;
  detail: string;
  ip: string;
}

export type LoginResult =
  | { user: User; two_factor_required?: undefined }
  | { two_factor_required: true; challenge: string };

export interface TwoFactorStatus {
  enabled: boolean;
  recovery_codes_left: number;
}

export interface TwoFactorSetup {
  secret: string;
  otpauth_url: string;
  qr_png?: string;
}

export type ApiKeyStatus = "active" | "expired" | "revoked";

export type ApiKeyScope = "full" | "read";

export interface ApiKey {
  id: number;
  user_id: number;
  username: string;
  name: string;
  prefix: string;
  role: Role;
  scope: ApiKeyScope;
  created_at: number;
  last_used_at: number;
  expires_at: number;
  revoked_at: number;
  status: ApiKeyStatus;
}

export interface AuthState {
  setup_needed: boolean;
  user: User | null;
  version: string;
  /** "Şifremi unuttum" kullanılabilir (sistem e-postası ayarlı). Eski sunucuda gelmez. */
  password_reset?: boolean;
  /** SSO düğmesi; local_login false ise şifre formu bağlantıyla açılır. */
  oidc?: { enabled: boolean; name: string; local_login: boolean; password_login?: boolean };
  /** Ana sunucu konum adı (yalnız oturum açıkken; boş: varsayılan). */
  local_location_name?: string;
  /** Boşta zaman aşımı (dakika, 0 kapalı); yalnız oturumla. */
  session_idle_min?: number;
}

/** OIDC/SSO ayarları (yönetici; client_secret maskeli gelir, maskeli gönderilirse issuer değişmedikçe korunur). */
export interface OIDCSettings {
  enabled: boolean;
  name: string;
  issuer: string;
  client_id: string;
  client_secret: string;
  scopes: string;
  link_email: boolean;
  trust_unverified_email: boolean;
  auto_provision: boolean;
  default_role: Role;
  username_claim: string;
  role_claim: string;
  admin_values: string;
  editor_values: string;
  viewer_values: string;
  local_login: boolean;
  /** ÜRÜN-92: parola girişi tamamen kapalı (bağlı yönetici şartı sunucuda). */
  oidc_only: boolean;
}

export interface Bucket {
  t: number;
  up: number;
  down: number;
  ping: number;
  ping_min: number;
  ping_max: number;
}

export interface MonitorView {
  server_id?: number;
  /** Üst monitör (bağımlılık); yoksa alan gelmez. */
  depends_on?: number;
  /** Süreli duraklatmanın bitişi (unix sn); süresiz ya da çalışıyorsa alan gelmez. */
  paused_until?: number;
  id: number;
  name: string;
  type: MonitorType;
  description: string;
  /** Çözüm adımlarının adresi (ÜRÜN-58); kesinti bildirimine yazılır. */
  runbook_url?: string;
  active: boolean;
  interval: number;
  retry_interval: number;
  max_retries: number;
  /** Düzelme onayı (ÜRÜN-113): DOWN'dan çıkmak için ek ardışık başarılı kontrol, 0-10. */
  recovery_retries?: number;
  /** Kararsızlık algılama (ÜRÜN-114): pencerede durum değişimi eşiği (0 kapalı, 3-20) ve pencere (dk). */
  flap_changes?: number;
  flap_window_min?: number;
  timeout: number;
  resend_every: number;
  upside_down: boolean;
  config: Record<string, unknown>;
  push_token?: string;
  /** Yavaş yanıt eşiği (ms; 0 = kapalı) ve ortalama penceresi (kontrol sayısı). Eski sunucuda yok. */
  slow_ms?: number;
  slow_checks?: number;
  slow_factor?: number;
  slow_min_ms?: number;
  /** Şu an yavaş (son kontrollerin ortalaması eşiği aşıyor). */
  slow?: boolean;
  status: number;
  last_check_at: number;
  last_change_at: number;
  last_ping_ms: number;
  last_message: string;
  cert_expires_at: number;
  cert_issuer: string;
  /** Alan adı bitiş uyarısı (RDAP; eski sunucuda gelmez → açık). */
  domain_expiry?: boolean;
  /** Günlük RDAP sorgusunun sonucu (yalnızca ana sunucu). */
  domain_name?: string;
  domain_expires_at?: number;
  domain_registrar?: string;
  domain_status?: DomainStatus;
  domain_checked_at?: number;
  created_at: number;
  updated_at: number;
  target: string;
  notification_ids: number[];
  /** Etiket kuralıyla bağlanan kanallar (gösterim; eski sunucuda gelmez). */
  tag_notification_ids?: number[];
  uptime_24h: number | null;
  bars: Bucket[];
  in_maintenance?: boolean;
  tags?: MonitorTag[];
  locations?: LocationSetup;
  /** Süren olayın kimliği ("Olayı gör"); yoksa null. Eski sunucularda alan yok. */
  open_incident_id?: number | null;
  /**
   * Süren konum kesintisinin kimliği: bazı kontrol konumları çalışmıyor, monitör
   * genel olarak çalışıyor (durum ve uptime etkilenmez). Yoksa null.
   */
  open_partial_incident_id?: number | null;
  /** Süren yavaş yanıt olayının kimliği; yoksa null. Eski sunucuda alan yok. */
  open_degraded_incident_id?: number | null;
  /**
   * Son kontrollerin yanıt süreleri (ms, eskiden yeniye; en çok 30). PING_DOWN:
   * başarısız kontrol, PING_NONE: ölçüm yok. Eski sunucularda alan yok.
   */
  pings?: number[];
  uptime_7d?: number | null;
  uptime_30d?: number | null;
  /** Çok konumlu, çalışan monitörde konumların canlı durumu. */
  loc_states?: LocationDot[];
}

/** Yanıt süresi listesindeki özel değerler (MonitorView.pings). */
export const PING_NONE = -1;
export const PING_DOWN = -2;

/** Listedeki konum noktası. status: up | down | retrying | unknown (| waiting …). */
export interface LocationDot {
  probe_id: number;
  name: string;
  status: string;
  ping_ms: number;
}

/** Monitör listesindeki toplu işlemler (POST /api/monitors/bulk). */
export type BulkAction =
  | { action: "pause" | "resume" | "delete" }
  | { action: "add_tag"; tag_id: number; value: string }
  | { action: "remove_tag"; tag_id: number }
  | {
      action: "add_notification" | "remove_notification";
      notification_id: number;
    };

export interface BulkResult {
  /** Gerçekten değişen monitör sayısı (zaten durdurulmuş olanlar vb. sayılmaz). */
  changed: number;
  monitors: MonitorView[];
  deleted: number[];
}

// Etiketler ------------------------------------------------------------------------

export interface Tag {
  id: number;
  name: string;
  color: string;
  created_at: number;
  updated_at: number;
  monitor_count: number;
}

/** Etiket kuralı: "bu etiketi (= değeri) taşıyan monitörler". name/color yalnızca okumada. */
export interface TagRule {
  tag_id: number;
  /** Boş: etiketin her değeri. */
  value: string;
  name?: string;
  color?: string;
}

/** Monitöre bağlı etiket (id etiketin kimliğidir). */
export interface MonitorTag {
  id: number;
  name: string;
  color: string;
  value: string;
}

// Kontrol noktaları ------------------------------------------------------------------

/** Görünen üst bilgi; boş: belirtilmemiş. */
export interface ProbeLabels {
  role?: string;
  region?: string;
  provider?: string;
  code?: string;
}

export interface Probe extends ProbeLabels {
  id: number;
  name: string;
  active: boolean;
  online: boolean;
  last_seen_at: number;
  // Yalnızca yönetici görünümünde:
  token_prefix?: string;
  created_at?: number;
  last_ip?: string;
  version?: string;
  monitor_count?: number;
  /** Sunucu metrikleri toplanıyor mu (yönetici görünümü; eski sunucularda yok). */
  metrics?: boolean;
  /** Ajan yalnızca ilk bağlandığı IP'den veri gönderebilir mi (yönetici görünümü). */
  ip_lock?: boolean;
  /** Sabitlenmiş IP; boşsa ajan henüz bağlanmadı (yönetici görünümü). */
  locked_ip?: string;
  /** Çevrimdışı kalınca / tekrar çevrimiçi olunca bildirim (yönetici görünümü; eski sunucuda yok). */
  notify_offline?: boolean;
  /** Çevrimdışı bildiriminin gideceği kanallar (yönetici görünümü). */
  notification_ids?: number[];
  /** Ajanın bildirdiği os/arch (boş: kendini güncelleyemeyen eski ajan). */
  platform?: string;
  /** Ajanın güncelleme durumu (yönetici görünümü; eski sunucuda yok). */
  update?: AgentUpdate;
  // Mesh (yalnızca kontrol noktası, yönetici görünümü; eski sunucuda yok).
  /** Probe başına ezmeler; null: genel ayar. */
  mesh_ping_sec?: number | null;
  mesh_loss_threshold?: number | null;
  panel_sec?: number | null;
  /** "" görülen IP + 7480; "-" dinlemiyor (NAT); aksi host:port. */
  mesh_addr?: string;
  /** Main'e ulaşılamazsa yedek bildirici olabilir. */
  fallback_notifier?: boolean;
  /** Genel + ezme birleşimi etkin zamanlama. */
  timing?: ProbeTiming;
  // OOB ikinci hat (yönetici görünümü; eski sunucuda yok).
  /** OOB hattının IP'si; boş: OOB tanımlı değil. */
  oob_ip?: string;
  /** OOB hattının adı; boş: "OOB". */
  oob_name?: string;
  /** Ajanın etkin hattı. */
  uplink?: Uplink;
  /** Son hat geçişinin anı (unix sn; 0: hiç geçiş yok). */
  uplink_since?: number;
  /** Ajan OOB IP'sinin bağlı olduğu arayüzü bulamadı (PROBE_OOB_IFACE gerekir). */
  oob_iface_missing?: boolean;
}

/** Ajanın etkin bağlantı hattı (store.UplinkPrimary / UplinkOOB). */
export type Uplink = "primary" | "oob";

/** OOB tanımlı kontrol noktasının hat adı ("" : OOB yok). */
export const oobLabel = (p: { oob_ip?: string; oob_name?: string }) =>
  p.oob_ip ? p.oob_name || "OOB" : "";

/** Bir kontrol noktasının etkin mesh zamanlaması (store.ProbeTiming). */
export interface ProbeTiming {
  mesh_enabled: boolean;
  ping_sec: number;
  loss_threshold: number;
  panel_sec: number;
}

/** PUT /api/probes/{id} mesh alanları: sayı ezme, null genel değer, yok: değişmez. */
export interface ProbeMeshInput {
  mesh_ping_sec?: number | null;
  mesh_loss_threshold?: number | null;
  panel_sec?: number | null;
  mesh_addr?: string;
  fallback_notifier?: boolean;
}

/** Ajan (sunucu ajanı / kontrol noktası) güncelleme durumu (internal/agentupdate.Status). */
export type AgentUpdateState =
  | "current"
  | "outdated"
  | "updating"
  | "failed"
  | "unsupported"
  | "unsigned"
  | "unversioned"
  | "newer"
  | "off"
  | "readonly"
  | "unknown";

export interface AgentUpdate {
  state: AgentUpdateState;
  /** Panelin sürümü (sunulacak sürüm). */
  panel: string;
  /** Başarısızlık nedeni ya da ek açıklama. */
  note?: string;
  /** Ajan başına ayar; null: genel ayar. */
  auto: boolean | null;
  auto_effective: boolean;
  /** "Şimdi güncelle" istendi, henüz uygulanmadı. */
  requested: boolean;
  at?: number;
}

export interface ProbeSetup {
  probe: Probe;
  token: string;
  server_url: string;
  docker_command: string;
  /** Sunucu ajanı (host metrikleri) için Docker komutu; eski sunucularda yok. */
  docker_agent?: string;
  docker_agent_sock?: string;
  /** Doğrudan kurulum (systemd) betiği; eski sunucularda yok. */
  systemd?: string;
  /** Windows hizmeti kurulumu (Yönetici PowerShell); eski sunucularda yok. */
  windows?: string;
}

export type DownWhen = "any" | "majority" | "all";

export interface LocationSetup {
  include_local: boolean;
  probe_ids: number[];
  down_when: DownWhen;
  /** Konum kesintisinde (monitör çalışırken bir konum düştüğünde) de bildirim. */
  notify_partial?: boolean;
}

/** waiting: konum yeni eklendi, ilk sonucu henüz gelmedi (süresi dolunca unknown). */
export type LocationState = "up" | "down" | "retrying" | "waiting" | "unknown";

export interface LocationStatus {
  probe_id: number;
  name: string;
  status: LocationState;
  last_check_at: number;
  ping_ms: number;
  message: string;
  /** Konumun ajanı OOB hattında: sonucu karara katılmıyor. */
  oob?: boolean;
}

export interface MonitorLocations extends LocationSetup {
  supported: boolean;
  locations: LocationStatus[];
}

/**
 * SSE "probe" olayı. Çevrimiçi/çevrimdışı yükü online + last_seen_at taşır;
 * hat geçişi yükü yalnızca uplink + uplink_since, arayüz uyarısı yalnızca
 * oob_iface_missing taşır. Gelmeyen alanlar değişmemiş sayılmalı.
 */
export interface ProbeEvent {
  probe_id: number;
  name: string;
  online?: boolean;
  last_seen_at?: number;
  uplink?: Uplink;
  uplink_since?: number;
  oob_iface_missing?: boolean;
}

// Yedekleme ve içe aktarma ---------------------------------------------------------------

/** Açık oturum (Hesabım › Oturumlar). */
export interface SessionInfo {
  id: string;
  user_id: number;
  ip: string;
  user_agent: string;
  via: "password" | "oidc";
  created_at: number;
  last_seen_at: number;
  expires_at: number;
  current: boolean;
}

/** Mobil cihaz (Hesabım › Mobil cihazlar). */
export interface MobileDevice {
  id: number;
  user_id: number;
  username: string;
  name: string;
  platform: string;
  app_version: string;
  locale: string;
  role: string;
  push: boolean;
  /** Kayıtlı yönetim izni (panelde mobil yönetim kapalıysa etkin değildir). */
  manage: boolean;
  /** Etkin erişim düzeyi. */
  access: "watch" | "respond" | "manage";
  created_at: number;
  last_used_at: number;
  expires_at: number;
  current: boolean;
}

/** Yedek dışa aktarma seçenekleri (POST /api/export). */
export interface ExportOptions {
  users: boolean;
  two_factor: boolean;
  password: string;
}

export interface ImportCounts {
  monitors: number;
  notifications: number;
  tags: number;
  status_pages: number;
  /** Kullanıcılı yedeklerde (eski sunucuda gelmez). */
  users?: number;
  /** Bakım pencereleri (eski sunucuda gelmez). */
  maintenance?: number;
}

export type ImportKind =
  "monitor" | "notification" | "tag" | "status_page" | "settings" | "user" | "maintenance";
export type ImportResultKind = "created" | "existing" | "skipped";

export interface ImportItem {
  kind: ImportKind;
  name: string;
  type?: string;
  result: ImportResultKind;
  id?: number;
  messages?: string[];
}

export interface ImportSummary {
  source: "bekci" | "uptime-kadir" | "uptime-kuma" | "uptimerobot" | "healthchecks" | "betterstack";
  mode: "merge" | "replace";
  dry_run: boolean;
  created: ImportCounts;
  existing: ImportCounts;
  skipped: ImportCounts;
  deleted?: ImportCounts;
  settings_applied: boolean;
  warnings: string[] | null;
  items: ImportItem[] | null;
}

export interface MonitorInput {
  /** Çalıştığı sunucu; 0 bağı kaldırır, alan yoksa değişmez. */
  server_id?: number;
  /** Üst monitör; 0 bağı kaldırır, alan yoksa değişmez. */
  depends_on?: number;
  /** Runbook adresi (http/https); "" kaldırır, alan yoksa değişmez. */
  runbook_url?: string;
  name: string;
  type: MonitorType;
  description: string;
  interval: number;
  retry_interval: number;
  max_retries: number;
  /** Düzelme onayı (ÜRÜN-113): DOWN'dan çıkmak için ek ardışık başarılı kontrol, 0-10. */
  recovery_retries?: number;
  /** Kararsızlık algılama (ÜRÜN-114): pencerede durum değişimi eşiği (0 kapalı, 3-20) ve pencere (dk). */
  flap_changes?: number;
  flap_window_min?: number;
  timeout: number;
  resend_every: number;
  upside_down: boolean;
  config: Record<string, unknown>;
  notification_ids: number[] | null;
  /** Yavaş yanıt eşiği (ms; 0 = kapalı) ve penceresi (kontrol sayısı; 0 = varsayılan 3). */
  slow_ms?: number;
  slow_checks?: number;
  slow_factor?: number;
  slow_min_ms?: number;
  /** Alan adı bitiş uyarısı (gönderilmezse açık). */
  domain_expiry?: boolean;
}

/** Alan adı sorgusunun durumu: ok | unsupported (RDAP yok) | not_found | no_expiry | error (geçici hata). */
export type DomainStatus =
  "ok" | "unsupported" | "not_found" | "no_expiry" | "error" | "";

export type UptimeKey = "24h" | "7d" | "30d" | "90d";

export interface MonitorDetail {
  monitor: MonitorView;
  uptime: Record<UptimeKey, number | null>;
  avg_ping_24h: number;
  open_incident_since: number;
  /** Açık olayın kimliği (0: yok; eski sunucuda alan gelmez). */
  open_incident_id?: number;
  /** Sayfa içeriği izleme (ÜRÜN-26b; yalnız http + content_change ve kayıt varsa). */
  content?: MonitorContent;
  /** SLA hedefi ve hata bütçesi (ÜRÜN-48; hedef yoksa alan gelmez). */
  sla?: MonitorSLA;
  /** Push izleyicinin son gövdeli sinyali (ÜRÜN-57; yoksa alan gelmez). */
  push_output?: PushOutput;
}

export interface PushOutput {
  time: number;
  up: boolean;
  body: string;
  size: number;
  truncated: boolean;
}

export interface MonitorSLA {
  target: number;
  window_days: number;
  uptime: number | null;
  checks: number;
  down: number;
  /** Pencerede izin verilen kesinti (dk). */
  allowed_min: number;
  used_min: number | null;
  /** Kalan bütçe yüzdesi (eksi olabilir). */
  left_pct: number | null;
  state: 'ok' | 'low' | 'exhausted' | 'nodata';
}

export interface MonitorContent {
  /** body ya da re:<ifade> */
  mode: string;
  excerpt: string;
  /** Son değişiklikten önceki özet (changed_at 0 ise boş). */
  prev_excerpt: string;
  /** Son değişiklik (0: taban alındığından beri değişmedi). */
  changed_at: number;
  /** Tabanın ya da son değişikliğin yazıldığı an. */
  baseline_at: number;
}

export interface Summary {
  total: number;
  up: number;
  down: number;
  pending: number;
  paused: number;
  maintenance?: number;
  uptime_24h: number | null;
  incidents_24h: number;
}

export interface RawPoint {
  t: number;
  s: number;
  p: number;
  m?: string;
}

/** Monitör ayrıntısındaki "son kontroller" satırı (yeniden eskiye). */
export interface BeatRow {
  time: number;
  status: number;
  /** -1: ölçüm yok. */
  ping_ms: number;
  message: string;
  /** Çok konumlu monitörde sonucu üreten konumlar; tek konumda yok. */
  location?: string;
}

export type SeriesRange = "24h" | "7d" | "30d" | "90d";

export type Series =
  | { range: SeriesRange; kind: "raw"; points: RawPoint[] }
  | { range: SeriesRange; kind: "hourly" | "daily"; points: Bucket[] };

/**
 * Olay türü: monitor (kesinti), partial (kısmi kesinti: bazı konumlar çalışmıyor,
 * monitör çalışıyor; bildirim yok), server_offline / server_alert (sunucu takibi).
 * Eski sunucular türü göndermez (monitor sayılır).
 */
export type IncidentKind =
  | "monitor"
  | "partial"
  | "server_offline"
  | "server_alert"
  | "probe_offline"
  | "mesh"
  | "incoming"
  | "degraded"
  | "manual";
/** Olay listesi süzgeci (sunucu: sunucu ve kontrol noktası türleri birlikte). */
export type IncidentFilterKind =
  "" | "monitor" | "server" | "partial" | "degraded" | "manual";

/** Olay güncellemesi aşamaları (sırayla) ve manuel olay önem dereceleri. */
export type IncidentState =
  "investigating" | "identified" | "monitoring" | "resolved";
export const INCIDENT_STATES: IncidentState[] = [
  "investigating",
  "identified",
  "monitoring",
  "resolved",
];
export type IncidentSeverity = "minor" | "major" | "critical";
export const INCIDENT_SEVERITIES: IncidentSeverity[] = [
  "minor",
  "major",
  "critical",
];

export interface Incident {
  id: number;
  kind?: IncidentKind;
  monitor_id: number;
  monitor_name: string;
  /** Yalnızca sunucu olaylarında. */
  server_id?: number;
  server_name?: string;
  started_at: number;
  resolved_at: number;
  cause: string;
  /** Türe özgü veri: kısmi → { locations: string[] }; sunucu → ServerIncidentData. */
  data?: Record<string, unknown> | null;
  /** Manuel olay: durum sayfası, başlık, önem; state son güncellemenin aşaması (otomatik olayda da). */
  page_id?: number;
  page_title?: string;
  title?: string;
  severity?: IncidentSeverity;
  state?: IncidentState;
  created_by?: string;
  /** Onay (0 = onaysız) ve susturma bitişi (0 = yok; geçmişse süresi dolmuş). Eski sunucuda gelmez. */
  acked_at?: number;
  acked_by?: string;
  ack_note?: string;
  snoozed_until?: number;
  /** Elle başka bir olaya bağlıysa ebeveyn olayın kimliği (ÜRÜN-72). */
  parent_id?: number;
  /** Katlanmış listede (fold=1) süzgece uyan bağlı olay sayısı. */
  child_count?: number;
}

/** İnsan eliyle yazılan olay güncellemesi. */
export interface IncidentNote {
  id: number;
  incident_id: number;
  time: number;
  body: string;
  user_id?: number;
  username?: string;
}

export interface Postmortem {
  body: string;
  published: boolean;
  updated_at?: number;
  updated_by?: string;
}

export interface IncidentUpdate {
  id: number;
  incident_id: number;
  time: number;
  state: IncidentState;
  body: string;
  user_id?: number;
  username?: string;
}

/** Olay güncellemesi şablonu (ÜRÜN-43). Başlık güncelleme formunda kullanılmaz. */
export interface IncidentTemplateInput {
  name: string;
  title: string;
  state: IncidentState;
  body: string;
}
export interface IncidentTemplate extends IncidentTemplateInput {
  id: number;
  created_at: number;
  updated_at: number;
}

/** İzleyici şablonu ayarları (ÜRÜN-70); olmayan alan formda değişmez. */
export interface MonitorTemplateSettings {
  type?: string;
  interval?: number;
  retry_interval?: number;
  max_retries?: number;
  timeout?: number;
  resend_every?: number;
  notification_ids?: number[];
  tags?: { tag_id: number; value: string }[];
  locations?: LocationSetup;
}
export interface MonitorTemplate {
  id: number;
  name: string;
  settings: MonitorTemplateSettings;
  created_at: number;
  updated_at: number;
}

export interface ManualIncidentInput {
  page_id: number;
  title: string;
  severity: IncidentSeverity;
  monitor_ids: number[];
  started_at?: number;
  /** Yalnızca eklemede: ilk güncelleme. */
  state?: IncidentState;
  body?: string;
}

/** Olay listesi süzgeçleri. */
export interface IncidentStats {
  total: number;
  open: number;
  acked: number;
  resolved: number;
  mtta_sec: number;
  mttr_sec: number;
  top: { monitor_id: number; name: string; count: number; down_sec: number }[];
}
export interface IncidentStatsResp {
  stats: IncidentStats;
  from: number;
  to: number;
}

export interface IncidentQuery {
  kind?: IncidentFilterKind;
  open?: boolean;
  monitor_id?: number;
  server_id?: number;
  from?: number;
  to?: number;
  q?: string;
  /** Ana olayı da listede olan bağlı olayları sunucu tarafında katla (ÜRÜN-72d). */
  fold?: boolean;
}

/** Sunucu olayının verisi (store.ServerIncidentData). */
export interface ServerIncidentData {
  metric: string;
  mount?: string;
  threshold?: number;
  minutes: number;
  value: number;
  peak: number;
  last: number;
  last_seen?: number;
}

/** Ajan olayı: sunucu (server_offline/server_alert) veya kontrol noktası (probe_offline); server_id dolu. */
export const isServerIncident = (k: IncidentKind | undefined) =>
  k === "server_offline" || k === "server_alert" || k === "probe_offline" || k === "mesh";
/** Kontrol noktası çevrimdışı olayı (ayrıntı ve bağlantılar kontrol noktaları sayfasına gider). */
export const isProbeIncident = (k: IncidentKind | undefined) =>
  k === "probe_offline" || k === "mesh";

/** Olay ayrıntıları (docs/PLAN.md §13). */
export type IncidentEventKind =
  | "retry"
  | "merged"
  | "unmerged"
  | "down"
  | "flapping"
  | "change"
  | "mesh_change"
  | "mesh_fallback"
  | "trace"
  | "location"
  | "dependency"
  | "oncall_escalated"
  | "reminder"
  | "maint_start"
  | "maint_end"
  | "notify"
  | "edited"
  | "paused"
  | "up"
  | "limit"
  | "escalated"
  | "from_partial"
  | "resumed"
  | "ack"
  | "unack"
  | "snooze"
  | "unsnooze";

export interface IncidentEvent {
  id: number;
  time: number;
  kind: IncidentEventKind;
  location: string;
  message: string;
  data: Record<string, unknown> | null;
}

export interface HttpHeader {
  name: string;
  value: string;
}

/** HTTP dışı tipin bağlantı denemesi (tek IP). */
export interface ConnAttempt {
  ip: string;
  /** ok | refused | timeout | reset | unreachable | dns_error | tls_error | other */
  result: string;
  elapsed_ms: number;
  error?: string;
}

/** HTTP dışı tipin başarısızlık tanısı (sunucu: check.Diag). Kodlar arayüzde çevrilir. */
export interface ConnDiag {
  target?: string;
  port?: number;
  resolved?: string[];
  resolve_ms?: number;
  resolve_error?: string;
  attempts?: ConnAttempt[];
  timeout_ms?: number;
  elapsed_ms?: number;
  phase?: string;
  error_class?: string;
  raw_error?: string;
  banner?: string;
  ping?: {
    target: string;
    sent: number;
    received: number;
    loss_pct: number;
    min_ms?: number;
    avg_ms?: number;
    max_ms?: number;
    /** unavailable (ICMP izni yok) | failed */
    error?: string;
    raw_error?: string;
  };
  dns?: {
    server: string;
    type: string;
    query: string;
    transport?: string;
    rcode?: string;
    answers?: string[];
    elapsed_ms?: number;
  };
}

/** Başarısız kontrolün ayrıntısı: HTTP isteği ve yanıtı ya da (diğer tiplerde) bağlantı tanısı (maskeli). */
export interface CheckDetail {
  /** Monitör tipi; eski HTTP kayıtlarında yok. */
  kind?: string;
  diag?: ConnDiag;
  method?: string;
  url?: string;
  request_headers?: HttpHeader[];
  status?: number;
  status_text?: string;
  proto?: string;
  final_url?: string;
  response_headers?: HttpHeader[];
  content_type?: string;
  body?: string;
  body_size?: number;
  body_truncated?: boolean;
  body_binary?: boolean;
  error?: string;
  /** Çok adımlı HTTP (http_steps): adım özeti, son satır düşen adım. */
  steps?: StepDetail[];
}

export interface StepDetail {
  name: string;
  code?: number;
  ms: number;
  ok: boolean;
  /** Çekilen değişkenler: değer gelmez, yalnız uzunluk. */
  vars?: { name: string; len: number }[];
}

/** POST /api/monitors/try yanıtı (kaydetmeden deneme). */
export interface TryResult {
  up: boolean;
  pending?: boolean;
  ping_ms: number;
  message: string;
  detail?: CheckDetail;
}

export interface IncidentCapture {
  time: number;
  location: string;
  detail: CheckDetail;
}

export interface IncidentLocation {
  probe_id: number;
  name: string;
  status: LocationState;
  message: string;
}

export interface IncidentDetail {
  incident: Incident;
  /** Kontrol noktalarına ulaşılamıyordu; karar yalnız ana sunucunun (probe_id 0) sonucuna dayanıyor. */
  mesh_lost?: boolean;
  /** Mesh olayı: son yorum ve tüm bağlantılar (yanıt dilinde). */
  mesh?: {
    owner: string;
    findings: string[];
    /** Kayıttaki düğümler (eski kayıt/sunucuda yok). */
    nodes?: { id: number; name: string }[];
    pairs: { a: number; b: number; state: 'up' | 'down' | 'oneway' | 'unknown'; ab?: string; ba?: string; text: string }[];
  };
  /** Sunucu olayında boş (id 0). */
  /** type/target olay anındaki değerler; changed: sonradan değiştirildi (güncel değerler current_*). */
  monitor: {
    id: number;
    name: string;
    type: string;
    target: string;
    active: boolean;
    status: number;
    changed?: boolean;
    current_type?: string;
    current_target?: string;
    /** Monitörde "konum kesintisinde de bildirim gönder" açık. */
    notify_partial?: boolean;
    /** Monitör şu an bakım penceresinde (yalnızca süren olayda). */
    in_maintenance?: boolean;
  };
  /** Yalnızca sunucu olayında. */
  server?: { id: number; name: string; hostname: string; active: boolean };
  location: string;
  locations: IncidentLocation[];
  events: IncidentEvent[];
  capture: IncidentCapture | null;
  /** Çok konumlu olayda çalışmayan her konumun kaydı (ilki = capture); eski sunucuda yok. */
  captures?: IncidentCapture[];
  details: boolean;
  /** Güncellemeler (yeniden eskiye; eski sunucuda yok). */
  updates?: IncidentUpdate[];
  /** Manuel olayın etkilediği monitörler. */
  affected?: { id: number; name: string }[];
}

export type NotificationType =
  | "whatsapp"
  | "telegram"
  | "email"
  | "discord"
  | "slack"
  | "webhook"
  | "ntfy"
  | "gotify"
  | "pushover"
  | "teams"
  | "googlechat"
  | "mattermost"
  | "rocketchat"
  | "matrix"
  | "signal"
  | "pagerduty"
  | "opsgenie"
  | "splunkoncall"
  | "signl4"
  | "incidentio"
  | "squadcast"
  | "rootly"
  | "nextcloudtalk"
  | "alertmanager"
  | "webex"
  | "sns"
  | "dingtalk"
  | "wecom"
  | "zulip"
  | "feishu"
  | "threema"
  | "pagertree"
  | "github"
  | "jira"
  | "homeassistant"
  | "netgsm"
  | "twilio"
  | "pushbullet"
  | "bark"
  | "line"
  | "apprise"
  | "webpush"
  | "ios";

/** Web Push cihazı (kullanıcının kendi aboneliği). */
/** Kişisel bildirim adımı: ios | webpush | email | channel:<id>; gecikme dakika. */
export interface UserContact {
  method: string;
  delay_min: number;
}

export interface PushDevice {
  id: number;
  user_id: number;
  endpoint: string;
  user_agent: string;
  created_at: number;
  last_used_at: number;
  fail_count: number;
}

/** Bildirim türleri (kanal süzgeci için; test hariç). */
export type NotifyKind =
  | "down"
  | "up"
  | "reminder"
  | "cert"
  | "domain"
  | "location_down"
  | "location_up"
  | "slow"
  | "slow_resolved"
  | "content_change"
  | "server_alert"
  | "server_resolved"
  | "probe_offline"
  | "probe_online"
  | "mesh"
  | "mesh_resolved"
  | "probe_uplink_failover"
  | "probe_uplink_restored"
  | "server_reboot"
  | "acked";

/** Sessiz saatler: start/end "SS:DD" (tz diliminde; end <= start gece yarısını aşar). */
export interface QuietHours {
  start: string;
  end: string;
  /** IANA saat dilimi; boş: sunucunun yerel saati. */
  tz: string;
  /** critical: yalnızca kritik olanlar ve onların düzelmesi geçer; none: her şey pencere bitimine ertelenir. */
  mode: "critical" | "none";
}

/** Kanal kuralları (eski sunucuda gelmez → kural yok). */
export interface NotificationRules {
  /** Alınacak olay türleri; boş = hepsi. */
  events?: NotifyKind[] | null;
  quiet_hours?: QuietHours | null;
  /** Gecikme (dk): sorun bu kadar sürmezse kesinti (ve düzelme) bildirimi gitmez. 0 = kapalı. */
  delay_min?: number;
  /** Eskalasyon (dk): bu kadar süredir açık her olay bağlı olmasa da bu kanala gider. 0 = kapalı. */
  escalate_min?: number;
  /** Toplu kesinti özeti penceresi (sn): pencerede birden çok kesinti/düzelme tek iletide gider. 0 = kapalı. */
  group_sec?: number;
  rate_per_hour?: number;
  /** Kanalın bildirim dili; "" = ayarlardaki. */
  lang?: "" | Locale;
  /** Etiket kuralları: bu etiketi taşıyan monitörlere açık bağlantıya ek olarak gönderir. */
  tag_rules?: TagRule[] | null;
}

export interface NotificationChannel extends NotificationRules {
  id: number;
  name: string;
  type: NotificationType;
  config: Record<string, unknown>;
  is_default: boolean;
  active: boolean;
  /** Mesh-2 yedek kanal: Main'e ulaşılamazsa ajanlar bu kanaldan bildirir. */
  fallback?: boolean;
  created_at: number;
  updated_at: number;
}

export interface NotificationInput extends NotificationRules {
  name: string;
  type: NotificationType;
  config: Record<string, unknown>;
  is_default: boolean;
  active: boolean;
  fallback: boolean;
  apply_existing: boolean;
}

export interface AppSettings {
  retention_raw_days: number;
  retention_hourly_days: number;
  cert_days: number[];
  /** Sunucu sertifikası uyarı eşikleri (gün); boş = kapalı. */
  server_cert_days?: number[];
  /** Alan adı bitiş uyarı eşikleri (gün; [] = kapalı; eski sunucuda gelmez). */
  domain_days?: number[];
  backup_keep: number;
  /** Bildirim metinlerinin dili (eski sunucuda gelmez → tr). */
  notify_lang?: Locale;
  /** Kontrol isteklerinin User-Agent'ı; boş: varsayılan. */
  check_user_agent?: string;
  /** Ana sunucunun konum adı; boş: varsayılan ("Ana sunucu" / "Main server"). */
  local_location_name?: string;
  /** Yalnızca okunur: varsayılan User-Agent (GET yanıtında). */
  default_user_agent?: string;
  /** Saklama süreleri (gün; 0 = süresiz). Eski sunucuda gelmez → 365 / 90 / 365. */
  retention_incident_days?: number;
  retention_capture_days?: number;
  retention_audit_days?: number;
  /** Sistem e-postası (şifre sıfırlama) için e-posta kanalı; 0 = kapalı. */
  system_mail_channel_id?: number;
  /** Ajanlar panelin sürümüne kendiliğinden güncellensin (varsayılan açık). */
  agent_auto_update?: boolean;
  /** Yeni Bekci sürümü denetimi (varsayılan açık). */
  update_check?: boolean;
  mobile_manage?: boolean;
  monthly_summary?: boolean;
  weekly_summary?: boolean;
  /** 2FA zorunluluğu: "" kapalı | admins | all (ÜRÜN-54). */
  require_2fa?: '' | 'admins' | 'all';
  session_idle_min?: number;
  /** Panel girişi IP izin listesi (CIDR; boş = her yer; ÜRÜN-62). */
  login_allow_nets?: string[];
  /** Yalnız GET: isteği yapan adres (bilgi). */
  client_ip?: string;
  /** Mesh (kontrol noktaları arası ping) açık mı; yoksa/null açık. */
  mesh_enabled?: boolean | null;
  /** Mesh ping aralığı (sn, 1-60; 0 = varsayılan 5). */
  mesh_ping_sec?: number;
  /** Kopukluk eşiği (ardışık kayıp, 1-10; 0 = varsayılan 3). */
  mesh_loss_threshold?: number;
  /** Probe <-> panel haberleşme aralığı (sn, 1-60; 0 = varsayılan 5). */
  probe_panel_sec?: number;
}

export interface BeatEvent {
  monitor_id: number;
  status: number;
  time: number;
  ping: number;
  message: string;
  last_change_at: number;
  cert_expires_at: number;
  /** Yavaş yanıt durumu (eski sunucuda gelmez). */
  slow?: boolean;
}

// Durum sayfaları ------------------------------------------------------------------

export interface PageMonitorRef {
  id: number;
  name: string;
  /** Etiket kuralıyla geldi (saklanmaz; kaydetmede atlanır). */
  auto?: boolean;
}

export interface PageSection {
  title: string;
  monitors: PageMonitorRef[];
  /** Etikete bağlı grup: etiketi (tag_value boş değilse o değerle) taşıyan monitörler kendiliğinden eklenir. */
  tag_id?: number;
  tag_value?: string;
  /** Grup adının diğer dillerdeki karşılığı; boş = title. */
  titles?: Partial<Record<Locale, string>>;
}

/** Bir dildeki durum sayfası metinleri; boş alan sayfanın kendi metnine düşer. */
export interface PageText {
  title?: string;
  description?: string;
  footer?: string;
}

export type AnalyticsProvider = 'plausible' | 'umami' | 'ga4';
/** Durum sayfası ziyaretçi analitiği (ÜRÜN-44). host: Plausible/Umami kendi kurulumu. */
export interface PageAnalytics {
  provider: AnalyticsProvider | '';
  site: string;
  host?: string;
}

export interface StatusPage {
  id: number;
  slug: string;
  title: string;
  description: string;
  footer: string;
  /** Herkese açık sayfaya eklenen CSS (ÜRÜN-8). */
  custom_css?: string;
  sections: PageSection[];
  custom_domain: string;
  has_password: boolean;
  show_targets: boolean;
  bar_range: BarRange;
  /** Son 14 günün olayları herkese açık sayfada görünsün mü (eski sunucuda gelmez: görünür). */
  show_incidents?: boolean;
  /** Gruplar ziyaretçi tarafından açılıp kapanabilir mi (eski sunucuda gelmez: hayır). */
  collapsible?: boolean;
  /** Monitör satırlarında son 24 sa yanıt süresi grafiği (eski sunucuda gelmez: kapalı). */
  show_latency?: boolean;
  /** Yalnız oturumlu panel kullanıcıları görür (ÜRÜN-69; eski sunucuda gelmez: hayır). */
  members_only?: boolean;
  /** Arama motorlarından gizle (ÜRÜN-80; eski sunucuda gelmez: kapalı). */
  noindex?: boolean;
  /** Ziyaretçi analitiği (ÜRÜN-44; eski sunucuda gelmez: kapalı). */
  analytics?: PageAnalytics | null;
  /** Diğer dillerde başlık/açıklama/alt bilgi (ÜRÜN-49; eski sunucuda gelmez). */
  translations?: Partial<Record<Locale, PageText>>;
  /** Herkese açık sayfanın dili (eski sunucuda gelmez: tr). */
  lang?: Locale;
  /** Yerleşim, genişlik ve bölüm sırası (eski sunucuda gelmez: varsayılan). */
  layout?: PageLayout;
  /** Olay bölümünün penceresi (gün; eski sunucuda gelmez: 14). */
  incident_days?: number;
  /** Uptime pencereleri (boş: çubuk kapsamına göre tek pencere). */
  uptime_windows?: UptimeWindow[];
  /** Ziyaretçiler e-postayla güncellemelere abone olabilir mi (eski sunucuda gelmez: hayır). */
  subscriptions?: boolean;
  /** Abonelere bakımdan kaç saat önce hatırlatılır (0 = yok; ÜRÜN-68). */
  maint_remind_hours?: number;
  published: boolean;
  has_logo: boolean;
  created_at: number;
  updated_at: number;
}

/** Liste ekranındaki sayfa özeti (GET /api/status-pages; eski sunucuda gelmez). */
export interface PageSummary {
  status: OverallStatus;
  monitors: number;
  down: number;
  /** Sayfadaki monitörlerin yüzdelerinin ortalaması; veri yoksa null. */
  uptime_24h: number | null;
  uptime_30d: number | null;
  sections: { title: string; statuses: PublicMonitorStatus[] }[];
  /** Son 90 günün en yeni olayı (sayfadaki görünen adla). */
  last_incident: {
    monitor: string;
    started_at: number;
    resolved_at: number;
  } | null;
  ongoing: number;
}

export interface StatusPageListItem extends StatusPage {
  summary?: PageSummary;
}

export interface PageInput {
  slug: string;
  title: string;
  description: string;
  footer: string;
  /** Herkese açık sayfaya eklenen CSS (ÜRÜN-8). */
  custom_css?: string;
  sections: PageSection[];
  custom_domain: string;
  show_targets: boolean;
  show_latency?: boolean;
  /** Gönderilmezse değişmez (ÜRÜN-69). */
  members_only?: boolean;
  /** Gönderilmezse değişmez (ÜRÜN-80). */
  noindex?: boolean;
  /** Yok = değişmez; provider "" kapatır. */
  analytics?: PageAnalytics;
  /** Yok = değişmez; {} hepsini kaldırır (ÜRÜN-49). */
  translations?: Partial<Record<Locale, PageText>>;
  bar_range: BarRange;
  show_incidents: boolean;
  collapsible: boolean;
  /** Gönderilmezse değişmez (yeni sayfada tr). */
  lang?: Locale;
  /** Gönderilmezse değişmez. Olaylar bölümünün görünürlüğü show_incidents ile aynıdır. */
  layout?: PageLayout;
  published: boolean;
  /** Gönderilmezse değişmez, "" kaldırır, dolu değer yeni şifredir. */
  password?: string;
  /** Gönderilmezse değişmez. */
  incident_days?: number;
  uptime_windows?: UptimeWindow[];
  /** E-posta aboneliği (gönderilmezse değişmez). */
  subscriptions?: boolean;
  maint_remind_hours?: number;
}

/** Durum sayfası webhook / Slack abonesi (ÜRÜN-27). secret yalnız ekleme yanıtında. */
export interface PageWebhook {
  id: number;
  page_id: number;
  kind: 'webhook' | 'slack';
  url: string;
  created_at: number;
  last_at: number;
  last_error: string;
  secret?: string;
}

/** Durum sayfası abonesi (GET /api/status-pages/{id}/subscribers). */
export interface PageSubscriber {
  id: number;
  email: string;
  confirmed: boolean;
  created_at: number;
  confirmed_at: number;
  /** Abonenin seçtiği gruplar (ÜRÜN-53); yoksa tüm sayfa. */
  sections?: string[];
}

/** Özel alan adı durumu (GET /api/status-pages/{id}/domain). */
export interface PageDomainStatus {
  domain: string;
  /** CNAME hedefi (uygulamanın adresi). */
  target: string;
  /** A/AAAA hedefleri. */
  target_ips: string[];
  /** Alan adının şu an çözüldüğü adresler. */
  domain_ips: string[];
  dns: boolean;
  https: boolean;
  https_error: string;
  /** Hata türü: no_host | refused | timeout | tls | http | not_bekci | unbound | other_page | other. */
  https_code: string;
  published: boolean;
  state: "none" | "unpublished" | "dns" | "cert" | "active";
}

/** Abone içe aktarma özeti (POST /api/status-pages/{id}/subscribers/import). */
export interface PageSubscriberImport {
  added: number;
  existing: number;
  /** Geçersiz hücreler (en çok 20). */
  invalid: string[];
  over_limit: number;
  /** Onay e-postası kuyruğa alınan adres sayısı. */
  mailed: number;
  mode: 'confirm' | 'consented';
}

export interface PageSubscribers {
  /** Sistem e-postası yapılandırılmış mı (değilse abonelik açılamaz). */
  available: boolean;
  /** Onaylı abone sayısı. */
  count: number;
  /** Onay bekleyen kayıt sayısı. */
  pending: number;
  items: PageSubscriber[];
}

export type Severity = "info" | "warning" | "danger" | "success";

export interface Announcement {
  id: number;
  page_id: number;
  title: string;
  body: string;
  severity: Severity;
  starts_at: number;
  ends_at: number;
  created_at: number;
  updated_at: number;
  /** Diğer dillerdeki başlık/metin (ÜRÜN-49c; eski sunucuda gelmez). */
  translations?: Partial<Record<Locale, AnnouncementText>>;
}

export interface AnnouncementText {
  title?: string;
  body?: string;
}

export interface AnnouncementInput {
  title: string;
  body: string;
  severity: Severity;
  starts_at: number;
  ends_at: number;
  /** Gönderilmezse değişmez, {} hepsini kaldırır. */
  translations?: Partial<Record<Locale, AnnouncementText>>;
  /** Yalnızca eklemede: kopyası eklenecek diğer sayfalar / tüm sayfalar. */
  page_ids?: number[];
  all_pages?: boolean;
}

/**
 * Durum sayfası yerleşimi: liste (çubuklu), ızgara (geniş ekranda iki sütun),
 * sık liste (çubuksuz), tek satır (durum ışığı, ad, çubuklar ve uptime aynı satırda).
 */
export type PageStyle = "list" | "grid" | "compact" | "rows";
export type PageWidth = "narrow" | "wide";
/** Herkese açık sayfanın sıralanabilir bölümleri. */
export type PageBlockId =
  "overall" | "announcements" | "maintenance" | "groups" | "incidents";

export interface PageLayout {
  style: PageStyle;
  width: PageWidth;
  /** Dört bölüm de sırasıyla. */
  blocks: { id: PageBlockId; visible: boolean }[];
  /** Monitörlerin uptime yüzdesi gösterilsin mi (eski sunucu/sayfa: gösterilir). */
  show_uptime: boolean;
  /** Izgarada en çok grup sütunu (1-6); yok/0 = otomatik (genişliğe göre 1-3). */
  columns?: number;
}

/** Düzenleyicideki canlı önizleme verisi (POST /api/status-pages/preview-data). */
export interface PagePreviewData {
  range: BarRange;
  uptime_window: "24h" | "90d";
  updated_at: number;
  /** Monitör kimliği → herkese açık veri (ad: monitörün kendi adı). */
  monitors: Record<string, PublicMonitor>;
  incidents: { monitor_id: number; started_at: number; resolved_at: number }[];
  announcements: PublicAnnouncement[];
}

/** Durum sayfası çubukları: son kontroller (her çubuk bir kontrol), son 24 saat (saatlik), son 90 gün (günlük). */
export type BarRange = "recent" | "24h" | "90d";

export type PublicMonitorStatus =
  "up" | "down" | "pending" | "paused" | "maintenance";
export type OverallStatus = "up" | "partial" | "down" | "unknown";

export interface PublicBar {
  t: number;
  up: number;
  down: number;
}

export interface PublicMonitor {
  name: string;
  status: PublicMonitorStatus;
  /** Sayfanın uptime_window'u için (recent/24h: son 24 saat, 90d: 90 gün). */
  uptime?: number | null;
  uptime_90d: number | null;
  bars: PublicBar[];
  target?: string;
  /** Sayfada birden fazla uptime penceresi seçiliyse pencere → yüzde (veri yoksa null). */
  uptimes?: Record<string, number | null>;
  /** Çalışıyor ama yanıt süresi eşiği aşıyor (açık yavaş yanıt olayı); yalnızca true gelir. */
  slow?: boolean;
  /** Son 24 sa saatlik ortalama yanıt süresi (sayfada show_latency açık ve ölçüm varsa). */
  latency?: PublicLatency;
}

export interface PublicLatency {
  /** points[i] = start + i saat ortalaması (ms); -1 ölçüm yok. */
  start: number;
  points: number[];
  avg_ms: number;
  max_ms: number;
}

/** Durum sayfasındaki uptime pencereleri (sabit sıra). */
export type UptimeWindow = "24h" | "7d" | "30d" | "90d";
export const UPTIME_WINDOWS: UptimeWindow[] = ["24h", "7d", "30d", "90d"];
/** Olay bölümünün penceresi (gün). */
export const INCIDENT_DAY_OPTIONS = [7, 14, 30, 90] as const;

/** Herkese açık sayfadaki olay: monitör kesintisi ya da elle açılan olay (title/severity dolu). */
/** Durum sayfası olay geçmişi arşivinin bir ayı (ÜRÜN-93). */
export interface PublicHistory {
  month: string;
  oldest?: string;
  incidents: PublicIncident[];
  truncated?: boolean;
}

export interface PublicIncident {
  id?: number;
  kind?: "monitor" | "manual";
  monitor: string;
  monitors?: string[];
  title?: string;
  severity?: IncidentSeverity;
  state?: IncidentState;
  started_at: number;
  resolved_at: number;
  updates?: { time: number; state: IncidentState; body: string }[];
  postmortem?: string;
}

/** Herkese açık sayfadaki planlı bakım. */
export interface PublicMaintenance {
  id: number;
  title: string;
  description: string;
  starts_at: number;
  /** 0: bitiş belirsiz (elle açılan pencere). */
  ends_at: number;
  ongoing: boolean;
  monitors: string[];
  all_monitors: boolean;
}

export interface PublicAnnouncement {
  id: number;
  title: string;
  body: string;
  severity: Severity;
  starts_at: number;
  ends_at: number;
  /** Sayfanın dili dışındaki başlık/metin (ÜRÜN-49c). */
  translations?: Partial<Record<Locale, AnnouncementText>>;
}

export interface PublicPage {
  slug: string;
  title: string;
  description: string;
  footer: string;
  custom_css?: string;
  has_logo: boolean;
  logo_url: string | null;
  updated_at: number;
  /** Eski sunucularda yok → 90d kabul edilir. */
  range?: BarRange;
  uptime_window?: "24h" | "90d";
  status: OverallStatus;
  /** key: yerelleştirmeden önceki grup adı (abone grup seçimi bunu gönderir; istemcide doldurulur). */
  sections: { title: string; key?: string; titles?: Partial<Record<Locale, string>>; monitors: PublicMonitor[] }[];
  announcements: PublicAnnouncement[];
  incidents: PublicIncident[];
  /** Sayfadaki monitörleri etkileyen süren ve 7 gün içindeki planlı bakımlar (eski sunucuda yok). */
  maintenance?: PublicMaintenance[];
  /** false ise olay bölümü gösterilmez (eski sunucuda gelmez: gösterilir). */
  show_incidents?: boolean;
  /** true ise gruplar açılıp kapanabilir. */
  collapsible?: boolean;
  /** Monitör satırlarında yanıt süresi grafiği (ÜRÜN-20). */
  show_latency?: boolean;
  /** Ziyaretçi analitiği betiği (yalnız gerçek sayfada yüklenir). */
  analytics?: { provider: AnalyticsProvider; src: string; site: string };
  /** Arama motorlarından gizle (ÜRÜN-80): meta robots eklenir. */
  noindex?: boolean;
  /** Sayfanın kendi dili dışındaki metinler (ÜRÜN-49); ziyaretçi diline göre seçilir. */
  translations?: Partial<Record<Locale, PageText>>;
  /** Sayfanın dili; sayfa bu dilde gösterilir (eski sunucuda gelmez: tr). */
  lang?: Locale;
  /** Sayfa şifreli (ziyaretçi açmış): RSS bağlantısı gösterilmez. Eski sunucuda gelmez. */
  has_password?: boolean;
  /** Yerleşim, genişlik ve bölüm sırası (eski sunucuda gelmez: varsayılan). */
  layout?: PageLayout;
  /** Olay bölümünün penceresi (gün; eski sunucuda gelmez: 14). */
  incident_days?: number;
  /** Monitör satırlarında gösterilen uptime pencereleri (boş: tek pencere, uptime_window). */
  uptime_windows?: UptimeWindow[];
  /** Ziyaretçi e-postayla abone olabilir ("Abone ol" düğmesi; eski sunucuda gelmez: hayır). */
  subscribe?: boolean;
}

/** Şifreli sayfanın 401 yanıtı. */
export interface PublicLocked {
  password_required: true;
  /** Şifreyle açılabilir (eski sunucuda gelmez: evet). */
  has_password?: boolean;
  /** Panel hesabıyla giriş yapan görür (ÜRÜN-69). */
  members_only?: boolean;
  title: string;
  has_logo: boolean;
  logo_url: string | null;
  lang?: Locale;
}

// Bakım pencereleri -------------------------------------------------------------------

export type MaintStrategy =
  "manual" | "once" | "recurring_weekly" | "recurring_daily" | "cron";
export type MaintStatus = "active" | "scheduled" | "ended" | "inactive";

export interface MaintenanceInput {
  title: string;
  description: string;
  active: boolean;
  strategy: MaintStrategy;
  timezone: string;
  start: string;
  end: string;
  weekdays: number[];
  start_time: string;
  end_time: string;
  date_from: string;
  date_to: string;
  cron: string;
  duration_minutes: number;
  all_monitors: boolean;
  monitor_ids: number[];
  /** Etiketle seçim (ÜRÜN-56): etiketi taşıyan izleyiciler bakım anında kapsanır. */
  tag_ids?: number[];
  /** Sunucular (eski sunucuda gelmez / gönderilmez: kapsanmaz). */
  all_servers?: boolean;
  server_ids?: number[];
}

export interface Maintenance extends MaintenanceInput {
  id: number;
  created_at: number;
  updated_at: number;
  /** Süren tekrar "şimdi bitir" ile bitirildiyse o an (unix); 0: yok. */
  ended_at?: number;
  /** Etiketlerden şu an çözülen izleyiciler (salt okunur). */
  tag_monitor_ids?: number[];
  status: MaintStatus;
  next_start: number;
  next_end: number;
}

// Sunucu takibi ---------------------------------------------------------------------
// Alanlar internal/metrics/types.go ile aynıdır (docs/PLAN.md §12.9). Zamanlar unix saniye.

export interface HostInfo {
  hostname: string;
  os: string;
  platform: string;
  kernel: string;
  arch: string;
  cpu_model: string;
  cores: number;
  threads: number;
  mem_total: number;
  boot_time: number;
  docker: boolean;
}

export interface DiskInfo {
  mount: string;
  device: string;
  fs: string;
  total: number;
  used: number;
  /** Inode toplamı ve kullanılanı (Linux; eski ajan, Windows, btrfs: yok). */
  inodes?: number;
  inodes_used?: number;
  ro?: boolean;
}

export interface TempInfo {
  name: string;
  c: number;
}

export interface ContainerInfo {
  id: string;
  name: string;
  cpu: number;
  mem: number;
  mem_limit?: number;
  net_rx_bps: number;
  net_tx_bps: number;
  /** running | restarting | exited | paused | dead | created (eski ajan: yok = çalışıyor). */
  state?: string;
  /** Docker healthcheck: healthy | unhealthy | starting (tanımlı değilse yok; ÜRÜN-129). */
  health?: string;
}

export interface ServerStats {
  cpu: number;
  cpu_max?: number;
  load1: number;
  load5: number;
  load15: number;
  mem_total: number;
  mem_used: number;
  mem_cache: number;
  swap_total: number;
  swap_used: number;
  disk_read_bps: number;
  disk_write_bps: number;
  net_rx_bps: number;
  net_tx_bps: number;
  uptime: number;
  /** Zombi süreç sayısı (Linux; eski ajan ve Windows: yok). */
  zombies?: number;
  /** CPU G/Ç beklemesi ve steal payı % (Linux; eski ajan ve Windows: yok). */
  iowait_pct?: number;
  steal_pct?: number;
  /** Saat NTP ile eşitlenmemiş, tahmini en büyük hata ms (Linux; yok: bilinmiyor). */
  /** conntrack doluluğu %, girdi sayısı ve TCP yeniden iletim % (ÜRÜN-110, Linux; yok: bilinmiyor). */
  conntrack_pct?: number;
  conntrack?: number;
  tcp_retrans_pct?: number;
  /** Kurulu (CurrEstab) ve TIME_WAIT TCP bağlantı sayısı (ÜRÜN-131, Linux; yok: bilinmiyor). */
  tcp_estab?: number;
  tcp_timewait?: number;
  /** PSI baskısı %, some avg60 (ÜRÜN-117, Linux; yok: bilinmiyor). */
  psi_cpu?: number;
  psi_mem?: number;
  psi_io?: number;
  /** Açık dosya tanıtıcısı doluluğu % ve kullanılan sayı; swap giriş/çıkış sayfa/sn (ÜRÜN-118, Linux; yok: bilinmiyor). */
  fd_pct?: number;
  fd_used?: number;
  swap_in_ps?: number;
  swap_out_ps?: number;
  /** En meşgul fiziksel disk %, adı ve en kötü ortalama G/Ç bekleme ms (ÜRÜN-124, Linux; yok: bilinmiyor). */
  disk_busy_pct?: number;
  disk_busy_dev?: string;
  disk_await_ms?: number;
  /** Arayüz başına hata / düşürülen paket hızının en kötüsü, paket/sn (ÜRÜN-115; yok: bilinmiyor). */
  net_err_ps?: number;
  net_drop_ps?: number;
  clock_unsync?: boolean;
  clock_err_ms?: number;
  /** Başarısız systemd birimleri (Linux; yok: bilinmiyor). */
  failed_units?: string[];
  /** RAID md dizileri ve ZFS havuzları (Linux; yok: bilinmiyor). */
  /** SMART disk sağlığı (Linux, smartctl 7+; yok: bilinmiyor). */
  /** LVM thin pool doluluğu (Linux, lvs; yok: bilinmiyor). */
  lvm_thin?: { name: string; size?: number; data: number; meta: number }[];
  /** WireGuard eşleri (Linux, wg show; yok: bilinmiyor). age sn. */
  /** Ceph küme sağlığı (Linux, ceph status; yok: bilinmiyor). */
  ceph?: { health: string; osds: number; osd_up: number; osd_in: number; checks?: string[]; summary?: string };
  /** Docker Swarm servisleri (yalnız yönetici; yok: bilinmiyor). */
  swarm?: { name: string; mode?: string; desired: number; running: number }[];
  wireguard?: { iface: string; peer: string; allowed?: string; age: number; never?: boolean; keepalive?: number; rx?: number; tx?: number }[];
  /** BMC sensörleri (Linux, ipmitool; yok: bilinmiyor). */
  ipmi?: { name: string; value?: number; unit?: string; status: 'ok' | 'nc' | 'cr' | 'nr' }[];
  /** UPS durumu (ajan yerel NUT/apcupsd'ye sorar; yok: bilinmiyor). */
  ups?: { name: string; source: string; status?: string; on_battery?: boolean; low_battery?: boolean; charge?: number; runtime_min?: number; load?: number; model?: string }[];
  /** SMART disk sağlığı (Linux, smartctl 7+; yok: bilinmiyor). */
  smart?: { name: string; model?: string; state: 'ok' | 'warning' | 'failed'; temp_c?: number; reallocated?: number; pending?: number; uncorrectable?: number; media_errors?: number; used_pct?: number; detail?: string }[];
  raid?: { name: string; kind: string; state: 'ok' | 'degraded' | 'recovering' | 'resync' | 'failed'; detail?: string }[];
  /** Fiziksel arayüzlerin bağlantı durumu ve hızı (Mbit/sn; Linux; yok: bilinmiyor). */
  net_links?: { name: string; up: boolean; speed?: number }[];
  /** En çok CPU/bellek kullanan süreçler (Linux, yalnız son örnekte). */
  procs?: ProcInfo[] | null;
  disks?: DiskInfo[] | null;
  temps?: TempInfo[] | null;
  containers?: ContainerInfo[] | null;
}

export interface ProcInfo {
  pid: number;
  name: string;
  /** Makinenin tüm çekirdeklerine göre pay (%). */
  cpu: number;
  /** Yerleşik bellek (RSS, bayt). */
  mem: number;
}

/** online | offline | unavailable (ajan toplayamıyor) | waiting (hiç örnek yok) | disabled */
export type ServerState =
  "online" | "offline" | "unavailable" | "waiting" | "disabled";

export type ServerMetric =
  | "cpu"
  | "iowait"
  | "steal"
  | "clock"
  | "conntrack"
  | "tcp_retrans"
  | "tcp_estab"
  | "tcp_timewait"
  | "psi_mem"
  | "psi_io"
  | "fd"
  | "swap_io"
  | "disk_busy"
  | "disk_await"
  | "container_mem"
  | "container_cpu"
  | "container_health"
  | "container_restart"
  | "port_listen"
  | "net_err"
  | "net_drop"
  | "mem"
  | "swap"
  | "disk"
  | "load"
  | "temp"
  | "net"
  | "offline"
  | "container"
  | "reboot"
  | "disk_forecast"
  | "disk_fast"
  | "inode"
  | "ro_fs"
  | "kernel_err"
  | "oom"
  | "zombies"
  | "failed_units"
  | "raid"
  | "smart"
  | "ups"
  | "lvm_thin"
  | "ipmi"
  | "wg_peer"
  | "swarm_replicas"
  | "ceph"
  | "net_link"
  | "sec_updates_age"
  | "reboot_required"
  | "auth_failed"
  | "av_signature_age"
  | "av_off"
  | "firewall_off"
  | "wu_failed"
  | "cert";
/** Sunucu uyarı seviyesi (eski kurallarda boş = kritik). */
export type AlertLevel = "warning" | "critical";

/** Bir bölümün dolma tahmini. days yalnızca status "growing" iken doludur. */
export interface DiskForecast {
  mount: string;
  status: "growing" | "flat" | "learning";
  days: number | null;
  per_day: number;
  per_day_30: number;
  used: number;
  total: number;
  r2: number;
}

/** Sunucu zaman çizelgesi kaydı; metin kind + data'dan üretilir. */
export interface TimelineEvent {
  time: number;
  kind: string;
  subject: string;
  level: "info" | "warning" | "error";
  data: Record<string, string | number | string[]> | null;
}

export interface ServerView extends ProbeLabels {
  disk_forecast?: DiskForecast[] | null;
  id: number;
  name: string;
  active: boolean;
  metrics: boolean;
  state: ServerState;
  note: string;
  interval: number;
  last_seen_at: number;
  metrics_at: number;
  version: string;
  host: HostInfo | null;
  /** Liste biçiminde containers ve temps boş gelir. */
  latest: ServerStats | null;
  container_count: number;
  temp_max: number | null;
  firing: ServerMetric[] | null;
  /** Ajan yalnızca ilk bağlandığı IP'den veri gönderebilir mi. */
  ip_lock: boolean;
  /** Sabitlenmiş IP; boşsa ajan henüz bağlanmadı. */
  locked_ip: string;
  /** Ajanın son bağlandığı IP (yalnızca yöneticiye). */
  ip?: string;
  /** Liste biçiminde son bir saatin dakikalık CPU değerleri (eskiden yeniye). */
  cpu_hist?: number[];
  /** Sunucu şu an bakım penceresinde (uyarı ve çevrimdışı bildirimi gitmez). */
  in_maintenance?: boolean;
  /** Ajanın güncelleme durumu (eski sunucuda yok). */
  update?: AgentUpdate;
  // OOB ikinci hat: yalnızca OOB tanımlıysa dolu.
  uplink?: Uplink;
  uplink_since?: number;
  /** OOB hattının görünen adı. */
  uplink_name?: string;
  /** Yalnızca yöneticiye. */
  oob_ip?: string;
  oob_iface_missing?: boolean;
  /** Güncelleme / yeniden başlatma özeti (ajan güvenlik raporu gönderdiyse). */
  security?: ServerSecuritySummary;
}

/** Liste ve ayrıntıdaki güvenlik özeti. upd_security -1: dağıtım güvenlik bilgisi vermiyor. */
export interface ServerSecuritySummary {
  upd_total: number;
  upd_security: number;
  reboot_required: boolean;
  /** Panelin yeniden başlatma gereğini ilk gördüğü an (unix sn). */
  reboot_since?: number;
  /** En eski bekleyen güvenlik paketinin first_seen'i (unix sn). */
  oldest_security?: number;
  /** Güvenlik duvarı: -1 bilinmiyor, 0 kapalı, 1 açık. */
  fw_active?: number;
  /** Defender: -1 yok/bilinmiyor, 0 sorunlu, 1 sağlam. */
  av_ok?: number;
  /** Kayıt anındaki imza yaşı (saat; -1 bilinmiyor). */
  av_sig_age_h?: number;
  /** Paket dizininin son tazelenmesi (unix sn). */
  index_time?: number;
}

export type SecNoteCode = "unsupported" | "no_host" | "failed" | "no_manager" | "cache_missing" | "locked" | "no_errata" | "no_source" | "no_tool" | "no_defender" | "no_chroot" | "no_net_admin";

export interface SecSession {
  user: string;
  tty?: string;
  from?: string;
  /** Giriş zamanı (unix sn). */
  since?: number;
  kind: "ssh" | "tty" | "rdp" | string;
  state?: string;
}

export interface SecFirewall {
  active: boolean;
  backend?: "firewalld" | "ufw" | "nftables" | "iptables-legacy" | string;
  rules: number;
  policy?: "accept" | "drop" | "reject" | string;
  /** Windows profilleri (733). */
  profiles?: SecFwProfile[];
}

export interface SecFwProfile {
  name: "domain" | "private" | "public" | string;
  enabled: boolean;
  inbound?: "allow" | "block" | string;
  connected?: boolean;
}

/** Windows Defender durumu (733). Yaşlar -1: hiç / bilinmiyor. */
export interface SecAV {
  product: string;
  service: boolean;
  enabled: boolean;
  realtime: boolean;
  /** İmzaların son güncellenmesi (unix sn; 0 bilinmiyor). */
  sig_updated: number;
  sig_version?: string;
  quick_age_d: number;
  full_age_d: number;
  threats_30d: number;
  active_threats: number;
  tamper: boolean;
}

/** Panelde toplanan SSH giriş özeti. */
export interface SecAuthView {
  /** Son 7 gün, yalnız boş olmayan saatler (hour: saat başı unix sn). */
  hours: { hour: number; failed: number; accepted: number }[];
  failed_24h: number;
  accepted_24h: number;
  failed_7d: number;
  top_ips_24h: { ip: string; count: number }[];
  top_ips_7d: { ip: string; count: number }[];
}

export interface SecUpdates {
  manager: "apt" | "dnf" | "yum" | "zypper" | "wu" | string;
  total: number;
  /** -1: dağıtım güvenlik bilgisi vermiyor. */
  security: number;
  /** Paket dizininin son tazelenmesi (unix sn; 0 bilinmiyor). */
  index_time?: number;
  /** Son gerçek sorgu (unix ms). */
  checked_at?: number;
  truncated?: boolean;
}

export interface SecReboot {
  required: boolean;
  reason?: "file" | "tool" | "kernel" | "registry" | string;
  packages?: string[];
}

export interface SecPackage {
  name: string;
  current?: string;
  new: string;
  security: boolean;
  severity?: string;
  esm?: boolean;
  /** Panelin paketi ilk gördüğü an (unix sn). */
  first_seen: number;
}

/** Windows Update başarısız kurulum kaydı (734). */
export interface SecWUFail {
  kb?: string;
  title: string;
  /** unix sn */
  time: number;
  /** OperationResultCode: 4 başarısız, 5 yarıda kaldı. */
  code: number;
}

/** Windows Update geçmişi: son 30 günde başarısız kurulumlar (734). */
export interface SecWU {
  failed_30d: number;
  /** En yeni önce. */
  failed?: SecWUFail[];
}

/** Denetim metriği (eklenti çıktısı, taban birimde). */
export interface CheckMetric {
  name: string;
  value: number;
  unit?: string;
  warn?: unknown;
  crit?: unknown;
  min?: number;
  max?: number;
}

/** Denetim durumu (eklenti ya da yerleşik). status "" = henüz çalışmadı. */
export interface ServerCheck {
  name: string;
  source: 'plugin' | 'builtin';
  kind?: string;
  version: number;
  status: '' | 'ok' | 'warning' | 'critical' | 'unknown';
  message: string;
  error?: string;
  stderr?: string;
  metrics: CheckMetric[] | null;
  dropped?: number;
  truncated?: boolean;
  last_run: number;
  last_ok: number;
  duration_ms: number;
  status_since: number;
  unknown_streak: number;
  enabled: boolean;
  interval: number;
  has_manifest: boolean;
  updated_at: number;
  /** Yerleşik denetimin parametreleri. */
  params?: Record<string, unknown>;
}

export type LocText = { tr: string; en: string };

/** Yerleşik denetim parametresi (GET /api/check-kinds). */
export interface CheckParam {
  name: string;
  type: 'string' | 'int' | 'bool' | 'select' | 'target' | 'url' | 'socket' | 'credential';
  required?: boolean;
  default?: string | number | boolean;
  options?: { value: string; label: LocText }[];
  min?: number;
  max?: number;
  label: LocText;
  help?: LocText;
}

/** Yerleşik denetim türü; locked: Pro ve lisans yok. platforms boş = hepsi. */
export interface CheckKind {
  kind: string;
  pro: boolean;
  locked: boolean;
  platforms: string[];
  interval: { min: number; max: number; default: number };
  credential: boolean;
  label: LocText;
  help: LocText;
  params: CheckParam[];
}

/** GET /api/servers/{id}/checks; rules: metric=check, mount '<ad>' ya da '<ad>/<metrik>'. */
export interface ServerChecks {
  checks: ServerCheck[];
  rules: ServerAlertRule[];
  max: number;
  samples: boolean;
  now: number;
}

export interface ServerAlertRule {
  id: number;
  metric: string;
  threshold: number;
  warn_threshold: number;
  minutes: number;
  mount: string;
  active: boolean;
  firing: boolean;
  below?: boolean;
}

export interface CheckPoint {
  t: number;
  avg: number;
  min: number;
  max: number;
}

export interface CheckSeries {
  metric: string;
  unit: string;
  range: string;
  hourly: boolean;
  points: CheckPoint[];
}

export interface CheckRuleInput {
  metric: string;
  threshold: number;
  warn_threshold: number;
  minutes: number;
  below: boolean;
  active: boolean;
}

export interface CheckInput {
  enabled?: boolean;
  interval?: number;
  manifest?: unknown;
  body?: string;
  rules?: CheckRuleInput[];
  /** Yalnız oluştururken: yerleşik denetim türü. */
  kind?: string;
  params?: Record<string, string | number | boolean>;
}

/** GET /api/servers/{id}/security */
export interface ServerSecurity {
  /** 0: ajan hiç rapor göndermedi. */
  received_at: number;
  report: {
    time: number;
    updates?: SecUpdates | null;
    reboot?: SecReboot | null;
    /** source: "journal" | "file" | "eventlog" (Windows, 734). */
    auth?: { source: "eventlog" | string } | null;
    /** null: toplanamadı; []: oturum yok. */
    sessions?: SecSession[] | null;
    firewall?: SecFirewall | null;
    av?: SecAV | null;
    /** Windows Update geçmişi (734). */
    wu?: SecWU | null;
  } | null;
  auth: SecAuthView;
  reboot_since?: number;
  /** Sıra: güvenlik önce, en eski önce. */
  packages: SecPackage[] | null;
  notes: { updates?: SecNoteCode | string; reboot?: SecNoteCode | string; auth?: string; sessions?: string; firewall?: string; av?: string; wu?: string } | null;
  /** Rapor aralığı (sn); 0 = bu sunucuda kapalı. */
  interval: number;
  /** sec_updates_age eşiği (gün); kural kapalıysa yok. */
  age_threshold?: number;
  now: number;
}

export interface AlertRule {
  id: number;
  metric: ServerMetric;
  /** Disk: bölüm ("" = en dolu bölüm); container: konteyner adı ("" = herhangi biri); diğerlerinde boş. */
  mount?: string;
  /** Kritik eşik. */
  threshold: number;
  minutes: number;
  active: boolean;
  firing: boolean;
  fired_at: number;
  /** İsteğe bağlı uyarı eşiği (0 = yok; eski sunucuda gelmez). */
  warn_threshold?: number;
  /** Tetiklenmiş kuralın seviyesi. */
  level?: AlertLevel | "";
}

export type AlertRuleInput = Pick<
  AlertRule,
  "metric" | "mount" | "threshold" | "minutes" | "active" | "warn_threshold"
>;

/** Sunucuya bağlı kanal ve alacağı seviye ("" = hepsi). */
export interface NotificationBinding {
  notification_id: number;
  level: AlertLevel | "";
}

export interface ServerDetail extends ServerView {
  alerts: AlertRule[] | null;
  notification_ids: number[] | null;
  /** Kanal + seviye (eski sunucuda gelmez → hepsi). */
  notification_bindings?: NotificationBinding[] | null;
}

export type StatsRange = "1h" | "24h" | "7d" | "30d" | "1y";

export interface StatsPoint {
  t: number;
  cpu: number;
  cpu_max?: number;
  load1: number;
  load5: number;
  load15: number;
  mem_used: number;
  mem_cache: number;
  mem_total: number;
  swap_used: number;
  swap_total: number;
  disk_read_bps: number;
  disk_write_bps: number;
  net_rx_bps: number;
  net_tx_bps: number;
  disk_pct: number;
  /** Bölüm başına doluluk (%). */
  disks?: { mount: string; pct: number }[];
  temp?: number | null;
  /** ÜRÜN-103b: CPU G/Ç bekleme ve steal (%); ajan göndermiyorsa yok. */
  iowait?: number;
  steal?: number;
  containers?: { name: string; cpu: number; mem: number }[] | null;
}

export interface InvService {
  name: string;
  active: string;
  sub?: string;
  enabled?: string;
  description?: string;
  first_seen: number;
  last_seen: number;
}

export interface InvContainer {
  id?: string;
  name: string;
  image: string;
  state: string;
  health?: string;
  restart_count: number;
  command?: string;
  /** Docker'dan gelen RFC 3339 zaman damgası. */
  started_at?: string;
  first_seen: number;
  last_seen: number;
}

export interface InvPort {
  proto: string;
  addr: string;
  port: number;
  process?: string;
  cmd?: string;
  first_seen: number;
  last_seen: number;
}

export interface InvCert {
  source: string;
  location: string;
  subject?: string;
  sans?: string[] | null;
  issuer?: string;
  not_before?: number;
  not_after: number;
  fingerprint: string;
  /** Uyarı açmayan bilgi sertifikası nedeni (boş = olağan). */
  note?: 'self_signed' | 'local_ca' | 'unused_volume' | '';
  ignored: boolean;
  first_seen: number;
  last_seen: number;
}

export interface InvDisk {
  mount: string;
  device?: string;
  fs?: string;
  total: number;
  first_seen: number;
  last_seen: number;
}

/** collected_at 0: ajan envanter göndermedi (eski ajan). */
export interface ServerInventory {
  collected_at: number;
  notes: Record<string, string> | null;
  services: InvService[];
  containers: InvContainer[];
  ports: InvPort[];
  certs: InvCert[];
  disks: InvDisk[];
}

/** Aylık ağ trafiği (ÜRÜN-119); hızlar bayt/sn. */
export interface ServerTraffic {
  month: string;
  from: number;
  to: number;
  res: number;
  buckets: number;
  coverage: number;
  rx_bytes: number;
  tx_bytes: number;
  rx_p95_bps: number;
  tx_p95_bps: number;
  p95_bps: number;
  rx_max_bps: number;
  tx_max_bps: number;
}

export interface StatsSeries {
  range: StatsRange;
  /** Çözünürlük (dakika): 1, 10 veya 60. */
  res: number;
  from: number;
  to: number;
  /** Noktalar arası beklenen süre (sn); bunun 2 katından büyük boşlukta çizgi kesilir. */
  interval: number;
  points: StatsPoint[] | null;
}

export interface ServerEvent {
  id: number;
  metric: ServerMetric;
  /** Disk uyarısında dolan bölüm. */
  mount?: string;
  value: number;
  threshold: number;
  started_at: number;
  ended_at: number | null;
}

export class ApiError extends Error {
  status: number;
  code: string;
  data: unknown;
  constructor(
    status: number,
    message: string,
    code = "",
    data: unknown = null,
  ) {
    super(message);
    this.status = status;
    this.code = code;
    this.data = data;
  }
}

let unauthorizedHandler: (() => void) | null = null;
let passwordChangeHandler: (() => void) | null = null;
let twoFactorHandler: (() => void) | null = null;

/** Oturum düştüğünde (401) çağrılacak fonksiyonu ayarlar. */
export function onUnauthorized(fn: () => void) {
  unauthorizedHandler = fn;
}

/** Sunucu "önce 2FA'yı açın" dediğinde (403 two_factor_required) çağrılır. */
export function onTwoFactorRequired(fn: () => void) {
  twoFactorHandler = fn;
}

/** Sunucu "önce şifrenizi değiştirin" dediğinde (403 password_change_required) çağrılır. */
export function onPasswordChangeRequired(fn: () => void) {
  passwordChangeHandler = fn;
}

// Bu yollarda 401 oturumun düştüğü anlamına gelmez (hatalı şifre/kod, şifreli durum sayfası).
const NO_SESSION_401 = [
  "/api/auth/login",
  "/api/auth/login/2fa",
  "/api/auth/setup",
  "/api/auth/forgot",
  "/api/auth/reset",
];
const noSession401 = (path: string) =>
  NO_SESSION_401.includes(path) || path.startsWith("/api/public/");

/** Ortak istek katmanı (oturum, CSRF başlığı, dil, ApiError); Pro modülleri de kullanır. */
export async function request<T>(
  method: string,
  path: string,
  body?: unknown,
  raw?: { type: string; data: Blob },
  meta?: { total?: number },
): Promise<T> {
  // X-Uptime-Lang: sunucu hata mesajlarını arayüzün dilinde döndürsün.
  const headers: Record<string, string> = {
    Accept: "application/json",
    "X-Uptime-Lang": i18n.locale,
  };
  if (method !== "GET") {
    headers["X-Uptime"] = "1";
    headers["Content-Type"] = raw ? raw.type : "application/json";
  }
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      headers,
      credentials: "same-origin",
      body: raw
        ? raw.data
        : body === undefined
          ? undefined
          : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, t("common.errors.unreachable"));
  }
  let data: unknown = null;
  const text = await res.text();
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = null;
    }
  }
  if (!res.ok)
    throw failure(path, res.status, data, res.headers.get("Retry-After"));
  if (meta) {
    const total = Number(res.headers.get("X-Total-Count"));
    if (Number.isFinite(total)) meta.total = total;
  }
  return data as T;
}

/** Başarısız yanıttan ApiError üretir; oturum/şifre işleyicilerini tetikler. */
function failure(
  path: string,
  status: number,
  data: unknown,
  retryAfter: string | null,
): ApiError {
  const obj =
    data && typeof data === "object"
      ? (data as { error?: unknown; code?: unknown })
      : null;
  let msg =
    typeof obj?.error === "string"
      ? obj.error
      : t("common.errors.requestFailed", { status });
  const code = typeof obj?.code === "string" ? obj.code : "";
  if (status === 429 && typeof obj?.error !== "string") {
    const wait = Number(retryAfter);
    msg =
      wait > 0
        ? t("common.errors.tooManyWait", { min: Math.ceil(wait / 60) })
        : t("common.errors.tooMany");
  }
  if (status === 413 && typeof obj?.error !== "string")
    msg = t("common.errors.tooLarge");
  // Giriş denemesindeki 401 "hatalı şifre" demektir; diğerlerinde oturum düşmüştür.
  if (status === 401 && !noSession401(path)) unauthorizedHandler?.();
  if (status === 403 && code === "password_change_required")
    passwordChangeHandler?.();
  if (status === 403 && code === "two_factor_required") twoFactorHandler?.();
  return new ApiError(status, msg, code, data);
}

/**
 * Dosyayı multipart/form-data ("file" alanı) olarak yükler. fetch yükleme
 * ilerlemesi bildirmediği için XMLHttpRequest kullanılır. Content-Type'ı
 * tarayıcı (sınır değeriyle) kendisi koyar; CSRF başlığı burada da gönderilir.
 */
export function upload<T>(
  path: string,
  file: File,
  onProgress?: (loaded: number, total: number) => void,
  headers?: Record<string, string>,
): Promise<T> {
  return new Promise((resolve, reject) => {
    const form = new FormData();
    form.append("file", file, file.name);
    const xhr = new XMLHttpRequest();
    xhr.open("POST", path);
    xhr.withCredentials = true;
    xhr.setRequestHeader("Accept", "application/json");
    xhr.setRequestHeader("X-Uptime", "1");
    xhr.setRequestHeader("X-Uptime-Lang", i18n.locale);
    for (const [k, v] of Object.entries(headers ?? {}))
      if (v) xhr.setRequestHeader(k, v);
    if (onProgress)
      xhr.upload.onprogress = (e) =>
        onProgress(e.loaded, e.lengthComputable ? e.total : file.size);
    xhr.onerror = () => reject(new ApiError(0, t("common.errors.unreachable")));
    xhr.onabort = () =>
      reject(new ApiError(0, t("common.errors.uploadAborted")));
    xhr.onload = () => {
      let data: unknown = null;
      if (xhr.responseText) {
        try {
          data = JSON.parse(xhr.responseText);
        } catch {
          data = null;
        }
      }
      if (xhr.status >= 200 && xhr.status < 300) resolve(data as T);
      else
        reject(
          failure(path, xhr.status, data, xhr.getResponseHeader("Retry-After")),
        );
    };
    xhr.send(form);
  });
}

/** İzleyici listesi kayıtlı görünümü (ÜRÜN-108). */
export interface ListView {
  name: string;
  filter: "all" | "down" | "up" | "maint" | "paused" | "partial";
  sort: "status" | "name" | "uptime";
  tag: string;
  search: string;
}

const get = <T>(p: string) => request<T>("GET", p);

/** Sayfa numaralı liste yanıtı (toplam X-Total-Count başlığından). */
export interface Paged<T> {
  items: T[];
  total: number;
}
const getPaged = async <T>(p: string): Promise<Paged<T>> => {
  const meta: { total?: number } = {};
  const items = await request<T[]>("GET", p, undefined, undefined, meta);
  return { items, total: meta.total ?? items.length };
};
const post = <T>(p: string, b?: unknown) => request<T>("POST", p, b);
const put = <T>(p: string, b?: unknown) => request<T>("PUT", p, b);
const del = <T>(p: string) => request<T>("DELETE", p);

const qs = (params: Record<string, string | number | undefined>) => {
  const u = new URLSearchParams();
  for (const [k, v] of Object.entries(params))
    if (v !== undefined && v !== "" && v !== 0) u.set(k, String(v));
  const s = u.toString();
  return s ? `?${s}` : "";
};

/** Yeni sürüm durumu (GET /api/update, yalnız yönetici). */
export interface UpdateInfo {
  enabled: boolean;
  current: string;
  latest: string;
  newer: boolean;
  notes_url: string;
  dismissed: string;
  /** Bu kullanıcıya şerit gösterilsin. */
  show: boolean;
  checked_at: number;
}

export const api = {
  authState: () => get<AuthState>("/api/auth/state"),
  setup: (username: string, password: string) =>
    post<{ user: User }>("/api/auth/setup", { username, password }),
  login: (username: string, password: string) =>
    post<LoginResult>("/api/auth/login", { username, password }),
  login2fa: (challenge: string, code: string) =>
    post<{ user: User }>("/api/auth/login/2fa", { challenge, code }),
  logout: () => post<{ ok: boolean }>("/api/auth/logout"),
  changePassword: (current: string, next: string) =>
    post<{ ok: boolean }>("/api/auth/password", { current, new: next }),
  /** Kendi arayüz dili tercihi; "" = tarayıcı dili. */
  setPreferences: (p: { lang?: "" | Locale; theme?: "" | "light" | "dark" }) =>
    put<{ user: User }>("/api/auth/preferences", p),
  /** İzleyici listesinde kayıtlı süzgeç görünümleri (ÜRÜN-108), kullanıcı başına. */
  listViews: () => get<{ views: ListView[] }>("/api/auth/list-views"),
  saveListViews: (views: ListView[]) => put<{ views: ListView[] }>("/api/auth/list-views", { views }),
  // Web Push (bu hesabın cihazları)
  webpushVapid: () => get<{ public_key: string }>("/api/webpush/vapid"),
  webpushDevices: () => get<PushDevice[]>("/api/webpush/subscriptions"),
  webpushSubscribe: (sub: {
    endpoint: string;
    keys: { p256dh: string; auth: string };
  }) => post<{ id: number }>("/api/webpush/subscriptions", sub),
  webpushUnsubscribe: (id: number) =>
    del<{ ok: boolean }>(`/api/webpush/subscriptions/${id}`),
  webpushTest: () =>
    post<{ sent: number; failed: number }>("/api/webpush/test", {}),
  // Telegram hesabı bağlama (ÜRÜN-24: bildirimdeki Onayla / 1 sa ertele düğmeleri)
  telegramLink: () =>
    get<{ linked: boolean; link?: { tg_user_id: number; tg_username: string; created_at: number } }>("/api/auth/telegram"),
  telegramLinkCode: () => post<{ code: string; expires_at: number }>("/api/auth/telegram/code", {}),
  telegramUnlink: () => del<{ linked: boolean }>("/api/auth/telegram"),
  // Kişisel bildirim yolları (nöbet adımları; ÜRÜN-11)
  myContacts: () => get<UserContact[]>("/api/auth/contacts"),
  setMyContacts: (c: UserContact[]) => put<UserContact[]>("/api/auth/contacts", c),
  testMyContacts: () =>
    post<{ method: string; ok: boolean; error?: string }[]>("/api/auth/contacts/test", {}),
  changeEmail: (password: string, email: string) =>
    post<{ user: User }>("/api/auth/email", { password, email }),
  forgotPassword: (login: string) =>
    post<{ ok: boolean }>("/api/auth/forgot", { login }),
  inviteInfo: (token: string) =>
    get<{ email: string; role: Role; display_name: string; invited_by: string; expires_at: number }>(
      "/api/invite/" + encodeURIComponent(token),
    ),
  acceptInvite: (token: string, username: string, password: string, display_name = "") =>
    post<{ ok: boolean; username: string }>("/api/invite/accept", { token, username, password, display_name }),
  invites: () => get<UserInvite[]>("/api/users/invites"),
  createInvite: (email: string, role: Role, display_name = "") =>
    post<{ invite: UserInvite; link: string; mailed: boolean }>("/api/users/invites", { email, role, display_name }),
  deleteInvite: (id: number) => del<{ ok: boolean }>("/api/users/invites/" + id),
  resetPassword: (token: string, password: string) =>
    post<{ ok: boolean; username: string }>("/api/auth/reset", {
      token,
      password,
    }),
  oidcSettings: () =>
    get<{ settings: OIDCSettings; redirect_uri: string }>("/api/settings/oidc"),
  saveOidcSettings: (s: OIDCSettings) =>
    put<{ settings: OIDCSettings; redirect_uri: string }>(
      "/api/settings/oidc",
      s,
    ),
  testOidc: (issuer: string) =>
    post<{
      ok: boolean;
      authorization_endpoint: string;
      token_endpoint: string;
      scopes_supported: string[] | null;
    }>("/api/settings/oidc/test", { issuer }),

  summary: () => get<Summary>("/api/summary"),
  monitors: () => get<MonitorView[]>("/api/monitors"),
  monitor: (id: number) => get<MonitorDetail>(`/api/monitors/${id}`),
  createMonitor: (m: MonitorInput) => post<MonitorView>("/api/monitors", m),
  /** Hedef adresinden sunucu önerisi; hiçbir şey kaydetmez. */
  monitorServerSuggestion: (type: string, config: unknown) =>
    post<ServerSuggestion>("/api/monitors/server-suggestion", { type, config }),
  /** Push cron modu: sonraki üç beklenen zaman (RFC3339, seçilen saat diliminde). */
  pushCronPreview: (cron: string, tz: string) =>
    get<{ next: string[]; tz: string }>(
      `/api/monitors/push-cron-preview?cron=${encodeURIComponent(cron)}&tz=${encodeURIComponent(tz)}`,
    ),
  updateMonitor: (id: number, m: MonitorInput) =>
    put<MonitorView>(`/api/monitors/${id}`, m),
  tryMonitor: (m: Partial<MonitorInput> & { id?: number }) => post<TryResult>('/api/monitors/try', m),
  deleteMonitor: (id: number) => del<{ ok: boolean }>(`/api/monitors/${id}`),
  /** forMin verilirse o kadar dakika sonra kendiliğinden başlar. */
  pauseMonitor: (id: number, forMin?: number) =>
    post<MonitorView>(`/api/monitors/${id}/pause`, forMin ? { for_min: forMin } : undefined),
  resumeMonitor: (id: number) =>
    post<MonitorView>(`/api/monitors/${id}/resume`),
  /** Elle izleyicinin durumunu belirler (ÜRÜN-101). */
  setManualStatus: (id: number, status: 'up' | 'down', msg?: string) =>
    post<MonitorView>(`/api/monitors/${id}/manual`, { status, msg: msg ?? '' }),
  // Listedeki hızlı işlemler
  cloneMonitor: (id: number) => post<MonitorView>(`/api/monitors/${id}/clone`),
  resetMonitorStats: (id: number) =>
    post<MonitorView>(`/api/monitors/${id}/reset-stats`),
  /** Push monitörünün adresini (token) yeniler; eski adres hemen geçersiz olur. */
  regeneratePushToken: (id: number) =>
    post<MonitorView>(`/api/monitors/${id}/push-token`),
  /** Gelen uyarı belirteci: durum (düz belirteç dönmez) ve oluştur/yenile (yalnız bu yanıtta görünür). */
  pushKey: () => get<{ set: boolean }>('/api/settings/push-key'),
  rotatePushKey: () => post<{ set: boolean; key: string }>('/api/settings/push-key'),
  deletePushKey: () => del<{ set: boolean }>('/api/settings/push-key'),
  monthlySummaryTest: (period?: 'week') =>
    post<{ to: string }>('/api/settings/monthly-summary/test' + (period ? '?period=' + period : ''), {}),
  incomingToken: (id: number) => get<IncomingTokenState>(`/api/monitors/${id}/incoming-token`),
  rotateIncomingToken: (id: number) => post<IncomingTokenState>(`/api/monitors/${id}/incoming-token`),
  incomingAlerts: (id: number) => get<IncomingAlert[]>(`/api/monitors/${id}/incoming-alerts`),
  setMonitorSLA: (id: number, target: number, window_days: number) =>
    put<{ sla: MonitorSLA | null }>(`/api/monitors/${id}/sla`, { target, window_days }),
  setMonitorNotifications: (id: number, ids: number[]) =>
    put<MonitorView>(`/api/monitors/${id}/notifications`, {
      notification_ids: ids,
    }),
  bulkMonitors: (ids: number[], a: BulkAction) =>
    post<BulkResult>("/api/monitors/bulk", { ids, ...a }),
  addPageMonitor: (
    pageId: number,
    body: {
      monitor_id: number;
      section: number;
      section_title: string;
      name: string;
    },
  ) => post<StatusPage>(`/api/status-pages/${pageId}/monitors`, body),
  series: (id: number, range: SeriesRange) =>
    get<Series>(`/api/monitors/${id}/series?range=${range}`),
  /** Takvim ısı haritası (ÜRÜN-90): son 365 günün günlük özeti (yerel gün başı). */
  calendar: (id: number) =>
    get<{ range: "365d"; kind: "daily"; points: Bucket[] }>(`/api/monitors/${id}/series?range=365d`),
  monitorIncidents: (id: number) =>
    get<Incident[]>(`/api/monitors/${id}/incidents`),
  /** open: yalnızca süren (çözülmemiş) olaylar; diğer süzgeçler isteğe bağlı. */
  incidents: (
    before: number,
    limit: number,
    kind: IncidentFilterKind = "",
    open = false,
    f: IncidentQuery = {},
  ) =>
    get<Incident[]>(
      `/api/incidents${qs({
        limit,
        before: before > 0 ? before : undefined,
        kind: kind || undefined,
        open: open ? 1 : undefined,
        monitor_id: f.monitor_id || undefined,
        server_id: f.server_id || undefined,
        from: f.from || undefined,
        to: f.to || undefined,
        q: f.q?.trim() || undefined,
      })}`,
    ),
  /** Sayfa numaralı olay listesi (offset/limit; toplam ile). */
  incidentsPage: (
    offset: number,
    limit: number,
    kind: IncidentFilterKind = "",
    open = false,
    f: IncidentQuery = {},
  ) =>
    getPaged<Incident>(
      `/api/incidents${qs({
        offset: String(offset),
        limit,
        kind: kind || undefined,
        open: open ? 1 : undefined,
        monitor_id: f.monitor_id || undefined,
        server_id: f.server_id || undefined,
        from: f.from || undefined,
        to: f.to || undefined,
        q: f.q?.trim() || undefined,
        fold: f.fold ? 1 : undefined,
      })}`,
    ),
  // Olay istatistikleri (ÜRÜN-89): listeyle aynı süzgeç; tarih yoksa son 30 gün.
  incidentStats: (kind: IncidentFilterKind = "", open = false, f: IncidentQuery = {}) =>
    get<IncidentStatsResp>(
      `/api/incidents/stats${qs({
        kind: kind || undefined,
        open: open ? 1 : undefined,
        monitor_id: f.monitor_id || undefined,
        server_id: f.server_id || undefined,
        from: f.from || undefined,
        to: f.to || undefined,
        q: f.q?.trim() || undefined,
      })}`,
    ),
  serverIncidents: (id: number) =>
    get<Incident[]>(`/api/servers/${id}/incidents`),
  incident: (id: number) => get<IncidentDetail>(`/api/incidents/${id}`),
  // Manuel olaylar ve güncellemeler (editör+)
  createIncident: (m: ManualIncidentInput) =>
    post<Incident>("/api/incidents", m),
  updateIncident: (
    id: number,
    m: Pick<ManualIncidentInput, "title" | "severity" | "monitor_ids">,
  ) => put<Incident>(`/api/incidents/${id}`, m),
  deleteIncident: (id: number) => del<{ ok: boolean }>(`/api/incidents/${id}`),
  addIncidentUpdate: (id: number, u: { state: IncidentState; body: string }) =>
    post<IncidentUpdate>(`/api/incidents/${id}/updates`, u),
  deleteIncidentUpdate: (id: number, uid: number) =>
    del<{ ok: boolean }>(`/api/incidents/${id}/updates/${uid}`),
  // Olay güncellemesi şablonları (ÜRÜN-43, editör+).
  incidentTemplates: () => get<IncidentTemplate[]>("/api/incident-templates"),
  createIncidentTemplate: (t: IncidentTemplateInput) => post<IncidentTemplate>("/api/incident-templates", t),
  deleteIncidentTemplate: (id: number) => del<{ ok: boolean }>(`/api/incident-templates/${id}`),
  // İzleyici şablonları (ÜRÜN-70, editör+).
  monitorTemplates: () => get<MonitorTemplate[]>("/api/monitor-templates"),
  createMonitorTemplate: (t: { name: string; settings: MonitorTemplateSettings }) => post<MonitorTemplate>("/api/monitor-templates", t),
  deleteMonitorTemplate: (id: number) => del<{ ok: boolean }>(`/api/monitor-templates/${id}`),
  // İç notlar (editör+) ve olay sonrası metni (ÜRÜN-9).
  incidentNotes: (id: number) => get<IncidentNote[]>(`/api/incidents/${id}/notes`),
  addIncidentNote: (id: number, body: string) => post<IncidentNote>(`/api/incidents/${id}/notes`, { body }),
  deleteIncidentNote: (id: number, nid: number) => del<{ ok: boolean }>(`/api/incidents/${id}/notes/${nid}`),
  postmortem: (id: number) => get<Postmortem>(`/api/incidents/${id}/postmortem`),
  savePostmortem: (id: number, p: { body: string; published: boolean }) => put<Postmortem>(`/api/incidents/${id}/postmortem`, p),
  // Onay ve susturma (editör+); yanıt güncel olay satırı.
  ackIncident: (id: number, note: string) =>
    post<Incident>(`/api/incidents/${id}/ack`, { note }),
  unackIncident: (id: number) => del<Incident>(`/api/incidents/${id}/ack`),
  snoozeIncident: (id: number, minutes: number) =>
    post<Incident>(`/api/incidents/${id}/snooze`, { minutes }),
  unsnoozeIncident: (id: number) =>
    del<Incident>(`/api/incidents/${id}/snooze`),
  // Olay birleştirme (ÜRÜN-72, editör+): çocuklar ebeveyne bağlanır, onay/susturma yayılır.
  mergeIncidents: (parentId: number, ids: number[]) =>
    post<Incident>("/api/incidents/merge", { parent_id: parentId, ids }),
  unmergeIncident: (id: number) => post<Incident>(`/api/incidents/${id}/unmerge`, {}),
  incidentChildren: (id: number) => get<Incident[]>(`/api/incidents/${id}/children`),

  notifications: () => get<NotificationChannel[]>("/api/notifications"),
  createNotification: (n: NotificationInput) =>
    post<NotificationChannel>("/api/notifications", n),
  updateNotification: (id: number, n: NotificationInput) =>
    put<NotificationChannel>(`/api/notifications/${id}`, n),
  deleteNotification: (id: number) =>
    del<{ ok: boolean }>(`/api/notifications/${id}`),
  testNotification: (body: {
    id?: number;
    type: NotificationType;
    config: Record<string, unknown>;
    lang?: "" | Locale;
  }) => post<{ ok: boolean }>("/api/notifications/test", body),
  /** Kayıtlı kanala her bildirim türünden birer örnek gönderir (arka planda, sırayla). */
  sampleNotifications: (id: number) =>
    post<{ count: number }>(`/api/notifications/${id}/samples`, {}),

  updateInfo: () => get<UpdateInfo>("/api/update"),
  updateCheck: () => post<UpdateInfo>("/api/update/check", {}),
  updateDismiss: (version: string) =>
    post<UpdateInfo>("/api/update/dismiss", { version }),
  settings: () => get<AppSettings>("/api/settings"),
  saveSettings: (s: AppSettings) => put<AppSettings>("/api/settings", s),

  // Kullanıcılar ve işlem kaydı (yönetici)
  users: () => get<UserRecord[]>("/api/users"),
  createUser: (u: UserCreateInput) => post<UserRecord>("/api/users", u),
  updateUser: (id: number, u: UserInput) =>
    put<UserRecord>(`/api/users/${id}`, u),
  deleteUser: (id: number) => del<{ ok: boolean }>(`/api/users/${id}`),
  resetUserPassword: (id: number, password: string, revokeKeys = true) =>
    post<{ ok: boolean }>(`/api/users/${id}/password`, { password, revoke_keys: revokeKeys }),
  resetUser2fa: (id: number) =>
    post<{ ok: boolean }>(`/api/users/${id}/2fa/reset`),
  audit: (q: AuditQuery) => get<AuditEntry[]>(`/api/audit${qs({ ...q })}`),
  /** Sayfa numaralı işlem kaydı (offset/limit; toplam ile). */
  auditPage: (q: AuditQuery & { offset: number }) =>
    getPaged<AuditEntry>(`/api/audit${qs({ ...q, offset: String(q.offset) })}`),
  auditFacets: () => get<AuditFacets>("/api/audit/facets"),

  // İki adımlı doğrulama
  twoFactor: () => get<TwoFactorStatus>("/api/auth/2fa"),
  twoFactorSetup: (password: string) =>
    post<TwoFactorSetup>("/api/auth/2fa/setup", { password }),
  twoFactorEnable: (code: string) =>
    post<{ recovery_codes: string[] }>("/api/auth/2fa/enable", { code }),
  twoFactorDisable: (password: string, code: string) =>
    post<{ ok: boolean }>("/api/auth/2fa/disable", { password, code }),
  twoFactorRecovery: (password: string, code: string) =>
    post<{ recovery_codes: string[] }>("/api/auth/2fa/recovery-codes", {
      password,
      code,
    }),

  // API anahtarları
  apiKeys: (all = false) =>
    get<ApiKey[]>(`/api/api-keys${all ? "?all=1" : ""}`),
  createApiKey: (
    name: string,
    role: Role,
    scope: ApiKeyScope,
    expires_at: number,
  ) =>
    post<{ key: ApiKey; secret: string }>("/api/api-keys", {
      name,
      role,
      scope,
      expires_at,
    }),
  revokeApiKey: (id: number) => del<{ ok: boolean }>(`/api/api-keys/${id}`),

  // Durum sayfaları
  pages: () => get<StatusPageListItem[]>("/api/status-pages"),
  page: (id: number) => get<StatusPage>(`/api/status-pages/${id}`),
  createPage: (p: PageInput) => post<StatusPage>("/api/status-pages", p),
  updatePage: (id: number, p: PageInput) =>
    put<StatusPage>(`/api/status-pages/${id}`, p),
  deletePage: (id: number) => del<{ ok: boolean }>(`/api/status-pages/${id}`),
  previewPage: (id: number) =>
    get<PublicPage>(`/api/status-pages/${id}/preview`),
  pagePreviewData: (body: {
    page_id?: number;
    monitor_ids: number[];
    bar_range: BarRange;
    show_targets: boolean;
    show_latency?: boolean;
    incident_days?: number;
    uptime_windows?: UptimeWindow[];
  }) => post<PagePreviewData>("/api/status-pages/preview-data", body),
  uploadLogo: (id: number, file: File) =>
    request<StatusPage>("PUT", `/api/status-pages/${id}/logo`, undefined, {
      type: file.type,
      data: file,
    }),
  deleteLogo: (id: number) => del<StatusPage>(`/api/status-pages/${id}/logo`),
  pageDomainStatus: (pageId: number) =>
    get<PageDomainStatus>(`/api/status-pages/${pageId}/domain`),
  pageSubscribers: (pageId: number) =>
    get<PageSubscribers>(`/api/status-pages/${pageId}/subscribers`),
  importPageSubscribers: (pageId: number, csv: string, mode: 'confirm' | 'consented') =>
    post<PageSubscriberImport>(`/api/status-pages/${pageId}/subscribers/import`, { csv, mode }),
  deletePageSubscriber: (pageId: number, id: number) =>
    del<void>(`/api/status-pages/${pageId}/subscribers/${id}`),
  pageWebhooks: (pageId: number) =>
    get<PageWebhook[]>(`/api/status-pages/${pageId}/webhooks`),
  addPageWebhook: (pageId: number, kind: string, url: string) =>
    post<PageWebhook>(`/api/status-pages/${pageId}/webhooks`, { kind, url }),
  deletePageWebhook: (pageId: number, id: number) =>
    del<void>(`/api/status-pages/${pageId}/webhooks/${id}`),
  /** CSV dışa aktarımı (bağlantı olarak indirilir). */
  pageSubscribersCsvUrl: (pageId: number) =>
    `/api/status-pages/${pageId}/subscribers.csv`,
  announcements: (pageId: number) =>
    get<Announcement[]>(`/api/status-pages/${pageId}/announcements`),
  createAnnouncement: (pageId: number, a: AnnouncementInput) =>
    post<Announcement & { copies?: number }>(
      `/api/status-pages/${pageId}/announcements`,
      a,
    ),
  updateAnnouncement: (id: number, a: AnnouncementInput) =>
    put<Announcement>(`/api/announcements/${id}`, a),
  deleteAnnouncement: (id: number) =>
    del<{ ok: boolean }>(`/api/announcements/${id}`),

  // Herkese açık durum sayfası (oturum gerekmez)
  publicResolve: () => get<{ slug: string | null }>("/api/public/resolve"),
  /** fresh: canlı sinyalden sonra tarayıcı önbelleği (max-age=30) atlanır. */
  publicPage: (slug: string, fresh = false) =>
    get<PublicPage>(
      `/api/public/pages/${encodeURIComponent(slug)}${fresh ? `?t=${Date.now()}` : ""}`,
    ),
  /** Olay geçmişi arşivi (ÜRÜN-93): month YYYY-MM, boşsa bu ay. */
  publicHistory: (slug: string, month = "") =>
    get<PublicHistory>(
      `/api/public/pages/${encodeURIComponent(slug)}/history${month ? `?month=${encodeURIComponent(month)}` : ""}`,
    ),
  publicUnlock: (slug: string, password: string) =>
    post<{ ok: boolean }>(
      `/api/public/pages/${encodeURIComponent(slug)}/unlock`,
      { password },
    ),
  /** Yanıt her durumda aynıdır (202); 429 çok deneme, 400 geçersiz e-posta. */
  publicSubscribe: (slug: string, email: string, lang: Locale, sections?: string[]) =>
    post<{ ok: boolean }>(
      `/api/public/pages/${encodeURIComponent(slug)}/subscribe`,
      { email, lang, sections },
    ),
  publicConfirmSubscription: (token: string) =>
    post<{ ok: boolean; page?: string }>("/api/public/subscriptions/confirm", {
      token,
    }),
  publicUnsubscribe: (token: string) =>
    post<{ ok: boolean }>("/api/public/subscriptions/unsubscribe", { token }),
  // Onaylı abonenin grup seçimi (ÜRÜN-53b); belirteç e-postadaki bağlantıdan.
  publicSubPrefs: (token: string) =>
    post<{ page: string; sections: string[] }>("/api/public/subscriptions/preferences", { token }),
  publicSaveSubPrefs: (token: string, sections: string[]) =>
    put<{ page: string; sections: string[] }>("/api/public/subscriptions/preferences", { token, sections }),

  // Bakım pencereleri
  maintenance: () => get<Maintenance[]>("/api/maintenance"),
  maintenanceItem: (id: number) => get<Maintenance>(`/api/maintenance/${id}`),
  createMaintenance: (m: MaintenanceInput) =>
    post<Maintenance>("/api/maintenance", m),
  updateMaintenance: (id: number, m: MaintenanceInput) =>
    put<Maintenance>(`/api/maintenance/${id}`, m),
  deleteMaintenance: (id: number) =>
    del<{ ok: boolean }>(`/api/maintenance/${id}`),
  pauseMaintenance: (id: number) =>
    post<Maintenance>(`/api/maintenance/${id}/pause`),
  resumeMaintenance: (id: number) =>
    post<Maintenance>(`/api/maintenance/${id}/resume`),
  /** Süren bakımı hemen bitirir; zamanlama açık kalır. */
  endMaintenance: (id: number) =>
    post<Maintenance>(`/api/maintenance/${id}/end`),

  // Etiketler
  tags: () => get<Tag[]>("/api/tags"),
  createTag: (name: string, color: string) =>
    post<Tag>("/api/tags", { name, color }),
  updateTag: (id: number, name: string, color: string) =>
    put<Tag>(`/api/tags/${id}`, { name, color }),
  deleteTag: (id: number) => del<{ ok: boolean }>(`/api/tags/${id}`),
  setMonitorTags: (id: number, tags: { tag_id: number; value: string }[]) =>
    put<MonitorTag[]>(`/api/monitors/${id}/tags`, tags),

  // Kontrol noktaları
  probes: () => get<Probe[]>("/api/probes"),
  mesh: () => get<MeshMatrix>("/api/mesh"),
  createProbe: (name: string) => post<ProbeSetup>("/api/probes", { name }),
  /** Takip edilecek sunucu ekler (kontrol noktalarından ayrı kayıt). */
  createServer: (name: string) => post<ProbeSetup>("/api/servers", { name }),
  // Yalnızca verilen alanlar gönderilir (sunucu bilinmeyen alanı reddeder):
  // metrics, ip_lock ve reset_ip (kilitli IP'yi sıfırla) isteğe bağlıdır.
  updateProbe: (
    id: number,
    name: string,
    active: boolean,
    metrics?: boolean,
    opts?: {
      ipLock?: boolean;
      resetIp?: boolean;
      notifyOffline?: boolean;
      notificationIds?: number[];
      autoUpdate?: boolean | null;
      mesh?: ProbeMeshInput;
      /** OOB ikinci hat; boş IP OOB'yi kaldırır, alan yoksa değişmez. */
      oob?: { oob_ip: string; oob_name: string };
      /** Alan yoksa değişmez, boş metin siler. */
      labels?: ProbeLabels;
    },
  ) => {
    const body: Record<string, unknown> = { name, active, ...opts?.mesh, ...opts?.oob, ...opts?.labels };
    if (metrics !== undefined) body.metrics = metrics;
    if (opts?.ipLock !== undefined) body.ip_lock = opts.ipLock;
    if (opts?.resetIp) body.reset_ip = true;
    if (opts?.notifyOffline !== undefined)
      body.notify_offline = opts.notifyOffline;
    if (opts?.notificationIds !== undefined)
      body.notification_ids = opts.notificationIds;
    // null: genel ayara dön; alan yoksa değişmez.
    if (opts?.autoUpdate !== undefined) body.auto_update = opts.autoUpdate;
    return put<Probe>(`/api/probes/${id}`, body);
  },
  /** Ajanı panelin sürümüne şimdi güncelle (otomatik güncelleme kapalı olsa da). */
  updateAgent: (id: number) => post<Probe>(`/api/probes/${id}/update`),
  /** Verilen türdeki güncellenebilir tüm ajanlar için güncelleme ister. */
  updateAllAgents: (kind: "server" | "location") =>
    post<{ requested: number }>(`/api/probes/update-all?kind=${kind}`),
  deleteProbe: (id: number) => del<{ ok: boolean }>(`/api/probes/${id}`),
  regenerateProbeToken: (id: number) =>
    post<ProbeSetup>(`/api/probes/${id}/token`),
  monitorLocations: (id: number) =>
    get<MonitorLocations>(`/api/monitors/${id}/locations`),
  beats: (id: number, limit = 50) =>
    get<BeatRow[]>(`/api/monitors/${id}/beats${qs({ limit })}`),
  setMonitorLocations: (id: number, l: LocationSetup) =>
    put<MonitorLocations>(`/api/monitors/${id}/locations`, l),

  // Sunucu takibi (sunucular kontrol noktalarından ayrıdır; ekleme createServer ile)
  listServers: () =>
    get<{ servers: ServerView[] | null }>("/api/servers").then(
      (r) => r.servers ?? [],
    ),
  getServer: (id: number) => get<ServerDetail>(`/api/servers/${id}`),
  getServerStats: (id: number, range: StatsRange) =>
    get<StatsSeries>(`/api/servers/${id}/stats?range=${range}`),
  getServerTraffic: (id: number, month: string) =>
    get<ServerTraffic>(`/api/servers/${id}/traffic?month=${encodeURIComponent(month)}`),
  getServerInventory: (id: number) => get<ServerInventory>(`/api/servers/${id}/inventory`),
  getServerSecurity: (id: number) => get<ServerSecurity>(`/api/servers/${id}/security`),
  getServerChecks: (id: number) => get<ServerChecks>(`/api/servers/${id}/checks`),
  getCheckSeries: (id: number, name: string, metric: string, range: string) =>
    get<CheckSeries>(
      `/api/servers/${id}/checks/${encodeURIComponent(name)}/series?metric=${encodeURIComponent(metric)}&range=${range}`,
    ),
  /** Kayıtlı izleyici türleri; experimental = gerçek serviste denenmemiş (SAĞLAM-3). */
  monitorTypes: () => get<{ types: { type: string; experimental: boolean }[]; experimental: string[] }>('/api/monitor-types'),
  getCheckKinds: () => get<{ kinds: CheckKind[] | null }>('/api/check-kinds'),
  putServerCheck: (id: number, name: string, input: CheckInput) =>
    put<unknown>(`/api/servers/${id}/checks/${encodeURIComponent(name)}`, input),
  setInventoryCertIgnored: (id: number, fingerprint: string, ignored: boolean) =>
    put<void>(`/api/servers/${id}/inventory/certs/${encodeURIComponent(fingerprint)}`, { ignored }),
  getServerTimeline: (id: number, q: { before?: number; limit?: number; kinds?: string[] } = {}) => {
    const p = new URLSearchParams();
    if (q.before) p.set("before", String(q.before));
    if (q.limit) p.set("limit", String(q.limit));
    if (q.kinds?.length) p.set("kind", q.kinds.join(","));
    return get<{ events: TimelineEvent[] | null; more: boolean }>(`/api/servers/${id}/timeline?${p}`).then((r) => ({
      events: r.events ?? [],
      more: r.more,
    }));
  },
  getServerEvents: (id: number) =>
    get<{ events: ServerEvent[] | null }>(`/api/servers/${id}/events`).then(
      (r) => r.events ?? [],
    ),
  putServerAlerts: (id: number, alerts: AlertRuleInput[]) =>
    put<{ alerts: AlertRule[] | null }>(`/api/servers/${id}/alerts`, {
      alerts,
    }).then((r) => r.alerts ?? []),
  putServerNotifications: (
    id: number,
    ids: number[],
    bindings?: NotificationBinding[],
  ) =>
    put<{
      notification_ids?: number[] | null;
      notification_bindings?: NotificationBinding[] | null;
    }>(`/api/servers/${id}/notifications`, {
      notification_ids: ids,
      ...(bindings ? { notification_bindings: bindings } : {}),
    }),

  // Yedekle / geri yükle ve içe aktarma (yönetici)
  importBackup: (
    file: File,
    mode: "merge" | "replace",
    dryRun: boolean,
    onProgress?: (l: number, t: number) => void,
    password = "",
  ) =>
    upload<ImportSummary>(
      `/api/import?mode=${mode}${dryRun ? "&dry_run=1" : mode === "replace" ? "&confirm=yes" : ""}`,
      file,
      onProgress,
      password ? { "X-Backup-Password": password } : undefined,
    ),
  /** Seçenekli yedek: dosya adı ve içerik (indirme istemcide yapılır). */
  exportBackup: async (
    opt: ExportOptions,
  ): Promise<{ name: string; blob: Blob }> => {
    const res = await fetch("/api/export", {
      method: "POST",
      credentials: "same-origin",
      headers: {
        "Content-Type": "application/json",
        Accept: "application/json",
        "X-Uptime": "1",
        "X-Uptime-Lang": i18n.locale,
      },
      body: JSON.stringify(opt),
    });
    if (!res.ok) {
      let data: unknown = null;
      try {
        data = await res.json();
      } catch {
        data = null;
      }
      throw failure(
        "/api/export",
        res.status,
        data,
        res.headers.get("Retry-After"),
      );
    }
    const m = /filename="([^"]+)"/.exec(
      res.headers.get("Content-Disposition") ?? "",
    );
    return { name: m?.[1] ?? "uptime-yedek.json", blob: await res.blob() };
  },
  // Oturumlar (Hesabım)
  sessions: () => get<SessionInfo[]>("/api/auth/sessions"),
  revokeSession: (id: string) =>
    del<{ ok: boolean }>(`/api/auth/sessions/${id}`),
  mobileDevices: (all = false) =>
    get<MobileDevice[]>(`/api/mobile/devices${all ? "?all=1" : ""}`),
  setMobileManage: (id: number, on: boolean) =>
    put<MobileDevice>(`/api/mobile/devices/${id}/manage`, { on }),
  revokeMobileDevice: (id: number) =>
    del<{ ok: boolean }>(`/api/mobile/devices/${id}`),
  revokeOtherSessions: () => del<{ revoked: number }>("/api/auth/sessions"),
  importKuma: (
    file: File,
    dryRun: boolean,
    onProgress?: (l: number, t: number) => void,
  ) =>
    upload<ImportSummary>(
      `/api/import/uptime-kuma${dryRun ? "?dry_run=1" : ""}`,
      file,
      onProgress,
    ),
  importCSV: (
    file: File,
    dryRun: boolean,
    onProgress?: (l: number, t: number) => void,
  ) =>
    upload<ImportSummary>(
      `/api/import/csv${dryRun ? "?dry_run=1" : ""}`,
      file,
      onProgress,
    ),
  importUptimeRobot: (apiKey: string, dryRun: boolean) =>
    post<ImportSummary>(
      `/api/import/uptimerobot${dryRun ? "?dry_run=1" : ""}`,
      { api_key: apiKey },
    ),
  importHealthchecks: (apiKey: string, baseUrl: string, dryRun: boolean) =>
    post<ImportSummary>(
      `/api/import/healthchecks${dryRun ? "?dry_run=1" : ""}`,
      { api_key: apiKey, base_url: baseUrl },
    ),
  importBetterStack: (apiKey: string, dryRun: boolean) =>
    post<ImportSummary>(
      `/api/import/betterstack${dryRun ? "?dry_run=1" : ""}`,
      { api_key: apiKey },
    ),
};

/** Hata nesnesinden kullanıcıya gösterilecek mesaj. */
export function errorMessage(e: unknown): string {
  if (e instanceof ApiError) return e.message;
  if (e instanceof Error) return e.message;
  return t("common.errors.unexpected");
}

/** GET /api/mesh: kontrol noktaları arası bağlantı matrisi (yönetici). */
export interface MeshMatrix {
  active: boolean;
  nodes: { id: number; name: string }[];
  /** a < b; ab: a'nın b'yi ölçümü, ba: tersi ("up" | "down" | "unknown"). */
  pairs: { a: number; b: number; state: string; ab: string; ba: string }[];
  findings: string[];
  /** Yönlü bağlantılar (çift başına iki); ölçüm ayrıntısı yalnız noktalar arası (eski sunucuda yok). */
  links?: MeshLink[];
}

export interface MeshLink {
  src: number;
  dst: number;
  state: string;
  rtt_ms?: number;
  loss_streak?: number;
  /** unix sn; 0: hiç */
  last_ok_at?: number;
}

export interface ServerSuggestion {
  host: string;
  matches: { server_id: number; name: string; match: "ip" | "hostname" | "name" | "dns"; value: string }[];
}

// ---- Lisans (docs/LISANS-TASARIM.md "API") ----

/** Lisansın geldiği yer: yok | deneme (ilk 30 gün) | lisans. */
export type LicenseSource = "yok" | "deneme" | "lisans";

export type LicenseKind = "" | "abonelik" | "omur_cevrimici" | "omur_cevrimdisi";

/** Kapalı/kısıtlı olma nedeni (lisans.Degerlendir). */
export type LicenseReason =
  | ""
  | "saat_geri"
  | "pro_degil"
  | "deneme_bitti"
  | "cihaz_yok"
  | "cihaz"
  | "guncelleme_bitis"
  | "kira_yok"
  | "kira_uyusmaz"
  | "kira_bitti"
  | "suresi_doldu";

/** Şerit uyarısı (öncelik sunucuda seçilir). */
export type LicenseWarning =
  | ""
  | "saat_geri"
  | "suresi_doldu"
  | "kira_bitti"
  | "sunucu_ulasilamiyor"
  | "bitis_1"
  | "bitis_7"
  | "bitis_14"
  | "deneme";

/** Zaman alanları RFC3339 metni ("" = yok); sayı gelirse Unix saniyesi sayılır. */
export type LicenseTime = string | number | null;

/** GET /api/license (her oturum). */
export interface LicenseState {
  pro_derleme: boolean;
  etkin: boolean;
  kaynak: LicenseSource;
  neden: LicenseReason | string;
  /** Açık özellik bayrakları; ["*"] = hepsi. */
  ozellikler: string[] | null;
  tur: LicenseKind | string;
  bitis: LicenseTime;
  kalan_gun: number | null;
  uyari: LicenseWarning | string;
}

/** GET /api/license/detail (yönetici). */
export interface LicenseDetail extends LicenseState {
  panel_id: string;
  cihaz_id: string;
  cihaz_hata: string;
  musteri: string;
  lisans_kimlik: string;
  kira_bitis: LicenseTime;
  cevrimdisi: boolean;
  son_basari: LicenseTime;
  son_deneme: LicenseTime;
  son_hata: string;
  deneme_bitis: LicenseTime;
  derleme: string;
  sunucu_adresi: string;
  gonderilen_veri: string[] | null;
}

/**
 * Lisans uçları. Hata kodları ApiError.code içinde: PUT 400 lisans_gecersiz|cihaz_yok|cihaz,
 * 409 sunucu kodu (iptal|bilinmeyen|cihaz|panel_sinir|tasima_sinir), 502 sunucu_ulasilamiyor.
 */
export const licenseApi = {
  getLicense: () => get<LicenseState>("/api/license"),
  getLicenseDetail: () => get<LicenseDetail>("/api/license/detail"),
  putLicense: (anahtar: string, kira?: string) =>
    put<LicenseDetail>("/api/license", kira ? { anahtar, kira } : { anahtar }),
  postLicenseLease: (kira: string) =>
    post<LicenseDetail>("/api/license/lease", { kira }),
  refreshLicense: () => post<LicenseDetail>("/api/license/refresh", {}),
  deleteLicense: () => del<LicenseDetail>("/api/license"),
};

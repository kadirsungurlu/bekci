// Package notify bildirim kanallarını içerir. Her servis Provider arayüzünü
// uygular ve init() içinde Register ile kendini kaydeder.
package kanal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/kadirsungurlu/bekci/internal/netguard"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/brand"
	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/mesh"
)

// Olay türleri.
const (
	KindDown     = "down"
	KindUp       = "up"
	KindReminder = "reminder"
	KindCert     = "cert"
	KindDomain   = "domain" // alan adı bitiş uyarısı (RDAP)
	// Sayfa içeriği değişti (ÜRÜN-26): ContentOld/ContentNew kısa özetler.
	KindContentChange = "content_change"
	KindTest          = "test"
	// KindRateLimit kanal hız sınırına ulaşıldı uyarısı (ÜRÜN-88): olaya bağlı
	// değildir, kural hattından geçmez; Message bastırma ayrıntısını taşır.
	KindRateLimit = "rate_limit"

	// Sunucu takibi: eşik uyarısı başladı / bitti (ProbeID dolu, MonitorID 0).
	// Konum kesintisi (çok konumlu monitör çalışırken bir konum düştü / düzeldi);
	// yalnızca monitörde "konum kesintisinde bildir" açıksa.
	KindLocationDown = "location_down"
	KindLocationUp   = "location_up"

	KindServerAlert    = "server_alert"
	KindServerResolved = "server_resolved"

	// Yavaş yanıt: son Checks kontrolün ortalaması (Value, ms) Threshold'u (ms)
	// aştı / normale döndü. Uptime etkilenmez; monitörün kanallarına gider.
	KindSlow         = "slow"
	KindSlowResolved = "slow_resolved"

	// Kontrol noktası çevrimdışı kaldı / tekrar çevrimiçi (ProbeID kontrol
	// noktasının kimliği, Metric "offline", LastSeen son isteğin zamanı).
	KindProbeOffline = "probe_offline"
	KindProbeOnline  = "probe_online"

	// Kontrol noktaları arası bağlantı sorunu (Mesh: tüm bağlantılar + yorum)
	// / tüm bağlantılar düzeldi. Kanallar: yorumda geçen ve "çevrimdışında
	// bildir" açık kontrol noktalarının kanalları (MeshProbes).
	// Ajanın OOB ikinci hattına geçişi ve ana hatta dönüşü (engine/uplink.go).
	KindUplinkFailover = "probe_uplink_failover"
	KindUplinkRestored = "probe_uplink_restored"

	KindMesh         = "mesh"
	KindMeshResolved = "mesh_resolved"

	// Sunucu yeniden başlatıldı (ajanın bildirdiği açılış zamanı değişti;
	// BootTime yeni açılış). Olaya bağlı değildir; yalnızca "reboot" kuralı
	// açık sunucularda gider.
	KindServerReboot = "server_reboot"

	// Olay bir kullanıcı tarafından onaylandı (AckedBy, AckNote). Olayın
	// kanallarına gider ama yalnızca bu türü AÇIKÇA seçen kanallara
	// (OptInEvents): süzgeçsiz eski kanallar onay mesajı almaz.
	KindAcked = "acked"

	// KindIncoming / KindIncomingResolved gelen uyarı (ÜRÜN-19, Alertmanager/
	// Grafana webhook): parmak izi başına olay. Şiddet down_severities dışındaysa
	// Level = warning (sessiz saatlerin "yalnızca kritik" kipinde geçmez).
	KindIncoming         = "incoming"
	KindIncomingResolved = "incoming_resolved"
)

// Uyarı seviyeleri (sunucu kuralları; boş = kritik).
const (
	LevelWarning  = "warning"
	LevelCritical = "critical"
)

// Event gönderilecek bildirimin içeriği.
type Event struct {
	Kind        string
	MonitorID   int64
	MonitorName string
	MonitorType string
	Target      string
	Message     string        // hata nedeni / son kontrol mesajı
	Time        time.Time     // olay zamanı
	Downtime    time.Duration // up ve reminder için kesinti süresi
	CertDays    int           // cert: kalan gün
	CertExpires time.Time     // cert: bitiş tarihi
	CertIssuer  string
	// domain: alan adı, kalan gün, bitiş ve kayıt operatörü. DomainCritical
	// kritik eşiği (kalan gün DomainCritical ve altındaysa kritik, üstü uyarı).
	Domain          string
	DomainDays      int
	DomainExpires   time.Time
	DomainRegistrar string
	DomainCritical  int
	// content_change: eski ve yeni içeriğin kısa özeti.
	// CertChanged KindContentChange olayı sertifika değişikliğidir (ÜRÜN-133):
	// ContentOld/ContentNew sertifika özetleri.
	CertChanged bool `json:",omitempty"`
	ContentOld  string
	ContentNew  string
	URL         string // monitörün arayüzdeki adresi (varsa)
	// Note monitörün açıklaması, Runbook çözüm adımlarının adresi (ÜRÜN-58):
	// kesinti, hatırlatma ve konum kesintisi bildiriminin gövdesine yazılır.
	Note    string
	Runbook string

	// IncidentID doluysa her kanalın gönderim sonucu olayın işlem geçmişine
	// yazılır (docs/PLAN.md §13): monitör olayları (down/up/reminder) ve sunucu
	// olayları (server_alert/server_resolved).
	// IncidentURL olay sayfasının adresi; varsa "Detay" bağlantısı odur.
	IncidentID  int64
	IncidentURL string

	// Sunucu uyarıları: ProbeID doluysa olay bir sunucuya (ajana) aittir;
	// MonitorName sunucunun adı, Target host adıdır. Metric: cpu, mem, swap,
	// disk, load, temp, net, offline. Value ortalama değer (offline: veri gelmeyen
	// dakika), Threshold eşik, Minutes ortalama penceresi.
	ProbeID   int64
	Metric    string
	Value     float64
	Threshold float64
	Minutes   int
	Mount     string // disk uyarısında bölüm (ör. "/home")
	Checks    int    // yavaş yanıt: ortalama penceresi (kontrol sayısı)

	// LastSeen çevrimdışı uyarısında son verinin zamanı; GoneMinutes değeri
	// artık gelmeyen metrikte kaç dakikadır gelmediği. "Ayrıntı" satırı
	// bunlardan bildirim dilinde üretilir (ikisi de boşsa Message).
	LastSeen    time.Time
	GoneMinutes int

	// Level sunucu uyarısının seviyesi (warning | critical; boş = kritik);
	// PeakLevel düzelme bildiriminde olay boyunca ulaşılan en yüksek seviye;
	// Downgraded kritikten uyarıya iniş bildirimi. BootTime yeniden başlatma
	// bildiriminde yeni açılış zamanı.
	Level     string
	PeakLevel string
	// AlertTitle / AlertFP / Severity gelen uyarının başlığı, parmak izi ve
	// kaynaktaki şiddeti (yalnız incoming türlerinde).
	AlertTitle string
	AlertFP    string
	Severity   string
	// Channels nil değilse olay monitörün kanalları yerine yalnız bu
	// kanallara gider (gelen uyarı eşleme kuralı, D12; boş = yalnız
	// sorun bildirimini almış kanallar).
	Channels   []int64
	Downgraded bool
	BootTime   time.Time

	// Sample örnek bildirim (gerçek bir olay değil); metne not düşülür.
	Sample bool

	// Locations çok konumlu monitörde çalışmayan / sonuç gelmeyen konumlar:
	// doluysa "Neden" yerine her konum ayrı satırda yazılır.
	Locations []LocationNote
	// MeshLost kontrol noktalarına ulaşılamıyordu; karar yalnız ana sunucunun
	// (LocalName) sonucuna dayanıyor: gövdenin başına not düşülür.
	MeshLost bool
	// Mesh mesh ve mesh_resolved bildiriminin raporu (bağlantılar, yorum, mesaj sahibi).
	Mesh *mesh.Report
	// Image yalnız mesh bildiriminde: topoloji şemasının PNG'si (motor olay
	// başına bir kez çizer; boşsa yalnız metin). Kuyruğa yazılmaz: ertelenen
	// bildirim yalnız metinle gider.
	Image []byte `json:"-"`
	// UplinkName OOB hat geçişi bildiriminde ikinci hattın adı (vars. "OOB").
	UplinkName string
	// MeshProbes mesh bildiriminin kanallarının alınacağı kontrol noktaları.
	MeshProbes []int64
	// MeshFallback Main'in görmediği, yalnız ajanın yedek kanaldan bildirdiği
	// kesintinin "düzeldi" bildirimi: kanallar MeshProbes yerine yedek kanallar
	// (alarmı alanlar).
	MeshFallback bool `json:",omitempty"`
	LocalName    string

	// Lang bildirim metninin dili (tr/en). Boşsa Dispatcher ayarlardaki
	// bildirim dilini (AppSettings.NotifyLang) doldurur; yine boşsa tr.
	Lang string

	// Onay bildirimi (KindAcked): onaylayan kullanıcı ve notu.
	AckedBy string
	AckNote string

	// AckURL e-postadaki tek kullanımlık onay/ertele sayfası (ÜRÜN-67). Yalnız
	// ack_links açık e-posta kanalına giden açık olay bildiriminde dispatcher
	// doldurur; diğer kanallar görmez.
	AckURL string `json:"-"`

	// Kural hattı (dispatcher): Escalated eskalasyon bildirimi (olay kanala
	// bağlı olmasa da N dakikadır sürdüğü için gidiyor); Delayed gecikme
	// kuralıyla ya da sessiz saatlerin bitiminde gönderilen ertelenmiş
	// bildirim (DeferReason: "delay" | "quiet"); Elapsed o ana kadar geçen süre.
	Escalated   bool
	Delayed     bool
	DeferReason string
	Elapsed     time.Duration

	// Group toplu kesinti özeti (ÜRÜN-46): > 1 ise bildirim bu kadar
	// monitörün kesinti/düzelme bildirimini tek iletide toplar; Message her
	// monitör için bir satırdır, başlık sayıyı söyler.
	Group int `json:",omitempty"`
}

// Kinds tüm bildirim türleri (kanal süzgeci için; test hariç).
var Kinds = []string{
	KindDown, KindUp, KindReminder, KindCert, KindLocationDown, KindLocationUp,
	KindSlow, KindSlowResolved, KindServerAlert, KindServerResolved, KindProbeOffline, KindProbeOnline,
	KindServerReboot, KindDomain, KindAcked, KindMesh, KindMeshResolved, KindUplinkFailover, KindUplinkRestored,
	KindIncoming, KindIncomingResolved, KindContentChange,
}

// DefaultKinds süzgeçsiz (events boş) kanalın aldığı türler: Kinds eksi
// yalnızca açıkça seçilince giden türler (OptInEvents).
func DefaultKinds() []string {
	out := make([]string, 0, len(Kinds))
	for _, k := range Kinds {
		if !OptInEvents[k] {
			out = append(out, k)
		}
	}
	return out
}

// DomainIsCritical alan adı uyarısı kritik mü (kalan gün kritik eşiğin altında ya da süresi dolmuş)?
func (e Event) DomainIsCritical() bool { return e.DomainDays <= e.DomainCritical }

// IsWarning sunucu uyarısı uyarı seviyesinde mi?
func (e Event) IsWarning() bool { return e.Level == LevelWarning }

// ValidKind tür bilinen bir bildirim türü mü (test hariç)?
func ValidKind(k string) bool { return slices.Contains(Kinds, k) }

// ProblemOf düzelme ve hatırlatma türlerinin eşlendiği sorun türü ("" = yok):
// up → down, server_resolved → server_alert, probe_online → probe_offline,
// location_up → location_down, slow_resolved → slow, reminder → down.
func ProblemOf(kind string) string {
	switch kind {
	case KindUp, KindReminder:
		return KindDown
	case KindServerResolved:
		return KindServerAlert
	case KindProbeOnline:
		return KindProbeOffline
	case KindMeshResolved:
		return KindMesh
	case KindLocationUp:
		return KindLocationDown
	case KindSlowResolved:
		return KindSlow
	case KindIncomingResolved:
		return KindIncoming
	}
	return ""
}

// IsProblemStart olaya bağlı bir sorunun başlangıç bildirimi mi (gecikme
// kuralı ve sessiz saat ertelemesi bunlara uygulanır; hatırlatma değildir).
func IsProblemStart(kind string) bool {
	return kind == KindDown || kind == KindServerAlert || kind == KindProbeOffline || kind == KindLocationDown || kind == KindSlow ||
		kind == KindMesh || kind == KindIncoming
}

// IsCritical sessiz saatlerin "yalnızca kritik" kipinde geçen kritik türler.
func IsCritical(kind string) bool {
	return kind == KindDown || kind == KindServerAlert || kind == KindProbeOffline || kind == KindMesh || kind == KindIncoming
}

// MetricName sunucu metriğinin bildirimlerdeki adı ("Yük" / "Load").
func MetricName(lang, metric string) string {
	if k := "metric." + metric; i18n.Has(k) {
		return i18n.T(lang, k)
	}
	return metric
}

// FormatMetric sunucu metriğinin değerini birimiyle yazar: tr "%94", "1,25",
// "72 °C"; en "94%", "1.25", "72 °C".
func FormatMetric(lang, metric string, v float64) string { return i18n.MetricValue(lang, metric, v) }

// serverTitle sunucu uyarısının başlığı.
func (e Event) serverTitle() string {
	l := e.Lang
	name := MetricName(l, e.Metric)
	switch {
	case e.Metric == "offline" && e.Kind == KindServerAlert:
		return i18n.T(l, "notify.server.offline", e.MonitorName)
	case e.Metric == "offline":
		return i18n.T(l, "notify.server.online", e.MonitorName)
	case e.Metric == "container" && e.Kind == KindServerAlert:
		return i18n.T(l, "notify.server.container_down", e.MonitorName, e.Mount)
	case e.Metric == "container":
		return i18n.T(l, "notify.server.container_up", e.MonitorName, e.Mount)
	case e.Kind == KindServerReboot:
		return i18n.T(l, "notify.server.reboot", e.MonitorName)
	case e.Metric == "disk_forecast" && e.Kind == KindServerAlert:
		return i18n.T(l, "notify.server.disk_forecast", e.MonitorName, e.Mount, FormatMetric(l, e.Metric, e.Value))
	case e.Metric == "disk_forecast":
		return i18n.T(l, "notify.server.disk_forecast_ok", e.MonitorName, e.Mount, FormatMetric(l, e.Metric, e.Value))
	case e.Metric == "check" && e.Kind == KindServerAlert && !strings.Contains(e.Mount, "/"):
		return i18n.T(l, "notify.server.check", e.MonitorName, e.Mount, i18n.CheckStatus(l, e.Value))
	case e.Metric == "check" && e.Kind == KindServerAlert:
		return i18n.T(l, "notify.server.check_metric", e.MonitorName, e.Mount, FormatMetric(l, e.Metric, e.Value))
	case e.Metric == "check":
		return i18n.T(l, "notify.server.check_ok", e.MonitorName, e.Mount)
	case e.Metric == "sec_updates_age" && e.Kind == KindServerAlert:
		return i18n.T(l, "notify.server.sec_updates_age", e.MonitorName, FormatMetric(l, e.Metric, e.Value), e.Mount)
	case e.Metric == "sec_updates_age":
		return i18n.T(l, "notify.server.sec_updates_age_ok", e.MonitorName)
	case e.Metric == "auth_failed" && e.Kind == KindServerAlert:
		return i18n.T(l, "notify.server.auth_failed", e.MonitorName, FormatMetric(l, e.Metric, e.Value), e.Minutes)
	case e.Metric == "wu_failed" && e.Kind == KindServerAlert:
		return i18n.T(l, "notify.server.wu_failed", e.MonitorName, e.Mount)
	case (e.Metric == "reboot_required" || e.Metric == "av_signature_age") && e.Kind == KindServerAlert:
		return i18n.T(l, "notify.server."+e.Metric, e.MonitorName, FormatMetric(l, e.Metric, e.Value))
	case (e.Metric == "av_off" || e.Metric == "firewall_off") && e.Kind == KindServerAlert:
		return i18n.T(l, "notify.server."+e.Metric, e.MonitorName)
	case e.Metric == "reboot_required" || e.Metric == "auth_failed" || e.Metric == "av_signature_age" ||
		e.Metric == "av_off" || e.Metric == "firewall_off" || e.Metric == "wu_failed":
		return i18n.T(l, "notify.server."+e.Metric+"_ok", e.MonitorName)
	case e.Metric == "disk_fast" && e.Kind == KindServerAlert:
		return i18n.T(l, "notify.server.disk_fast", e.MonitorName, e.Mount, e.Minutes, FormatMetric(l, e.Metric, e.Value))
	case e.Metric == "disk_fast":
		return i18n.T(l, "notify.server.disk_fast_ok", e.MonitorName, e.Mount)
	case e.Metric == "cert" && e.Kind == KindServerAlert && e.Value < 0:
		return i18n.T(l, "notify.server.cert_expired", e.MonitorName, e.Mount)
	case e.Metric == "cert" && e.Kind == KindServerAlert:
		return i18n.T(l, "notify.server.cert_expiring", e.MonitorName, e.Mount, int(e.Value))
	case e.Metric == "cert":
		return i18n.T(l, "notify.server.cert_renewed", e.MonitorName, e.Mount)
	case e.Kind == KindServerAlert:
		detail := i18n.T(l, "notify.server.avg")
		if e.Metric == "load" {
			detail = i18n.T(l, "notify.server.avg_per_core")
		}
		if e.Mount != "" {
			name += " (" + e.Mount + ")"
		}
		key := "notify.server.alert"
		switch {
		case e.Downgraded:
			key = "notify.server.downgraded"
		case e.IsWarning():
			key = "notify.server.warning"
		}
		return i18n.T(l, key, e.MonitorName, name,
			FormatMetric(l, e.Metric, e.Value), e.Minutes, detail, FormatMetric(l, e.Metric, e.Threshold))
	}
	if e.Mount != "" {
		name += " (" + e.Mount + ")"
	}
	return i18n.T(l, "notify.server.resolved", e.MonitorName, name)
}

// Title kısa başlık (e-posta konusu, push başlığı).
func (e Event) Title() string {
	if title, ok := extTitles[e.Kind]; ok {
		return title(e)
	}
	l := e.Lang
	if e.Group > 1 && (e.Kind == KindDown || e.Kind == KindUp) {
		return i18n.T(l, "notify."+e.Kind+".group", e.Group)
	}
	switch e.Kind {
	case KindDown:
		return i18n.T(l, "notify.down.title", e.MonitorName)
	case KindUp:
		return i18n.T(l, "notify.up.title", e.MonitorName)
	case KindReminder:
		return i18n.T(l, "notify.reminder.title", e.MonitorName)
	case KindCert:
		if e.CertDays <= 0 {
			return i18n.T(l, "notify.cert.expired", e.MonitorName)
		}
		return i18n.TN(l, "notify.cert.expiring", e.CertDays, e.MonitorName, e.CertDays)
	case KindDomain:
		switch {
		case e.DomainDays <= 0:
			return i18n.T(l, "notify.domain.expired", e.MonitorName, e.Domain)
		case e.DomainIsCritical():
			return i18n.TN(l, "notify.domain.critical", e.DomainDays, e.MonitorName, e.Domain, e.DomainDays)
		}
		return i18n.TN(l, "notify.domain.expiring", e.DomainDays, e.MonitorName, e.Domain, e.DomainDays)
	case KindContentChange:
		if e.CertChanged {
			return i18n.T(l, "notify.content_change.cert_title", e.MonitorName)
		}
		if e.MonitorType == "dns" {
			return i18n.T(l, "notify.content_change.dns_title", e.MonitorName)
		}
		if e.MonitorType == "ct" {
			return i18n.T(l, "notify.content_change.ct_title", e.MonitorName)
		}
		return i18n.T(l, "notify.content_change.title", e.MonitorName)
	case KindTest:
		return i18n.T(l, "notify.test.title")
	case KindRateLimit:
		return i18n.T(l, "notify.rate_limit.title")
	case KindLocationDown:
		return i18n.T(l, "notify.location_down.title", e.MonitorName)
	case KindLocationUp:
		return i18n.T(l, "notify.location_up.title", e.MonitorName)
	case KindServerAlert, KindServerResolved, KindServerReboot:
		return e.serverTitle()
	case KindSlow:
		return i18n.T(l, "notify.slow.title", e.MonitorName)
	case KindSlowResolved:
		return i18n.T(l, "notify.slow_resolved.title", e.MonitorName)
	case KindIncoming:
		return i18n.T(l, "notify.incoming.title", e.MonitorName, e.AlertTitle)
	case KindIncomingResolved:
		return i18n.T(l, "notify.incoming_resolved.title", e.MonitorName, e.AlertTitle)
	case KindProbeOffline:
		return i18n.T(l, "notify.probe.offline", e.MonitorName)
	case KindProbeOnline:
		return i18n.T(l, "notify.probe.online", e.MonitorName)
	case KindUplinkFailover:
		return i18n.T(l, "notify.uplink.failover", e.MonitorName, e.UplinkName)
	case KindUplinkRestored:
		return i18n.T(l, "notify.uplink.restored", e.MonitorName)
	case KindMesh:
		return i18n.T(l, "mesh.title")
	case KindMeshResolved:
		return i18n.T(l, "mesh.title.resolved")
	case KindAcked:
		return i18n.T(l, "notify.acked.title", e.MonitorName, e.AckedBy)
	}
	return e.MonitorName
}

// LocationNote bildirimde bir konumun satırı. NoData: konumdan sonuç gelmiyor;
// OK: konum çalışıyor ("Başarılı"); ikisi de değilse "Başarısız".
type LocationNote struct {
	Name    string `json:"name"`
	Message string `json:"message,omitempty"`
	NoData  bool   `json:"no_data,omitempty"`
	OK      bool   `json:"ok,omitempty"`
}

// Text başlık dahil tam düz metin (başlığı ayrı alanda gitmeyen kanallar).
func (e Event) Text() string { return e.Title() + "\n" + e.Body() }

// Row bildirim gövdesinin bir satırı: etiket ve değer; Locations doluysa
// değer yerine her konum ayrı satırda yazılır.
type Row struct {
	Key       string // notify.field.* anahtarı (link, time… kanal biçimi için)
	Label     string
	Value     string
	Locations []LocRow
}

// LocRow konum satırı (bildirim dilinde). NoData: sonuç gelmiyor; OK: çalışıyor.
type LocRow struct {
	Name, Message string
	NoData, OK    bool
}

// Notes test/örnek bildirim açıklamaları (gövdenin başında).
func (e Event) Notes() []string {
	var out []string
	if e.Kind == KindTest {
		out = append(out, i18n.T(e.Lang, "notify.test.body", brand.Name))
	}
	if e.Sample {
		out = append(out, i18n.T(e.Lang, "notify.sample.note"))
	}
	if e.MeshLost {
		out = append(out, i18n.T(e.Lang, "notify.mesh_lost.note", i18n.Message(e.Lang, e.LocalName)))
	}
	switch {
	case e.Escalated:
		out = append(out, i18n.T(e.Lang, "notify.escalation.note", i18n.Duration(e.Lang, e.Elapsed)))
	case e.Delayed && e.DeferReason == "quiet":
		out = append(out, i18n.T(e.Lang, "notify.quiet.note"))
	case e.Delayed && e.Elapsed > 0:
		out = append(out, i18n.T(e.Lang, "notify.delayed.note", i18n.Duration(e.Lang, e.Elapsed)))
	case e.Delayed:
		out = append(out, i18n.T(e.Lang, "notify.delayed.note_plain"))
	}
	return out
}

// Rows gövde satırları (düz metin ve e-posta HTML'i aynı satırlardan üretilir).
func (e Event) Rows() []Row {
	l := e.Lang
	var rows []Row
	add := func(key, v string) {
		if v != "" {
			rows = append(rows, Row{Key: key, Label: i18n.T(l, "notify.field."+key), Value: v})
		}
	}
	switch {
	case e.Kind == KindProbeOffline || e.Kind == KindProbeOnline || ((e.Kind == KindUplinkFailover || e.Kind == KindUplinkRestored) && e.MonitorType == "probe"):
		add("probe", e.Target)
	case e.ProbeID != 0:
		add("server", e.Target)
	default:
		add("target", e.Target)
	}
	locations := func(key string) {
		r := Row{Key: key, Label: i18n.T(l, "notify.field."+key)}
		for _, n := range e.Locations {
			// Satır: "<konum>: Başarılı" / "<konum>: Başarısız (hata)".
			lr := LocRow{Name: i18n.Message(l, n.Name), NoData: n.NoData, OK: n.OK}
			switch {
			case n.NoData:
				lr.Message = i18n.T(l, "notify.loc.no_data")
			case n.OK:
				lr.Message = i18n.T(l, "notify.loc.ok")
			case n.Message != "":
				lr.Message = i18n.T(l, "notify.loc.failed_msg", i18n.Message(l, n.Message))
			default:
				lr.Message = i18n.T(l, "notify.loc.failed")
			}
			r.Locations = append(r.Locations, lr)
		}
		rows = append(rows, r)
	}
	reason := func() {
		if len(e.Locations) == 0 {
			add("reason", e.LocalMessage())
			return
		}
		locations("locations")
	}
	switch e.Kind {
	case KindDown, KindLocationDown:
		reason()
	case KindUp, KindLocationUp:
		add("downtime", i18n.Duration(l, e.Downtime))
		if len(e.Locations) > 0 {
			// Monitör düzeldi ama bazı konumlar hâlâ çalışmıyor (konum
			// kesintisi sürüyor; ayrıca uyarı gönderilmez).
			locations("still_down")
		}
	case KindReminder:
		add("downtime", i18n.Duration(l, e.Downtime))
		reason()
	case KindCert:
		add("expires", i18n.DateTimeMin(l, e.CertExpires.Local()))
		add("issuer", e.CertIssuer)
	case KindContentChange:
		if e.CertChanged {
			add("cert_old", e.ContentOld)
			add("cert_new", e.ContentNew)
			break
		}
		add("content_old", e.ContentOld)
		add("content_new", e.ContentNew)
	case KindDomain:
		add("domain", e.Domain)
		add("expires", i18n.DateTimeMin(l, e.DomainExpires.Local()))
		add("registrar", e.DomainRegistrar)
	case KindServerAlert, KindServerResolved:
		if e.Metric == "container" {
			add("container", e.Mount)
			if e.Kind == KindServerAlert {
				add("info", e.LocalMessage())
			}
			break
		}
		if e.Metric == "cert" {
			add("certificate", e.Mount)
			if e.Level != "" {
				add("level", i18n.T(l, "notify.level."+e.Level))
			}
			break
		}
		if e.Metric != "offline" && e.Kind == KindServerResolved {
			add("last_avg", FormatMetric(l, e.Metric, e.Value))
		}
		if e.Level != "" && e.Metric != "offline" {
			add("level", i18n.T(l, "notify.level."+e.Level))
		}
		add("info", e.info())
	case KindServerReboot:
		if !e.BootTime.IsZero() {
			add("boot_time", i18n.DateTime(l, e.BootTime.Local()))
		}
	case KindProbeOffline:
		add("info", e.info())
	case KindProbeOnline:
		add("downtime", i18n.Duration(l, e.Downtime))
	case KindUplinkFailover:
		add("uplink", e.UplinkName)
	case KindUplinkRestored:
		if e.Downtime > 0 {
			add("uplink_time", i18n.Duration(l, e.Downtime))
		}
	case KindMesh, KindMeshResolved:
		if e.Kind == KindMeshResolved {
			add("downtime", i18n.Duration(l, e.Downtime))
		}
		rows = append(rows, e.meshRows()...)
	case KindSlow:
		add("avg_response", i18n.T(l, "notify.slow.window", int(e.Value), e.Checks))
		add("threshold", fmt.Sprintf("%d ms", int(e.Threshold)))
	case KindSlowResolved:
		// Yavaşlık kesinti değildir: etiket "Süre".
		add("duration", i18n.Duration(l, e.Downtime))
		add("avg_response", i18n.T(l, "notify.slow.window", int(e.Value), e.Checks))
	case KindIncoming:
		add("severity", e.Severity)
		add("description", e.Message)
	case KindIncomingResolved:
		add("severity", e.Severity)
		add("downtime", i18n.Duration(l, e.Downtime))
	case KindAcked:
		add("acked_by", e.AckedBy)
		add("note", e.AckNote)
		add("downtime", i18n.Duration(l, e.Downtime))
	}
	switch e.Kind {
	case KindDown, KindReminder, KindLocationDown, KindIncoming:
		add("monitor_note", e.Note)
		add("runbook", e.Runbook)
	}
	add("time", i18n.DateTime(l, e.Time.Local()))
	add("link", e.DetailURL())
	return rows
}

// Body başlıksız gövde: başlığı ayrı gönderen kanallar (ntfy, Gotify,
// Pushover, e-posta konusu…) başlığı gövdede tekrarlamasın.
func (e Event) Body() string {
	var lines []string
	lines = append(lines, e.Notes()...)
	for _, r := range e.Rows() {
		if r.Locations == nil {
			lines = append(lines, r.Label+": "+r.Value)
			continue
		}
		lines = append(lines, r.Label+":")
		for _, lr := range r.Locations {
			if lr.Message == "" {
				lines = append(lines, "• "+lr.Name)
				continue
			}
			lines = append(lines, "• "+lr.Name+": "+lr.Message)
		}
	}
	return strings.Join(lines, "\n")
}

// info sunucu uyarısının "Ayrıntı" satırı: yapılandırılmış alanlardan (dile
// göre) üretilir, yoksa Message.
func (e Event) info() string {
	switch {
	case !e.LastSeen.IsZero():
		return i18n.T(e.Lang, "notify.server.last_data", i18n.DateTime(e.Lang, e.LastSeen.Local()))
	case e.GoneMinutes > 0:
		return i18n.T(e.Lang, "notify.server.value_gone", e.GoneMinutes)
	}
	return e.LocalMessage()
}

// DetailURL bildirimdeki "Detay" bağlantısı: olay sayfası, yoksa monitör sayfası.
func (e Event) DetailURL() string {
	if e.IncidentURL != "" {
		return e.IncidentURL
	}
	return e.URL
}

// IsProblem olayın kötü haber olup olmadığı (öncelik/renk seçimi için).
func (e Event) IsProblem() bool {
	return e.Kind == KindDown || e.Kind == KindReminder || e.Kind == KindCert || e.Kind == KindServerAlert || e.Kind == KindLocationDown ||
		e.Kind == KindProbeOffline || e.Kind == KindSlow || e.Kind == KindServerReboot || e.Kind == KindDomain || e.Kind == KindMesh ||
		e.Kind == KindUplinkFailover || e.Kind == KindIncoming || e.Kind == KindContentChange
}

// IsRecovery sorunun bittiğini bildiren olay mı (monitör tekrar çalışıyor,
// sunucu uyarısı bitti). Olay kapatan servisler (PagerDuty, Opsgenie) için.
func (e Event) IsRecovery() bool {
	return e.Kind == KindUp || e.Kind == KindServerResolved || e.Kind == KindLocationUp || e.Kind == KindProbeOnline || e.Kind == KindSlowResolved ||
		e.Kind == KindMeshResolved || e.Kind == KindUplinkRestored || e.Kind == KindIncomingResolved
}

// AlertKey olayın dış servislerdeki kimliği: aynı sorunun başlangıç ve bitiş
// olayları aynı anahtarı taşır (PagerDuty dedup_key, Opsgenie alias).
// Örnek ve test bildirimleri ayrı bir ad alanı kullanır: gerçek monitör/sunucu
// kimliğini taşısalar bile gerçek olayları açıp kapatamazlar.
func (e Event) AlertKey() string {
	if e.Kind == KindTest {
		return "uptime-test"
	}
	if e.Kind == KindRateLimit {
		return "uptime-rate-limit"
	}
	prefix := "uptime-"
	if e.Sample {
		prefix = "uptime-sample-"
	}
	switch {
	case e.Kind == KindMesh || e.Kind == KindMeshResolved:
		return prefix + "mesh"
	case e.Kind == KindProbeOffline || e.Kind == KindProbeOnline:
		return fmt.Sprintf("%sprobe-%d-offline", prefix, e.ProbeID)
	case e.Kind == KindUplinkFailover || e.Kind == KindUplinkRestored:
		return fmt.Sprintf("%sprobe-%d-uplink", prefix, e.ProbeID)
	case e.Kind == KindServerReboot:
		return fmt.Sprintf("%sserver-%d-reboot-%d", prefix, e.ProbeID, e.BootTime.Unix())
	case extTitles[e.Kind] != nil:
		return fmt.Sprintf("%s%s-%s-%d", prefix, e.Kind, e.Mount, e.Time.UnixNano())
	case e.ProbeID != 0 && e.Metric == "container":
		return fmt.Sprintf("%sserver-%d-container-%s", prefix, e.ProbeID, e.Mount)
	case e.ProbeID != 0:
		return fmt.Sprintf("%sserver-%d-%s", prefix, e.ProbeID, e.Metric)
	case e.Kind == KindCert:
		return fmt.Sprintf("%smonitor-%d-cert", prefix, e.MonitorID)
	case e.Kind == KindDomain:
		return fmt.Sprintf("%smonitor-%d-domain", prefix, e.MonitorID)
	case e.Kind == KindContentChange:
		return fmt.Sprintf("%smonitor-%d-content-%d", prefix, e.MonitorID, e.Time.Unix())
	case e.Kind == KindLocationDown || e.Kind == KindLocationUp:
		return fmt.Sprintf("%smonitor-%d-locations", prefix, e.MonitorID)
	case e.Kind == KindSlow || e.Kind == KindSlowResolved:
		return fmt.Sprintf("%smonitor-%d-slow", prefix, e.MonitorID)
	case e.Kind == KindIncoming || e.Kind == KindIncomingResolved:
		return fmt.Sprintf("%smonitor-%d-incoming-%s", prefix, e.MonitorID, e.AlertFP)
	}
	return fmt.Sprintf("%smonitor-%d", prefix, e.MonitorID)
}

// FormatDuration süreyi kısa biçimde yazar (tr: "45 sn", "2 sa 5 dk"; en: "45s", "2h 5m").
func FormatDuration(lang string, d time.Duration) string { return i18n.Duration(lang, d) }

type Provider interface {
	// Normalize ayarı doğrular ve varsayılanları doldurur.
	Normalize(cfg json.RawMessage) (json.RawMessage, error)
	Send(ctx context.Context, cfg json.RawMessage, ev Event) error
	// Secrets API'de maskelenecek alan adları.
	Secrets() []string
}

var registry = map[string]Provider{}

func Register(name string, p Provider) { registry[name] = p }

func Get(name string) (Provider, bool) {
	p, ok := registry[name]
	return p, ok
}

func Types() []string {
	out := make([]string, 0, len(registry))
	for k := range registry {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ValidationError kullanıcı girdisindeki hatadır (API'de 400).
type ValidationError string

func (e ValidationError) Error() string { return string(e) }

func invalid(format string, args ...any) error { return ValidationError(fmt.Sprintf(format, args...)) }

func decode(cfg json.RawMessage, v any) error {
	if len(cfg) == 0 || string(cfg) == "null" {
		cfg = json.RawMessage("{}")
	}
	dec := json.NewDecoder(bytes.NewReader(cfg))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return invalid("Geçersiz ayar: %v", err)
	}
	return nil
}

func encode(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func required(name, v string) error {
	if strings.TrimSpace(v) == "" {
		return invalid("%s gerekli", name)
	}
	return nil
}

func validURL(name, v string) error {
	u, err := url.Parse(strings.TrimSpace(v))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return invalid("%s geçerli bir http(s) adresi olmalı", name)
	}
	return nil
}

// Maskeleme ------------------------------------------------------------------

// Mask API yanıtlarında gizli alanların yerine konan değer.
const Mask = "••••••"

// MaskSecrets gizli alanları maskeleyerek döner (boş olanlar boş kalır).
func MaskSecrets(typ string, cfg json.RawMessage) json.RawMessage {
	p, ok := Get(typ)
	if !ok {
		return cfg
	}
	var m map[string]any
	if json.Unmarshal(cfg, &m) != nil {
		return cfg
	}
	for _, k := range p.Secrets() {
		if s, ok := m[k].(string); ok && s != "" {
			m[k] = Mask
		}
	}
	return encode(m)
}

// ErrSecretRebind maskeli gizli alan, hedef adres değiştirilmiş bir ayarla
// birlikte gönderildi.
var ErrSecretRebind = ValidationError("Hedef adres değiştiği için şifre/token gibi gizli alanları yeniden girmeniz gerekiyor")

// ErrSecretBound maskeli gizli alan, gizli bilgiye bağlı bir ayar (sorgu,
// kullanıcı adı, veritabanı vb.) değiştirilmiş halde gönderildi.
var ErrSecretBound = ValidationError("Bağlantı ayarları (sorgu, kullanıcı adı, veritabanı vb.) değiştiği için şifre/token gibi gizli alanları yeniden girmeniz gerekiyor")

// destinationKeys gizli bilginin gönderildiği yeri belirleyen alanlar. Bunlardan
// biri değişirse kayıtlı gizli bilgi maskeli değerle yeni hedefe taşınamaz;
// aksi halde gizli bilgiyi hiç görmemiş biri adresi kendi sunucusuna çevirip
// "test gönder" ile onu ele geçirebilirdi.
var destinationKeys = []string{
	"url", "host", "port", "server", "endpoint", "webhook_url", "homeserver_url",
	"broker_url", "target", "proxy_url", "oauth_token_url", "token_url",
	"api_url", "base_url", "server_url", "repo",
}

// DestinationChanged yeni ayarda hedef alanlarından biri eskisinden farklı mı?
// secrets verilirse, kendisi gizli olup maskeli gönderilen hedef alanı
// değişmemiş sayılır: ör. Discord'da webhook_url hem hedef hem gizlidir;
// arayüz onu maskeli geri gönderir ve birleştirmede eski değer korunur.
func DestinationChanged(nm, om map[string]any, secrets ...string) bool {
	norm := func(v any) string {
		if v == nil {
			return ""
		}
		return strings.ToLower(strings.TrimSpace(fmt.Sprint(v)))
	}
	for _, k := range destinationKeys {
		if nm[k] == Mask && slices.Contains(secrets, k) {
			continue
		}
		if norm(nm[k]) != norm(om[k]) {
			return true
		}
	}
	return false
}

// boundChanged gizli bilgiye bağlı alanlardan biri değişti mi? Boş değerler
// (yok, "", 0, false) eşit sayılır; metinler büyük/küçük harf duyarlıdır
// (SQL sorgusu gibi).
func boundChanged(keys []string, nm, om map[string]any) bool {
	norm := func(v any) string {
		switch x := v.(type) {
		case nil:
			return ""
		case bool:
			if !x {
				return ""
			}
		case float64:
			if x == 0 {
				return ""
			}
		case string:
			return strings.TrimSpace(x)
		}
		b, _ := json.Marshal(v)
		return string(b)
	}
	for _, k := range keys {
		if norm(nm[k]) != norm(om[k]) {
			return true
		}
	}
	return false
}

// MergeSecretsFor düzenlemede maskeli gelen gizli alanları eski değerle
// doldurur; böylece arayüz gizli değeri hiç görmeden kaydedebilir. Hedef adres
// değiştiyse maskeli değer kabul edilmez (ErrSecretRebind).
func MergeSecretsFor(secrets []string, newCfg, oldCfg json.RawMessage) (json.RawMessage, error) {
	return MergeSecretsBound(secrets, nil, nil, newCfg, oldCfg)
}

// MergeSecretsBound MergeSecretsFor gibidir; ek olarak bound alanlarından biri
// değiştiyse de maskeli değeri kabul etmez (ErrSecretBound). Ör. veritabanı
// monitöründe kayıtlı şifreyle başka bir sorgu çalıştırıp sonucunu okumayı
// engeller: sorgu değişiyorsa şifre yeniden girilmelidir. normalize verilirse
// karşılaştırma iki ayarın normalize edilmiş halleri üzerinde yapılır (eksik
// gönderilen alan varsayılanıyla eşit sayılsın diye).
func MergeSecretsBound(secrets, bound []string, normalize func(json.RawMessage) (json.RawMessage, error), newCfg, oldCfg json.RawMessage) (json.RawMessage, error) {
	var nm, om map[string]any
	if json.Unmarshal(newCfg, &nm) != nil {
		return newCfg, nil
	}
	json.Unmarshal(oldCfg, &om)
	masked := false
	for _, k := range secrets {
		if nm[k] == Mask {
			masked = true
		}
	}
	if !masked {
		return newCfg, nil
	}
	if DestinationChanged(nm, om, secrets...) {
		return nil, ErrSecretRebind
	}
	for _, k := range secrets {
		if nm[k] == Mask {
			nm[k] = om[k]
		}
	}
	merged := encode(nm)
	if len(bound) > 0 {
		a, b := nm, om
		if normalize != nil {
			if na, err := normalize(merged); err == nil {
				if nb, err := normalize(oldCfg); err == nil {
					var ma, mb map[string]any
					if json.Unmarshal(na, &ma) == nil && json.Unmarshal(nb, &mb) == nil {
						a, b = ma, mb
					}
				}
			}
		}
		if boundChanged(bound, a, b) {
			return nil, ErrSecretBound
		}
	}
	return merged, nil
}

// MergeSecrets bildirim kanalı için MergeSecretsFor.
func MergeSecrets(typ string, newCfg, oldCfg json.RawMessage) (json.RawMessage, error) {
	p, ok := Get(typ)
	if !ok {
		return newCfg, nil
	}
	return MergeSecretsFor(p.Secrets(), newCfg, oldCfg)
}

// HTTP yardımcıları ---------------------------------------------------------------

// httpClient bildirim isteklerini yapar; bağlanılan adres netguard ile
// denetlenir (metadata/link-local varsayılan engelli).
var httpClient = &http.Client{Timeout: 20 * time.Second, Transport: guardedTransport()}

func guardedTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = netguard.Dialer(net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	return t
}

func doRequest(ctx context.Context, method, u string, body io.Reader, headers map[string]string) error {
	return doRequestOut(ctx, method, u, body, headers, nil)
}

// doRequestOut doRequest gibi; out nil değilse 2xx yanıt gövdesi (en çok
// 1 MiB) JSON olarak out'a çözülür. Hata yanıtının gövdesi yine okunmaz.
func doRequestOut(ctx context.Context, method, u string, body io.Reader, headers map[string]string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", brand.Name)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return RedactURLError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		// Uzak yanıt gövdesi mesaja EKLENMEZ: iç bir servise yönlendirilen
		// istekte gövde/hata sayfası kullanıcıya iç veri sızdırabilir. Yalnızca
		// durum kodu ve (varsa) Türkçe ipucu bırakılır; gövde okunmadan atılır.
		msg := fmt.Sprintf("HTTP %d", resp.StatusCode)
		switch {
		case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
			msg += " (yetki hatası: anahtar/token doğru mu?)"
		case resp.StatusCode == http.StatusNotFound:
			msg += " (adres bulunamadı: yol doğru mu?)"
		case resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusGatewayTimeout:
			msg += " (hedef sunucu yanıt vermiyor: adres doğru ve servis çalışıyor mu?)"
		}
		io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return errors.New(msg)
	}
	if out != nil {
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out); err != nil {
			return fmt.Errorf("yanıt çözülemedi: %w", err)
		}
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	return nil
}

// RedactURLError ağ hatasındaki tam adresi çıkarır. Telegram token'ı ve
// Discord/Slack webhook adresleri gizli bilgidir; hata mesajları loglara ve
// arayüze gittiği için sadece şema ve sunucu adı kalır.
func RedactURLError(err error) error {
	var ue *url.Error
	if !errors.As(err, &ue) {
		return err
	}
	host := "?"
	if u, perr := url.Parse(ue.URL); perr == nil {
		host = u.Scheme + "://" + u.Host
	}
	return fmt.Errorf("%s %s/…: %w", ue.Op, host, ue.Err)
}

func postJSON(ctx context.Context, u string, payload any, headers map[string]string) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	h := map[string]string{"Content-Type": "application/json"}
	for k, v := range headers {
		h[k] = v
	}
	return doRequest(ctx, http.MethodPost, u, bytes.NewReader(b), h)
}

// LocalMessage kontrol mesajı bildirim dilinde: kayıtlı (Türkçe) kontrol
// mesajları okunurken çevrilir (bkz. i18n.Message); bilinmeyen metin aynen döner.
func (e Event) LocalMessage() string { return i18n.Message(e.Lang, e.Message) }

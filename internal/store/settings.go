package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

// AppSettings arayüzden değiştirilebilen uygulama ayarları.
type AppSettings struct {
	RetentionRawDays    int   `json:"retention_raw_days"`    // ham kontrol kayıtları
	RetentionHourlyDays int   `json:"retention_hourly_days"` // saatlik özetler (günlükler süresiz)
	CertDays            []int `json:"cert_days"`             // SSL uyarı eşikleri (gün)
	// ServerCertDays sunucu envanterindeki sertifikaların uyarı eşikleri (gün);
	// son eşik kritik. [] = kapalı.
	ServerCertDays []int `json:"server_cert_days"`
	// DomainDays alan adı bitiş uyarı eşikleri (gün; boş liste = uyarı yok;
	// eski kayıtta alan yoksa varsayılan). 7 gün ve altı kritik, üstü uyarı.
	DomainDays []int `json:"domain_days"`
	BackupKeep int   `json:"backup_keep"` // saklanacak gece yedeği sayısı
	// NotifyLang bildirim metinlerinin dili (tr | en). Boş (eski kayıt) tr sayılır.
	NotifyLang string `json:"notify_lang"`
	// CheckUserAgent kontrol isteklerinin User-Agent'ı; boş: varsayılan
	// (check.DefaultUserAgent, "Bekci" içerir). Kontrol noktalarına da gider.
	CheckUserAgent string `json:"check_user_agent"`

	// Saklama süreleri (gün; 0 = süresiz). Eski kayıtlarda alan yoksa
	// varsayılanlar (365 / 90 / 365) geçerlidir: davranış değişmez.
	RetentionIncidentDays *int `json:"retention_incident_days"` // çözülmüş olaylar (işlem geçmişiyle)
	RetentionCaptureDays  *int `json:"retention_capture_days"`  // olayı açan istek/yanıt kaydı
	RetentionAuditDays    *int `json:"retention_audit_days"`    // işlem kaydı

	// SystemMailChannelID sistem e-postalarının (şifre sıfırlama) gönderileceği
	// e-posta bildirim kanalı; 0 = kapalı (şifremi unuttum bağlantısı görünmez).
	// Kanalın SMTP ayarı kullanılır, alıcı kullanıcının kendi e-postasıdır.
	SystemMailChannelID int64 `json:"system_mail_channel_id"`

	// AgentAutoUpdate ajanlar (sunucu ajanları ve kontrol noktaları) panelin
	// imzalı sürümüne kendiliğinden güncellensin mi (ajan başına geçersiz
	// kılınabilir). nil (eski kayıt) açık sayılır.
	AgentAutoUpdate *bool `json:"agent_auto_update"`
	// UpdateCheck panel yeni Bekci sürümünü denetlesin mi (kapalıyken dışarıya
	// hiç istek gitmez). nil (eski kayıt) açık sayılır.
	UpdateCheck *bool `json:"update_check"`
	// MobileManage mobil cihazlarda yönetim düzeyine izin (nil = açık).
	MobileManage *bool `json:"mobile_manage"`
	// LocalLocationName ana sunucunun (panelin kendi kontrolü) konum adı:
	// konum kartı, olay kaydı ve bildirimlerde görünür. Boş: varsayılan
	// ("Ana sunucu", arayüz ve bildirim diline çevrilir).
	LocalLocationName string `json:"local_location_name"`
	// MonthlySummary (ÜRÜN-39): her ayın ilk günlerinde yöneticilere geçen
	// ayın uptime özeti e-postası (sistem e-posta kanalıyla). Varsayılan kapalı.
	MonthlySummary bool `json:"monthly_summary"`
	// WeeklySummary (ÜRÜN-71): pazartesi 08:00'den sonra geçen haftanın aynı
	// özeti. Aylıktan bağımsız; varsayılan kapalı.
	WeeklySummary bool `json:"weekly_summary"`
	// Require2FA (ÜRÜN-54): iki adımlı doğrulama zorunluluğu: "" kapalı,
	// "admins" yöneticiler, "all" herkes. 2FA'sı kapalı kullanıcının oturumu
	// yalnız 2FA kurulum uçlarına açılır; OIDC hesapları ve API anahtarları muaf.
	Require2FA string `json:"require_2fa"`
	// SessionIdleMin (ÜRÜN-61): tarayıcı oturumunun boşta kalma sınırı (dakika);
	// 0 kapalı, aksi halde 15-10080. Son istekten bu kadar süre geçen oturum
	// kapanır. API anahtarı ve mobil belirteç etkilenmez (çerez oturumu değil).
	SessionIdleMin int `json:"session_idle_min"`
	// LoginAllowNets (ÜRÜN-62): panel girişine izin verilen ağlar (CIDR ya da
	// tek adres). Boş = her yer. Yalnız tarayıcı girişi ve çerez oturumu
	// süzülür; API anahtarı, mobil belirteç, ajan, push ve genel sayfalar
	// muaf. Loopback hep açık; kurtarma: LOGIN_ALLOW_OFF=1 ortam değişkeni.
	LoginAllowNets []string `json:"login_allow_nets"`

	// Mesh (mesh.go): kontrol noktaları arası TCP ping ve panel haberleşmesi.
	// MeshEnabled nil (eski kayıt) açık sayılır; sayılarda 0 = varsayılan
	// (5 sn / 3 kayıp / 5 sn). Probe başına ezilebilir (probes tablosu).
	MeshEnabled       *bool `json:"mesh_enabled"`
	MeshPingSec       int   `json:"mesh_ping_sec"`
	MeshLossThreshold int   `json:"mesh_loss_threshold"`
	ProbePanelSec     int   `json:"probe_panel_sec"`
}

// Require2FA değerleri ("" = kapalı).
const (
	Require2FAAdmins = "admins"
	Require2FAAll    = "all"
)

// LocalLocationMax konum adının en uzun hâli (karakter).
const LocalLocationMax = 60

// Saklama varsayılanları (gün).
const (
	DefaultIncidentKeepDays = IncidentKeepDays
	DefaultCaptureKeepDays  = CaptureKeepDays
	DefaultAuditKeepDays    = 365
)

func intPtr(n int) *int { return &n }

// DefaultDomainDays alan adı uyarı eşikleri; DomainCriticalDays ve altı kritik.
var DefaultDomainDays = []int{30, 14, 7, 1}

const DomainCriticalDays = 7

func DefaultSettings() AppSettings {
	return AppSettings{RetentionRawDays: 14, RetentionHourlyDays: 365, CertDays: []int{21, 14, 7, 3, 1}, ServerCertDays: append([]int(nil), DefaultServerCertDays...), DomainDays: append([]int(nil), DefaultDomainDays...), BackupKeep: 7, NotifyLang: i18n.Default,
		RetentionIncidentDays: intPtr(DefaultIncidentKeepDays), RetentionCaptureDays: intPtr(DefaultCaptureKeepDays), RetentionAuditDays: intPtr(DefaultAuditKeepDays),
		AgentAutoUpdate: boolPtr(true)}
}

// IncidentKeep / CaptureKeep / AuditKeep saklama süreleri (gün; 0 = süresiz;
// alan yoksa varsayılan).
func (a AppSettings) IncidentKeep() int {
	return orDefault(a.RetentionIncidentDays, DefaultIncidentKeepDays)
}
func (a AppSettings) CaptureKeep() int {
	return orDefault(a.RetentionCaptureDays, DefaultCaptureKeepDays)
}
func (a AppSettings) AuditKeep() int { return orDefault(a.RetentionAuditDays, DefaultAuditKeepDays) }

// AgentAutoUpdateOn ajanlar otomatik güncellensin mi (varsayılan açık).
func (a AppSettings) AgentAutoUpdateOn() bool { return a.AgentAutoUpdate == nil || *a.AgentAutoUpdate }

// MobileManageOn mobil cihazlara yönetim düzeyi verilebilir mi (varsayılan açık).
// Kapalıyken bütün cihazlar en çok müdahale düzeyinde çalışır.
func (a AppSettings) MobileManageOn() bool { return a.MobileManage == nil || *a.MobileManage }

func (a AppSettings) UpdateCheckOn() bool { return a.UpdateCheck == nil || *a.UpdateCheck }

// DefaultServerCertDays sunucu sertifikası uyarı eşikleri (gün).
var DefaultServerCertDays = []int{14, 7, 1}

func boolPtr(b bool) *bool { return &b }

func orDefault(p *int, def int) int {
	if p == nil {
		return def
	}
	return *p
}

// Validate hatalıysa Türkçe açıklama döner; CertDays'i sıralar ve tekilleştirir.
func (a *AppSettings) Validate() error {
	if a.Require2FA == "off" {
		a.Require2FA = ""
	}
	switch a.Require2FA {
	case "", Require2FAAdmins, Require2FAAll:
	default:
		return errors.New("2FA zorunluluğu off, admins veya all olmalı")
	}
	if a.SessionIdleMin != 0 && (a.SessionIdleMin < 15 || a.SessionIdleMin > 10080) {
		return errors.New("oturum boşta zaman aşımı 0 (kapalı) ya da 15-10080 dakika olmalı")
	}
	if err := a.normalizeLoginNets(); err != nil {
		return err
	}
	a.CheckUserAgent = strings.TrimSpace(a.CheckUserAgent)
	if len(a.CheckUserAgent) > 300 {
		return fmt.Errorf("User-Agent en fazla 300 karakter olabilir")
	}
	for _, r := range a.CheckUserAgent {
		// HTTP başlık değeri: yazdırılabilir ASCII (satır sonu ile başlık eklenemez).
		if r < 0x20 || r > 0x7e {
			return fmt.Errorf("User-Agent yalnızca yazdırılabilir ASCII karakterler içerebilir")
		}
	}
	a.LocalLocationName = strings.TrimSpace(a.LocalLocationName)
	if utf8.RuneCountInString(a.LocalLocationName) > LocalLocationMax {
		return fmt.Errorf("Ana sunucu konum adı en fazla %d karakter olabilir", LocalLocationMax)
	}
	for _, r := range a.LocalLocationName {
		if unicode.IsControl(r) {
			return fmt.Errorf("Ana sunucu konum adı kontrol karakteri içeremez")
		}
	}
	mt := a.MeshTiming()
	if err := ValidateProbeTiming(mt); err != nil {
		return err
	}
	a.MeshPingSec, a.MeshLossThreshold, a.ProbePanelSec = mt.PingSec, mt.LossThreshold, mt.PanelSec
	if a.RetentionRawDays < 1 || a.RetentionRawDays > 90 {
		return fmt.Errorf("Ham kayıt saklama süresi 1-90 gün olmalı")
	}
	// 30 ve 90 günlük uptime ile grafikler saatlik özetlerden okunur.
	if a.RetentionHourlyDays < 90 || a.RetentionHourlyDays > 3650 {
		return fmt.Errorf("Saatlik özet saklama süresi 90-3650 gün olmalı")
	}
	if a.RetentionHourlyDays < a.RetentionRawDays {
		return fmt.Errorf("Saatlik özetler ham kayıtlardan daha kısa saklanamaz")
	}
	if len(a.CertDays) > 10 {
		return fmt.Errorf("En fazla 10 SSL uyarı eşiği girilebilir")
	}
	seen := map[int]bool{}
	days := []int{}
	for _, d := range a.CertDays {
		if d < 0 || d > 90 {
			return fmt.Errorf("SSL uyarı eşikleri 0-90 gün olmalı")
		}
		if !seen[d] {
			seen[d] = true
			days = append(days, d)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(days)))
	a.CertDays = days
	// Sunucu sertifikası eşikleri: gönderilmezse varsayılan; [] = kapalı.
	if a.ServerCertDays == nil {
		a.ServerCertDays = append([]int(nil), DefaultServerCertDays...)
	}
	if len(a.ServerCertDays) > 5 {
		return fmt.Errorf("En fazla 5 sunucu sertifikası uyarı eşiği girilebilir")
	}
	srvSeen := map[int]bool{}
	srvDays := []int{}
	for _, d := range a.ServerCertDays {
		if d < 1 || d > 365 {
			return fmt.Errorf("Sunucu sertifikası uyarı eşikleri 1-365 gün olmalı")
		}
		if !srvSeen[d] {
			srvSeen[d] = true
			srvDays = append(srvDays, d)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(srvDays)))
	a.ServerCertDays = srvDays
	// Alan adı eşikleri: gönderilmezse (eski arayüz) varsayılan; [] = kapalı.
	if a.DomainDays == nil {
		a.DomainDays = append([]int(nil), DefaultDomainDays...)
	}
	if len(a.DomainDays) > 10 {
		return fmt.Errorf("En fazla 10 alan adı uyarı eşiği girilebilir")
	}
	seenD, daysD := map[int]bool{}, []int{}
	for _, d := range a.DomainDays {
		if d < 0 || d > 365 {
			return fmt.Errorf("Alan adı uyarı eşikleri 0-365 gün olmalı")
		}
		if !seenD[d] {
			seenD[d] = true
			daysD = append(daysD, d)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(daysD)))
	a.DomainDays = daysD
	if a.BackupKeep < 0 || a.BackupKeep > 60 {
		return fmt.Errorf("Saklanacak yedek sayısı 0-60 olmalı (0: yedek alma)")
	}
	if a.RetentionIncidentDays == nil {
		a.RetentionIncidentDays = intPtr(DefaultIncidentKeepDays)
	}
	if a.RetentionCaptureDays == nil {
		a.RetentionCaptureDays = intPtr(DefaultCaptureKeepDays)
	}
	if a.RetentionAuditDays == nil {
		a.RetentionAuditDays = intPtr(DefaultAuditKeepDays)
	}
	if d := *a.RetentionIncidentDays; d != 0 && (d < 7 || d > 3650) {
		return fmt.Errorf("Olay saklama süresi 7-3650 gün ya da 0 (süresiz) olmalı")
	}
	if d := *a.RetentionCaptureDays; d != 0 && (d < 1 || d > 3650) {
		return fmt.Errorf("İstek/yanıt kaydı saklama süresi 1-3650 gün ya da 0 (süresiz) olmalı")
	}
	if d := *a.RetentionAuditDays; d != 0 && (d < 7 || d > 3650) {
		return fmt.Errorf("İşlem kaydı saklama süresi 7-3650 gün ya da 0 (süresiz) olmalı")
	}
	if a.AgentAutoUpdate == nil {
		a.AgentAutoUpdate = boolPtr(true)
	}
	if a.NotifyLang == "" {
		a.NotifyLang = i18n.Default
	}
	if !i18n.Valid(a.NotifyLang) {
		return fmt.Errorf("Bildirim dili tr veya en olmalı")
	}
	return nil
}

const appSettingsKey = "app"

// LoadSettings kayıtlı ayarları varsayılanların üzerine uygular.
func (s *Store) LoadSettings(ctx context.Context) (AppSettings, error) {
	a := DefaultSettings()
	v, ok, err := s.GetSetting(ctx, appSettingsKey)
	if err != nil || !ok {
		return a, err
	}
	if err := json.Unmarshal([]byte(v), &a); err != nil {
		return DefaultSettings(), nil
	}
	if a.Validate() != nil {
		return DefaultSettings(), nil
	}
	return a, nil
}

func (s *Store) SaveSettings(ctx context.Context, a AppSettings) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return s.SetSettings(ctx, map[string]string{appSettingsKey: string(b)})
}

func (s *Store) GetSetting(ctx context.Context, key string) (string, bool, error) {
	var v string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = ?", key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return v, err == nil, err
}

func (s *Store) SetSettings(ctx context.Context, kv map[string]string) error {
	return s.tx(ctx, func(tx *Tx) error {
		for k, v := range kv {
			if _, err := tx.ExecContext(ctx,
				"INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value",
				k, v); err != nil {
				return err
			}
		}
		return nil
	})
}

// maxLoginNets izin listesindeki en çok ağ sayısı (ÜRÜN-62).
const maxLoginNets = 100

// normalizeLoginNets izin listesini doğrular, kanonik CIDR'a çevirir
// (tek adres /32 ya da /128) ve tekilleştirir.
func (a *AppSettings) normalizeLoginNets() error {
	if len(a.LoginAllowNets) == 0 {
		a.LoginAllowNets = nil
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, raw := range a.LoginAllowNets {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		p, err := ParseLoginNet(v)
		if err != nil {
			return fmt.Errorf("geçersiz ağ: %q (ör. 203.0.113.0/24 ya da 198.51.100.7)", v)
		}
		if k := p.String(); !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	if len(out) > maxLoginNets {
		return fmt.Errorf("izin listesinde en çok %d ağ olabilir", maxLoginNets)
	}
	a.LoginAllowNets = out
	return nil
}

// ParseLoginNet "a.b.c.d/n" ya da tek adresi önek olarak çözer.
func ParseLoginNet(v string) (netip.Prefix, error) {
	if strings.Contains(v, "/") {
		p, err := netip.ParsePrefix(v)
		if err != nil {
			return netip.Prefix{}, err
		}
		return p.Masked(), nil
	}
	ad, err := netip.ParseAddr(v)
	if err != nil {
		return netip.Prefix{}, err
	}
	ad = ad.Unmap()
	return netip.PrefixFrom(ad, ad.BitLen()), nil
}

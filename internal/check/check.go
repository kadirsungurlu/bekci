// Package check monitör tiplerini içerir. Her tip Checker arayüzünü uygular ve
// init() içinde Register ile kendini kaydeder; yeni bir tip eklemek için tek
// dosya yazmak yeterlidir.
package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/kadirsungurlu/bekci/internal/netguard"
	"io"
	"net"
	"os"
	"sort"
	"strings"
	"syscall"
	"time"
)

// CertInfo HTTPS hedefinin sertifika bilgisi.
type CertInfo struct {
	NotAfter time.Time
	Issuer   string
	Subject  string
	// FP yaprak sertifikanın SHA-256 parmak izi (hex; ÜRÜN-133). Uzak
	// kontrol noktası sonuçlarında boştur: değişiklik denetimi yapılmaz.
	FP string
}

// CertChangeMode kayıtlı ayardaki cert_change seçimi (ÜRÜN-133): "" kapalı,
// "unexpected" yalnız beklenmeyen (veren değişti ya da eski sertifikanın
// bitmesine CertRenewDays'den çok vardı), "any" her yeni sertifika.
func CertChangeMode(raw json.RawMessage) string {
	var c struct {
		CertChange string `json:"cert_change"`
	}
	json.Unmarshal(raw, &c)
	switch c.CertChange {
	case "unexpected", "any":
		return c.CertChange
	}
	return ""
}

// CertRenewDays olağan yenileme penceresi: eski sertifikanın bitmesine bundan
// az kalmışken aynı verenden gelen yeni sertifika beklenen yenilemedir.
const CertRenewDays = 30

// Result tek kontrolün sonucu. PingMs < 0 "ölçüm yok" demektir.
type Result struct {
	Up      bool
	Pending bool // Up=false iken: sonuç henüz belirsiz (ör. grubun alt monitörü bekliyor); DOWN sayılmaz
	PingMs  int64
	Message string
	Cert    *CertInfo
	// Detail başarısız kontrolün ayrıntısı: HTTP isteği/yanıtı ya da diğer
	// tiplerde bağlantı tanısı (bkz. detail.go, diag.go).
	Detail *Detail
	// Content sayfa içeriği özeti (yalnız http + content_change, başarılı yanıtta).
	Content *ContentSum
}

func down(msg string) Result { return Result{Up: false, PingMs: -1, Message: msg} }

type Checker interface {
	// Normalize ayarları doğrular, eksikleri varsayılanlarla doldurur ve
	// saklanacak JSON'u döner. Hatalar kullanıcıya gösterilir (Türkçe).
	Normalize(cfg json.RawMessage) (json.RawMessage, error)
	// Check tek bir kontrol yapar; zaman aşımı ctx ile gelir.
	Check(ctx context.Context, cfg json.RawMessage) Result
	// Target listede gösterilecek kısa hedef açıklaması.
	Target(cfg json.RawMessage) string
}

// CertExpiryChecker sertifika bitiş uyarısını açıp kapatabilen tiplerin
// isteğe bağlı olarak uyguladığı arayüz. Bir Checker bunu uygulamazsa ve
// Result.Cert doldurulmuşsa uyarı her zaman açık kabul edilir.
type CertExpiryChecker interface {
	CertExpiryEnabled(cfg json.RawMessage) bool
}

// TypePush pasif monitör tipi: kontrolü uygulama yapmaz, hedef /api/push'a
// sinyal gönderir. Motor bu tipi özel olarak ele alır.
const TypePush = "push"

var registry = map[string]Checker{}

func Register(name string, c Checker) { registry[name] = c }

func Get(name string) (Checker, bool) {
	c, ok := registry[name]
	return c, ok
}

func Types() []string {
	out := make([]string, 0, len(registry))
	for k := range registry {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ValidationError kullanıcı girdisindeki hatadır (API'de 400 olarak döner).
type ValidationError string

func (e ValidationError) Error() string { return string(e) }

func invalid(format string, args ...any) error { return ValidationError(fmt.Sprintf(format, args...)) }

// decode boş ayarı {} kabul eder ve bilinmeyen alanları reddeder (yazım hatası yakalanır).
func decode(cfg json.RawMessage, v any) error {
	if len(cfg) == 0 || string(cfg) == "null" {
		cfg = json.RawMessage("{}")
	}
	dec := json.NewDecoder(strings.NewReader(string(cfg)))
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

// describeErr ağ hatalarını anlaşılır Türkçe mesajlara çevirir.
func describeErr(ctx context.Context, err error) string {
	// Hedef adres politika gereği engellendiyse (netguard) bu söylenir; bazı
	// sürücüler (mongo) hatayı sarmadan metne gömer ve süre dolana dek bekler.
	if msg := err.Error(); errors.Is(err, netguard.ErrBlocked) || strings.Contains(msg, netguard.ErrBlocked.Error()) {
		if i := strings.Index(msg, netguard.ErrBlocked.Error()); i >= 0 {
			msg = msg[i:]
			if j := strings.IndexAny(msg, ",\n\"}"); j > 0 {
				msg = msg[:j]
			}
		}
		return msg
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) || os.IsTimeout(err) {
		return "Zaman aşımı"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		if dnsErr.IsNotFound {
			return "Alan adı bulunamadı: " + dnsErr.Name
		}
		return "DNS hatası: " + dnsErr.Err
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return "Bağlantı reddedildi"
	}
	if errors.Is(err, syscall.EHOSTUNREACH) || errors.Is(err, syscall.ENETUNREACH) {
		return "Hedefe ulaşılamıyor"
	}
	if errors.Is(err, syscall.ECONNRESET) {
		return "Bağlantı karşı taraftan kesildi"
	}
	// istatistik/yönetim kapıları izinsiz adresi HTTP yanıtı vermeden kapatır
	// (BIND allow, dnsdist acl)
	// (net/http aynı durumu bazen dışa açık olmayan errServerClosedIdle ile bildirir)
	if errors.Is(err, io.EOF) || strings.HasSuffix(err.Error(), "http: server closed idle connection") {
		return "Sunucu yanıt vermeden bağlantıyı kapattı (port, TLS ve izinli adres ayarını denetleyin)"
	}
	if strings.Contains(err.Error(), "server gave HTTP response to HTTPS client") {
		return "Sunucu HTTPS değil düz HTTP yanıt verdi; adresi http:// ile girin"
	}
	var certErr *tls.CertificateVerificationError
	if errors.As(err, &certErr) {
		return "SSL sertifika hatası: " + certErr.Err.Error()
	}
	// karşı uç TLS uyarısıyla kesti (ör. SNI adını tanımıyor, istemci sertifikası istiyor)
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "remote error" && opErr.Err != nil {
		return "Sunucu TLS bağlantısını reddetti: " + strings.TrimPrefix(opErr.Err.Error(), "tls: ")
	}
	return err.Error()
}

func msSince(t time.Time) int64 {
	ms := time.Since(t).Milliseconds()
	if ms < 1 {
		ms = 1
	}
	return ms
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

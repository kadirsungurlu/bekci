package backup

// Better Stack Uptime'dan içe aktarma (ÜRÜN-77b): v2 API'sinin GET
// /api/v2/monitors ve /api/v2/heartbeats uçları takım API belirteciyle
// (Bearer) sayfa sayfa çağrılır. HTTP/anahtar kelime/ping/TCP monitörleri
// karşılığına, heartbeat'ler push izleyicisine çevrilir.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// BetterStackAPI varsayılan kök adres (testlerde değiştirilebilir).
var BetterStackAPI = "https://uptime.betterstack.com"

// betterStackMaxPages sayfalama döngüsü sınırı (sayfa başına 250 kayıt).
const betterStackMaxPages = 40

// ErrBetterStack Better Stack'in döndürdüğü hata (belirteç geçersiz vb.).
type ErrBetterStack struct{ Msg string }

func (e *ErrBetterStack) Error() string { return "Better Stack hatası: " + e.Msg }

// BSMonitor /api/v2/monitors kaydının kullanılan alanları.
type BSMonitor struct {
	URL                 string          `json:"url"`
	Name                string          `json:"pronounceable_name"`
	Type                string          `json:"monitor_type"`
	CheckFrequency      int             `json:"check_frequency"`
	RequestTimeout      int             `json:"request_timeout"`
	Paused              bool            `json:"paused"`
	Port                json.RawMessage `json:"port"`
	RequiredKeyword     string          `json:"required_keyword"`
	ExpectedStatusCodes []int           `json:"expected_status_codes"`
	VerifySSL           *bool           `json:"verify_ssl"`
	HTTPMethod          string          `json:"http_method"`
	RequestHeaders      []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"request_headers"`
	RequestBody     string `json:"request_body"`
	FollowRedirects *bool  `json:"follow_redirects"`
	SSLExpiration   *int   `json:"ssl_expiration"`
}

// BSHeartbeat /api/v2/heartbeats kaydının kullanılan alanları.
type BSHeartbeat struct {
	Name   string `json:"name"`
	Period int    `json:"period"`
	Grace  int    `json:"grace"`
	Paused bool   `json:"paused"`
}

// BetterStackData iki uçtan toplanan kayıtlar.
type BetterStackData struct {
	Monitors   []BSMonitor
	Heartbeats []BSHeartbeat
}

// FetchBetterStack monitörleri ve heartbeat'leri sayfa sayfa çeker.
func FetchBetterStack(ctx context.Context, client *http.Client, token string) (*BetterStackData, error) {
	out := &BetterStackData{}
	if err := bsFetchAll(ctx, client, token, "/api/v2/monitors", &out.Monitors); err != nil {
		return nil, err
	}
	if err := bsFetchAll(ctx, client, token, "/api/v2/heartbeats", &out.Heartbeats); err != nil {
		return nil, err
	}
	return out, nil
}

func bsFetchAll[T any](ctx context.Context, client *http.Client, token, path string, dst *[]T) error {
	base := strings.TrimRight(BetterStackAPI, "/")
	next := base + path + "?per_page=250"
	for page := 0; next != "" && page < betterStackMaxPages; page++ {
		// Sonraki sayfa adresi yanıttan gelir; belirteç başka sunucuya gitmesin.
		if !strings.HasPrefix(next, base+"/") {
			return &ErrBetterStack{"beklenmeyen sayfa adresi"}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, next, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("User-Agent", "Bekci")
		resp, err := client.Do(req)
		if err != nil {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err // adres mesaja girmesin
			}
			return err
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		resp.Body.Close()
		if err != nil {
			return fmt.Errorf("Better Stack yanıtı okunamadı: %v", err)
		}
		switch resp.StatusCode {
		case http.StatusOK:
		case http.StatusUnauthorized, http.StatusForbidden:
			return &ErrBetterStack{"API belirteci geçersiz"}
		default:
			return &ErrBetterStack{fmt.Sprintf("HTTP %d", resp.StatusCode)}
		}
		var body struct {
			Data *[]struct {
				Attributes T `json:"attributes"`
			} `json:"data"`
			Pagination struct {
				Next *string `json:"next"`
			} `json:"pagination"`
		}
		if err := json.Unmarshal(data, &body); err != nil || body.Data == nil {
			return &ErrBetterStack{"yanıt çözülemedi"}
		}
		for _, d := range *body.Data {
			*dst = append(*dst, d.Attributes)
		}
		next = ""
		if body.Pagination.Next != nil {
			next = *body.Pagination.Next
		}
	}
	return nil
}

func bsName(name, fallback string, i int) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = strings.TrimSpace(fallback)
	}
	if name == "" {
		name = fmt.Sprintf("Better Stack %d", i+1)
	}
	if r := []rune(name); len(r) > 100 {
		name = string(r[:100])
	}
	return name
}

// FromBetterStack kayıtları bu uygulamanın monitörlerine çevirir.
func FromBetterStack(d *BetterStackData) *Result {
	res := newResult()
	res.Warnings = append(res.Warnings,
		"Bildirim kuralları (on-call, eskalasyon), durum sayfaları, bölge seçimi ve geçmiş aktarılmaz; bildirim kanallarını bu uygulamada ayrıca bağlayın.")
	id := int64(0)
	for i, b := range d.Monitors {
		name := bsName(b.Name, b.URL, i)
		id++
		m := Monitor{
			ID: id, Name: name, Active: !b.Paused, Notifications: []string{}, Tags: []MonitorTag{},
			Description: "Better Stack'ten aktarıldı",
		}
		interval := b.CheckFrequency
		if interval <= 0 {
			interval = 180
		}
		m.Interval = clamp(interval, store.MinIntervalSec, store.MaxIntervalSec)
		m.RetryInterval = m.Interval
		m.MaxRetries = 1 // Better Stack kesintiyi doğrulama süresiyle onaylar
		m.Timeout = 30
		target := strings.TrimSpace(b.URL)
		var cfg map[string]any
		switch b.Type {
		case "status", "expected_status_code", "keyword", "keyword_absence":
			m.Type = "http"
			if b.RequestTimeout > 0 {
				m.Timeout = clamp(b.RequestTimeout, 1, 300)
			}
			cfg = map[string]any{"url": target, "method": "GET", "accepted_codes": []string{"200-399"}}
			if b.Type == "expected_status_code" && len(b.ExpectedStatusCodes) > 0 {
				codes := []string{}
				for _, c := range b.ExpectedStatusCodes {
					if c >= 100 && c <= 599 {
						codes = append(codes, strconv.Itoa(c))
					}
				}
				if len(codes) > 0 {
					cfg["accepted_codes"] = codes
				}
			}
			if meth := strings.ToUpper(strings.TrimSpace(b.HTTPMethod)); meth != "" && meth != "GET" {
				switch meth {
				case "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS":
					cfg["method"] = meth
				}
				if meth != "HEAD" && b.RequestBody != "" {
					cfg["body"] = b.RequestBody
				}
			}
			var hs []string
			for _, h := range b.RequestHeaders {
				n := strings.TrimSpace(h.Name)
				if n != "" && !strings.ContainsAny(n, ":\r\n") && !strings.ContainsAny(h.Value, "\r\n") {
					hs = append(hs, n+": "+h.Value)
				}
			}
			if len(hs) > 0 {
				cfg["headers"] = strings.Join(hs, "\n")
			}
			if b.VerifySSL != nil && !*b.VerifySSL {
				cfg["ignore_tls"] = true
			}
			if b.FollowRedirects != nil && !*b.FollowRedirects {
				cfg["max_redirects"] = 0
			}
			if b.SSLExpiration != nil && *b.SSLExpiration > 0 {
				cfg["cert_expiry"] = true
			}
			if b.Type == "keyword" || b.Type == "keyword_absence" {
				cfg["keyword"] = b.RequiredKeyword
				cfg["keyword_invert"] = b.Type == "keyword_absence"
			}
		case "ping":
			m.Type = "ping"
			cfg = map[string]any{"host": target}
		case "tcp":
			m.Type = "tcp"
			if b.RequestTimeout > 0 { // tcp için milisaniye
				m.Timeout = clamp((b.RequestTimeout+999)/1000, 1, 300)
			}
			port := rawInt(b.Port)
			if port <= 0 {
				if p, err := strconv.Atoi(strings.Trim(string(b.Port), `"`)); err == nil {
					port = p
				}
			}
			if port <= 0 || port > 65535 {
				res.skip("monitor", name, b.Type, "Port bilgisi yok")
				id--
				continue
			}
			cfg = map[string]any{"host": target, "port": port}
		default:
			res.skip("monitor", name, b.Type, "Bu monitör tipi desteklenmiyor")
			id--
			continue
		}
		if m.Interval != interval {
			m.Notes = append(m.Notes, fmt.Sprintf("Kontrol aralığı %d sn → %d sn", interval, m.Interval))
		}
		m.Config, _ = json.Marshal(cfg)
		res.Doc.Monitors = append(res.Doc.Monitors, m)
	}
	for i, h := range d.Heartbeats {
		name := bsName(h.Name, "", len(d.Monitors)+i)
		id++
		m := Monitor{
			ID: id, Name: name, Type: "push", Active: !h.Paused, Notifications: []string{}, Tags: []MonitorTag{},
			Description: "Better Stack'ten aktarıldı", Timeout: 30,
		}
		interval := h.Period
		if interval <= 0 {
			interval = 86400
		}
		m.Interval = clamp(interval, store.MinIntervalSec, store.MaxIntervalSec)
		if m.Interval != interval {
			m.Notes = append(m.Notes, fmt.Sprintf("Beklenen aralık %d sn → %d sn", interval, m.Interval))
		}
		m.RetryInterval = m.Interval
		cfg := map[string]any{}
		grace := h.Grace
		if grace > check.PushGraceMax {
			m.Notes = append(m.Notes, fmt.Sprintf("Tolerans %d sn → %d sn", grace, check.PushGraceMax))
			grace = check.PushGraceMax
		}
		if grace > 0 {
			cfg["grace_sec"] = grace
		}
		m.Notes = append(m.Notes, "Yeni push adresi oluşturuldu; işteki Better Stack heartbeat adresini güncelleyin")
		m.Config, _ = json.Marshal(cfg)
		res.Doc.Monitors = append(res.Doc.Monitors, m)
	}
	if len(d.Heartbeats) > 0 {
		res.Warnings = append(res.Warnings,
			"Heartbeat'ler için yeni push adresleri oluşturuldu; işlerinizdeki Better Stack adreslerini yenileriyle değiştirin.")
	}
	return res
}

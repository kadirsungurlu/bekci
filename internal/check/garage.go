package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Garage (S3 uyumlu dağıtık nesne deposu) izleyicisi; yönetim API'si
// (varsayılan 3903). Belirteç verilirse GET /v2/GetClusterHealth (yoksa
// eski sürümler için /v1/health) okunur: status unavailable down,
// degraded (bazı düğümler kopuk ama yeterli çoğunluk var) degraded_ok
// kapalıysa down; bağlı düğüm sayısı min_connected altındaysa down.
// Belirteç yoksa kimliksiz GET /health: 200 sağlıklı, değilse down.

type GarageConfig struct {
	URL          string `json:"url"` // ör. http://10.0.0.5:3903
	Token        string `json:"token,omitempty"`
	DegradedOK   bool   `json:"degraded_ok,omitempty"`
	MinConnected int    `json:"min_connected,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type garageChecker struct{}

func init() { Register("garage", garageChecker{}) }

func (garageChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GarageConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Garage yönetim adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Garage yönetim adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Garage yönetim adresinde sorgu ya da kimlik olmamalı")
	}
	if c.MinConnected < 0 || c.MinConnected > 10000 {
		return nil, invalid("Bağlı düğüm alt sınırı 0-10000 arasında olmalı")
	}
	c.Token = strings.TrimSpace(c.Token)
	if strings.ContainsAny(c.Token, "\r\n") || len(c.Token) > 1024 {
		return nil, invalid("Yönetim belirteci geçersiz")
	}
	return encode(c), nil
}

func (garageChecker) Target(raw json.RawMessage) string {
	var c GarageConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// garageHealth GetClusterHealth yanıtı; storageNodesOk eski (v1.x) ad.
type garageHealth struct {
	Status          string `json:"status"`
	KnownNodes      int    `json:"knownNodes"`
	ConnectedNodes  int    `json:"connectedNodes"`
	StorageNodes    int    `json:"storageNodes"`
	StorageNodesUp  *int   `json:"storageNodesUp"`
	StorageNodesOk  *int   `json:"storageNodesOk"`
	Partitions      int    `json:"partitions"`
	PartitionsQuo   int    `json:"partitionsQuorum"`
	PartitionsAllOk int    `json:"partitionsAllOk"`
}

// garageVerdict sağlık yanıtını değerlendirir (saf).
func garageVerdict(c GarageConfig, h garageHealth, ping int64) Result {
	up := 0
	if h.StorageNodesUp != nil {
		up = *h.StorageNodesUp
	} else if h.StorageNodesOk != nil {
		up = *h.StorageNodesOk
	}
	detail := fmt.Sprintf("bağlı düğüm %d/%d, depolama düğümü %d/%d, çoğunluklu bölüm %d/%d",
		h.ConnectedNodes, h.KnownNodes, up, h.StorageNodes, h.PartitionsQuo, h.Partitions)
	var bad []string
	switch h.Status {
	case "healthy":
	case "degraded":
		if !c.DegradedOK {
			bad = append(bad, "küme bozulmuş (degraded)")
		}
	case "unavailable":
		bad = append(bad, "küme kullanılamıyor (unavailable): bazı bölümlerde çoğunluk yok, okuma ve yazma başarısız")
	default:
		bad = append(bad, fmt.Sprintf("bilinmeyen durum %q", h.Status))
	}
	if c.MinConnected > 0 && h.ConnectedNodes < c.MinConnected {
		bad = append(bad, fmt.Sprintf("bağlı düğüm %d (en az %d)", h.ConnectedNodes, c.MinConnected))
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Garage: " + strings.Join(append(bad, detail), "; ")}
	}
	if h.Status == "degraded" {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Garage bozulmuş ama çalışıyor: %s", detail)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Garage sağlıklı: %s", detail)}
}

func (garageChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GarageConfig
	json.Unmarshal(raw, &c)
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			DialContext:       netguard.DialContext,
			DisableKeepAlives: true,
			TLSClientConfig:   &tls.Config{InsecureSkipVerify: c.IgnoreTLS},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	start := time.Now()
	get := func(path string, auth bool) (int, []byte, *Result) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return 0, nil, &r
		}
		if auth {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return 0, nil, &r
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			return 0, nil, &Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: describeErr(ctx, err)}
		}
		return resp.StatusCode, body, nil
	}
	if c.Token == "" {
		code, body, r := get("/health", false)
		if r != nil {
			return *r
		}
		ping := time.Since(start).Milliseconds()
		if code == http.StatusOK {
			return Result{Up: true, PingMs: ping, Message: "Garage sağlıklı (/health)"}
		}
		if code == http.StatusNotFound {
			return Result{Up: false, PingMs: ping, Message: "Yanıt Garage yönetim API'si gibi görünmüyor (HTTP 404): adres yönetim adresi olmalı (varsayılan 3903)"}
		}
		line := strings.TrimSpace(strings.SplitN(string(body), "\n", 2)[0])
		if len(line) > 200 {
			line = line[:200]
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Garage sağlıksız (HTTP %d): %s", code, line)}
	}
	code, body, r := get("/v2/GetClusterHealth", true)
	if r != nil {
		return *r
	}
	if code == http.StatusNotFound || code == http.StatusBadRequest {
		code, body, r = get("/v1/health", true)
		if r != nil {
			return *r
		}
	}
	ping := time.Since(start).Milliseconds()
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Garage yetki reddi (HTTP %d): yönetim belirtecini (admin_token) denetleyin", code)}
	case code == http.StatusNotFound:
		return Result{Up: false, PingMs: ping, Message: "Yanıt Garage yönetim API'si gibi görünmüyor (HTTP 404): adres yönetim adresi olmalı (varsayılan 3903)"}
	case code != http.StatusOK:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Garage sağlık API'si yanıt vermedi (HTTP %d)", code)}
	}
	var h garageHealth
	if err := json.Unmarshal(body, &h); err != nil || h.Status == "" {
		return Result{Up: false, PingMs: ping, Message: "Garage sağlık yanıtı okunamadı"}
	}
	return garageVerdict(c, h, ping)
}

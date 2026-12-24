package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Grafana Loki izleyicisi. GET <adres>/ready 200 ve "ready" değilse down
// (503 gövdesi iletide). İsteğe bağlı halka (ring) seçilirse halka sayfası
// Accept: application/json ile okunur: state UNHEALTHY üye sayısı
// max_unhealthy sınırını aşarsa down, ilk 5 kimlik iletide; halkada hiç üye
// yoksa down; ACTIVE dışı (JOINING/LEAVING/PENDING) üyeler iletide. Sürüm
// /loki/api/v1/status/buildinfo ile iletiye eklenir. İsteğe bağlı kiracı
// (X-Scope-OrgID) ve Basic kimlik (ağ geçidi/vekil arkasında). Yalnız okuma;
// yönlendirme izlenmez, parola iletiye girmez.

type LokiConfig struct {
	URL          string `json:"url"`
	Tenant       string `json:"tenant,omitempty"`
	Username     string `json:"username,omitempty"`
	Password     string `json:"password,omitempty"`
	Ring         string `json:"ring,omitempty"`
	MaxUnhealthy int    `json:"max_unhealthy"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type lokiChecker struct{}

func init() { Register("loki", lokiChecker{}) }

// lokiRings halka adı -> HTTP yolu.
var lokiRings = map[string]string{
	"ingester":      "/ring",
	"distributor":   "/distributor/ring",
	"compactor":     "/compactor/ring",
	"scheduler":     "/scheduler/ring",
	"ruler":         "/ruler/ring",
	"index_gateway": "/indexgateway/ring",
}

var lokiTenantRe = regexp.MustCompile(`^[A-Za-z0-9!\-_.*'()|]{1,150}$`)

func (lokiChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c LokiConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, "/ready"), "/")
	if c.URL == "" {
		return nil, invalid("Loki adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Loki adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Tenant = strings.TrimSpace(c.Tenant)
	if c.Tenant != "" && !lokiTenantRe.MatchString(c.Tenant) {
		return nil, invalid("Loki kiracı kimliği geçersiz")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 256 || strings.ContainsAny(c.Username, "\r\n:") || len(c.Password) > 4096 || strings.ContainsAny(c.Password, "\r\n") {
		return nil, invalid("Loki kullanıcı adı ya da parolası geçersiz")
	}
	if c.Password != "" && c.Username == "" {
		return nil, invalid("Loki parolası için kullanıcı adı gerekli")
	}
	c.Ring = strings.TrimSpace(c.Ring)
	if _, ok := lokiRings[c.Ring]; c.Ring != "" && !ok {
		return nil, invalid("Loki halka seçimi geçersiz")
	}
	if c.MaxUnhealthy < 0 || c.MaxUnhealthy > 1000 {
		return nil, invalid("Loki sağlıksız üye sınırı 0-1000 olmalı")
	}
	return encode(c), nil
}

func (lokiChecker) Target(raw json.RawMessage) string {
	var c LokiConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// lokiReady /ready yanıtını değerlendirir (saf).
func lokiReady(code int, body []byte) (bool, string) {
	text := strings.TrimSpace(string(body))
	switch {
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Loki yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return false, fmt.Sprintf("Loki kimlik istedi (HTTP %d): kullanıcı adı ve parolayı denetleyin", code)
	case code == http.StatusNotFound:
		return false, "Loki /ready ucu bulunamadı (HTTP 404): adres Loki değil olabilir"
	case code != http.StatusOK:
		if text != "" && len(text) < 300 && !strings.HasPrefix(text, "<") {
			return false, fmt.Sprintf("Loki hazır değil (HTTP %d): %s", code, truncate(text, 160))
		}
		return false, fmt.Sprintf("Loki hazır değil (HTTP %d)", code)
	case !strings.HasPrefix(strings.ToLower(text), "ready"):
		return false, "Loki yanıtı okunamadı: adres Loki değil olabilir"
	}
	return true, ""
}

// lokiRing halka JSON yanıtını değerlendirir (saf). ok iken msg temel ileti,
// extra sona eklenecek geçişteki üyeler parçasıdır.
func lokiRing(c LokiConfig, code int, ctype string, body []byte) (ok bool, msg, extra string) {
	switch {
	case code == http.StatusNotFound:
		return false, fmt.Sprintf("Loki %s halkası bulunamadı (HTTP 404): bileşen bu kurulumda çalışmıyor olabilir", c.Ring), ""
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return false, fmt.Sprintf("Loki kimlik istedi (HTTP %d): kullanıcı adı ve parolayı denetleyin", code), ""
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Loki yönlendirdi (HTTP %d): adresi denetleyin", code), ""
	case code != http.StatusOK:
		return false, fmt.Sprintf("Loki halka yanıtı HTTP %d", code), ""
	}
	if strings.Contains(strings.ToLower(ctype), "html") {
		// Loki 3.6: ruler sharding kapalıyken /ruler/ring 200 + HTML verir.
		return false, fmt.Sprintf("Loki %s halkası bu kurulumda açık değil (yanıt JSON değil, HTML)", c.Ring), ""
	}
	var resp struct {
		Shards *[]struct {
			ID    string `json:"id"`
			State string `json:"state"`
		} `json:"shards"`
	}
	if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &resp) != nil || resp.Shards == nil {
		return false, "Loki halka yanıtı okunamadı", ""
	}
	shards := *resp.Shards
	if len(shards) == 0 {
		return false, fmt.Sprintf("Loki %s halkasında üye yok", c.Ring), ""
	}
	var bad, moving []string
	active := 0
	for _, s := range shards {
		id := truncate(strings.TrimSpace(s.ID), 60)
		switch strings.ToUpper(strings.TrimSpace(s.State)) {
		case "ACTIVE":
			active++
		case "UNHEALTHY":
			bad = append(bad, id)
		default:
			moving = append(moving, id+" "+truncate(strings.ToUpper(strings.TrimSpace(s.State)), 20))
		}
	}
	first5 := func(l []string) string {
		if len(l) > 5 {
			return strings.Join(l[:5], ", ") + ", ..."
		}
		return strings.Join(l, ", ")
	}
	if len(bad) > c.MaxUnhealthy {
		return false, fmt.Sprintf("Loki %s halkasında %d/%d üye sağlıksız (sınır %d): %s", c.Ring, len(bad), len(shards), c.MaxUnhealthy, first5(bad)), ""
	}
	msg = fmt.Sprintf("Loki hazır: %s halkasında %d/%d üye ACTIVE", c.Ring, active, len(shards))
	if len(bad) > 0 {
		msg += "; " + fmt.Sprintf("%d sağlıksız üye sınır içinde", len(bad))
	}
	if len(moving) > 0 {
		extra = fmt.Sprintf("Geçişteki üyeler: %s", first5(moving))
	}
	return true, msg, extra
}

func (lokiChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c LokiConfig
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
	get := func(path string, jsonAccept bool) (int, string, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, "", nil, err
		}
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		if c.Tenant != "" {
			req.Header.Set("X-Scope-OrgID", c.Tenant)
		}
		if jsonAccept {
			req.Header.Set("Accept", "application/json")
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
	}
	start := time.Now()
	code, _, body, err := get("/ready", false)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	if ok, msg := lokiReady(code, body); !ok {
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	msg, extra := "Loki hazır", ""
	if c.Ring != "" {
		code, ctype, body, err := get(lokiRings[c.Ring], true)
		if err != nil {
			return Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
		}
		var ok bool
		if ok, msg, extra = lokiRing(c, code, ctype, body); !ok {
			return Result{Up: false, PingMs: ping, Message: msg}
		}
	}
	if code, ctype, body, err := get("/loki/api/v1/status/buildinfo", true); err == nil && code == http.StatusOK && strings.Contains(strings.ToLower(ctype), "json") {
		var v struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(body, &v) == nil && strings.TrimSpace(v.Version) != "" {
			msg += "; " + fmt.Sprintf("Loki sürümü %s", truncate(strings.TrimSpace(v.Version), 40))
		}
	}
	if extra != "" {
		msg += "; " + extra
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}

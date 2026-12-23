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

// Grafana izleyicisi. Kimliksiz GET /api/health: yanıt 200 ve database "ok"
// değilse down (Grafana veritabanına ulaşamazsa 503 döner); sürüm iletide.
// Hizmet hesabı belirteci (Viewer yeter) verilirse Grafana yönetimli uyarı
// kuralları GET /api/prometheus/grafana/api/v1/rules ile okunur: firing
// durumundaki kural sayısı max_firing sınırını aşarsa down, ilk 5 ad iletide.
// health error/nodata olan kurallar iletide sayılır; error_down açıksa onlar
// da kesinti sayılır. rules (virgülle, sonda * önek) kural adına uyar; uyan
// kural yoksa down. Yalnız okuma; yönlendirme izlenmez, belirteç iletiye girmez.

type GrafanaConfig struct {
	URL       string `json:"url"`
	Token     string `json:"token,omitempty"`
	Rules     string `json:"rules,omitempty"`
	MaxFiring int    `json:"max_firing"`
	ErrorDown bool   `json:"error_down,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type grafanaChecker struct{}

func init() { Register("grafana", grafanaChecker{}) }

func (grafanaChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GrafanaConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimSuffix(c.URL, "/api/health")
	c.URL = strings.TrimRight(c.URL, "/")
	if c.URL == "" {
		return nil, invalid("Grafana adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Grafana adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.Token), "Bearer "))
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n \t") {
		return nil, invalid("Grafana belirteci geçersiz")
	}
	parts := argocdList(c.Rules)
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
		return nil, invalid("Grafana kural süzgeci çok uzun")
	}
	c.Rules = strings.Join(parts, ",")
	if c.Rules != "" && c.Token == "" {
		return nil, invalid("Grafana kural süzgeci için belirteç gerekli")
	}
	if c.MaxFiring < 0 || c.MaxFiring > 100000 {
		return nil, invalid("En çok tetiklenen kural 0-100000 olmalı")
	}
	return encode(c), nil
}

func (grafanaChecker) Target(raw json.RawMessage) string {
	var c GrafanaConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// grafanaHealth /api/health yanıtını değerlendirir (saf); sürümü döndürür.
func grafanaHealth(code int, ctype string, body []byte) (bool, string, string) {
	var h struct {
		Database *string `json:"database"`
		Version  string  `json:"version"`
	}
	okJSON := strings.Contains(strings.ToLower(ctype), "json") && json.Unmarshal(body, &h) == nil && h.Database != nil
	switch {
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Grafana yönlendirdi (HTTP %d): adresi denetleyin", code), ""
	case code == http.StatusNotFound:
		return false, "Grafana sağlık ucu bulunamadı (HTTP 404): adresi denetleyin", ""
	case okJSON && *h.Database != "ok":
		return false, fmt.Sprintf("Grafana veritabanı sorunlu: %s", truncate(*h.Database, 80)), ""
	case code != http.StatusOK:
		return false, fmt.Sprintf("Grafana yanıtı HTTP %d", code), ""
	case !okJSON:
		return false, "Grafana yanıtı okunamadı: adres Grafana değil olabilir", ""
	}
	return true, "", truncate(h.Version, 40)
}

type grafanaRule struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Health string `json:"health"`
}

// grafanaRulesVerdict kural listesi yanıtını değerlendirir (saf).
func grafanaRulesVerdict(c GrafanaConfig, code int, ctype string, body []byte) (bool, string) {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return false, fmt.Sprintf("Grafana belirteci reddedildi (HTTP %d): hizmet hesabının en az Viewer rolü olmalı", code)
	case code == http.StatusNotFound:
		return false, "Grafana uyarı API'si bulunamadı (HTTP 404): Grafana Alerting kapalı olabilir"
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Grafana yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code != http.StatusOK:
		return false, fmt.Sprintf("Grafana uyarı API'si HTTP %d", code)
	}
	var resp struct {
		Data *struct {
			Groups []struct {
				Rules []grafanaRule `json:"rules"`
			} `json:"groups"`
		} `json:"data"`
	}
	if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &resp) != nil || resp.Data == nil {
		return false, "Grafana uyarı yanıtı okunamadı"
	}
	var names []string
	if c.Rules != "" {
		names = strings.Split(c.Rules, ",")
	}
	total, pending, broken, firing := 0, 0, 0, 0
	var bad []string
	for _, g := range resp.Data.Groups {
		for _, r := range g.Rules {
			if names != nil && !netbirdMatch(names, r.Name) {
				continue
			}
			total++
			name := truncate(r.Name, 60)
			health := strings.ToLower(r.Health)
			isBroken := health == "error" || health == "nodata"
			if isBroken {
				broken++
			}
			switch strings.ToLower(r.State) {
			case "firing", "alerting":
				firing++
				bad = append(bad, name)
				continue
			case "pending":
				pending++
			}
			if isBroken && c.ErrorDown {
				bad = append(bad, name+" ("+health+")")
			}
		}
	}
	if total == 0 && names != nil {
		return false, "Grafana: süzgece uyan kural yok"
	}
	if len(bad) > c.MaxFiring {
		list := bad
		if len(list) > 5 {
			list = list[:5]
		}
		if firing < len(bad) {
			return false, fmt.Sprintf("Grafana: %d/%d kural sorunlu: %s", len(bad), total, strings.Join(list, ", "))
		}
		return false, fmt.Sprintf("Grafana: %d/%d kural tetiklendi: %s", len(bad), total, strings.Join(list, ", "))
	}
	if len(bad) > 0 || pending > 0 || broken > 0 {
		return true, fmt.Sprintf("Grafana çalışıyor: %d kural, %d tetiklenen, %d bekleyen, %d hatalı", total, firing, pending, broken)
	}
	return true, fmt.Sprintf("Grafana çalışıyor: %d kural", total)
}

func (grafanaChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GrafanaConfig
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
	get := func(path string, auth bool) (int, string, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, "", nil, err
		}
		req.Header.Set("Accept", "application/json")
		if auth {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
	}
	start := time.Now()
	code, ctype, body, err := get("/api/health", false)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	ok, msg, version := grafanaHealth(code, ctype, body)
	if !ok {
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	if c.Token == "" {
		msg = "Grafana çalışıyor: veritabanı ok"
	} else {
		code, ctype, body, err = get("/api/prometheus/grafana/api/v1/rules", true)
		if err != nil {
			return Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
		}
		if ok, msg = grafanaRulesVerdict(c, code, ctype, body); !ok {
			return Result{Up: false, PingMs: ping, Message: msg}
		}
	}
	if version != "" {
		msg += "; " + fmt.Sprintf("Grafana sürümü %s", version)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}

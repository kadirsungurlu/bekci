package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Portainer izleyicisi. Kimliksiz GET /api/system/status (2.18 öncesi
// /api/status) okunur: yanıt gelmezse down. API anahtarı (X-API-Key)
// verilirse GET /api/endpoints ile ortamlar okunur: Status 2 (kapalı) ya da
// Edge ortamında Heartbeat false olan ortam sayısı max_down sınırını aşarsa
// down. environments süzgeci verilirse yalnız o ad/kimlikler değerlendirilir,
// bulunmayan down.

type PortainerConfig struct {
	URL          string `json:"url"` // ör. https://portainer.example.com:9443
	APIKey       string `json:"api_key,omitempty"`
	MaxDown      int    `json:"max_down,omitempty"`
	Environments string `json:"environments,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type portainerChecker struct{}

func init() { Register("portainer", portainerChecker{}) }

func (portainerChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PortainerConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(c.URL, "/api")
	c.APIKey = strings.TrimSpace(c.APIKey)
	if c.URL == "" {
		return nil, invalid("Portainer adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Portainer adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Portainer adresinde sorgu ya da kimlik olmamalı")
	}
	if c.MaxDown < 0 || c.MaxDown > 10000 {
		return nil, invalid("Kapalı ortam sınırı 0-10000 arasında olmalı")
	}
	envs := bsTubes(c.Environments)
	if len(envs) > 100 {
		return nil, invalid("En çok 100 ortam süzülebilir")
	}
	c.Environments = strings.Join(envs, ",")
	if c.Environments != "" && c.APIKey == "" {
		return nil, invalid("Ortam süzgeci için API anahtarı gerekli")
	}
	return encode(c), nil
}

func (portainerChecker) Target(raw json.RawMessage) string {
	var c PortainerConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type portainerStatus struct {
	Version string `json:"Version"`
}

// portainerEnv /api/endpoints öğesi (gerekli alanlar).
type portainerEnv struct {
	ID        int    `json:"Id"`
	Name      string `json:"Name"`
	Type      int    `json:"Type"`
	Status    int    `json:"Status"`
	Heartbeat *bool  `json:"Heartbeat"`
}

// portainerEdge Edge ajanlı ortam türleri (4 Edge Docker, 7 Edge Kubernetes).
func portainerEdge(t int) bool { return t == 4 || t == 7 }

func portainerEnvDown(e portainerEnv) bool {
	if portainerEdge(e.Type) && e.Heartbeat != nil {
		return !*e.Heartbeat
	}
	return e.Status == 2
}

// portainerVerdict ortam listesini değerlendirir (saf). envs nil ise yalnız
// sürüm iletilir.
func portainerVerdict(c PortainerConfig, version string, envs []portainerEnv, ping int64) Result {
	if envs == nil {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Portainer ayakta (%s)", version)}
	}
	sel := envs
	var missing []string
	if f := bsTubes(c.Environments); len(f) > 0 {
		sel = nil
		for _, want := range f {
			found := false
			for _, e := range envs {
				if e.Name == want || strconv.Itoa(e.ID) == want {
					sel = append(sel, e)
					found = true
					break
				}
			}
			if !found {
				missing = append(missing, want)
			}
		}
	}
	var downNames []string
	for _, e := range sel {
		if portainerEnvDown(e) {
			downNames = append(downNames, e.Name)
		}
	}
	var bad []string
	if len(missing) > 0 {
		bad = append(bad, fmt.Sprintf("ortam bulunamadı: %s", strings.Join(missing, ", ")))
	}
	if len(downNames) > c.MaxDown {
		names := downNames
		if len(names) > 5 {
			names = names[:5]
		}
		bad = append(bad, fmt.Sprintf("kapalı ortam %d (en çok %d): %s", len(downNames), c.MaxDown, strings.Join(names, ", ")))
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Portainer: " + strings.Join(bad, "; ")}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Portainer sağlıklı (%s): %d ortam, kapalı %d", version, len(sel), len(downNames))}
}

func (portainerChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c PortainerConfig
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
	// get 404'te (nil, 404) döner; diğer hatalar Result olarak.
	get := func(path string, key bool, v any) (*Result, int) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return &r, 0
		}
		if key {
			req.Header.Set("X-API-Key", c.APIKey)
		}
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return &r, 0
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		ping := time.Since(start).Milliseconds()
		if err != nil {
			return &Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}, 0
		}
		switch code := resp.StatusCode; {
		case code == http.StatusNotFound:
			return nil, code
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Portainer API anahtarı reddedildi (HTTP %d)", code)}, code
		case code >= 300 && code < 400:
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Portainer yönlendirdi (HTTP %d): adres https:// ya da doğru kök adres olmalı", code)}, code
		case code == http.StatusBadRequest && strings.Contains(string(body), "HTTP request to an HTTPS server"):
			return &Result{Up: false, PingMs: ping, Message: "Portainer bu kapıda HTTPS bekliyor: adres https:// ile başlamalı"}, code
		case code != http.StatusOK:
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Portainer yanıtı HTTP %d", code)}, code
		}
		if err := json.Unmarshal(body, v); err != nil {
			return &Result{Up: false, PingMs: ping, Message: "Portainer yanıtı okunamadı"}, resp.StatusCode
		}
		return nil, resp.StatusCode
	}
	notPortainer := func() Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Yanıt Portainer gibi görünmüyor (HTTP 404): adres Portainer'ın kök adresi olmalı (varsayılan 9443)"}
	}
	var st portainerStatus
	r, code := get("/api/system/status", false, &st)
	if r == nil && code == http.StatusNotFound {
		r, code = get("/api/status", false, &st)
	}
	if r != nil {
		return *r
	}
	if code == http.StatusNotFound {
		return notPortainer()
	}
	if st.Version == "" {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Portainer yanıtı okunamadı"}
	}
	if c.APIKey == "" {
		return portainerVerdict(c, st.Version, nil, time.Since(start).Milliseconds())
	}
	envs := []portainerEnv{}
	if r, code := get("/api/endpoints?excludeSnapshots=true", true, &envs); r != nil {
		return *r
	} else if code == http.StatusNotFound {
		return notPortainer()
	}
	return portainerVerdict(c, st.Version, envs, time.Since(start).Milliseconds())
}

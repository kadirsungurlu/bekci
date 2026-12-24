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

// Grafana Tempo izleyicisi. GET /ready 200 değilse down (503 gövdesindeki
// neden iletide). Ardından /status/services okunur: Running olmayan servis
// (Failed, Terminated, Starting...) down; services süzgeci verilirse yalnız
// o servislere bakılır, listede olmayan servis down. Eski sürümde
// /status/services yoksa (404) yalnız /ready sonucu kullanılır.

type TempoConfig struct {
	URL       string `json:"url"`                // ör. http://10.0.0.5:3200
	Services  string `json:"services,omitempty"` // virgülle ayrılmış servis adı
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type tempoChecker struct{}

func init() { Register("tempo", tempoChecker{}) }

func (tempoChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TempoConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.URL) == "" {
		return nil, invalid("Tempo adresi gerekli")
	}
	c.URL = panoAdresi(c.URL, "/ready", "/status/services", "/status")
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Tempo adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	svcs := bsTubes(c.Services)
	if len(svcs) > 50 {
		return nil, invalid("En çok 50 servis girilebilir")
	}
	for _, s := range svcs {
		if len(s) > 100 || strings.ContainsAny(s, " \t\r\n") {
			return nil, invalid("Tempo servis adı geçersiz")
		}
	}
	c.Services = strings.Join(svcs, ",")
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Tempo kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	if len(c.Password) > 4096 {
		return nil, invalid("Tempo parolası çok uzun")
	}
	return encode(c), nil
}

func (tempoChecker) Target(raw json.RawMessage) string {
	var c TempoConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// tempoServiceStates dskit servis durumları.
var tempoServiceStates = map[string]bool{
	"New": true, "Starting": true, "Running": true, "Stopping": true, "Terminated": true, "Failed": true,
}

type tempoService struct {
	Name, State, Failure string
}

// parseTempoServices /status/services metin tablosunu ayrıştırır (saf):
// "ad  durum  hata" satırları; başlık ve çizgi satırları atlanır. Tempo 3 aynı
// tabloyu çerçeveli verir: "| ad | durum | hata |".
func parseTempoServices(body string) []tempoService {
	var out []tempoService
	for _, line := range strings.Split(body, "\n") {
		f := strings.Fields(line)
		if cells := strings.Split(strings.TrimSpace(line), "|"); len(cells) >= 4 && cells[0] == "" {
			f = append([]string{strings.TrimSpace(cells[1]), strings.TrimSpace(cells[2])}, strings.Fields(strings.Join(cells[3:len(cells)-1], "|"))...)
		}
		if len(f) < 2 || !tempoServiceStates[f[1]] {
			continue
		}
		out = append(out, tempoService{Name: f[0], State: f[1], Failure: strings.Join(f[2:], " ")})
	}
	return out
}

// tempoVerdict servis listesini değerlendirir (saf).
func tempoVerdict(c TempoConfig, svcs []tempoService) (bool, string) {
	byName := map[string]tempoService{}
	for _, s := range svcs {
		byName[s.Name] = s
	}
	check := svcs
	var bad []string
	if want := bsTubes(c.Services); len(want) > 0 {
		check = nil
		for _, n := range want {
			s, ok := byName[n]
			if !ok {
				bad = append(bad, fmt.Sprintf("servis %s bulunamadı", n))
				continue
			}
			check = append(check, s)
		}
	}
	for _, s := range check {
		if s.State == "Running" {
			continue
		}
		if s.Failure != "" {
			bad = append(bad, fmt.Sprintf("servis %s durumu %s: %s", s.Name, s.State, truncate(s.Failure, 120)))
		} else {
			bad = append(bad, fmt.Sprintf("servis %s durumu %s", s.Name, s.State))
		}
	}
	if len(bad) > 0 {
		if len(bad) > 5 {
			bad = append(bad[:5], fmt.Sprintf("+%d", len(bad)-5))
		}
		return false, "Tempo: " + strings.Join(bad, "; ")
	}
	return true, fmt.Sprintf("Tempo hazır: %d servis çalışıyor", len(check))
}

func (tempoChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TempoConfig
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
	fail := func(msg string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: msg}
	}
	get := func(path string) (int, string, *Result) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return 0, "", &r
		}
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := fail(describeErr(ctx, err))
			return 0, "", &r
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			r := fail(describeErr(ctx, err))
			return 0, "", &r
		}
		code := resp.StatusCode
		switch {
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			r := fail(fmt.Sprintf("Tempo erişimi reddetti (HTTP %d): kullanıcı adı ve parolayı denetleyin", code))
			return 0, "", &r
		case code >= 300 && code < 400:
			r := fail(fmt.Sprintf("Tempo yönlendirdi (HTTP %d): adresi denetleyin", code))
			return 0, "", &r
		}
		return code, strings.TrimSpace(string(b)), nil
	}
	code, body, r := get("/ready")
	if r != nil {
		return *r
	}
	switch {
	case code == http.StatusServiceUnavailable:
		if body == "" {
			return fail("Tempo hazır değil (HTTP 503)")
		}
		return fail(fmt.Sprintf("Tempo hazır değil: %s", truncate(strings.SplitN(body, "\n", 2)[0], 200)))
	case code == http.StatusNotFound:
		return fail("Tempo /ready bulunamadı (HTTP 404): HTTP portunu (varsayılan 3200) denetleyin")
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Tempo yanıtı HTTP %d", code))
	}
	code, body, r = get("/status/services")
	if r != nil {
		return *r
	}
	if code == http.StatusNotFound {
		return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: "Tempo hazır"}
	}
	if code != http.StatusOK {
		return fail(fmt.Sprintf("Tempo /status/services yanıtı HTTP %d", code))
	}
	svcs := parseTempoServices(body)
	if len(svcs) == 0 {
		return fail("Tempo servis listesi okunamadı")
	}
	up, msg := tempoVerdict(c, svcs)
	return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: msg}
}

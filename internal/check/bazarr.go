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

// Bazarr (altyazı yöneticisi). X-API-KEY ile GET /api/system/health sorun
// listesi ({"data":[{"object","issue"}]}); yok sayılmayan sorun sayısı
// max_issues (0) değerini aşarsa down, ilk 5 ileti. /api/system/status
// sürümü iletiye (hata olursa yok sayılır). Yalnız okuma.

type BazarrConfig struct {
	URL       string `json:"url"` // ör. http://10.0.0.5:6767
	APIKey    string `json:"api_key"`
	MaxIssues int    `json:"max_issues"`
	Ignore    string `json:"ignore,omitempty"` // virgüllü nesne adı parçaları
	IgnoreTLS bool   `json:"ignore_tls"`
}

type bazarrChecker struct{}

func init() { Register("bazarr", bazarrChecker{}) }

func (bazarrChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c BazarrConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "api", "system", "settings", "series", "movies", "episodes", "wanted", "history", "blacklist", "login")
	if c.URL == "" {
		return nil, invalid("Bazarr adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Bazarr adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if c.APIKey == "" {
		return nil, invalid("Bazarr API anahtarı gerekli")
	}
	if len(c.APIKey) > 256 || strings.ContainsAny(c.APIKey, " \r\n") {
		return nil, invalid("Bazarr API anahtarı geçersiz")
	}
	if c.MaxIssues < 0 || c.MaxIssues > 1000 {
		return nil, invalid("Bazarr sorun sınırı 0-1000 olmalı")
	}
	ig := bsTubes(c.Ignore)
	if len(ig) > 50 {
		return nil, invalid("En çok 50 Bazarr nesnesi yok sayılabilir")
	}
	for _, s := range ig {
		if len(s) > 100 || strings.ContainsAny(s, "\r\n") {
			return nil, invalid("Yok sayılan Bazarr nesnesi geçersiz")
		}
	}
	c.Ignore = strings.Join(ig, ",")
	return encode(c), nil
}

func (bazarrChecker) Target(raw json.RawMessage) string {
	var c BazarrConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type bazarrIssue struct {
	Object string `json:"object"`
	Issue  string `json:"issue"`
}

// bazarrEval sorun listesini değerlendirir (saf).
func bazarrEval(c BazarrConfig, version string, issues []bazarrIssue) (bool, string) {
	var skip []string
	for _, s := range bsTubes(c.Ignore) {
		skip = append(skip, strings.ToLower(s))
	}
	var lines []string
	for _, i := range issues {
		obj := strings.ToLower(strings.TrimSpace(i.Object))
		ignored := false
		for _, s := range skip {
			if strings.Contains(obj, s) {
				ignored = true
				break
			}
		}
		if ignored {
			continue
		}
		line := gatusClip(strings.TrimSpace(i.Object), 60)
		if m := gatusClip(strings.TrimSpace(i.Issue), 100); m != "" {
			if line != "" {
				line += ": "
			}
			line += m
		}
		if line == "" {
			line = "?"
		}
		lines = append(lines, line)
	}
	ver := ""
	if version != "" {
		ver = " (Bazarr " + version + ")"
	}
	if len(lines) == 0 {
		return true, "Bazarr sağlık denetimi temiz" + ver
	}
	list := lines
	more := ""
	if len(list) > 5 {
		more = fmt.Sprintf(" (+%d)", len(list)-5)
		list = list[:5]
	}
	if len(lines) > c.MaxIssues {
		return false, fmt.Sprintf("Bazarr: %d sağlık sorunu (sınır %d): %s%s%s", len(lines), c.MaxIssues, strings.Join(list, "; "), more, ver)
	}
	return true, fmt.Sprintf("Bazarr çalışıyor, %d sağlık sorunu (sınır %d): %s%s%s", len(lines), c.MaxIssues, strings.Join(list, "; "), more, ver)
}

func (bazarrChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c BazarrConfig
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
	get := func(path string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/system/"+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("X-API-KEY", c.APIKey)
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, body, nil
	}
	start := time.Now()
	code, body, err := get("health")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fail(fmt.Sprintf("Bazarr API anahtarını reddetti (HTTP %d): Settings > General'daki anahtarı denetleyin", code))
	case code == http.StatusNotFound:
		return fail("Bazarr sağlık ucu bulunamadı (HTTP 404): adresi (URL Base) denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Bazarr yönlendirdi (HTTP %d): adresi (URL Base) denetleyin", code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Bazarr yanıtı HTTP %d", code))
	}
	var h struct {
		Data *[]bazarrIssue `json:"data"`
	}
	if json.Unmarshal(body, &h) != nil || h.Data == nil {
		return fail("Bazarr sağlık yanıtı okunamadı: adres Bazarr değil ya da URL Base eksik olabilir")
	}
	version := ""
	if sc, sb, err := get("status"); err == nil && sc == http.StatusOK {
		var st struct {
			Data struct {
				Version string `json:"bazarr_version"`
			} `json:"data"`
		}
		if json.Unmarshal(sb, &st) == nil {
			version = gatusClip(strings.TrimSpace(st.Data.Version), 40)
		}
	}
	up, msg := bazarrEval(c, version, *h.Data)
	return Result{Up: up, PingMs: ping, Message: msg}
}

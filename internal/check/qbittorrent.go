package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// qBittorrent izleyicisi (WebUI API v2). Kullanıcı ve parola verilirse
// POST /api/v2/auth/login ile oturum çerezi alınır (eski sürüm 200 "Ok."/"Fails.",
// yeni sürüm boş 204/401; 403 = çok hatalı girişten geçici IP engeli) (yerel ağ için kimlik
// doğrulaması kapalıysa boş bırakılır). GET /api/v2/app/version sürüm,
// GET /api/v2/torrents/info torrent durumları: error ya da missingFiles
// sayısı max_errored değerini aşarsa down; max_stalled > 0 iken stalledDL
// sayısı onu aşarsa down. İlk 5 ad iletide. Yalnız okuma; yönlendirme
// izlenmez, parola iletiye girmez.

type QBittorrentConfig struct {
	URL        string `json:"url"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	Category   string `json:"category"`
	MaxErrored int    `json:"max_errored"`
	MaxStalled int    `json:"max_stalled"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type qbittorrentChecker struct{}

func init() { Register("qbittorrent", qbittorrentChecker{}) }

func (qbittorrentChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c QBittorrentConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(c.URL, "/index.html")
	if c.URL == "" {
		return nil, invalid("qBittorrent adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("qBittorrent adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	path := u.Path
	if i := strings.Index(path, "/api/v2"); i >= 0 {
		path = path[:i]
	}
	u.Path, u.RawPath = strings.TrimRight(path, "/"), ""
	c.URL = u.String()
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 256 || strings.ContainsAny(c.Username, "\r\n") || len(c.Password) > 1024 {
		return nil, invalid("qBittorrent kullanıcı adı ya da parolası geçersiz")
	}
	if c.Username == "" && c.Password != "" {
		return nil, invalid("qBittorrent parolası için kullanıcı adı gerekli")
	}
	c.Category = strings.TrimSpace(c.Category)
	if len(c.Category) > 256 {
		return nil, invalid("Kategori adı çok uzun")
	}
	if c.MaxErrored < 0 || c.MaxErrored > 100000 || c.MaxStalled < 0 || c.MaxStalled > 100000 {
		return nil, invalid("qBittorrent sınırları 0-100000 olmalı")
	}
	return encode(c), nil
}

func (qbittorrentChecker) Target(raw json.RawMessage) string {
	var c QBittorrentConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func qbittorrentStatus(code int) string {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("qBittorrent erişimi reddetti (HTTP %d): kullanıcı adı ve parolayı denetleyin", code)
	case code >= 300 && code < 400:
		return fmt.Sprintf("qBittorrent yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("qBittorrent yanıtı HTTP %d", code)
}

type qbTorrent struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

// qbittorrentVerdict torrent listesini değerlendirir (saf).
func qbittorrentVerdict(c QBittorrentConfig, version string, ts []qbTorrent) (bool, string) {
	var errored, stalled []string
	for _, t := range ts {
		name := truncate(t.Name, 60)
		switch t.State {
		case "error", "missingFiles":
			errored = append(errored, name)
		case "stalledDL":
			stalled = append(stalled, name)
		}
	}
	ver := ""
	if version != "" {
		ver = fmt.Sprintf(" (qBittorrent %s)", truncate(version, 30))
	}
	first := func(l []string) string {
		sort.Strings(l)
		if len(l) > 5 {
			l = l[:5]
		}
		return strings.Join(l, ", ")
	}
	if len(errored) > c.MaxErrored {
		return false, fmt.Sprintf("qBittorrent: %d/%d torrent hatalı: %s%s", len(errored), len(ts), first(errored), ver)
	}
	if c.MaxStalled > 0 && len(stalled) > c.MaxStalled {
		return false, fmt.Sprintf("qBittorrent: %d/%d torrent indirmede takıldı: %s%s", len(stalled), len(ts), first(stalled), ver)
	}
	if len(errored) > 0 {
		return true, fmt.Sprintf("qBittorrent: %d torrent, %d hatalı (sınır %d), %d takılı%s", len(ts), len(errored), c.MaxErrored, len(stalled), ver)
	}
	return true, fmt.Sprintf("qBittorrent: %d torrent, %d takılı%s", len(ts), len(stalled), ver)
}

func (qbittorrentChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c QBittorrentConfig
	json.Unmarshal(raw, &c)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar: jar,
		Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			DialContext:       netguard.DialContext,
			DisableKeepAlives: true,
			TLSClientConfig:   &tls.Config{InsecureSkipVerify: c.IgnoreTLS},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	start := time.Now()
	fail := func(m string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	// do isteği gönderir; ok=false ise msg iletidir. Referer, qBittorrent'in
	// CSRF denetimi için kendi adresi verilir.
	code := 0
	do := func(method, path string, form url.Values) ([]byte, string, bool) {
		var body io.Reader
		if form != nil {
			body = strings.NewReader(form.Encode())
		}
		req, err := http.NewRequestWithContext(ctx, method, c.URL+path, body)
		if err != nil {
			return nil, describeErr(ctx, err), false
		}
		req.Header.Set("Referer", c.URL+"/")
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, describeErr(ctx, err), false
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		code = resp.StatusCode
		if code != http.StatusOK && (form == nil || code != http.StatusNoContent) {
			return nil, qbittorrentStatus(code), false
		}
		return b, "", true
	}
	if c.Username != "" {
		b, m, ok := do(http.MethodPost, "/api/v2/auth/login", url.Values{"username": {c.Username}, "password": {c.Password}})
		if !ok && code == http.StatusForbidden {
			return fail("qBittorrent girişi engelledi (HTTP 403): çok fazla hatalı giriş yüzünden adres geçici olarak yasaklanmış olabilir; parolayı düzeltip yasağın bitmesini bekleyin")
		}
		if !ok {
			return fail(m)
		}
		if code != http.StatusNoContent && strings.TrimSpace(string(b)) != "Ok." {
			return fail("qBittorrent girişi başarısız: kullanıcı adı ya da parola yanlış")
		}
	}
	vb, m, ok := do(http.MethodGet, "/api/v2/app/version", nil)
	if !ok {
		return fail(m)
	}
	version := strings.TrimSpace(string(vb))
	if len(version) > 40 || strings.ContainsAny(version, "<{\n") {
		return fail("qBittorrent yanıtı okunamadı: adres qBittorrent WebUI değil olabilir")
	}
	path := "/api/v2/torrents/info"
	if c.Category != "" {
		path += "?category=" + url.QueryEscape(c.Category)
	}
	tb, m, ok := do(http.MethodGet, path, nil)
	if !ok {
		return fail(m)
	}
	var ts []qbTorrent
	if json.Unmarshal(tb, &ts) != nil {
		return fail("qBittorrent yanıtı okunamadı: adres qBittorrent WebUI değil olabilir")
	}
	if c.Category != "" && len(ts) == 0 {
		// Yanlış yazılan kategori de boş liste döner; sağlıklı sayılmamalı.
		cb, m, ok := do(http.MethodGet, "/api/v2/torrents/categories", nil)
		if !ok {
			return fail(m)
		}
		var cats map[string]json.RawMessage
		if json.Unmarshal(cb, &cats) == nil {
			if _, found := cats[c.Category]; !found {
				return fail(fmt.Sprintf("qBittorrent kategorisi bulunamadı: %s", c.Category))
			}
		}
	}
	up, msg := qbittorrentVerdict(c, version, ts)
	r := fail(msg)
	r.Up = up
	return r
}

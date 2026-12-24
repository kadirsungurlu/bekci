package check

import (
	"bytes"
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

// Deluge izleyicisi (Web JSON-RPC). POST <adres>/json: auth.login (web
// arayüzü parolası, oturum çerezi), web.connected (web arayüzü daemon'a
// bağlı mı), core.get_torrents_status state "Error" olan torrent sayısı
// max_errors değerini aşarsa down, ilk 5 ad iletide; min_free_mb > 0 ise
// core.get_free_space altına inince down. Sürüm daemon.info'dan (okunamazsa
// iletide yok). Yalnız okuma; yönlendirme izlenmez, parola iletiye girmez.

type DelugeConfig struct {
	URL       string `json:"url"`
	Password  string `json:"password"`
	MaxErrors int    `json:"max_errors"`
	MinFreeMB int64  `json:"min_free_mb"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type delugeChecker struct{}

func init() { Register("deluge", delugeChecker{}) }

func (delugeChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c DelugeConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "json")
	if c.URL == "" {
		return nil, invalid("Deluge adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Deluge adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	path := strings.TrimRight(u.Path, "/")
	// Web arayüzü adresi verildiyse JSON-RPC yolu eklenir.
	if !strings.HasSuffix(path, "/json") {
		path += "/json"
	}
	u.Path, u.RawPath = path, ""
	c.URL = u.String()
	if c.Password == "" || len(c.Password) > 1024 {
		return nil, invalid("Deluge web arayüzü parolası gerekli")
	}
	if c.MaxErrors < 0 || c.MaxErrors > 100000 {
		return nil, invalid("Deluge sınırı 0-100000 olmalı")
	}
	if c.MinFreeMB < 0 || c.MinFreeMB > 100000000 {
		return nil, invalid("Deluge boş disk sınırı 0-100000000 MB olmalı")
	}
	return encode(c), nil
}

func (delugeChecker) Target(raw json.RawMessage) string {
	var c DelugeConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func delugeStatus(code int) string {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("Deluge erişimi reddetti (HTTP %d)", code)
	case code == http.StatusNotFound:
		return "Deluge JSON-RPC ucu bulunamadı (HTTP 404): adresi denetleyin"
	case code >= 300 && code < 400:
		return fmt.Sprintf("Deluge yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("Deluge yanıtı HTTP %d", code)
}

type delugeTorrent struct {
	Name    string `json:"name"`
	State   string `json:"state"`
	Message string `json:"message"`
}

// delugeVerdict torrent listesini ve boş alanı değerlendirir (saf).
// freeMB < 0 ise boş alan okunamadı demektir.
func delugeVerdict(c DelugeConfig, version string, torrents map[string]delugeTorrent, freeMB int64) (bool, string) {
	ver := ""
	if version != "" {
		ver = fmt.Sprintf(" (Deluge %s)", truncate(version, 30))
	}
	var errs []string
	for _, t := range torrents {
		if strings.EqualFold(t.State, "Error") {
			errs = append(errs, truncate(t.Name, 60))
		}
	}
	if len(errs) > c.MaxErrors {
		sort.Strings(errs)
		first := errs
		if len(first) > 5 {
			first = first[:5]
		}
		return false, fmt.Sprintf("Deluge: %d/%d torrent hata durumunda: %s%s", len(errs), len(torrents), strings.Join(first, ", "), ver)
	}
	if c.MinFreeMB > 0 && freeMB < 0 {
		return false, fmt.Sprintf("Deluge boş alan bilgisi vermedi: indirme klasörünü denetleyin%s", ver)
	}
	if c.MinFreeMB > 0 && freeMB < c.MinFreeMB {
		return false, fmt.Sprintf("Deluge: boş disk %d MB, sınır %d MB%s", freeMB, c.MinFreeMB, ver)
	}
	if freeMB < 0 {
		return true, fmt.Sprintf("Deluge: %d torrent, %d hata durumunda (sınır %d)%s", len(torrents), len(errs), c.MaxErrors, ver)
	}
	return true, fmt.Sprintf("Deluge: %d torrent, %d hata durumunda (sınır %d), boş disk %d MB%s", len(torrents), len(errs), c.MaxErrors, freeMB, ver)
}

func (delugeChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c DelugeConfig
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
	const unreadable = "Deluge yanıtı okunamadı: adres Deluge web arayüzü değil olabilir"
	id := 0
	rpc := func(method string, params []any, out any) (string, bool) {
		id++
		body, _ := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
		if err != nil {
			return describeErr(ctx, err), false
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return describeErr(ctx, err), false
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return delugeStatus(resp.StatusCode), false
		}
		var env struct {
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(b, &env) != nil {
			return unreadable, false
		}
		if env.Error != nil {
			if strings.Contains(strings.ToLower(env.Error.Message), "not authenticated") {
				return "Deluge oturumu açılamadı: parolayı denetleyin", false
			}
			return fmt.Sprintf("Deluge RPC hatası: %s", truncate(env.Error.Message, 120)), false
		}
		if len(env.Result) == 0 || json.Unmarshal(env.Result, out) != nil {
			return unreadable, false
		}
		return "", true
	}
	var logged bool
	if m, ok := rpc("auth.login", []any{c.Password}, &logged); !ok {
		return fail(m)
	}
	if !logged {
		return fail("Deluge parolası reddedildi")
	}
	var connected bool
	if m, ok := rpc("web.connected", []any{}, &connected); !ok {
		return fail(m)
	}
	if !connected {
		// Web arayüzü her yeniden başladığında bağlantı düşer (default_daemon yoksa);
		// daemon'un kendisi kapalıysa bunu ayrıca söyle.
		var hosts [][]any
		if _, ok := rpc("web.get_hosts", []any{}, &hosts); ok && len(hosts) > 0 && len(hosts[0]) > 0 {
			var st []any
			if _, ok := rpc("web.get_host_status", []any{hosts[0][0]}, &st); ok && len(st) > 1 {
				switch st[1] {
				case "Offline":
					return fail("Deluge daemon'u çalışmıyor: web arayüzü ona ulaşamıyor")
				case "Online":
					return fail("Deluge web arayüzü daemon'a bağlı değil: daemon çalışıyor, Connection Manager'dan bağlanın ya da default_daemon ayarlayın")
				}
			}
		}
		return fail("Deluge web arayüzü daemon'a bağlı değil")
	}
	var version string
	// Deluge 2: daemon.get_version; 1.3: daemon.info.
	if _, ok := rpc("daemon.get_version", []any{}, &version); !ok {
		if _, ok := rpc("daemon.info", []any{}, &version); !ok {
			version = ""
		}
	}
	var torrents map[string]delugeTorrent
	if m, ok := rpc("core.get_torrents_status", []any{map[string]any{}, []string{"name", "state", "message"}}, &torrents); !ok {
		return fail(m)
	}
	freeMB := int64(-1)
	var free int64
	if _, ok := rpc("core.get_free_space", []any{}, &free); ok && free >= 0 {
		freeMB = free / (1 << 20)
	}
	up, msg := delugeVerdict(c, strings.TrimSpace(version), torrents, freeMB)
	r := fail(msg)
	r.Up = up
	return r
}

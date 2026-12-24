package check

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Transmission izleyicisi (RPC). POST <adres>/transmission/rpc; ilk istek
// 409 ile X-Transmission-Session-Id döner, istek bu başlıkla yinelenir.
// Kullanıcı verilirse Basic kimlik. session-get sürüm, torrent-get
// id,name,error,errorString: error != 0 olan torrent sayısı max_errored
// değerini aşarsa down, ilk 5 ad iletide. Yalnız okuma; yönlendirme
// izlenmez, parola iletiye girmez.

type TransmissionConfig struct {
	URL        string `json:"url"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	MaxErrored int    `json:"max_errored"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type transmissionChecker struct{}

func init() { Register("transmission", transmissionChecker{}) }

func (transmissionChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TransmissionConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(c.URL, "/index.html")
	if c.URL == "" {
		return nil, invalid("Transmission adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Transmission adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	path := strings.TrimRight(u.Path, "/")
	// Yalnız sunucu adresi verildiyse RPC yolu eklenir; özel rpc-url korunur.
	if path == "" || path == "/transmission" || path == "/transmission/web" {
		path = "/transmission/rpc"
	}
	u.Path, u.RawPath = path, ""
	c.URL = u.String()
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 256 || strings.ContainsAny(c.Username, "\r\n:") || len(c.Password) > 1024 {
		return nil, invalid("Transmission kullanıcı adı ya da parolası geçersiz")
	}
	if c.Username == "" && c.Password != "" {
		return nil, invalid("Transmission parolası için kullanıcı adı gerekli")
	}
	if c.MaxErrored < 0 || c.MaxErrored > 100000 {
		return nil, invalid("Transmission sınırı 0-100000 olmalı")
	}
	return encode(c), nil
}

func (transmissionChecker) Target(raw json.RawMessage) string {
	var c TransmissionConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func transmissionStatus(code int) string {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("Transmission erişimi reddetti (HTTP %d): kullanıcı adı, parola ve rpc-whitelist ayarını denetleyin", code)
	case code >= 300 && code < 400:
		return fmt.Sprintf("Transmission yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("Transmission yanıtı HTTP %d", code)
}

type trTorrent struct {
	Name        string `json:"name"`
	Error       int    `json:"error"`
	ErrorString string `json:"errorString"`
}

// transmissionVerdict torrent listesini değerlendirir (saf).
func transmissionVerdict(c TransmissionConfig, version string, ts []trTorrent) (bool, string) {
	var errored []string
	for _, t := range ts {
		if t.Error != 0 {
			errored = append(errored, truncate(t.Name, 60))
		}
	}
	ver := ""
	// "4.1.5 (004527f8d1)": derleme özeti iletiye yazılmaz.
	version, _, _ = strings.Cut(version, " (")
	if version != "" {
		ver = fmt.Sprintf(" (Transmission %s)", truncate(version, 30))
	}
	if len(errored) > c.MaxErrored {
		sort.Strings(errored)
		first := errored
		if len(first) > 5 {
			first = first[:5]
		}
		return false, fmt.Sprintf("Transmission: %d/%d torrent hatalı: %s%s", len(errored), len(ts), strings.Join(first, ", "), ver)
	}
	if len(errored) > 0 {
		return true, fmt.Sprintf("Transmission: %d torrent, %d hatalı (sınır %d)%s", len(ts), len(errored), c.MaxErrored, ver)
	}
	return true, fmt.Sprintf("Transmission: %d torrent, hatalı yok%s", len(ts), ver)
}

func (transmissionChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TransmissionConfig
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
	fail := func(m string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	const unreadable = "Transmission yanıtı okunamadı: adres Transmission RPC değil olabilir"
	session := ""
	// rpc bir RPC yöntemi çağırır; 409'da oturum kimliği alınıp bir kez yinelenir.
	rpc := func(method string, args any, out any) (string, bool) {
		body, _ := json.Marshal(map[string]any{"method": method, "arguments": args})
		for try := 0; try < 2; try++ {
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
			if err != nil {
				return describeErr(ctx, err), false
			}
			req.Header.Set("Content-Type", "application/json")
			if session != "" {
				req.Header.Set("X-Transmission-Session-Id", session)
			}
			if c.Username != "" {
				req.SetBasicAuth(c.Username, c.Password)
			}
			resp, err := client.Do(req)
			if err != nil {
				return describeErr(ctx, err), false
			}
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
			resp.Body.Close()
			if resp.StatusCode == http.StatusConflict {
				id := resp.Header.Get("X-Transmission-Session-Id")
				if id == "" || try > 0 {
					return unreadable, false
				}
				session = id
				continue
			}
			if resp.StatusCode != http.StatusOK {
				return transmissionStatus(resp.StatusCode), false
			}
			var env struct {
				Result    string          `json:"result"`
				Arguments json.RawMessage `json:"arguments"`
			}
			if json.Unmarshal(b, &env) != nil || env.Result == "" {
				return unreadable, false
			}
			if env.Result != "success" {
				return fmt.Sprintf("Transmission RPC hatası: %s", truncate(env.Result, 120)), false
			}
			if json.Unmarshal(env.Arguments, out) != nil {
				return unreadable, false
			}
			return "", true
		}
		return unreadable, false
	}
	var sess struct {
		Version string `json:"version"`
	}
	if m, ok := rpc("session-get", map[string]any{"fields": []string{"version"}}, &sess); !ok {
		return fail(m)
	}
	var tg struct {
		Torrents []trTorrent `json:"torrents"`
	}
	if m, ok := rpc("torrent-get", map[string]any{"fields": []string{"id", "name", "error", "errorString"}}, &tg); !ok {
		return fail(m)
	}
	up, msg := transmissionVerdict(c, strings.TrimSpace(sess.Version), tg.Torrents)
	r := fail(msg)
	r.Up = up
	return r
}

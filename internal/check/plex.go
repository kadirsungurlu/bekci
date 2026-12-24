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

// Plex Media Server izleyicisi. Kimliksiz GET /identity (Accept JSON) 200 ve
// sürümlü MediaContainer değilse down; açılıştaki veritabanı güncellemesi (503,
// state databaseMigration) ilerlemesiyle iletiye yazılır. Belirteç (X-Plex-Token) verilirse
// GET /status/sessions etkin akış ve dönüştürme sayısını verir; max_sessions
// > 0 iken akış sayısı bunu aşarsa down. GET /updater/status bekleyen
// güncellemeyi iletiye yazar (yalnız sunucu sahibi okuyabilir; hata yok
// sayılır). Yalnız okuma; yönlendirme izlenmez, belirteç iletiye girmez.

type PlexConfig struct {
	URL         string `json:"url"`
	Token       string `json:"token,omitempty"`
	MaxSessions int    `json:"max_sessions"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type plexChecker struct{}

func init() { Register("plex", plexChecker{}) }

func (plexChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PlexConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "web", "identity")
	if c.URL == "" {
		return nil, invalid("Plex adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Plex adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n \t\"") {
		return nil, invalid("Plex belirteci geçersiz")
	}
	if c.MaxSessions < 0 || c.MaxSessions > 10000 {
		return nil, invalid("En çok akış 0-10000 olmalı")
	}
	if c.MaxSessions > 0 && c.Token == "" {
		return nil, invalid("Plex akış sınırı için belirteç gerekli")
	}
	return encode(c), nil
}

func (plexChecker) Target(raw json.RawMessage) string {
	var c PlexConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// plexMaintenance 503 gövdesindeki bakım durumunu iletiye çevirir (saf); yoksa boş.
func plexMaintenance(body []byte) string {
	var r struct {
		Response struct {
			State    string `json:"state"`
			Progress int    `json:"progress"`
		} `json:"Response"`
	}
	if json.Unmarshal(body, &r) != nil || r.Response.State == "" {
		return ""
	}
	if r.Response.State == "databaseMigration" {
		return fmt.Sprintf("Plex açılıyor: veritabanı güncelleniyor (%%%d)", r.Response.Progress)
	}
	return "Plex bakımda ya da açılıyor (HTTP 503)"
}

// plexIdentity kimliksiz /identity yanıtından sürümü çıkarır (saf).
func plexIdentity(code int, body []byte) (string, string) {
	switch {
	case code >= 300 && code < 400:
		return "", fmt.Sprintf("Plex yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code == http.StatusNotFound:
		return "", "Plex kimlik ucu bulunamadı (HTTP 404): adresi denetleyin"
	case code == http.StatusServiceUnavailable && plexMaintenance(body) != "":
		return "", plexMaintenance(body)
	case code != http.StatusOK:
		return "", fmt.Sprintf("Plex yanıtı HTTP %d", code)
	}
	var r struct {
		MediaContainer *struct {
			Version string `json:"version"`
		} `json:"MediaContainer"`
	}
	if json.Unmarshal(body, &r) != nil || r.MediaContainer == nil || strings.TrimSpace(r.MediaContainer.Version) == "" {
		return "", "Plex yanıtı okunamadı: adres Plex değil olabilir"
	}
	return truncate(strings.TrimSpace(r.MediaContainer.Version), 60), ""
}

// plexAuthErr belirteçli uç hata kodunu iletiye çevirir.
func plexAuthErr(code int) string {
	switch {
	case code == http.StatusUnauthorized:
		return "Plex belirteci reddedildi (HTTP 401)"
	case code == http.StatusForbidden:
		return "Plex belirtecinin yetkisi yok (HTTP 403)"
	case code >= 300 && code < 400:
		return fmt.Sprintf("Plex yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("Plex API'si HTTP %d", code)
}

// plexSessions /status/sessions yanıtından akış ve dönüştürme sayısını verir (saf).
func plexSessions(body []byte) (streams, transcodes int, ok bool) {
	var r struct {
		MediaContainer *struct {
			Size     int `json:"size"`
			Metadata []struct {
				TranscodeSession *struct {
					VideoDecision string `json:"videoDecision"`
					AudioDecision string `json:"audioDecision"`
				} `json:"TranscodeSession"`
			} `json:"Metadata"`
		} `json:"MediaContainer"`
	}
	if json.Unmarshal(body, &r) != nil || r.MediaContainer == nil {
		return 0, 0, false
	}
	streams = r.MediaContainer.Size
	if n := len(r.MediaContainer.Metadata); n > streams {
		streams = n
	}
	for _, m := range r.MediaContainer.Metadata {
		if t := m.TranscodeSession; t != nil && (t.VideoDecision == "transcode" || t.AudioDecision == "transcode") {
			transcodes++
		}
	}
	return streams, transcodes, true
}

// plexUpdate /updater/status yanıtından mevcut sürümden farklı yeni sürümü verir (saf).
func plexUpdate(body []byte, current string) string {
	var r struct {
		MediaContainer *struct {
			Release []struct {
				Version string `json:"version"`
			} `json:"Release"`
		} `json:"MediaContainer"`
	}
	if json.Unmarshal(body, &r) != nil || r.MediaContainer == nil {
		return ""
	}
	for _, rel := range r.MediaContainer.Release {
		v := strings.TrimSpace(rel.Version)
		if v != "" && v != current {
			return truncate(v, 60)
		}
	}
	return ""
}

func (plexChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c PlexConfig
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
	get := func(path string, auth bool) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		if auth && c.Token != "" {
			req.Header.Set("X-Plex-Token", c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, body, err
	}
	start := time.Now()
	code, body, err := get("/identity", false)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	version, emsg := plexIdentity(code, body)
	if emsg != "" {
		return Result{Up: false, PingMs: ping, Message: emsg}
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	verMsg := fmt.Sprintf("Plex sürümü %s", version)
	if c.Token == "" {
		return Result{Up: true, PingMs: ping, Message: "Plex çalışıyor" + "; " + verMsg}
	}
	code, body, err = get("/status/sessions", true)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	if code != http.StatusOK {
		return fail(plexAuthErr(code))
	}
	streams, transcodes, ok := plexSessions(body)
	if !ok {
		return fail("Plex akış yanıtı okunamadı")
	}
	if c.MaxSessions > 0 && streams > c.MaxSessions {
		return fail(fmt.Sprintf("Plex: %d akış, sınır %d (%d dönüştürme)", streams, c.MaxSessions, transcodes))
	}
	msg := fmt.Sprintf("Plex çalışıyor: %d akış, %d dönüştürme", streams, transcodes)
	if code, body, err = get("/updater/status", true); err == nil && code == http.StatusOK {
		if v := plexUpdate(body, version); v != "" {
			msg += "; " + fmt.Sprintf("Plex güncellemesi var: %s", v)
		}
	}
	msg += "; " + verMsg
	return Result{Up: true, PingMs: ping, Message: msg}
}

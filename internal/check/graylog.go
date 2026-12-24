package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Graylog. Önce kimliksiz GET /api/system/lbstatus (düz metin ALIVE / THROTTLED / DEAD;
// DEAD 503 döner, yük dengeleyiciden çıkarılmış düğüm): DEAD çalışmıyor, THROTTLED iletiye
// yazılır. Sonra GET /api/system/indexer/cluster/health (kimlikli; API belirteci Basic
// <belirteç>:token, yoksa kullanıcı adı + parola): {"status":"green","shards":{"active":..,
// "initializing":..,"relocating":..,"unassigned":..}}. red çalışmıyor; yellow iletiye yazılır,
// yellow_down açıksa çalışmıyor. Sağlıklıyken GET /api/system sürümü ve is_processing false
// ise "işleme duraklatılmış" notu iletiye eklenir. Yönlendirme izlenmez.

type GraylogConfig struct {
	URL        string `json:"url"` // ör. https://graylog.ornek.com
	Token      string `json:"token,omitempty"`
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	YellowDown bool   `json:"yellow_down"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type graylogChecker struct{}

func init() { Register("graylog", graylogChecker{}) }

func (graylogChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GraylogConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Tarayıcıdan kopyalanan pano adresi (/search, /streams, /system/overview, ...) köke iner.
	c.URL = panoKoku(c.URL, "search", "streams", "system", "alerts", "dashboards", "welcome", "sources", "security", "event-definitions", "inputs")
	c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, "/api"), "/")
	c.Token = strings.TrimSpace(c.Token)
	c.Username = strings.TrimSpace(c.Username)
	if c.URL == "" {
		return nil, invalid("Graylog adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Graylog adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if strings.ContainsAny(c.Username, ": \t") || len(c.Username) > 256 {
		return nil, invalid("Graylog kullanıcı adı boşluk ve iki nokta içermemeli")
	}
	if c.Token == "" && c.Username == "" {
		return nil, invalid("Graylog API belirteci ya da kullanıcı adı gerekli")
	}
	if c.Token != "" {
		c.Username, c.Password = "", ""
	}
	return encode(c), nil
}

func (graylogChecker) Target(raw json.RawMessage) string {
	var c GraylogConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (graylogChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GraylogConfig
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
		// lbstatus düz metin döner; Accept: application/json ile Graylog 406 verir.
		if auth {
			req.Header.Set("Accept", "application/json")
		} else {
			req.Header.Set("Accept", "text/plain, */*")
		}
		if auth {
			if c.Token != "" {
				req.SetBasicAuth(c.Token, "token")
			} else {
				req.SetBasicAuth(c.Username, c.Password)
			}
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return resp.StatusCode, body, nil
	}
	clip := func(s string, n int) string {
		s = strings.Join(strings.Fields(s), " ")
		if len(s) > n {
			s = s[:n] + "..."
		}
		return s
	}
	start := time.Now()
	code, body, err := get("/api/system/lbstatus", false)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	switch {
	case code == http.StatusNotFound:
		return fail("Graylog durum ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Graylog yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code == http.StatusNotAcceptable:
		return fail("Graylog durum ucu HTTP 406 verdi: adres Graylog API'si değil olabilir")
	}
	lb := strings.ToUpper(strings.TrimSpace(string(body)))
	lb = strings.Trim(lb, `"`)
	var notes []string
	switch lb {
	case "ALIVE":
	case "THROTTLED":
		notes = append(notes, "yük dengeleyici durumu THROTTLED")
	case "DEAD":
		return fail("Graylog düğümü DEAD: yük dengeleyiciden çıkarılmış")
	default:
		if code != http.StatusOK {
			return fail(fmt.Sprintf("Graylog yanıtı HTTP %d", code))
		}
		return fail("Graylog durum yanıtı okunamadı: adres Graylog değil olabilir")
	}

	code, body, err = get("/api/system/indexer/cluster/health", true)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) || os.IsTimeout(err) {
			// Graylog 7, MongoDB kapalıyken kimlikli isteği yanıtlamadan bekletir;
			// kimliksiz durum ucu ALIVE kalır (SAĞLAM-40e).
			return fail("Graylog kimlikli isteğe yanıt vermedi (durum ucu ALIVE): MongoDB erişilemiyor olabilir")
		}
		return fail(describeErr(ctx, err))
	}
	switch {
	case code == http.StatusUnauthorized:
		return fail("Graylog kimlik doğrulaması başarısız (HTTP 401): belirteci ya da parolayı denetleyin")
	case code == http.StatusForbidden:
		return fail("Graylog yetki vermedi (HTTP 403): kullanıcıya indexercluster:read izni gerekli")
	}
	var h struct {
		Status *string `json:"status"`
		Shards struct {
			Active       int `json:"active"`
			Initializing int `json:"initializing"`
			Relocating   int `json:"relocating"`
			Unassigned   int `json:"unassigned"`
		} `json:"shards"`
	}
	if json.Unmarshal(body, &h) != nil || h.Status == nil {
		if code != http.StatusOK {
			// OpenSearch kapalıyken 500 {"message":"Couldn't read Elasticsearch cluster health"}
			var e struct {
				Message string `json:"message"`
			}
			if json.Unmarshal(body, &e) == nil && e.Message != "" {
				return fail(fmt.Sprintf("Graylog dizin kümesine (OpenSearch) ulaşamıyor (HTTP %d): %s", code, clip(e.Message, 160)))
			}
			return fail(fmt.Sprintf("Graylog dizin kümesi yanıtı HTTP %d", code))
		}
		return fail("Graylog dizin kümesi sağlık yanıtı okunamadı")
	}
	st := strings.ToLower(strings.TrimSpace(*h.Status))
	switch st {
	case "green":
	case "yellow":
		if c.YellowDown {
			return fail(fmt.Sprintf("Graylog dizin kümesi yellow: %d atanmamış, %d başlatılan parça", h.Shards.Unassigned, h.Shards.Initializing))
		}
		notes = append(notes, fmt.Sprintf("dizin kümesi yellow (%d atanmamış parça)", h.Shards.Unassigned))
	case "red":
		return fail(fmt.Sprintf("Graylog dizin kümesi red: %d atanmamış parça", h.Shards.Unassigned))
	default:
		return fail(fmt.Sprintf("Graylog dizin kümesi durumu %s", clip(*h.Status, 20)))
	}

	ver := ""
	if vc, vb, err := get("/api/system", true); err == nil && vc == http.StatusOK {
		var s struct {
			Version      string `json:"version"`
			IsProcessing *bool  `json:"is_processing"`
		}
		if json.Unmarshal(vb, &s) == nil {
			v := s.Version
			if i := strings.IndexAny(v, "+ "); i > 0 {
				v = v[:i]
			}
			ver = clip(v, 40)
			if s.IsProcessing != nil && !*s.IsProcessing {
				notes = append(notes, "mesaj işleme duraklatılmış")
			}
		}
	}
	n := strings.Join(notes, "; ")
	switch {
	case ver != "" && n != "":
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Graylog %s çalışıyor, uyarı: %s", ver, n)}
	case n != "":
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Graylog çalışıyor, uyarı: %s", n)}
	case ver != "":
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Graylog %s çalışıyor, dizin kümesi green (%d parça)", ver, h.Shards.Active)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Graylog çalışıyor, dizin kümesi green (%d parça)", h.Shards.Active)}
}

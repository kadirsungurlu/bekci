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

// Listmonk (varsayılan 9000). Kimliksiz GET /health (yoksa /api/health): 200
// {"data":true} çalışıyor; ardından GET /api/public/lists ile veritabanı sınanır.
// İsteğe bağlı API kullanıcısı + belirteç verilirse GET /api/config
// "Authorization: token <kullanıcı>:<belirteç>" ile okunur: sürüm iletiye
// eklenir, needs_restart true ise iletide belirtilir (çalışıyor sayılır);
// 401/403 kimlik reddi olarak çalışmıyor sayılır. Yönlendirme izlenmez.

type ListmonkConfig struct {
	URL       string `json:"url"` // ör. http://10.0.0.5:9000
	APIUser   string `json:"api_user,omitempty"`
	Token     string `json:"token,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type listmonkChecker struct{}

func init() { Register("listmonk", listmonkChecker{}) }

func (listmonkChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ListmonkConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "admin", "subscription", "api", "health")
	c.APIUser = strings.TrimSpace(c.APIUser)
	c.Token = strings.TrimSpace(c.Token)
	if c.URL == "" {
		return nil, invalid("Listmonk adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Listmonk adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if strings.ContainsAny(c.APIUser, ": \t") || len(c.APIUser) > 256 {
		return nil, invalid("Listmonk API kullanıcı adı boşluk ve iki nokta içermemeli")
	}
	if (c.APIUser == "") != (c.Token == "") {
		return nil, invalid("Listmonk API kullanıcı adı ve belirteç birlikte verilmeli")
	}
	if len(c.Token) > 1024 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Listmonk belirteci geçersiz")
	}
	return encode(c), nil
}

func (listmonkChecker) Target(raw json.RawMessage) string {
	var c ListmonkConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (listmonkChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ListmonkConfig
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
		if auth {
			req.Header.Set("Authorization", "token "+c.APIUser+":"+c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return resp.StatusCode, body, nil
	}
	start := time.Now()
	// /api/health yeni sürümlerde oturum ister; kimliksiz uç /health'tir.
	code, body, err := get("/health", false)
	if err == nil && code == http.StatusNotFound {
		code, body, err = get("/api/health", false)
	}
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	var h struct {
		Data    *bool  `json:"data"`
		Message string `json:"message"`
	}
	jsonOK := json.Unmarshal(body, &h) == nil
	switch {
	case code == http.StatusNotFound:
		return fail("Listmonk sağlık ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Listmonk yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code != http.StatusOK:
		if jsonOK && strings.TrimSpace(h.Message) != "" {
			return fail(fmt.Sprintf("Listmonk sağlıksız (HTTP %d): %s", code, truncate(strings.TrimSpace(h.Message), 120)))
		}
		return fail(fmt.Sprintf("Listmonk yanıtı HTTP %d", code))
	case !jsonOK || h.Data == nil:
		return fail("Listmonk sağlık yanıtı okunamadı: adres Listmonk değil olabilir")
	case !*h.Data:
		return fail("Listmonk sağlıksız bildirdi (data false)")
	}
	// Sağlık ve yapılandırma uçları veritabanı kapalıyken de 200 döner; herkese
	// açık liste ucu veritabanına gerçekten sorar.
	dc, db, derr := get("/api/public/lists", false)
	if derr != nil {
		r := down(describeErr(ctx, derr))
		r.PingMs = ping
		return r
	}
	if dc == http.StatusBadRequest || dc >= 500 {
		var e struct {
			Message string `json:"message"`
		}
		json.Unmarshal(db, &e)
		if m := truncate(strings.TrimSpace(e.Message), 120); m != "" {
			return fail(fmt.Sprintf("Listmonk veritabanını okuyamıyor (HTTP %d): %s", dc, m))
		}
		return fail(fmt.Sprintf("Listmonk veritabanını okuyamıyor (HTTP %d)", dc))
	}
	var lists []json.RawMessage
	dbOK := dc == http.StatusOK && json.Unmarshal(db, &lists) == nil
	if c.APIUser == "" {
		if !dbOK {
			return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Listmonk çalışıyor, veritabanı denetlenemedi (HTTP %d)", dc)}
		}
		return Result{Up: true, PingMs: ping, Message: "Listmonk çalışıyor"}
	}
	cc, cb, cerr := get("/api/config", true)
	if cerr != nil {
		r := down(describeErr(ctx, cerr))
		r.PingMs = ping
		return r
	}
	switch {
	case cc == http.StatusUnauthorized || cc == http.StatusForbidden:
		return fail(fmt.Sprintf("Listmonk API kimliği reddedildi (HTTP %d): kullanıcı adı ve belirteci denetleyin", cc))
	case cc != http.StatusOK:
		return fail(fmt.Sprintf("Listmonk yapılandırma ucu HTTP %d", cc))
	}
	var cfg struct {
		Data struct {
			Version      string `json:"version"`
			NeedsRestart bool   `json:"needs_restart"`
		} `json:"data"`
	}
	if json.Unmarshal(cb, &cfg) != nil {
		return fail("Listmonk yapılandırma yanıtı okunamadı")
	}
	v := truncate(strings.TrimSpace(cfg.Data.Version), 40)
	switch {
	case v != "" && cfg.Data.NeedsRestart:
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Listmonk çalışıyor (sürüm %s), ayar değişikliği için yeniden başlatma bekliyor", v)}
	case v != "":
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Listmonk çalışıyor (sürüm %s)", v)}
	case cfg.Data.NeedsRestart:
		return Result{Up: true, PingMs: ping, Message: "Listmonk çalışıyor, ayar değişikliği için yeniden başlatma bekliyor"}
	}
	return Result{Up: true, PingMs: ping, Message: "Listmonk çalışıyor"}
}

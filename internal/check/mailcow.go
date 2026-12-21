package check

import (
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

// mailcow izleyicisi. X-API-Key (salt okunur anahtar yeterli) ile
// GET /api/v1/get/status/containers okunur: state "running" olmayan kapsayıcı
// sayısı max_stopped (0) sınırını aşarsa down, ilk 5 ad iletide; ignore
// (virgüllü ad parçaları) eşleşen kapsayıcılar sayılmaz. max_queue > 0 ise
// GET /api/v1/get/mailq/all öğe sayısı sınırı aşarsa down, ertelenenler
// iletide. Sürüm /api/v1/get/status/version (hata yok sayılır). Yalnız okuma;
// yönlendirme izlenmez, anahtar iletiye girmez.

type MailcowConfig struct {
	URL        string `json:"url"`
	APIKey     string `json:"api_key"`
	MaxStopped int    `json:"max_stopped"`
	MaxQueue   int    `json:"max_queue"`
	Ignore     string `json:"ignore"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type mailcowChecker struct{}

func init() { Register("mailcow", mailcowChecker{}) }

func (mailcowChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	c := MailcowConfig{MaxQueue: -1}
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, "/api/v1"), "/")
	if c.URL == "" {
		return nil, invalid("mailcow adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("mailcow adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if c.APIKey == "" {
		return nil, invalid("mailcow API anahtarı gerekli")
	}
	if len(c.APIKey) > 256 || strings.ContainsAny(c.APIKey, "\r\n ") {
		return nil, invalid("mailcow API anahtarı geçersiz")
	}
	if c.MaxStopped < 0 || c.MaxStopped > 100 {
		return nil, invalid("mailcow çalışmayan kapsayıcı sınırı 0-100 olmalı")
	}
	if c.MaxQueue == -1 {
		c.MaxQueue = 100
	}
	if c.MaxQueue < 0 || c.MaxQueue > 1_000_000 {
		return nil, invalid("mailcow kuyruk sınırı 0-1000000 olmalı")
	}
	var ign []string
	for _, p := range strings.Split(c.Ignore, ",") {
		if p = strings.TrimSpace(p); p != "" {
			ign = append(ign, p)
		}
	}
	c.Ignore = strings.Join(ign, ",")
	if len(c.Ignore) > 500 {
		return nil, invalid("mailcow yok sayılan kapsayıcı listesi çok uzun")
	}
	return encode(c), nil
}

func (mailcowChecker) Target(raw json.RawMessage) string {
	var c MailcowConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// mailcowHTTP ortak HTTP durum iletisi; boş dönerse 200.
func mailcowHTTP(code int) string {
	switch {
	case code == http.StatusOK:
		return ""
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("mailcow API anahtarını reddetti (HTTP %d): anahtarı ve API'ye izinli IP listesini denetleyin", code)
	case code == http.StatusNotFound:
		return "mailcow API ucu bulunamadı (HTTP 404): adres mailcow arayüzü olmalı"
	case code >= 300 && code < 400:
		return fmt.Sprintf("mailcow yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("mailcow yanıtı HTTP %d", code)
}

// mailcowAuthErr gövdedeki {"type":"error","msg":"authentication failed"} biçimini yakalar.
func mailcowAuthErr(body []byte) bool {
	var e struct {
		Type string `json:"type"`
		Msg  string `json:"msg"`
	}
	if json.Unmarshal(body, &e) != nil {
		return false
	}
	return e.Type == "error" && strings.Contains(strings.ToLower(e.Msg), "auth")
}

// mailcowContainers kapsayıcı durum yanıtını değerlendirir (saf). ok=false ise
// ileti down nedenidir; ok=true ise özet iletidir.
func mailcowContainers(c MailcowConfig, code int, body []byte) (bool, string) {
	if m := mailcowHTTP(code); m != "" {
		return false, m
	}
	if mailcowAuthErr(body) {
		return false, "mailcow API anahtarını reddetti: anahtarı ve API'ye izinli IP listesini denetleyin"
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(body, &raw) != nil {
		return false, "mailcow yanıtı okunamadı: adres mailcow değil olabilir"
	}
	var ign []string
	if c.Ignore != "" {
		ign = strings.Split(strings.ToLower(c.Ignore), ",")
	}
	names := make([]string, 0, len(raw))
	for k := range raw {
		names = append(names, k)
	}
	sort.Strings(names)
	total := 0
	var stopped []string
	for _, k := range names {
		var ct struct {
			Container string `json:"container"`
			State     string `json:"state"`
		}
		if json.Unmarshal(raw[k], &ct) != nil {
			continue
		}
		name := strings.TrimSpace(ct.Container)
		if name == "" {
			name = k
		}
		skip := false
		for _, p := range ign {
			if strings.Contains(strings.ToLower(name), p) {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		total++
		if !strings.EqualFold(strings.TrimSpace(ct.State), "running") {
			stopped = append(stopped, truncate(name, 60))
		}
	}
	if total == 0 {
		return false, "mailcow kapsayıcı listesi boş"
	}
	if len(stopped) > c.MaxStopped {
		list := strings.Join(stopped, ", ")
		if len(stopped) > 5 {
			list = strings.Join(stopped[:5], ", ") + ", ..."
		}
		return false, fmt.Sprintf("mailcow'da %d/%d kapsayıcı çalışmıyor (sınır %d): %s", len(stopped), total, c.MaxStopped, list)
	}
	msg := fmt.Sprintf("mailcow çalışıyor: %d/%d kapsayıcı", total-len(stopped), total)
	if len(stopped) > 0 {
		msg += "; " + fmt.Sprintf("Çalışmayan kapsayıcılar sınır içinde: %s", strings.Join(stopped, ", "))
	}
	return true, msg
}

// mailcowQueue posta kuyruğu yanıtını değerlendirir (saf).
func mailcowQueue(c MailcowConfig, code int, body []byte) (bool, string) {
	if m := mailcowHTTP(code); m != "" {
		return false, m
	}
	var items []struct {
		Queue string `json:"queue_name"`
	}
	if json.Unmarshal(body, &items) != nil {
		if mailcowAuthErr(body) {
			return false, "mailcow API anahtarını reddetti: anahtarı ve API'ye izinli IP listesini denetleyin"
		}
		return false, "mailcow posta kuyruğu okunamadı"
	}
	deferred := 0
	for _, it := range items {
		if strings.EqualFold(it.Queue, "deferred") {
			deferred++
		}
	}
	if len(items) > c.MaxQueue {
		return false, fmt.Sprintf("mailcow posta kuyruğunda %d ileti var, %d ertelenmiş (sınır %d)", len(items), deferred, c.MaxQueue)
	}
	return true, fmt.Sprintf("Posta kuyruğu %d ileti, %d ertelenmiş", len(items), deferred)
}

func (mailcowChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c MailcowConfig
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
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("X-API-Key", c.APIKey)
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		return resp.StatusCode, body, nil
	}
	start := time.Now()
	code, body, err := get("/api/v1/get/status/containers")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	ok, msg := mailcowContainers(c, code, body)
	if !ok {
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	parts := []string{msg}
	if c.MaxQueue > 0 {
		code, body, err := get("/api/v1/get/mailq/all")
		if err != nil {
			return Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
		}
		qok, qmsg := mailcowQueue(c, code, body)
		if !qok {
			return Result{Up: false, PingMs: ping, Message: qmsg}
		}
		parts = append(parts, qmsg)
	}
	if code, body, err := get("/api/v1/get/status/version"); err == nil && code == http.StatusOK {
		var v struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(body, &v) == nil && strings.TrimSpace(v.Version) != "" {
			parts = append(parts, fmt.Sprintf("mailcow sürümü %s", truncate(strings.TrimSpace(v.Version), 40)))
		}
	}
	return Result{Up: true, PingMs: ping, Message: strings.Join(parts, "; ")}
}

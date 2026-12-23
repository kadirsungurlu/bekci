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

// Coolify izleyicisi. GET /api/v1/applications "Authorization: Bearer" ile okunur
// (yalnız okuma yetkili API belirteci yeter; Ayarlar > API erişimi açık olmalı).
// status "durum:sağlık" biçimindedir (running:healthy, running:unknown,
// exited:unhealthy, degraded:unhealthy). exited/degraded ya da unhealthy olan
// uygulama sayısı max_unhealthy sınırını aşarsa down; ilk 5 adı iletide.
// ignore_exited açıksa durdurulmuş (exited) uygulamalar sayılmaz. names (virgülle,
// sonda * önek) süzgeci yalnız o uygulamaları sayar. Sağlıklıyken /api/v1/version
// sürümü iletiye eklenir. Yönlendirme izlenmez.

type CoolifyConfig struct {
	URL          string `json:"url"`             // ör. https://coolify.ornek.com
	Token        string `json:"token,omitempty"` // API belirteci (Bearer)
	Names        string `json:"names,omitempty"`
	MaxUnhealthy int    `json:"max_unhealthy"`
	IgnoreExited bool   `json:"ignore_exited,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type coolifyChecker struct{}

func init() { Register("coolify", coolifyChecker{}) }

func (coolifyChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CoolifyConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimSuffix(c.URL, "/api/v1/applications")
	c.URL = strings.TrimSuffix(c.URL, "/api/v1")
	c.URL = strings.TrimSuffix(c.URL, "/api")
	c.URL = strings.TrimRight(c.URL, "/")
	if c.URL == "" {
		return nil, invalid("Coolify adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Coolify adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	c.Token = strings.TrimSpace(strings.TrimPrefix(c.Token, "Bearer "))
	if c.Token == "" {
		return nil, invalid("Coolify API belirteci gerekli")
	}
	if len(c.Token) > 8192 || strings.ContainsAny(c.Token, "\r\n \t") {
		return nil, invalid("Coolify API belirteci geçersiz")
	}
	parts := argocdList(c.Names)
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
		return nil, invalid("Coolify uygulama süzgeci çok uzun")
	}
	c.Names = strings.Join(parts, ",")
	if c.MaxUnhealthy < 0 || c.MaxUnhealthy > 100000 {
		return nil, invalid("En çok sağlıksız uygulama 0-100000 olmalı")
	}
	return encode(c), nil
}

func (coolifyChecker) Target(raw json.RawMessage) string {
	var c CoolifyConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// coolifyVerdict uygulama listesi yanıtını değerlendirir (saf).
func coolifyVerdict(c CoolifyConfig, code int, ctype string, body []byte) (bool, string) {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return false, fmt.Sprintf("Coolify API belirteci reddedildi (HTTP %d): belirteci ve API erişiminin açık olduğunu denetleyin", code)
	case code == http.StatusNotFound:
		return false, "Coolify API ucu bulunamadı (HTTP 404): adresi denetleyin"
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Coolify yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code != http.StatusOK:
		return false, fmt.Sprintf("Coolify yanıtı HTTP %d", code)
	}
	var apps []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &apps) != nil {
		return false, "Coolify yanıtı okunamadı: adres Coolify API'si değil olabilir"
	}
	var names []string
	if c.Names != "" {
		names = strings.Split(c.Names, ",")
	}
	total, exited, starting := 0, 0, 0
	var bad []string
	for _, a := range apps {
		if !netbirdMatch(names, a.Name) {
			continue
		}
		total++
		st := strings.ToLower(strings.TrimSpace(a.Status))
		state, health, _ := strings.Cut(st, ":")
		state = strings.TrimSuffix(state, ")")
		if i := strings.IndexByte(state, '('); i >= 0 {
			state = state[:i]
		}
		name := truncate(a.Name, 60)
		switch {
		case strings.HasPrefix(state, "exited") || strings.HasPrefix(state, "stopped"):
			exited++
			if !c.IgnoreExited {
				bad = append(bad, name+" ("+st+")")
			}
		case strings.HasPrefix(state, "degraded") || health == "unhealthy":
			bad = append(bad, name+" ("+st+")")
		case strings.HasPrefix(state, "starting") || strings.HasPrefix(state, "restarting"):
			starting++
		}
	}
	if total == 0 && names != nil {
		return false, "Coolify: süzgece uyan uygulama yok"
	}
	if len(bad) > c.MaxUnhealthy {
		list := bad
		if len(list) > 5 {
			list = list[:5]
		}
		return false, fmt.Sprintf("Coolify: %d/%d uygulama sağlıksız: %s", len(bad), total, strings.Join(list, ", "))
	}
	extra := len(bad) > 0 || starting > 0 || (exited > 0 && c.IgnoreExited)
	stopped := 0
	if c.IgnoreExited {
		stopped = exited
	}
	if extra {
		return true, fmt.Sprintf("Coolify çalışıyor: %d uygulama, %d sağlıksız, %d durdurulmuş, %d başlıyor", total, len(bad), stopped, starting)
	}
	msg := fmt.Sprintf("Coolify çalışıyor: %d uygulama", total)
	return true, msg
}

// coolifyVersion /api/v1/version gövdesinden sürümü çıkarır (düz metin ya da JSON dize).
func coolifyVersion(body []byte) string {
	v := strings.TrimSpace(string(body))
	var s string
	if json.Unmarshal(body, &s) == nil {
		v = strings.TrimSpace(s)
	}
	if v == "" || len(v) > 40 || strings.ContainsAny(v, "<>{}[] \r\n\t") {
		return ""
	}
	return v
}

func (coolifyChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CoolifyConfig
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
	get := func(path string, limit int64) (int, string, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, "", nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Bearer "+c.Token)
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
	}
	start := time.Now()
	code, ctype, body, err := get("/api/v1/applications", 32<<20)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	ping := time.Since(start).Milliseconds()
	up, msg := coolifyVerdict(c, code, ctype, body)
	if up {
		if vc, _, vb, err := get("/api/v1/version", 4096); err == nil && vc == http.StatusOK {
			if v := coolifyVersion(vb); v != "" {
				msg += "; " + fmt.Sprintf("Coolify sürümü %s", v)
			}
		}
	}
	return Result{Up: up, PingMs: ping, Message: msg}
}

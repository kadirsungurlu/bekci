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
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Beszel izleyicisi (hafif sunucu izleme merkezi, PocketBase üstünde).
// POST /api/collections/users/auth-with-password ile kullanıcı/parola girilir,
// dönen belirteçle GET /api/collections/systems/records okunur (kullanıcının
// görebildiği sistemler). status "down" olan sistem sayısı max_down sınırını
// aşarsa down; ilk 5 adı iletide. "paused" sayılmaz, "pending" iletiye yazılır.
// names süzgeci (virgülle, sonda * önek) yalnız o sistemleri sayar; uyan yoksa
// down. Yönlendirme izlenmez.

type BeszelConfig struct {
	URL       string `json:"url"`                // ör. https://beszel.ornek.com
	Username  string `json:"username"`           // kullanıcı e-postası
	Password  string `json:"password,omitempty"` // kullanıcı parolası
	Names     string `json:"names,omitempty"`    // virgülle sistem adları, sonda * önek
	MaxDown   int    `json:"max_down"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type beszelChecker struct{}

func init() { Register("beszel", beszelChecker{}) }

func (beszelChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c BeszelConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "_", "api", "system", "containers", "smart", "settings", "login", "forgot-password", "request-otp")
	if c.URL == "" {
		return nil, invalid("Beszel adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Beszel adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" || c.Password == "" {
		return nil, invalid("Beszel kullanıcı adı ve parolası gerekli")
	}
	if len(c.Username) > 320 || len(c.Password) > 1024 || strings.ContainsAny(c.Username, "\r\n") {
		return nil, invalid("Beszel kullanıcı adı ya da parolası geçersiz")
	}
	var parts []string
	for _, p := range strings.Split(c.Names, ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
		return nil, invalid("Beszel sistem süzgeci çok uzun")
	}
	c.Names = strings.Join(parts, ",")
	if c.MaxDown < 0 || c.MaxDown > 100000 {
		return nil, invalid("En çok çalışmayan sistem 0-100000 olmalı")
	}
	return encode(c), nil
}

func (beszelChecker) Target(raw json.RawMessage) string {
	var c BeszelConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type beszelSystem struct {
	Name   string  `json:"name"`
	Host   string  `json:"host"`
	Status *string `json:"status"`
}

// beszelAuthVerdict giriş yanıtından belirteci çıkarır (saf).
func beszelAuthVerdict(code int, body []byte) (string, string) {
	switch {
	case code == http.StatusBadRequest || code == http.StatusUnauthorized || code == http.StatusForbidden:
		return "", fmt.Sprintf("Beszel girişi reddedildi (HTTP %d): kullanıcı adını ve parolayı denetleyin", code)
	case code == http.StatusNotFound:
		return "", "Beszel giriş ucu bulunamadı (HTTP 404): adresi denetleyin"
	case code >= 300 && code < 400:
		return "", fmt.Sprintf("Beszel yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code != http.StatusOK:
		return "", fmt.Sprintf("Beszel yanıtı HTTP %d", code)
	}
	var resp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &resp); err != nil || resp.Token == "" {
		return "", "Beszel yanıtı okunamadı: adres Beszel değil olabilir"
	}
	return resp.Token, ""
}

// beszelVerdict sistem listesini değerlendirir (saf).
func beszelVerdict(c BeszelConfig, code int, body []byte) (bool, string) {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return false, fmt.Sprintf("Beszel sistem listesi reddedildi (HTTP %d)", code)
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Beszel yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code != http.StatusOK:
		return false, fmt.Sprintf("Beszel yanıtı HTTP %d", code)
	}
	var resp struct {
		Items []beszelSystem `json:"items"`
	}
	if err := json.Unmarshal(body, &resp); err != nil || resp.Items == nil {
		return false, "Beszel yanıtı okunamadı: adres Beszel değil olabilir"
	}
	var filter []string
	if c.Names != "" {
		filter = strings.Split(c.Names, ",")
	}
	total, paused, pending := 0, 0, 0
	var bad []string
	for _, s := range resp.Items {
		if s.Status == nil {
			return false, "Beszel yanıtı okunamadı: adres Beszel değil olabilir"
		}
		name := s.Name
		if name == "" {
			name = s.Host
		}
		if !netbirdMatch(filter, name) {
			continue
		}
		switch *s.Status {
		case "paused":
			paused++
			continue
		case "down":
			bad = append(bad, truncate(name, 60))
		case "pending":
			pending++
		}
		total++
	}
	if total == 0 && paused == 0 {
		if len(filter) > 0 {
			return false, "Beszel: süzgece uyan sistem yok"
		}
		// Kullanıcıyla paylaşılmamış sistemler listede görünmez.
		return false, "Beszel: bu kullanıcının gördüğü sistem yok"
	}
	if len(bad) > c.MaxDown {
		list := bad
		if len(list) > 5 {
			list = list[:5]
		}
		return false, fmt.Sprintf("Beszel: %d/%d sistem çalışmıyor: %s", len(bad), total, strings.Join(list, ", "))
	}
	if len(bad) > 0 || pending > 0 || paused > 0 {
		return true, fmt.Sprintf("Beszel çalışıyor: %d sistem, %d çalışmıyor, %d bekliyor, %d duraklatılmış", total, len(bad), pending, paused)
	}
	return true, fmt.Sprintf("Beszel çalışıyor: %d sistem", total)
}

func (beszelChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c BeszelConfig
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
	fail := func(err error) Result {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	creds, _ := json.Marshal(map[string]string{"identity": c.Username, "password": c.Password})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/api/collections/users/auth-with-password", bytes.NewReader(creds))
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return fail(err)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	token, msg := beszelAuthVerdict(resp.StatusCode, body)
	if token == "" {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: msg}
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/collections/systems/records?perPage=1000&fields=name,host,status", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", token)
	resp, err = client.Do(req)
	if err != nil {
		return fail(err)
	}
	defer resp.Body.Close()
	body, _ = io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	up, msg := beszelVerdict(c, resp.StatusCode, body)
	return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: msg}
}

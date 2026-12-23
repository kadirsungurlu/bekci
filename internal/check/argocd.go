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

// Argo CD izleyicisi. GET /api/v1/applications "Authorization: Bearer" ile okunur
// (yalnız okuma yetkili hesabın belirteci yeter; RBAC'ın göstermediği uygulama
// listede yoktur). Sağlığı Degraded ya da Missing olan uygulama sayısı
// max_unhealthy sınırını aşarsa down; ilk 5 adı iletide. OutOfSync uygulamalar
// iletiye yazılır, sync_down açıksa onlar da sağlıksız sayılır. projects
// (virgülle, tam ad) ve names (virgülle, sonda * önek) süzgeçleri yalnız o
// uygulamaları sayar. Yönlendirme izlenmez.

type ArgoCDConfig struct {
	URL          string `json:"url"`             // ör. https://argocd.ornek.com
	Token        string `json:"token,omitempty"` // API belirteci (Bearer)
	Projects     string `json:"projects,omitempty"`
	Names        string `json:"names,omitempty"`
	MaxUnhealthy int    `json:"max_unhealthy"`
	SyncDown     bool   `json:"sync_down,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type argocdChecker struct{}

func init() { Register("argocd", argocdChecker{}) }

func argocdList(s string) []string {
	var parts []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	return parts
}

func (argocdChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ArgoCDConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimSuffix(c.URL, "/api/v1/applications")
	c.URL = strings.TrimSuffix(c.URL, "/applications")
	c.URL = strings.TrimSuffix(c.URL, "/api/v1")
	c.URL = strings.TrimRight(c.URL, "/")
	if c.URL == "" {
		return nil, invalid("Argo CD adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Argo CD adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	c.Token = strings.TrimSpace(strings.TrimPrefix(c.Token, "Bearer "))
	if c.Token == "" {
		return nil, invalid("Argo CD API belirteci gerekli")
	}
	if len(c.Token) > 8192 || strings.ContainsAny(c.Token, "\r\n \t") {
		return nil, invalid("Argo CD API belirteci geçersiz")
	}
	for _, f := range []*string{&c.Projects, &c.Names} {
		parts := argocdList(*f)
		if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
			return nil, invalid("Argo CD süzgeci çok uzun")
		}
		*f = strings.Join(parts, ",")
	}
	if c.MaxUnhealthy < 0 || c.MaxUnhealthy > 100000 {
		return nil, invalid("En çok sağlıksız uygulama 0-100000 olmalı")
	}
	return encode(c), nil
}

func (argocdChecker) Target(raw json.RawMessage) string {
	var c ArgoCDConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type argoApp struct {
	Metadata struct {
		Name string `json:"name"`
	} `json:"metadata"`
	Spec struct {
		Project string `json:"project"`
	} `json:"spec"`
	Status struct {
		Health struct {
			Status string `json:"status"`
		} `json:"health"`
		Sync struct {
			Status string `json:"status"`
		} `json:"sync"`
	} `json:"status"`
}

// argocdVerdict yanıtı değerlendirir (saf).
func argocdVerdict(c ArgoCDConfig, code int, ctype string, body []byte) (bool, string) {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return false, fmt.Sprintf("Argo CD API belirteci reddedildi (HTTP %d)", code)
	case code == http.StatusNotFound:
		return false, "Argo CD API ucu bulunamadı (HTTP 404): adresi denetleyin"
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Argo CD yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code != http.StatusOK:
		return false, fmt.Sprintf("Argo CD yanıtı HTTP %d", code)
	}
	var resp struct {
		Items []argoApp `json:"items"`
	}
	if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &resp) != nil {
		return false, "Argo CD yanıtı okunamadı: adres Argo CD API'si değil olabilir"
	}
	if !jsonHas(body, "items") && !jsonHas(body, "metadata") {
		return false, "Argo CD beklenmeyen yanıt: uygulama listesi (items) yok"
	}
	var projects map[string]bool
	if c.Projects != "" {
		projects = map[string]bool{}
		for _, p := range strings.Split(c.Projects, ",") {
			projects[strings.ToLower(p)] = true
		}
	}
	var names []string
	if c.Names != "" {
		names = strings.Split(c.Names, ",")
	}
	total, outOfSync, progressing, syncUnknown, healthUnknown := 0, 0, 0, 0, 0
	var bad []string
	for _, a := range resp.Items {
		if projects != nil && !projects[strings.ToLower(a.Spec.Project)] {
			continue
		}
		if !netbirdMatch(names, a.Metadata.Name) {
			continue
		}
		total++
		name := truncate(a.Metadata.Name, 60)
		health := a.Status.Health.Status
		sync := a.Status.Sync.Status
		switch health {
		case "Degraded", "Missing":
			bad = append(bad, name+" ("+health+")")
			continue
		case "Progressing":
			progressing++
		case "", "Unknown":
			healthUnknown++
		}
		switch sync {
		case "OutOfSync":
			outOfSync++
			if c.SyncDown {
				bad = append(bad, name+" (OutOfSync)")
			}
		case "", "Unknown":
			// Depo ya da küme okunamıyor: sağlık son bilinen değerde kalır.
			syncUnknown++
			if c.SyncDown {
				bad = append(bad, name+" (sync Unknown)")
			}
		}
	}
	if total == 0 && (projects != nil || names != nil) {
		return false, "Argo CD: süzgece uyan uygulama yok"
	}
	if len(bad) > c.MaxUnhealthy {
		list := bad
		if len(list) > 5 {
			list = list[:5]
		}
		return false, fmt.Sprintf("Argo CD: %d/%d uygulama sağlıksız: %s", len(bad), total, strings.Join(list, ", "))
	}
	if total == 0 {
		return true, "Argo CD çalışıyor: 0 uygulama (uygulama varsa belirtecin yetkisini denetleyin)"
	}
	msg := fmt.Sprintf("Argo CD çalışıyor: %d uygulama", total)
	if n := len(bad); n > 0 {
		msg += fmt.Sprintf("; %d sağlıksız", n)
	}
	if outOfSync > 0 && !c.SyncDown {
		msg += fmt.Sprintf("; %d eşitlenmemiş", outOfSync)
	}
	if progressing > 0 {
		msg += fmt.Sprintf("; %d ilerliyor", progressing)
	}
	if healthUnknown > 0 {
		msg += fmt.Sprintf("; %d sağlığı bilinmiyor", healthUnknown)
	}
	if syncUnknown > 0 && !c.SyncDown {
		msg += fmt.Sprintf("; %d eşitlemesi belirsiz", syncUnknown)
	}
	return true, msg
}

func (argocdChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ArgoCDConfig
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
	// fields ile yalnız gereken alanlar istenir (büyük kurulumlarda status.resources çok yer tutar).
	// items.status.health bütün istenir: Argo CD 3.6.7 "items.status.health.status" için sağlığı hiç döndürmez.
	q := url.Values{"fields": {"items.metadata.name,items.spec.project,items.status.health,items.status.sync.status"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/v1/applications?"+q.Encode(), nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := client.Do(req)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	ping := time.Since(start).Milliseconds()
	up, msg := argocdVerdict(c, resp.StatusCode, resp.Header.Get("Content-Type"), body)
	return Result{Up: up, PingMs: ping, Message: msg}
}

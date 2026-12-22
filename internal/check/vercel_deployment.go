package check

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Vercel dağıtım sonucu izleyicisi. GET /v6/deployments?projectId=..&limit=20
// (Bearer belirteç) ile projenin son dağıtımları okunur (yeni önce).
// Varsayılan yalnız üretim (target=production); preview açıkken önizleme
// dağıtımları da sayılır. Dal verilirse yalnız o dalın commit'inden çıkan
// dağıtımlar (meta.githubCommitRef / gitlabCommitRef / bitbucketCommitRef).
// Biten ilk dağıtım değerlendirilir: ERROR çalışmıyor; canceled_down açıkken
// CANCELED da hata, kapalıyken geçilir. Kuyruktaki/derlenen beklenmez.
// max_age_h > 0 ise en yeni biten dağıtım o kadar saatten eskiyse bayat.
// Ekip verilirse team_ ile başlıyorsa teamId, değilse slug olarak gönderilir.
// Yalnız okunur; yönlendirme izlenmez.

type VercelDeploymentConfig struct {
	Project      string `json:"project"` // proje adı ya da prj_ kimliği
	Team         string `json:"team,omitempty"`
	Branch       string `json:"branch,omitempty"`
	Token        string `json:"token"`
	Preview      bool   `json:"preview"`
	MaxAgeH      int    `json:"max_age_h"`
	CanceledDown bool   `json:"canceled_down"`
}

type vercelDeploymentChecker struct{}

func init() { Register("vercel_deployment", vercelDeploymentChecker{}) }

// vercelAPI testte httptest adresine çevrilir.
var vercelAPI = "https://api.vercel.com"

var (
	vercelNameRe = regexp.MustCompile(`^[A-Za-z0-9_.\-]{1,100}$`)
)

func (vercelDeploymentChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c VercelDeploymentConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	p := strings.TrimSpace(c.Project)
	// Panelden kopyalanan https://vercel.com/<ekip>/<proje>[/...] adresi de
	// kabul edilir: ekip ve proje adı alınır.
	if strings.Contains(p, "://") {
		u, err := url.Parse(p)
		if err != nil || !strings.EqualFold(strings.TrimPrefix(u.Hostname(), "www."), "vercel.com") {
			return nil, invalid("Vercel proje adresi https://vercel.com/<ekip>/<proje> biçiminde olmalı")
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
			return nil, invalid("Vercel proje adresi https://vercel.com/<ekip>/<proje> biçiminde olmalı")
		}
		if strings.TrimSpace(c.Team) == "" {
			c.Team = parts[0]
		}
		p = parts[1]
	}
	if p == "" {
		return nil, invalid("Vercel proje adı ya da kimliği gerekli")
	}
	if !vercelNameRe.MatchString(p) || strings.Contains(p, "..") {
		return nil, invalid("Vercel proje adı yalnız harf, rakam, nokta, tire ve alt çizgi içerebilir")
	}
	c.Project = p
	c.Team = strings.TrimSpace(c.Team)
	if c.Team != "" && (!vercelNameRe.MatchString(c.Team) || strings.Contains(c.Team, "..")) {
		return nil, invalid("Vercel ekip adı ya da kimliği geçersiz")
	}
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, " \r\n\t") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Vercel erişim belirteci gerekli")
	}
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Vercel erişim belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (vercelDeploymentChecker) Target(raw json.RawMessage) string {
	var c VercelDeploymentConfig
	json.Unmarshal(raw, &c)
	if c.Team != "" {
		return "vercel.com/" + c.Team + "/" + c.Project
	}
	return "vercel.com/" + c.Project
}

type vercelDeployment struct {
	UID        string            `json:"uid"`
	URL        string            `json:"url"`
	State      string            `json:"state"`
	ReadyState string            `json:"readyState"`
	Target     *string           `json:"target"`
	Created    int64             `json:"created"` // ms
	Ready      int64             `json:"ready"`   // ms
	Meta       map[string]string `json:"meta"`
}

func (d vercelDeployment) ref() string {
	for _, k := range []string{"githubCommitRef", "gitlabCommitRef", "bitbucketCommitRef"} {
		if v := d.Meta[k]; v != "" {
			return v
		}
	}
	return ""
}

func (d vercelDeployment) message() string {
	for _, k := range []string{"githubCommitMessage", "gitlabCommitMessage", "bitbucketCommitMessage"} {
		if v := d.Meta[k]; v != "" {
			return v
		}
	}
	return ""
}

// vercelVerdict dağıtımları değerlendirir (saf; yeni önce).
func vercelVerdict(ds []vercelDeployment, c VercelDeploymentConfig, now time.Time) (bool, string) {
	name := c.Project
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	for _, d := range ds {
		if !c.Preview && (d.Target == nil || *d.Target != "production") {
			continue
		}
		if c.Branch != "" && d.ref() != c.Branch {
			continue
		}
		st := strings.ToUpper(d.State)
		if st == "" {
			st = strings.ToUpper(d.ReadyState)
		}
		bad := false
		switch st {
		case "READY":
		case "ERROR":
			bad = true
		case "CANCELED":
			if !c.CanceledDown {
				continue
			}
			bad = true
		default: // QUEUED, INITIALIZING, BUILDING
			continue
		}
		at := d.Ready
		if at == 0 {
			at = d.Created
		}
		var age time.Duration
		if at > 0 {
			if age = now.Sub(time.UnixMilli(at)); age < 0 {
				age = 0
			}
		}
		if bad {
			msg := strings.TrimSpace(strings.SplitN(d.message(), "\n", 2)[0])
			if len([]rune(msg)) > 100 {
				msg = string([]rune(msg)[:100]) + "..."
			}
			if msg == "" {
				return false, fmt.Sprintf("Vercel: %s dağıtımı başarısız: %s, %s önce", name, st, ghAgo(age))
			}
			return false, fmt.Sprintf("Vercel: %s dağıtımı başarısız: %s, %s önce: %s", name, st, ghAgo(age), msg)
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Vercel: %s son dağıtım %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Vercel: %s hazır, %s önce", name, ghAgo(age))
	}
	return false, fmt.Sprintf("Vercel: %s için biten dağıtım yok", name)
}

func (vercelDeploymentChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c VercelDeploymentConfig
	json.Unmarshal(raw, &c)
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			DialContext:       netguard.DialContext,
			DisableKeepAlives: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	start := time.Now()
	res := func(up bool, m string) Result {
		return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	q := url.Values{"projectId": {c.Project}, "limit": {"20"}}
	if !c.Preview {
		q.Set("target", "production")
	}
	if c.Team != "" {
		if strings.HasPrefix(c.Team, "team_") {
			q.Set("teamId", c.Team)
		} else {
			q.Set("slug", c.Team)
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, vercelAPI+"/v6/deployments?"+q.Encode(), nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return res(false, "Vercel yetki reddi (HTTP 401): erişim belirtecini denetleyin")
	case resp.StatusCode == http.StatusForbidden:
		return res(false, "Vercel yetki reddi (HTTP 403): belirtecin bu ekibe erişimi yok ya da ekip adı yanlış")
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Vercel: proje ya da ekip bulunamadı")
	case resp.StatusCode == http.StatusTooManyRequests:
		return res(false, "Vercel istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Vercel yönlendirme döndürdü (HTTP %d)", resp.StatusCode))
	}
	var body struct {
		Deployments []vercelDeployment `json:"deployments"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &body) != nil || body.Deployments == nil {
		return res(false, fmt.Sprintf("Yanıt Vercel API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	up, msg := vercelVerdict(body.Deployments, c, time.Now())
	return res(up, msg)
}

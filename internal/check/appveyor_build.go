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

// AppVeyor derleme sonucu izleyicisi. GET
// /api/projects/{hesap}/{proje}/history?recordsNumber=100[&branch=] ile
// projenin son derlemeleri okunur (yeni önce). Çekme isteği derlemeleri
// (pullRequestId dolu) sayılmaz; dal verilirse yalnız o dalın derlemeleri.
// Biten ilk derleme değerlendirilir: failed çalışmıyor; cancelled_down
// açıkken iptal edilen (cancelled) de hata, kapalıyken geçilir. max_age_h > 0
// ise son derleme o kadar saatten eskiyse bayat. Adres boşsa ci.appveyor.com;
// AppVeyor Server'da kendi adresi. Belirteç isteğe bağlı (herkese açık
// proje), "Authorization: Bearer ...". Yalnız okunur; yönlendirme izlenmez.

type AppVeyorBuildConfig struct {
	URL           string `json:"url,omitempty"`
	Project       string `json:"project"` // hesap/proje-adı
	Branch        string `json:"branch,omitempty"`
	Token         string `json:"token,omitempty"`
	MaxAgeH       int    `json:"max_age_h"`
	CancelledDown bool   `json:"cancelled_down"`
	IgnoreTLS     bool   `json:"ignore_tls"`
}

type appveyorBuildChecker struct{}

func init() { Register("appveyor_build", appveyorBuildChecker{}) }

const appveyorDefaultURL = "https://ci.appveyor.com"

func (appveyorBuildChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c AppVeyorBuildConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, "/api"), "/")
	if c.URL == "" {
		c.URL = appveyorDefaultURL
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("AppVeyor adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("AppVeyor adresinde sorgu ya da kimlik olmamalı")
	}
	if strings.EqualFold(u.Hostname(), "www.appveyor.com") || strings.EqualFold(u.Hostname(), "appveyor.com") {
		c.URL = appveyorDefaultURL
	}
	p := strings.TrimSpace(c.Project)
	// Arayüzden kopyalanan https://ci.appveyor.com/project/hesap/ad[/build/..]
	// adresi de kabul edilir: "project" parçasından sonraki iki parça alınır.
	if strings.Contains(p, "://") {
		if pu, err := url.Parse(p); err == nil {
			p = pu.Path
		}
		parts := strings.Split(strings.Trim(p, "/"), "/")
		for i, s := range parts {
			if (s == "project" || s == "projects") && i+2 < len(parts) {
				parts = parts[i+1:]
				break
			}
		}
		if len(parts) > 2 {
			parts = parts[:2]
		}
		p = strings.Join(parts, "/")
	}
	p = strings.Trim(p, "/")
	if p == "" {
		return nil, invalid("Proje adı gerekli (hesap/proje)")
	}
	if !droneRepoRe.MatchString(p) || strings.Contains(p, "..") {
		return nil, invalid("Proje adı hesap/proje biçiminde olmalı")
	}
	c.Project = p
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, " \r\n\t") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Token = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.Token), "Bearer "))
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("AppVeyor API belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (appveyorBuildChecker) Target(raw json.RawMessage) string {
	var c AppVeyorBuildConfig
	json.Unmarshal(raw, &c)
	h := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		h = u.Host
	}
	return h + "/" + c.Project
}

type appveyorBuild struct {
	Version       string `json:"version"`
	Status        string `json:"status"` // queued, starting, running, success, failed, cancelling, cancelled
	Branch        string `json:"branch"`
	Message       string `json:"message"`
	PullRequestID string `json:"pullRequestId"`
	Finished      string `json:"finished"`
}

type appveyorHistory struct {
	Project json.RawMessage `json:"project"`
	Builds  []appveyorBuild `json:"builds"`
}

// appveyorBuildVerdict derlemeleri değerlendirir (saf; yeni önce).
func appveyorBuildVerdict(bs []appveyorBuild, c AppVeyorBuildConfig, now time.Time) (bool, string) {
	name := c.Project
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	for _, b := range bs {
		if b.PullRequestID != "" {
			continue
		}
		if c.Branch != "" && b.Branch != c.Branch {
			continue
		}
		st := strings.ToLower(b.Status)
		bad := false
		switch st {
		case "success":
		case "failed":
			bad = true
		case "cancelled":
			if !c.CancelledDown {
				continue
			}
			bad = true
		default: // queued, starting, running, cancelling
			continue
		}
		var age time.Duration
		if t, err := time.Parse(time.RFC3339, b.Finished); err == nil {
			if age = now.Sub(t); age < 0 {
				age = 0
			}
		}
		if bad {
			msg := strings.TrimSpace(strings.SplitN(b.Message, "\n", 2)[0])
			if len([]rune(msg)) > 100 {
				msg = string([]rune(msg)[:100]) + "..."
			}
			if msg == "" {
				return false, fmt.Sprintf("AppVeyor: %s %s başarısız: %s, %s önce", name, b.Version, st, ghAgo(age))
			}
			return false, fmt.Sprintf("AppVeyor: %s %s başarısız: %s, %s önce: %s", name, b.Version, st, ghAgo(age), msg)
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("AppVeyor: %s %s son derleme %s önce, en fazla %d sa olmalı", name, b.Version, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("AppVeyor: %s %s sonuç %s, %s önce", name, b.Version, st, ghAgo(age))
	}
	return false, fmt.Sprintf("AppVeyor: %s için biten derleme yok", name)
}

func (appveyorBuildChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AppVeyorBuildConfig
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
	res := func(up bool, m string) Result {
		return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	q := url.Values{"recordsNumber": {"100"}} // çekme istekleri pencereyi doldurabilir
	if c.Branch != "" {
		q.Set("branch", c.Branch)
	}
	acct, slug, _ := strings.Cut(c.Project, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.URL+"/api/projects/"+url.PathEscape(acct)+"/"+url.PathEscape(slug)+"/history?"+q.Encode(), nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		if c.Token == "" {
			return res(false, fmt.Sprintf("AppVeyor yetki reddi (HTTP %d): API belirteci girin", resp.StatusCode))
		}
		return res(false, fmt.Sprintf("AppVeyor yetki reddi (HTTP %d): API belirtecini ve proje erişimini denetleyin", resp.StatusCode))
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "AppVeyor: proje bulunamadı (hesap/proje adını denetleyin)")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("AppVeyor yönlendirme döndürdü (HTTP %d): adresi ve belirteci denetleyin", resp.StatusCode))
	}
	var h appveyorHistory
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &h) != nil || len(h.Project) == 0 || string(h.Project) == "null" {
		return res(false, fmt.Sprintf("Yanıt AppVeyor API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	up, msg := appveyorBuildVerdict(h.Builds, c, time.Now())
	return res(up, msg)
}

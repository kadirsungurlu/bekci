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

// Rundeck izleyicisi. API belirteciyle (X-Rundeck-Auth-Token)
// GET /api/N/system/info okunur: yanıt gelmezse down, yürütme kipi passive
// ise (passive_ok yoksa) down. window_min verilirse projelerin son
// window_min dakikada failed biten yürütmeleri sayılır (recentFilter Nn),
// toplam max_failed sınırını aşarsa down. projects süzgeci boşsa tüm
// projeler (/api/N/projects, en çok 50) değerlendirilir; bulunamayan proje
// down.

type RundeckConfig struct {
	URL        string `json:"url"` // ör. https://rundeck.example.com:4440
	Token      string `json:"token"`
	APIVersion int    `json:"api_version,omitempty"`
	PassiveOK  bool   `json:"passive_ok,omitempty"`
	WindowMin  int    `json:"window_min,omitempty"`
	MaxFailed  int    `json:"max_failed,omitempty"`
	Projects   string `json:"projects,omitempty"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type rundeckChecker struct{}

func init() { Register("rundeck", rundeckChecker{}) }

const rundeckMaxProjects = 50

func (rundeckChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c RundeckConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "menu", "project", "user", "api")
	c.Token = strings.TrimSpace(c.Token)
	if c.URL == "" {
		return nil, invalid("Rundeck adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Rundeck adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Rundeck adresinde sorgu ya da kimlik olmamalı")
	}
	if c.Token == "" {
		return nil, invalid("Rundeck API belirteci gerekli")
	}
	if c.APIVersion == 0 {
		c.APIVersion = 41
	}
	if c.APIVersion < 14 || c.APIVersion > 99 {
		return nil, invalid("Rundeck API sürümü 14-99 arasında olmalı")
	}
	if c.WindowMin < 0 || c.WindowMin > 10080 {
		return nil, invalid("Pencere 0-10080 dakika arasında olmalı")
	}
	if c.MaxFailed < 0 || c.MaxFailed > 100000 {
		return nil, invalid("Başarısız yürütme sınırı 0-100000 arasında olmalı")
	}
	projects := bsTubes(c.Projects)
	if len(projects) > rundeckMaxProjects {
		return nil, invalid("En çok 50 proje süzülebilir")
	}
	for _, p := range projects {
		if strings.ContainsAny(p, "/?#%\\ ") {
			return nil, invalid("Proje adı geçersiz: %s", p)
		}
	}
	c.Projects = strings.Join(projects, ",")
	if c.WindowMin == 0 {
		c.MaxFailed = 0
		c.Projects = ""
	}
	return encode(c), nil
}

func (rundeckChecker) Target(raw json.RawMessage) string {
	var c RundeckConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type rundeckInfo struct {
	System struct {
		Rundeck struct {
			Version string `json:"version"`
			Node    string `json:"node"`
		} `json:"rundeck"`
		// Gerçek sunucuda active dizedir ("true"); belirtecin sistem bilgisini okuma
		// yetkisi yoksa executions null gelir (HTTP 200 ile).
		Executions *struct {
			Active        omvBool `json:"active"`
			ExecutionMode string  `json:"executionMode"`
		} `json:"executions"`
	} `json:"system"`
}

type rundeckExecs struct {
	Paging struct {
		Total int `json:"total"`
	} `json:"paging"`
	Executions []struct {
		Job *struct {
			Name string `json:"name"`
		} `json:"job"`
	} `json:"executions"`
}

// rundeckFailed proje başına başarısız yürütme özeti.
type rundeckFailed struct {
	Project string
	Count   int
	Jobs    []string
}

// rundeckVerdict sonucu üretir (saf). failed nil ise yürütmeler sayılmadı.
func rundeckVerdict(c RundeckConfig, info rundeckInfo, failed []rundeckFailed, missing []string, ping int64) Result {
	ver := info.System.Rundeck.Version
	mode := ""
	if ex := info.System.Executions; ex != nil {
		mode = strings.ToLower(ex.ExecutionMode)
	}
	if mode == "" && info.System.Executions != nil {
		if info.System.Executions.Active {
			mode = "active"
		} else {
			mode = "passive"
		}
	}
	var bad []string
	if mode == "" {
		if !c.PassiveOK {
			bad = append(bad, "yürütme kipi okunamadı: belirtecin rolüne sistem okuma yetkisi verin")
		}
		mode = "bilinmiyor"
	} else if mode != "active" && !c.PassiveOK {
		bad = append(bad, fmt.Sprintf("yürütme kipi %s (işler çalışmıyor)", mode))
	}
	if len(missing) > 0 {
		bad = append(bad, fmt.Sprintf("proje bulunamadı: %s", strings.Join(missing, ", ")))
	}
	total := 0
	var parts []string
	for _, f := range failed {
		total += f.Count
		if f.Count > 0 && len(parts) < 5 {
			s := fmt.Sprintf("%s %d", f.Project, f.Count)
			if len(f.Jobs) > 0 {
				s += " (" + strings.Join(f.Jobs, ", ") + ")"
			}
			parts = append(parts, s)
		}
	}
	if failed != nil && total > c.MaxFailed {
		bad = append(bad, fmt.Sprintf("son %d dk başarısız yürütme %d (en çok %d): %s", c.WindowMin, total, c.MaxFailed, strings.Join(parts, "; ")))
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Rundeck: " + strings.Join(bad, "; ")}
	}
	if failed == nil {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Rundeck ayakta (%s, kip %s)", ver, mode)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Rundeck sağlıklı (%s, kip %s): %d proje, son %d dk başarısız %d", ver, mode, len(failed), c.WindowMin, total)}
}

func (rundeckChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c RundeckConfig
	json.Unmarshal(raw, &c)
	if c.APIVersion == 0 {
		c.APIVersion = 41
	}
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
	base := fmt.Sprintf("%s/api/%d", c.URL, c.APIVersion)
	// get 404'te (nil, 404) döner; diğer hatalar Result olarak.
	get := func(path string, v any) (*Result, int) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
		if err != nil {
			r := down(err.Error())
			return &r, 0
		}
		req.Header.Set("X-Rundeck-Auth-Token", c.Token)
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return &r, 0
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		ping := time.Since(start).Milliseconds()
		if err != nil {
			return &Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}, 0
		}
		switch code := resp.StatusCode; {
		case code == http.StatusNotFound:
			return nil, code
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Rundeck API belirteci reddedildi ya da yetkisi yetmiyor (HTTP %d)", code)}, code
		case code >= 300 && code < 400:
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Rundeck yönlendirdi (HTTP %d): belirteç geçersiz ya da adres yanlış", code)}, code
		case code != http.StatusOK:
			if strings.Contains(string(body), "api.error.api-version.unsupported") {
				return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Rundeck API sürümü %d desteklenmiyor (HTTP %d)", c.APIVersion, code)}, code
			}
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Rundeck yanıtı HTTP %d", code)}, code
		}
		if err := json.Unmarshal(body, v); err != nil {
			return &Result{Up: false, PingMs: ping, Message: "Rundeck yanıtı okunamadı"}, resp.StatusCode
		}
		return nil, resp.StatusCode
	}
	var info rundeckInfo
	if r, code := get("/system/info", &info); r != nil {
		return *r
	} else if code == http.StatusNotFound {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Yanıt Rundeck gibi görünmüyor (HTTP 404): adres Rundeck'in kök adresi olmalı (varsayılan 4440)"}
	}
	if info.System.Rundeck.Version == "" {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Rundeck yanıtı okunamadı"}
	}
	if c.WindowMin == 0 {
		return rundeckVerdict(c, info, nil, nil, time.Since(start).Milliseconds())
	}
	projects := bsTubes(c.Projects)
	if len(projects) == 0 {
		var list []struct {
			Name string `json:"name"`
		}
		if r, _ := get("/projects", &list); r != nil {
			return *r
		}
		for _, p := range list {
			if len(projects) == rundeckMaxProjects {
				break
			}
			projects = append(projects, p.Name)
		}
		if len(projects) == 0 {
			return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Rundeck: belirteç hiçbir projeyi göremiyor, başarısız yürütmeler sayılamadı"}
		}
	}
	failed := []rundeckFailed{}
	var missing []string
	for _, p := range projects {
		var ex rundeckExecs
		q := fmt.Sprintf("/project/%s/executions?statusFilter=failed&recentFilter=%dn&max=3", url.PathEscape(p), c.WindowMin)
		r, code := get(q, &ex)
		if r != nil {
			return *r
		}
		if code == http.StatusNotFound {
			missing = append(missing, p)
			continue
		}
		f := rundeckFailed{Project: p, Count: ex.Paging.Total}
		if f.Count < len(ex.Executions) {
			f.Count = len(ex.Executions)
		}
		for _, e := range ex.Executions {
			if e.Job != nil && e.Job.Name != "" {
				f.Jobs = append(f.Jobs, e.Job.Name)
			}
		}
		failed = append(failed, f)
	}
	return rundeckVerdict(c, info, failed, missing, time.Since(start).Milliseconds())
}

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
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// GitLab çalıştırıcı (runner) izleyicisi. Kapsam:
//   - instance: GET /api/v4/runners/all (yönetici belirteci)
//   - group:    GET /api/v4/groups/:id/runners
//   - project:  GET /api/v4/projects/:id/runners
// :id sayısal kimlik ya da tam yol (grup/alt-grup/proje). Etiket süzgeci
// GitLab'a tag_list olarak gider. Duraklatılmış (paused) çalıştırıcılar
// sayılmaz. Ad süzgeci verilirse her biri var ve online olmalı; yoksa
// min_online > 0 ise en az o kadar online, değilse tümü online olmalı.
// Belirteç read_api kapsamı ister. Yalnız okunur; yönlendirme izlenmez.

type GitLabRunnersConfig struct {
	URL       string `json:"url"`
	Scope     string `json:"scope"`
	ID        string `json:"id"`
	Token     string `json:"token"`
	Runners   string `json:"runners"`
	Tags      string `json:"tags"`
	MinOnline int    `json:"min_online"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type gitlabRunnersChecker struct{}

func init() { Register("gitlab_runners", gitlabRunnersChecker{}) }

// gitlabPathOK: sayısal kimlik ya da grup/proje yolu (harf, rakam, . _ - /).
func gitlabPathOK(s string) bool {
	if s == "" || len(s) > 255 || strings.HasPrefix(s, "/") || strings.HasSuffix(s, "/") || strings.Contains(s, "//") {
		return false
	}
	for _, p := range strings.Split(s, "/") {
		if p == "." || p == ".." {
			return false
		}
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' || r == '/') {
			return false
		}
	}
	return true
}

func splitList(s string) []string {
	var parts []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	return parts
}

func (gitlabRunnersChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GitLabRunnersConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL, c.Scope = gitlabKoku(c.URL), strings.TrimSpace(c.Scope)
	if c.Scope != "instance" {
		// kimlik alanına yapıştırılan sayfa adresi: .../groups/<grup>/-/runners
		c.URL, c.ID = gitlabProjeYapistir(c.URL, c.ID)
		if c.Scope != "project" {
			c.ID = strings.TrimPrefix(c.ID, "groups/")
		}
	}
	if c.URL == "" {
		c.URL = "https://gitlab.com"
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("GitLab adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if c.Scope == "" {
		c.Scope = "group"
	}
	c.ID = strings.Trim(strings.TrimSpace(c.ID), "/")
	switch c.Scope {
	case "instance":
		c.ID = ""
	case "group", "project":
		if !gitlabPathOK(c.ID) {
			return nil, invalid("GitLab grup ya da proje kimliği geçersiz")
		}
	default:
		return nil, invalid("GitLab kapsamı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("GitLab belirteci gerekli")
	}
	if len(c.Token) > 300 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("GitLab belirteci geçersiz")
	}
	runners, tags := splitList(c.Runners), splitList(c.Tags)
	if len(runners) > 50 || len(strings.Join(runners, ",")) > 1000 || len(tags) > 20 || len(strings.Join(tags, ",")) > 500 {
		return nil, invalid("GitLab çalıştırıcı süzgeci çok uzun")
	}
	c.Runners, c.Tags = strings.Join(runners, ","), strings.Join(tags, ",")
	if c.MinOnline < 0 || c.MinOnline > 1000 {
		return nil, invalid("En az çevrimiçi çalıştırıcı 0-1000 arasında olmalı")
	}
	return encode(c), nil
}

func (gitlabRunnersChecker) Target(raw json.RawMessage) string {
	var c GitLabRunnersConfig
	json.Unmarshal(raw, &c)
	h := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		h = u.Host
	}
	if c.ID != "" {
		return h + "/" + c.ID
	}
	return h
}

type gitlabRunner struct {
	ID          int    `json:"id"`
	Description string `json:"description"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	Paused      bool   `json:"paused"`
	Active      *bool  `json:"active"`
}

func (r gitlabRunner) label() string {
	if s := strings.TrimSpace(r.Description); s != "" {
		return s
	}
	if s := strings.TrimSpace(r.Name); s != "" {
		return s
	}
	return "#" + strconv.Itoa(r.ID)
}

// gitlabRunnersVerdict çalıştırıcı listesini değerlendirir (saf). Duraklatılmış
// çalıştırıcılar süzgeçte adıyla istense de sayılmaz.
func gitlabRunnersVerdict(rs []gitlabRunner, filter string, minOnline int) (bool, string) {
	var live []gitlabRunner
	paused := 0
	for _, r := range rs {
		if r.Paused || (r.Active != nil && !*r.Active) || strings.EqualFold(r.Status, "paused") {
			paused++
			continue
		}
		live = append(live, r)
	}
	online := 0
	var offline []string
	if filter != "" {
		// Aynı açıklama birden çok çalıştırıcıda olabilir (yeniden kayıtta eskisi
		// "stale" kalır): biri çevrimiçiyse ad çevrimiçi sayılır. "#12" kimlikle seçer.
		by := map[string]gitlabRunner{}
		for _, r := range live {
			for _, k := range []string{strings.ToLower(r.label()), "#" + strconv.Itoa(r.ID)} {
				if old, ok := by[k]; !ok || !strings.EqualFold(old.Status, "online") {
					by[k] = r
				}
			}
		}
		var missing []string
		for _, f := range strings.Split(filter, ",") {
			r, ok := by[strings.ToLower(f)]
			switch {
			case !ok:
				missing = append(missing, f)
			case !strings.EqualFold(r.Status, "online"):
				offline = append(offline, r.label())
			default:
				online++
			}
		}
		if len(offline) > 0 {
			return false, fmt.Sprintf("GitLab: %d çalıştırıcı çevrimdışı: %s", len(offline), ghFirst(offline))
		}
		if len(missing) > 0 {
			return false, fmt.Sprintf("GitLab: çalıştırıcı bulunamadı ya da duraklatılmış: %s", ghFirst(missing))
		}
		return true, fmt.Sprintf("GitLab: %d çalıştırıcı çevrimiçi (%d duraklatılmış)", online, paused)
	}
	for _, r := range live {
		if strings.EqualFold(r.Status, "online") {
			online++
		} else {
			offline = append(offline, r.label())
		}
	}
	sort.Strings(offline)
	if len(live) == 0 {
		if paused > 0 {
			return false, fmt.Sprintf("GitLab: etkin çalıştırıcı yok (%d duraklatılmış)", paused)
		}
		return false, "GitLab: kayıtlı çalıştırıcı yok"
	}
	if minOnline > 0 {
		if online < minOnline {
			return false, fmt.Sprintf("GitLab: %d çalıştırıcı çevrimiçi, en az %d olmalı", online, minOnline)
		}
	} else if len(offline) > 0 {
		return false, fmt.Sprintf("GitLab: %d çalıştırıcı çevrimdışı: %s", len(offline), ghFirst(offline))
	}
	return true, fmt.Sprintf("GitLab: %d çalıştırıcı çevrimiçi (%d duraklatılmış)", online, paused)
}

func gitlabRunnersStatus(code int, loc string, body []byte) string {
	var e struct {
		Message any    `json:"message"`
		Error   string `json:"error"`
	}
	json.Unmarshal(body, &e)
	msg := e.Error
	if s, ok := e.Message.(string); ok && s != "" {
		msg = s
	}
	switch {
	case code == http.StatusUnauthorized:
		return "GitLab belirteci reddedildi (HTTP 401)"
	case code == http.StatusForbidden && strings.Contains(msg, "insufficient_scope"):
		return "GitLab belirtecinin kapsamı yetersiz (HTTP 403): read_api kapsamı gerekli"
	case code == http.StatusForbidden || code == http.StatusTooManyRequests:
		if msg != "" {
			return fmt.Sprintf("GitLab erişimi reddetti (HTTP %d): %s", code, truncate(msg, 150))
		}
		return fmt.Sprintf("GitLab erişimi reddetti (HTTP %d)", code)
	case code == http.StatusBadGateway || code == http.StatusGatewayTimeout:
		return gitlabPumaYok(code)
	case code == http.StatusNotFound:
		return "GitLab: grup ya da proje bulunamadı veya belirtecin erişimi yok"
	case code >= 300 && code < 400:
		if loc != "" {
			return fmt.Sprintf("GitLab API yönlendirdi (HTTP %d -> %s): adresi denetleyin", code, truncate(loc, 100))
		}
		return fmt.Sprintf("GitLab API yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("GitLab API yanıtı HTTP %d", code)
}

func (gitlabRunnersChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GitLabRunnersConfig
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
	var path string
	switch c.Scope {
	case "instance":
		path = "/api/v4/runners/all"
	case "project":
		path = "/api/v4/projects/" + url.PathEscape(c.ID) + "/runners"
	default:
		path = "/api/v4/groups/" + url.PathEscape(c.ID) + "/runners"
	}
	q := url.Values{"per_page": {"100"}}
	if c.Tags != "" {
		q.Set("tag_list", c.Tags)
	}
	var all []gitlabRunner
	for page := 1; page <= 10; page++ {
		q.Set("page", strconv.Itoa(page))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path+"?"+q.Encode(), nil)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		req.Header.Set("PRIVATE-TOKEN", c.Token)
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			m := gitlabRunnersStatus(resp.StatusCode, resp.Header.Get("Location"), b)
			// Rol eksikliğinde GitLab yalnız "403 Forbidden" der (boru hattı türünde
			// Maintainer gerekmediği için ileti ortak işlevde değil burada).
			if resp.StatusCode == http.StatusForbidden && strings.HasSuffix(m, "): 403 Forbidden") {
				m = "GitLab belirtecinin rolü yetersiz (HTTP 403): grup ve projede en az Maintainer, tüm sunucu için yönetici olmalı"
			}
			return res(false, m)
		}
		var v []gitlabRunner
		if json.Unmarshal(b, &v) != nil {
			return res(false, "GitLab API yanıtı okunamadı: adres bir GitLab sunucusu değil olabilir")
		}
		all = append(all, v...)
		if len(v) < 100 || resp.Header.Get("X-Next-Page") == "" && resp.Header.Get("X-Total-Pages") != "" {
			break
		}
	}
	if len(all) == 0 && c.Tags != "" {
		return res(false, "GitLab: bu etiketleri taşıyan çalıştırıcı yok: "+c.Tags)
	}
	up, msg := gitlabRunnersVerdict(all, c.Runners, c.MinOnline)
	return res(up, msg)
}

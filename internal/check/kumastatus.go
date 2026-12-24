package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Uptime Kuma durum sayfası. Kimliksiz GET /api/status-page/heartbeat/{slug}:
// {"heartbeatList":{"<id>":[{"status":1,"time":"...","msg":"..."}]},"uptimeList":{...}}.
// Her izleyicinin en yeni kalp atışına bakılır: 0 DOWN, 1 UP, 2 PENDING, 3 MAINTENANCE.
// DOWN olan izleyici sayısı max_down'u aşarsa çalışmıyor; PENDING iletiye yazılır
// (pending_down ile çalışmıyor sayılır); bakımdakiler sayılmaz. Adlar
// GET /api/status-page/{slug} publicGroupList'ten okunur; ad süzgeci (virgüllü,
// sonda * önek) yalnız uyan izleyicileri sayar. Yönlendirme izlenmez.

type KumaStatusConfig struct {
	URL         string `json:"url"`  // Uptime Kuma kök adresi
	Slug        string `json:"slug"` // durum sayfası kısa adı
	MaxDown     int    `json:"max_down"`
	PendingDown bool   `json:"pending_down"`
	Names       string `json:"names"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type kumaStatusChecker struct{}

func init() { Register("kuma_status", kumaStatusChecker{}) }

var kumaSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

func (kumaStatusChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c KumaStatusConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Durum sayfası adresi yapıştırıldıysa sorgu ve "#..." parçası düşer.
	c.URL = strings.TrimSpace(c.URL)
	if strings.Contains(c.URL, "/status/") {
		c.URL, _, _ = strings.Cut(c.URL, "?")
	}
	c.URL = panoKoku(c.URL, "dashboard", "add", "edit", "list", "settings", "maintenance", "manage-status-page", "add-status-page")
	c.Slug = strings.ToLower(strings.Trim(strings.TrimSpace(c.Slug), "/"))
	// Durum sayfası adresi yapıştırıldıysa (…/status/<slug>) kısa adı oradan al.
	if i := strings.LastIndex(c.URL, "/status/"); i >= 0 {
		if s := strings.ToLower(c.URL[i+len("/status/"):]); kumaSlugRe.MatchString(s) {
			if c.Slug == "" {
				c.Slug = s
			}
			c.URL = c.URL[:i]
		}
	}
	if i := strings.Index(c.URL, "/api/status-page"); i >= 0 {
		c.URL = c.URL[:i]
	}
	if c.URL == "" {
		return nil, invalid("Uptime Kuma adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Uptime Kuma adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if !kumaSlugRe.MatchString(c.Slug) {
		return nil, invalid("Durum sayfası kısa adı küçük harf, rakam ve tire içermeli")
	}
	if c.MaxDown < 0 || c.MaxDown > 1000 {
		return nil, invalid("İzin verilen çalışmayan sayısı 0 ile 1000 arasında olmalı")
	}
	var parts []string
	for _, p := range strings.Split(c.Names, ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	c.Names = strings.Join(parts, ",")
	if len(c.Names) > 500 {
		return nil, invalid("Ad süzgeci en çok 500 karakter olmalı")
	}
	return encode(c), nil
}

func (kumaStatusChecker) Target(raw json.RawMessage) string {
	var c KumaStatusConfig
	json.Unmarshal(raw, &c)
	host := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		host = u.Host
	}
	return host + "/status/" + c.Slug
}

func (kumaStatusChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c KumaStatusConfig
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
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, body, nil
	}
	slug := url.PathEscape(c.Slug)
	start := time.Now()
	code, body, err := get("/api/status-page/heartbeat/" + slug)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	switch {
	case code == http.StatusNotFound:
		return fail("Uptime Kuma durum sayfası bulunamadı (HTTP 404): kısa adı denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Uptime Kuma yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Uptime Kuma yanıtı HTTP %d", code))
	}
	var hb struct {
		List map[string][]struct {
			Status int    `json:"status"`
			Time   string `json:"time"`
			Msg    string `json:"msg"`
		} `json:"heartbeatList"`
	}
	if json.Unmarshal(body, &hb) != nil || hb.List == nil {
		return fail("Uptime Kuma kalp atışı yanıtı okunamadı: adres Uptime Kuma değil olabilir")
	}
	// Adlar ayrı uçtan; okunamazsa kimlikle devam edilir (süzgeç varsa çalışmıyor).
	names := map[string]string{}
	title := ""
	mc, mb, err := get("/api/status-page/" + slug)
	if err == nil && mc == http.StatusNotFound && len(hb.List) == 0 {
		// Kuma 2 olmayan sayfanın kalp atışı ucuna 200 + boş liste verir.
		return fail("Uptime Kuma durum sayfası bulunamadı (HTTP 404): kısa adı denetleyin")
	}
	if err == nil && mc == http.StatusOK {
		var pg struct {
			Config struct {
				Title string `json:"title"`
			} `json:"config"`
			Groups []struct {
				Monitors []struct {
					ID   json.Number `json:"id"`
					Name string      `json:"name"`
				} `json:"monitorList"`
			} `json:"publicGroupList"`
		}
		if json.Unmarshal(mb, &pg) == nil {
			title = strings.TrimSpace(pg.Config.Title)
			for _, g := range pg.Groups {
				for _, m := range g.Monitors {
					names[m.ID.String()] = m.Name
				}
			}
		}
	}
	var filter []string
	if c.Names != "" {
		if len(names) == 0 {
			return fail("Uptime Kuma izleyici adları okunamadı: ad süzgeci uygulanamıyor")
		}
		filter = strings.Split(c.Names, ",")
	}
	ids := make([]string, 0, len(hb.List))
	for id := range hb.List {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, ea := strconv.Atoi(ids[i])
		b, eb := strconv.Atoi(ids[j])
		if ea == nil && eb == nil {
			return a < b
		}
		return ids[i] < ids[j]
	})
	clip := func(s string, n int) string {
		s = strings.Join(strings.Fields(strings.ReplaceAll(s, ";", ",")), " ")
		if len(s) > n {
			s = s[:n] + "..."
		}
		return s
	}
	var downs, pendings []string
	total, maint := 0, 0
	for _, id := range ids {
		beats := hb.List[id]
		if len(beats) == 0 {
			continue
		}
		name := names[id]
		if name == "" {
			name = "#" + id
		}
		if len(filter) > 0 && !netbirdMatch(filter, name) {
			continue
		}
		last := beats[len(beats)-1]
		for _, b := range beats {
			if b.Time > last.Time {
				last = b
			}
		}
		total++
		label := clip(name, 60)
		switch last.Status {
		case 0:
			if m := clip(last.Msg, 80); m != "" {
				label += " (" + m + ")"
			}
			downs = append(downs, label)
		case 2:
			pendings = append(pendings, label)
		case 3:
			maint++
		}
	}
	if len(filter) > 0 && total == 0 {
		return fail("Uptime Kuma durum sayfasında süzgece uyan izleyici yok")
	}
	if total == 0 {
		return fail("Uptime Kuma durum sayfasında sonucu olan izleyici yok")
	}
	list := func(xs []string) string {
		if len(xs) > 5 {
			return strings.Join(xs[:5], ", ") + fmt.Sprintf(" +%d", len(xs)-5)
		}
		return strings.Join(xs, ", ")
	}
	page := "Uptime Kuma"
	if title != "" {
		page += " " + clip(title, 40)
	}
	if len(downs) > c.MaxDown {
		return fail(fmt.Sprintf("%s: %d/%d izleyici çalışmıyor: %s", page, len(downs), total, list(downs)))
	}
	if len(pendings) > 0 && c.PendingDown {
		return fail(fmt.Sprintf("%s: %d izleyici bekliyor: %s", page, len(pendings), list(pendings)))
	}
	msg := fmt.Sprintf("%s: %d izleyici", page, total)
	if len(downs) > 0 {
		msg += fmt.Sprintf("; %d çalışmıyor (izin verilen %d): %s", len(downs), c.MaxDown, list(downs))
	}
	if len(pendings) > 0 {
		msg += fmt.Sprintf("; %d bekliyor: %s", len(pendings), list(pendings))
	}
	if maint > 0 {
		msg += fmt.Sprintf("; %d bakımda", maint)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}

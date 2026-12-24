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

// Paperless-ngx (varsayılan 8000). GET /api/status/ yönetici (superuser) API
// belirteci ister ("Authorization: Token <belirteç>"). Yanıtta veritabanı
// (database.status, migration_status.unapplied_migrations) ile tasks altında
// redis_status, celery_status, index_status, classifier_status,
// sanity_check_status (yeni sürümlerde llmindex_status) bulunur; değerler OK, WARNING ya da ERROR. Herhangi bir
// ERROR çalışmıyor sayılır; WARNING (ör. sınıflandırıcı henüz eğitilmedi) ve
// uygulanmamış migration çalışıyor sayılır, iletide belirtilir; warn_down açıksa
// çalışmıyor sayılır. Yönlendirme izlenmez.

type PaperlessConfig struct {
	URL       string `json:"url"` // ör. http://10.0.0.5:8000
	Token     string `json:"token"`
	WarnDown  bool   `json:"warn_down,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type paperlessChecker struct{}

// paperlessPages arayüz ve API yollarının ilk bölümleri (panoKoku).
var paperlessPages = []string{"dashboard", "documents", "view", "savedviews", "tags", "correspondents", "documenttypes",
	"storagepaths", "customfields", "attributes", "templates", "workflows", "mail", "trash", "tasks", "logs", "settings",
	"config", "usersgroups", "accounts", "admin", "api"}

func init() { Register("paperless", paperlessChecker{}) }

func (paperlessChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PaperlessConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, paperlessPages...)
	if c.URL == "" {
		return nil, invalid("Paperless adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Paperless adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Paperless API belirteci gerekli")
	}
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n ") {
		return nil, invalid("Paperless API belirteci geçersiz")
	}
	return encode(c), nil
}

func (paperlessChecker) Target(raw json.RawMessage) string {
	var c PaperlessConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type paperlessStatus struct {
	Version  string `json:"pngx_version"`
	Database *struct {
		Status    string `json:"status"`
		Migration struct {
			Unapplied []string `json:"unapplied_migrations"`
		} `json:"migration_status"`
	} `json:"database"`
	Tasks *struct {
		Redis      string `json:"redis_status"`
		Celery     string `json:"celery_status"`
		Index      string `json:"index_status"`
		Classifier string `json:"classifier_status"`
		Sanity     string `json:"sanity_check_status"`
		LLMIndex   string `json:"llmindex_status"` // 3.x; kapalıysa DISABLED
	} `json:"tasks"`
}

// parts: bileşen adı ve durumu, sabit sırada.
func (s paperlessStatus) parts() [][2]string {
	p := [][2]string{{"database", strings.ToUpper(s.Database.Status)}}
	if t := s.Tasks; t != nil {
		p = append(p,
			[2]string{"redis", strings.ToUpper(t.Redis)},
			[2]string{"celery", strings.ToUpper(t.Celery)},
			[2]string{"index", strings.ToUpper(t.Index)},
			[2]string{"classifier", strings.ToUpper(t.Classifier)},
			[2]string{"sanity_check", strings.ToUpper(t.Sanity)},
			[2]string{"llmindex", strings.ToUpper(t.LLMIndex)},
		)
	}
	return p
}

func (paperlessChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c PaperlessConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/status/", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Token "+c.Token)
	resp, err := client.Do(req)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	ping := time.Since(start).Milliseconds()
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }

	code := resp.StatusCode
	switch {
	case code == http.StatusNotFound:
		return fail("Paperless durum ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Paperless yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code == http.StatusUnauthorized:
		return fail("Paperless belirteci reddedildi (HTTP 401)")
	case code == http.StatusForbidden:
		return fail("Paperless belirtecinin yönetici yetkisi yok (HTTP 403)")
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Paperless yanıtı HTTP %d", code))
	}
	var s paperlessStatus
	if json.Unmarshal(body, &s) != nil || s.Database == nil || s.Database.Status == "" {
		return fail("Paperless durum yanıtı okunamadı: adres Paperless-ngx değil olabilir")
	}
	var errs, warns []string
	for _, p := range s.parts() {
		switch p[1] {
		case "ERROR":
			errs = append(errs, p[0])
		case "WARNING":
			warns = append(warns, p[0])
		}
	}
	if n := len(s.Database.Migration.Unapplied); n > 0 {
		warns = append(warns, fmt.Sprintf("%d migration", n))
	}
	if len(errs) > 0 {
		return fail(fmt.Sprintf("Paperless sağlıksız: %s", strings.Join(errs, ", ")))
	}
	ver := truncate(strings.TrimSpace(s.Version), 40)
	if len(warns) > 0 {
		return Result{Up: !c.WarnDown, PingMs: ping, Message: fmt.Sprintf("Paperless çalışıyor, uyarı: %s", strings.Join(warns, ", "))}
	}
	if ver != "" {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Paperless sağlıklı (sürüm %s)", ver)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s sağlıklı", "Paperless")}
}

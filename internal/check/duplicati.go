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

// Duplicati izleyicisi (2.1+ REST API). Parola verilirse POST
// /api/v1/auth/login ile erişim belirteci alınır, GET /api/v1/backups
// Bearer ile okunur. Her yedek işinin Metadata alanına bakılır: son yedek
// (LastBackupFinished, yoksa LastBackupDate) hiç yoksa ya da max_age_h
// saatten eskiyse bayat, LastErrorDate son yedekten yeniyse hatalı sayılır.
// Bayat + hatalı iş sayısı max_stale sınırını aşarsa down, ilk 5 iş adı
// iletide. backups (virgülle, sonda * önek) ad ya da kimlikle süzer. Yalnız
// okuma; yönlendirme izlenmez, parola ve belirteç iletiye girmez.

type DuplicatiConfig struct {
	URL       string `json:"url"`
	Password  string `json:"password,omitempty"`
	Backups   string `json:"backups,omitempty"`
	MaxAgeH   int    `json:"max_age_h"`
	MaxStale  int    `json:"max_stale"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type duplicatiChecker struct{}

func init() { Register("duplicati", duplicatiChecker{}) }

// duplicatiNow testte sabitlenir.
var duplicatiNow = time.Now

func (duplicatiChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c DuplicatiConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Duplicati adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Duplicati adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	path := strings.TrimSuffix(u.Path, "/index.html")
	for _, s := range []string{"/backups", "/v1", "/api", "/ngax", "/ngclient"} {
		path = strings.TrimRight(strings.TrimSuffix(path, s), "/")
	}
	u.Path, u.RawPath = path, ""
	c.URL = u.String()
	if len(c.Password) > 1024 || strings.ContainsAny(c.Password, "\r\n") {
		return nil, invalid("Duplicati parolası geçersiz")
	}
	parts := argocdList(c.Backups)
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 4000 {
		return nil, invalid("Duplicati iş süzgeci çok uzun")
	}
	c.Backups = strings.Join(parts, ",")
	if c.MaxAgeH == 0 {
		c.MaxAgeH = 26
	}
	if c.MaxAgeH < 1 || c.MaxAgeH > 8760 {
		return nil, invalid("En çok yaş 1-8760 saat olmalı")
	}
	if c.MaxStale < 0 || c.MaxStale > 100000 {
		return nil, invalid("En çok sorunlu iş 0-100000 olmalı")
	}
	return encode(c), nil
}

func (duplicatiChecker) Target(raw json.RawMessage) string {
	var c DuplicatiConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func duplicatiStatus(code int) string {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("Duplicati kimliği reddetti (HTTP %d): arayüz parolasını girin", code)
	case code >= 300 && code < 400:
		return fmt.Sprintf("Duplicati yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code == http.StatusNotFound:
		return "Duplicati API bulunamadı (HTTP 404): 2.1 ve sonrası gerekir"
	}
	return fmt.Sprintf("Duplicati yanıtı HTTP %d", code)
}

const duplicatiUnreadable = "Duplicati yanıtı okunamadı: adres Duplicati 2.1+ değil olabilir"

type duplicatiBackup struct {
	Backup struct {
		ID       string            `json:"ID"`
		Name     string            `json:"Name"`
		Metadata map[string]string `json:"Metadata"`
	} `json:"Backup"`
}

// duplicatiTime Duplicati'nin sıkışık (20241201T020000Z) ve RFC 3339
// biçimlerini okur.
func duplicatiTime(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, f := range []string{"20060102T150405Z", time.RFC3339Nano, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(f, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// duplicatiVerdict iş listesini değerlendirir (saf).
func duplicatiVerdict(c DuplicatiConfig, now time.Time, list []duplicatiBackup) (ok bool, total, stale, failed int, msg string) {
	var names []string
	if c.Backups != "" {
		names = strings.Split(c.Backups, ",")
	}
	var bad []string
	maxAge := time.Duration(c.MaxAgeH) * time.Hour
	for _, b := range list {
		name := b.Backup.Name
		if name == "" {
			name = "#" + b.Backup.ID
		}
		if names != nil && !netbirdMatch(names, b.Backup.Name) && !netbirdMatch(names, b.Backup.ID) {
			continue
		}
		total++
		md := b.Backup.Metadata
		last := duplicatiTime(md["LastBackupFinished"])
		if last.IsZero() {
			last = duplicatiTime(md["LastBackupDate"])
		}
		errAt := duplicatiTime(md["LastErrorDate"])
		switch {
		case last.IsZero() || now.Sub(last) > maxAge:
			stale++
			bad = append(bad, truncate(name, 80))
		case !errAt.IsZero() && errAt.After(last):
			failed++
			bad = append(bad, truncate(name, 80))
		}
	}
	if total == 0 {
		if c.Backups != "" {
			return false, 0, 0, 0, "Duplicati: süzgece uyan yedek işi yok"
		}
		return false, 0, 0, 0, "Duplicati: yedek işi yok"
	}
	if len(bad) > c.MaxStale {
		if len(bad) > 5 {
			bad = bad[:5]
		}
		return false, total, stale, failed, fmt.Sprintf("Duplicati: %d iş bayat, %d iş hatalı: %s", stale, failed, strings.Join(bad, ", "))
	}
	return true, total, stale, failed, ""
}

func (duplicatiChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c DuplicatiConfig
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
	do := func(method, path, token string, body []byte) (int, string, []byte, string) {
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.URL+path, rd)
		if err != nil {
			return 0, "", nil, describeErr(ctx, err)
		}
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		r, err := client.Do(req)
		if err != nil {
			return 0, "", nil, describeErr(ctx, err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(r.Body, 16<<20))
		return r.StatusCode, r.Header.Get("Content-Type"), b, ""
	}
	start := time.Now()
	fail := func(m string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	token := ""
	if c.Password != "" {
		lb, _ := json.Marshal(map[string]any{"Password": c.Password, "RememberMe": false})
		code, _, body, msg := do(http.MethodPost, "/api/v1/auth/login", "", lb)
		if msg != "" {
			return fail(msg)
		}
		if code != http.StatusOK {
			return fail(duplicatiStatus(code))
		}
		var lr struct {
			AccessToken string `json:"AccessToken"`
		}
		if json.Unmarshal(body, &lr) != nil || lr.AccessToken == "" {
			return fail(duplicatiUnreadable)
		}
		token = lr.AccessToken
	}
	code, ctype, body, msg := do(http.MethodGet, "/api/v1/backups", token, nil)
	if msg != "" {
		return fail(msg)
	}
	if code != http.StatusOK {
		return fail(duplicatiStatus(code))
	}
	var list []duplicatiBackup
	if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &list) != nil || list == nil {
		return fail(duplicatiUnreadable)
	}
	ok, total, stale, failed, m := duplicatiVerdict(c, duplicatiNow(), list)
	if !ok {
		return fail(m)
	}
	r := fail("")
	r.Up, r.Message = true, fmt.Sprintf("Duplicati: %d iş, %d bayat, %d hatalı", total, stale, failed)
	return r
}

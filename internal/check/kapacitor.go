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

// Kapacitor izleyicisi. Önce /kapacitor/v1/ping okunur: 204 ve
// X-Kapacitor-Version başlığı beklenir, sürüm iletiye eklenir. Sonra
// /kapacitor/v1/tasks okunur: etkin (status enabled) görevlerden çalışmayan
// (executing false) ya da hata iletisi olanların sayısı max_failed sınırını
// aşarsa down, ilk 5 kimlik iletide. tasks (virgülle, sonda * önek) görev
// kimliğiyle süzer. Kullanıcı adı verilirse Basic kimlik gönderilir. Yalnız
// okuma; yönlendirme izlenmez, parola iletiye girmez.

type KapacitorConfig struct {
	URL       string `json:"url"`
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	Tasks     string `json:"tasks,omitempty"`
	MaxFailed int    `json:"max_failed"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type kapacitorChecker struct{}

func init() { Register("kapacitor", kapacitorChecker{}) }

func (kapacitorChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c KapacitorConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Kapacitor adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Kapacitor adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	// Yapıştırılan uç yolu (/kapacitor/v1/ping gibi) yalnız yol kısmından atılır.
	path := u.Path
	for _, s := range []string{"/ping", "/tasks", "/v1", "/kapacitor"} {
		path = strings.TrimRight(strings.TrimSuffix(path, s), "/")
	}
	u.Path, u.RawPath = path, ""
	c.URL = u.String()
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 200 || strings.ContainsAny(c.Username, "\r\n:") {
		return nil, invalid("Kapacitor kullanıcı adı geçersiz")
	}
	if len(c.Password) > 1024 || strings.ContainsAny(c.Password, "\r\n") {
		return nil, invalid("Kapacitor parolası geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	parts := argocdList(c.Tasks)
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
		return nil, invalid("Kapacitor görev süzgeci çok uzun")
	}
	c.Tasks = strings.Join(parts, ",")
	if c.MaxFailed < 0 || c.MaxFailed > 100000 {
		return nil, invalid("En çok başarısız görev 0-100000 olmalı")
	}
	return encode(c), nil
}

func (kapacitorChecker) Target(raw json.RawMessage) string {
	var c KapacitorConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// kapacitorStatus 401/403, yönlendirme ve beklenmeyen kodları açıklar.
func kapacitorStatus(code int, user string) string {
	switch {
	case (code == http.StatusUnauthorized || code == http.StatusForbidden) && user == "":
		return fmt.Sprintf("Kapacitor kimlik istiyor (HTTP %d): kullanıcı adı ve parola girin", code)
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("Kapacitor kimliği reddetti (HTTP %d)", code)
	case code >= 300 && code < 400:
		return fmt.Sprintf("Kapacitor yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("Kapacitor yanıtı HTTP %d", code)
}

const kapacitorUnreadable = "Kapacitor yanıtı okunamadı: adres Kapacitor değil olabilir"

type kapacitorTask struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	Executing bool   `json:"executing"`
	Error     string `json:"error"`
}

// kapacitorVerdict görev listesini değerlendirir (saf).
func kapacitorVerdict(c KapacitorConfig, tasks []kapacitorTask) (ok bool, total int, failed []string, msg string) {
	var names []string
	if c.Tasks != "" {
		names = strings.Split(c.Tasks, ",")
	}
	for _, t := range tasks {
		if names != nil && !netbirdMatch(names, t.ID) {
			continue
		}
		// Açılışta başlatılamayan görevi Kapacitor "disabled" yapar ve nedenini
		// error alanında bırakır; bilerek kapatılan görevde error boştur.
		if !strings.EqualFold(t.Status, "enabled") && strings.TrimSpace(t.Error) == "" {
			continue
		}
		total++
		if !t.Executing || strings.TrimSpace(t.Error) != "" {
			failed = append(failed, truncate(t.ID, 60))
		}
	}
	if total == 0 && c.Tasks != "" {
		return false, 0, nil, "Kapacitor: süzgece uyan etkin görev yok"
	}
	if len(failed) > c.MaxFailed {
		list := failed
		if len(list) > 5 {
			list = list[:5]
		}
		return false, total, failed, fmt.Sprintf("Kapacitor: %d görev çalışmıyor: %s", len(failed), strings.Join(list, ", "))
	}
	return true, total, failed, ""
}

func (kapacitorChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c KapacitorConfig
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
	type resp struct {
		code   int
		ctype  string
		verHdr string
		body   []byte
	}
	get := func(path string) (resp, string) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return resp{}, describeErr(ctx, err)
		}
		req.Header.Set("Accept", "application/json")
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		r, err := client.Do(req)
		if err != nil {
			return resp{}, describeErr(ctx, err)
		}
		defer r.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(r.Body, 16<<20))
		return resp{r.StatusCode, r.Header.Get("Content-Type"), r.Header.Get("X-Kapacitor-Version"), body}, ""
	}
	start := time.Now()
	p, msg := get("/kapacitor/v1/ping")
	if msg != "" {
		r := down(msg)
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	ping := time.Since(start).Milliseconds()
	switch {
	case p.code != http.StatusNoContent && p.code != http.StatusOK:
		return Result{Up: false, PingMs: ping, Message: kapacitorStatus(p.code, c.Username)}
	case p.verHdr == "":
		return Result{Up: false, PingMs: ping, Message: kapacitorUnreadable}
	}
	version := truncate(strings.TrimSpace(p.verHdr), 40)
	q := url.Values{"limit": {"1000"}, "fields": {"status", "executing", "error"}}
	t, msg := get("/kapacitor/v1/tasks?" + q.Encode())
	if msg != "" {
		r := down(msg)
		r.PingMs = ping
		return r
	}
	if t.code != http.StatusOK {
		return Result{Up: false, PingMs: ping, Message: kapacitorStatus(t.code, c.Username)}
	}
	var tl struct {
		Tasks []kapacitorTask `json:"tasks"`
	}
	if !strings.Contains(strings.ToLower(t.ctype), "json") || json.Unmarshal(t.body, &tl) != nil || tl.Tasks == nil {
		return Result{Up: false, PingMs: ping, Message: kapacitorUnreadable}
	}
	ok, total, failed, m := kapacitorVerdict(c, tl.Tasks)
	if !ok {
		return Result{Up: false, PingMs: ping, Message: m}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Kapacitor çalışıyor (sürüm %s): %d görev, %d çalışmıyor", version, total, len(failed))}
}

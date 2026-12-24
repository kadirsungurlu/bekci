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

// Kopia izleyicisi. kopia server denetim API'sinden (Basic, varsayılan
// kullanıcı server-control) GET /api/v1/control/sources okunur; 404 dönerse
// arayüz ucu /api/v1/sources denenir. Her kaynağın son anlık görüntüsüne
// bakılır: hiç yoksa ya da başlangıcı max_age_h saatten eskiyse bayat,
// stats.errorCount ya da rootEntry.summ.numFailed sıfırdan büyükse hatalı
// sayılır. Bayat + hatalı kaynak sayısı max_stale sınırını aşarsa down,
// ilk 5 kaynak iletide. sources (virgülle, sonda * önek) yol ya da
// kullanıcı@makine:yol ile süzer. Yalnız okuma; yönlendirme izlenmez, parola
// iletiye girmez.

type KopiaConfig struct {
	URL       string `json:"url"`
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	Sources   string `json:"sources,omitempty"`
	MaxAgeH   int    `json:"max_age_h"`
	MaxStale  int    `json:"max_stale"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type kopiaChecker struct{}

func init() { Register("kopia", kopiaChecker{}) }

// kopiaNow testte sabitlenir.
var kopiaNow = time.Now

func (kopiaChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c KopiaConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "snapshots", "policies", "tasks", "repo", "preferences")
	if c.URL == "" {
		return nil, invalid("Kopia adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Kopia adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	path := u.Path
	for _, s := range []string{"/sources", "/control", "/v1", "/api"} {
		path = strings.TrimRight(strings.TrimSuffix(path, s), "/")
	}
	u.Path, u.RawPath = path, ""
	c.URL = u.String()
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" {
		c.Username = "server-control"
	}
	if len(c.Username) > 200 || strings.ContainsAny(c.Username, "\r\n:") {
		return nil, invalid("Kopia kullanıcı adı geçersiz")
	}
	if len(c.Password) > 1024 || strings.ContainsAny(c.Password, "\r\n") {
		return nil, invalid("Kopia parolası geçersiz")
	}
	parts := argocdList(c.Sources)
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 4000 {
		return nil, invalid("Kopia kaynak süzgeci çok uzun")
	}
	c.Sources = strings.Join(parts, ",")
	if c.MaxAgeH == 0 {
		c.MaxAgeH = 26
	}
	if c.MaxAgeH < 1 || c.MaxAgeH > 8760 {
		return nil, invalid("En çok yaş 1-8760 saat olmalı")
	}
	if c.MaxStale < 0 || c.MaxStale > 100000 {
		return nil, invalid("En çok sorunlu kaynak 0-100000 olmalı")
	}
	return encode(c), nil
}

func (kopiaChecker) Target(raw json.RawMessage) string {
	var c KopiaConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func kopiaStatus(code int) string {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("Kopia kimliği reddetti (HTTP %d): --server-control-username/--server-control-password değerlerini girin", code)
	case code >= 300 && code < 400:
		return fmt.Sprintf("Kopia yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("Kopia yanıtı HTTP %d", code)
}

const kopiaUnreadable = "Kopia yanıtı okunamadı: adres kopia server değil olabilir"

type kopiaSource struct {
	Source struct {
		Host     string `json:"host"`
		UserName string `json:"userName"`
		Path     string `json:"path"`
	} `json:"source"`
	Status       string `json:"status"`
	LastSnapshot *struct {
		StartTime time.Time `json:"startTime"`
		Stats     struct {
			ErrorCount int `json:"errorCount"`
		} `json:"stats"`
		RootEntry *struct {
			Summ *struct {
				NumFailed int `json:"numFailed"`
			} `json:"summ"`
		} `json:"rootEntry"`
	} `json:"lastSnapshot"`
}

func (s kopiaSource) id() string {
	return s.Source.UserName + "@" + s.Source.Host + ":" + s.Source.Path
}

// kopiaVerdict kaynak listesini değerlendirir (saf).
func kopiaVerdict(c KopiaConfig, now time.Time, list []kopiaSource) (ok bool, total, stale, failed int, msg string) {
	var names []string
	if c.Sources != "" {
		names = strings.Split(c.Sources, ",")
	}
	var bad []string
	maxAge := time.Duration(c.MaxAgeH) * time.Hour
	for _, s := range list {
		if names != nil && !netbirdMatch(names, s.Source.Path) && !netbirdMatch(names, s.id()) {
			continue
		}
		total++
		ls := s.LastSnapshot
		switch {
		case ls == nil || ls.StartTime.IsZero() || now.Sub(ls.StartTime) > maxAge:
			stale++
			bad = append(bad, truncate(s.id(), 80))
		case ls.Stats.ErrorCount > 0 || (ls.RootEntry != nil && ls.RootEntry.Summ != nil && ls.RootEntry.Summ.NumFailed > 0):
			failed++
			bad = append(bad, truncate(s.id(), 80))
		}
	}
	if total == 0 {
		if c.Sources != "" {
			return false, 0, 0, 0, "Kopia: süzgece uyan kaynak yok"
		}
		return false, 0, 0, 0, "Kopia: izlenen kaynak yok"
	}
	if len(bad) > c.MaxStale {
		if len(bad) > 5 {
			bad = bad[:5]
		}
		return false, total, stale, failed, fmt.Sprintf("Kopia: %d kaynak bayat, %d kaynak hatalı: %s", stale, failed, strings.Join(bad, ", "))
	}
	return true, total, stale, failed, ""
}

func (kopiaChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c KopiaConfig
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
	get := func(path string) (int, string, []byte, string) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, "", nil, describeErr(ctx, err)
		}
		req.Header.Set("Accept", "application/json")
		req.SetBasicAuth(c.Username, c.Password)
		r, err := client.Do(req)
		if err != nil {
			return 0, "", nil, describeErr(ctx, err)
		}
		defer r.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(r.Body, 16<<20))
		return r.StatusCode, r.Header.Get("Content-Type"), body, ""
	}
	start := time.Now()
	code, ctype, body, msg := get("/api/v1/control/sources")
	if msg == "" && code == http.StatusNotFound {
		code, ctype, body, msg = get("/api/v1/sources")
	}
	ping := time.Since(start).Milliseconds()
	if msg != "" {
		r := down(msg)
		r.PingMs = ping
		return r
	}
	if code == http.StatusBadRequest && strings.Contains(string(body), "NOT_CONNECTED") {
		return Result{Up: false, PingMs: ping, Message: "Kopia sunucusu depoya bağlı değil: kopia repository connect çalıştırın"}
	}
	if code != http.StatusOK {
		return Result{Up: false, PingMs: ping, Message: kopiaStatus(code)}
	}
	var resp struct {
		Sources []kopiaSource `json:"sources"`
	}
	if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &resp) != nil || resp.Sources == nil {
		return Result{Up: false, PingMs: ping, Message: kopiaUnreadable}
	}
	ok, total, stale, failed, m := kopiaVerdict(c, kopiaNow(), resp.Sources)
	if !ok {
		return Result{Up: false, PingMs: ping, Message: m}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Kopia: %d kaynak, %d bayat, %d hatalı", total, stale, failed)}
}

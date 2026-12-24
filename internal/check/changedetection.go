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
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// changedetection.io (web sayfası değişiklik izleyicisi, varsayılan 5000). GET /api/v1/watch
// (x-api-key başlığı) izlemeleri uuid anahtarlı nesne olarak verir: {"<uuid>":{"title","url",
// "last_error"(false ya da metin),"last_checked","paused"}}. last_error dolu izleme hatalıdır;
// sayısı max_errors'u aşınca çalışmıyor, ilk 5 ad iletiye yazılır. Duraklatılmış izleme
// sayılmaz. Etiket süzgeci API'nin ?tag= parametresiyle sunucuda uygulanır. Yönlendirme
// izlenmez; alt yol adreste yazılır.

type ChangedetectionConfig struct {
	URL       string `json:"url"` // ör. http://cd:5000
	APIKey    string `json:"api_key"`
	Tag       string `json:"tag,omitempty"`
	MaxErrors int    `json:"max_errors"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type changedetectionChecker struct{}

func init() { Register("changedetection", changedetectionChecker{}) }

func (changedetectionChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ChangedetectionConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "edit", "preview", "diff", "settings", "tags", "imports", "login")
	c.URL = strings.TrimSuffix(c.URL, "/api/v1/watch")
	c.URL = strings.TrimSuffix(c.URL, "/api/v1")
	c.URL = strings.TrimRight(c.URL, "/")
	if c.URL == "" {
		return nil, invalid("changedetection.io adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("changedetection.io adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if c.APIKey == "" {
		return nil, invalid("changedetection.io API anahtarı gerekli")
	}
	if len(c.APIKey) > 512 || strings.ContainsAny(c.APIKey, "\r\n") {
		return nil, invalid("changedetection.io API anahtarı geçersiz")
	}
	c.Tag = strings.TrimSpace(c.Tag)
	if len(c.Tag) > 200 || strings.ContainsAny(c.Tag, "\r\n") {
		return nil, invalid("changedetection.io etiket süzgeci çok uzun")
	}
	if c.MaxErrors < 0 || c.MaxErrors > 100000 {
		return nil, invalid("changedetection.io izin verilen hatalı izleme sayısı 0-100000 olmalı")
	}
	return encode(c), nil
}

func (changedetectionChecker) Target(raw json.RawMessage) string {
	var c ChangedetectionConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (changedetectionChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ChangedetectionConfig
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
	target := c.URL + "/api/v1/watch"
	if c.Tag != "" {
		target += "?tag=" + url.QueryEscape(c.Tag)
	}
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-api-key", c.APIKey)
	resp, err := client.Do(req)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	code := resp.StatusCode
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fail(fmt.Sprintf("changedetection.io API anahtarı reddedildi (HTTP %d)", code))
	case code == http.StatusNotFound:
		return fail("changedetection.io API ucu bulunamadı (HTTP 404): adresi ve sürümü (0.40+) denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("changedetection.io yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("changedetection.io yanıtı HTTP %d", code))
	}
	var watches map[string]struct {
		Title     string          `json:"title"`
		PageTitle string          `json:"page_title"`
		URL       string          `json:"url"`
		LastError json.RawMessage `json:"last_error"`
		Paused    any             `json:"paused"`
	}
	if json.Unmarshal(body, &watches) != nil || watches == nil {
		return fail("changedetection.io yanıtı okunamadı: adres changedetection.io değil olabilir")
	}
	clip := func(s string, n int) string {
		s = strings.Join(strings.Fields(s), " ")
		if len(s) > n {
			s = s[:n] + "..."
		}
		return s
	}
	keys := make([]string, 0, len(watches))
	for k := range watches {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	total := 0
	var bad []string
	for _, k := range keys {
		w := watches[k]
		if p, ok := w.Paused.(bool); ok && p {
			continue
		}
		total++
		if e := cdError(w.LastError); e != "" {
			name := clip(w.Title, 60)
			if name == "" {
				name = clip(w.PageTitle, 60)
			}
			if name == "" {
				name = clip(w.URL, 60)
			}
			if name == "" {
				name = k
			}
			bad = append(bad, name+" ("+clip(e, 80)+")")
		}
	}
	list := func(xs []string) string {
		if len(xs) > 5 {
			return strings.Join(xs[:5], "; ") + fmt.Sprintf(" (+%d)", len(xs)-5)
		}
		return strings.Join(xs, "; ")
	}
	switch {
	case total == 0 && c.Tag != "":
		return fail("changedetection.io: etikete uyan etkin izleme yok")
	case total == 0:
		return fail("changedetection.io: etkin izleme yok")
	case cdAllPaused(ctx, client, c):
		return fail("changedetection.io: tüm izlemeler genel ayardan duraklatılmış")
	case len(bad) > c.MaxErrors:
		return fail(fmt.Sprintf("changedetection.io %d/%d izleme hatalı: %s", len(bad), total, list(bad)))
	case len(bad) > 0:
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("changedetection.io %d izleme, %d hatalı (sınır %d): %s", total, len(bad), c.MaxErrors, list(bad))}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("changedetection.io: %d izleme sorunsuz", total)}
}

// cdAllPaused genel duraklatmayı (all_paused) okur. İzleme listesinde görünmez:
// hiçbir sayfa denetlenmezken son sonuçlar temiz kalır. Okunamazsa ya da eski
// sürümde alan yoksa false.
func cdAllPaused(ctx context.Context, client *http.Client, c ChangedetectionConfig) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/v1/systeminfo", nil)
	if err != nil {
		return false
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-api-key", c.APIKey)
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var s struct {
		AllPaused bool `json:"all_paused"`
	}
	return resp.StatusCode == http.StatusOK &&
		json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&s) == nil && s.AllPaused
}

// cdError last_error alanını metne çevirir: false/null/boş -> "".
func cdError(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		if b {
			return "last_error"
		}
		return ""
	}
	if string(raw) == "null" {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

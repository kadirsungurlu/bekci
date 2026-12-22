package check

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Upsun (eski adı Platform.sh) ortam etkinliği sonucu izleyicisi. API
// belirteci (POST https://auth.upsun.com/oauth2/token, grant_type=api_token,
// istemci platform-api-user) kısa ömürlü Bearer belirtecine çevrilir,
// bellekte süresi dolana dek saklanır. Sonra
// GET https://api.upsun.com/projects/<proje>/environments/<ortam>/activities
// ile son etkinlikler okunur. Yedek (environment.backup*) ve varsayılan olarak
// cron (environment.cron) etkinlikleri sayılmaz; kalan en yeni biten etkinlik
// (state complete) result failure ise çalışmıyor, success ise başarılı.
// Süren etkinlik (pending, in_progress, staged) beklenmez; cancelled
// canceled_down kapalıyken geçilir. max_age_h > 0 ise en yeni biten etkinlik
// o kadar saatten eskiyse bayat. Proje: kimlik ya da konsolda ortam açıkken
// tarayıcı adresi (console.upsun.com/<kuruluş>/<proje>/<ortam>); ortam ve
// sağlayıcı (platform.sh adresi) oradan alınır. Yalnız okuma yapılır,
// belirteç sır olarak saklanır, iletiye yazılmaz. Yönlendirme izlenmez.

type UpsunActivityConfig struct {
	Project      string `json:"project"`
	Environment  string `json:"environment"`
	Vendor       string `json:"vendor"` // upsun | platformsh
	Token        string `json:"token"`
	CronsDown    bool   `json:"crons_down"`
	CanceledDown bool   `json:"canceled_down"`
	MaxAgeH      int    `json:"max_age_h"`
}

type upsunActivityChecker struct{}

func init() { Register("upsun_activity", upsunActivityChecker{}) }

var (
	upsunProjectRe = regexp.MustCompile(`^[a-z0-9]{6,32}$`)
	upsunEnvRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	upsunTagRe     = regexp.MustCompile(`<[^>]*>`)
	// Testte değişir.
	upsunAuthURL = func(vendor string) string {
		if vendor == "platformsh" {
			return "https://auth.api.platform.sh"
		}
		return "https://auth.upsun.com"
	}
	upsunAPIURL = func(vendor string) string {
		if vendor == "platformsh" {
			return "https://api.platform.sh"
		}
		return "https://api.upsun.com"
	}
)

const upsunProjectMsg = "Upsun projesi kimlik ya da konsolda ortam açıkken tarayıcı adresi (console.upsun.com/<kuruluş>/<proje>/<ortam>) olmalı"

func (upsunActivityChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c UpsunActivityConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	p := strings.TrimSpace(c.Project)
	if strings.Contains(p, "://") {
		u, err := url.Parse(p)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
			return nil, invalid(upsunProjectMsg)
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 2 || parts[1] == "" {
			return nil, invalid(upsunProjectMsg)
		}
		p = parts[1]
		if len(parts) >= 3 && parts[2] != "" {
			if e, err := url.PathUnescape(parts[2]); err == nil {
				c.Environment = e
			}
		}
		if h := strings.ToLower(u.Hostname()); h == "platform.sh" || strings.HasSuffix(h, ".platform.sh") {
			c.Vendor = "platformsh"
		}
	}
	if p == "" {
		return nil, invalid("Upsun proje kimliği gerekli")
	}
	p = strings.ToLower(p)
	if !upsunProjectRe.MatchString(p) {
		return nil, invalid(upsunProjectMsg)
	}
	c.Project = p
	c.Environment = strings.TrimSpace(c.Environment)
	if c.Environment == "" {
		c.Environment = "main"
	}
	if !upsunEnvRe.MatchString(c.Environment) {
		return nil, invalid("Upsun ortam kimliği geçersiz (ör. main, staging)")
	}
	c.Vendor = strings.ToLower(strings.TrimSpace(c.Vendor))
	switch c.Vendor {
	case "":
		c.Vendor = "upsun"
	case "upsun", "platformsh":
	default:
		return nil, invalid("Upsun sağlayıcısı upsun ya da platformsh olmalı")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Upsun API belirteci gerekli")
	}
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Upsun API belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (upsunActivityChecker) Target(raw json.RawMessage) string {
	var c UpsunActivityConfig
	json.Unmarshal(raw, &c)
	return "upsun:" + c.Project + "/" + c.Environment
}

type upsunActivity struct {
	Type        string `json:"type"`
	State       string `json:"state"`
	Result      string `json:"result"`
	CreatedAt   string `json:"created_at"`
	CompletedAt string `json:"completed_at"`
	Text        string `json:"text"`
	Description string `json:"description"`
}

// upsunSummary etkinliğin kısa açıklaması (HTML etiketleri atılır, en çok 160 karakter).
func upsunSummary(a upsunActivity) string {
	s := a.Text
	if strings.TrimSpace(s) == "" {
		s = a.Description
	}
	s = strings.Join(strings.Fields(upsunTagRe.ReplaceAllString(s, "")), " ")
	if utf8.RuneCountInString(s) > 160 {
		r := []rune(s)
		s = string(r[:157]) + "..."
	}
	return s
}

// upsunVerdict etkinlikleri değerlendirir (saf).
func upsunVerdict(as []upsunActivity, c UpsunActivityConfig, now time.Time) (bool, string) {
	sort.SliceStable(as, func(i, j int) bool { return as[i].CreatedAt > as[j].CreatedAt })
	name := c.Project + "/" + c.Environment
	for _, a := range as {
		typ := strings.ToLower(a.Type)
		if strings.HasPrefix(typ, "environment.backup") || (typ == "environment.cron" && !c.CronsDown) {
			continue
		}
		var f [2]string // açıklamalı, açıklamasız biçim
		switch st := strings.ToLower(a.State); {
		case st == "cancelled" || st == "canceled":
			if !c.CanceledDown {
				continue
			}
			f = [2]string{"Upsun: %s son etkinliği iptal edildi (%s), %s önce: %s", "Upsun: %s son etkinliği iptal edildi (%s), %s önce"}
		case st != "complete":
			continue // pending, in_progress, staged
		case strings.EqualFold(a.Result, "failure"):
			f = [2]string{"Upsun: %s son etkinliği başarısız (%s), %s önce: %s", "Upsun: %s son etkinliği başarısız (%s), %s önce"}
		}
		var age time.Duration
		at := a.CompletedAt
		if at == "" {
			at = a.CreatedAt
		}
		if t, err := time.Parse(time.RFC3339, at); err == nil {
			if age = now.Sub(t); age < 0 {
				age = 0
			}
		}
		if f[0] != "" {
			if s := upsunSummary(a); s != "" {
				return false, fmt.Sprintf(f[0], name, typ, ghAgo(age), s)
			}
			return false, fmt.Sprintf(f[1], name, typ, ghAgo(age))
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Upsun: %s son etkinlik %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Upsun: %s son etkinliği başarılı (%s), %s önce", name, typ, ghAgo(age))
	}
	return false, fmt.Sprintf("Upsun: %s için biten etkinlik yok", name)
}

type errUpsun string

func (e errUpsun) Error() string { return string(e) }

type upsunCachedToken struct {
	token string
	exp   time.Time
}

var (
	upsunTokenMu    sync.Mutex
	upsunTokenCache = map[[32]byte]upsunCachedToken{}
)

func upsunKey(vendor, token string) [32]byte {
	return sha256.Sum256([]byte(upsunAuthURL(vendor) + "\x00" + token))
}

func upsunForget(vendor, token string) {
	upsunTokenMu.Lock()
	delete(upsunTokenCache, upsunKey(vendor, token))
	upsunTokenMu.Unlock()
}

// upsunBearer API belirtecini önbellekten ya da OAuth2 ucundan Bearer'a çevirir.
func upsunBearer(ctx context.Context, client *http.Client, vendor, token string) (string, error) {
	ck := upsunKey(vendor, token)
	upsunTokenMu.Lock()
	if t, ok := upsunTokenCache[ck]; ok && time.Until(t.exp) > time.Minute {
		upsunTokenMu.Unlock()
		return t.token, nil
	}
	upsunTokenMu.Unlock()
	form := url.Values{"grant_type": {"api_token"}, "api_token": {token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, upsunAuthURL(vendor)+"/oauth2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth("platform-api-user", "")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return "", errUpsun(fmt.Sprintf("Upsun API belirteci reddedildi (HTTP %d): belirteci denetleyin", resp.StatusCode))
	case resp.StatusCode == http.StatusTooManyRequests:
		return "", errUpsun("Upsun istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &out) != nil || out.AccessToken == "" {
		return "", errUpsun(fmt.Sprintf("Upsun belirteç ucu beklenmeyen yanıt verdi (HTTP %d)", resp.StatusCode))
	}
	exp := time.Now().Add(15 * time.Minute)
	if out.ExpiresIn > 0 && out.ExpiresIn < 86400 {
		exp = time.Now().Add(time.Duration(out.ExpiresIn) * time.Second)
	}
	upsunTokenMu.Lock()
	if len(upsunTokenCache) > 1000 {
		upsunTokenCache = map[[32]byte]upsunCachedToken{}
	}
	upsunTokenCache[ck] = upsunCachedToken{token: out.AccessToken, exp: exp}
	upsunTokenMu.Unlock()
	return out.AccessToken, nil
}

func (upsunActivityChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c UpsunActivityConfig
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
	bearer, err := upsunBearer(ctx, client, c.Vendor, c.Token)
	if err != nil {
		if e, ok := err.(errUpsun); ok {
			return res(false, string(e))
		}
		return res(false, describeErr(ctx, err))
	}
	u := upsunAPIURL(c.Vendor) + "/projects/" + url.PathEscape(c.Project) + "/environments/" + url.PathEscape(c.Environment) + "/activities?count=50"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+bearer)
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		upsunForget(c.Vendor, c.Token)
		return res(false, "Upsun yetki reddi (HTTP 401): belirteç bir sonraki denetimde yenilenecek")
	case resp.StatusCode == http.StatusForbidden:
		return res(false, "Upsun yetki reddi (HTTP 403): belirtecin bu projeye erişimi yok")
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Upsun: proje ya da ortam bulunamadı (kimlikleri ve sağlayıcıyı denetleyin)")
	case resp.StatusCode == http.StatusTooManyRequests:
		return res(false, "Upsun istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Upsun yönlendirme döndürdü (HTTP %d)", resp.StatusCode))
	}
	var out []upsunActivity
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &out) != nil || out == nil {
		return res(false, fmt.Sprintf("Yanıt Upsun API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	up, msg := upsunVerdict(out, c, time.Now())
	return res(up, msg)
}

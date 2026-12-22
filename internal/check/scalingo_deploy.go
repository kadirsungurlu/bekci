package check

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Scalingo dağıtım sonucu izleyicisi. API belirteci
// (POST https://auth.scalingo.com/v1/tokens/exchange, Basic :<belirteç>)
// kısa ömürlü Bearer belirtecine çevrilir, bellekte süresi dolana dek
// saklanır. Sonra GET https://api.<bölge>.scalingo.com/v1/apps/<uygulama>/deployments
// ile son 20 dağıtım okunur (yeni önce). Süren dağıtım (queued, building,
// pushing, starting) beklenmez; aborted canceled_down kapalıyken geçilir.
// Biten ilk dağıtım: success başarılı, build-error/crashed-error/
// timeout-error/hook-error çalışmıyor (iletide git ref ilk 7 karakter).
// max_age_h > 0 ise en yeni biten dağıtım o kadar saatten eskiyse bayat.
// Uygulama: ad ya da panelde uygulama açıkken tarayıcı adresi
// (dashboard.scalingo.com/apps/<bölge>/<uygulama>); bölge oradan alınır.
// Yalnız okuma yapılır, belirteç sır olarak saklanır, iletiye yazılmaz.
// Yönlendirme izlenmez.

type ScalingoDeployConfig struct {
	App          string `json:"app"`
	Region       string `json:"region"`
	Token        string `json:"token"`
	CanceledDown bool   `json:"canceled_down"`
	MaxAgeH      int    `json:"max_age_h"`
}

type scalingoDeployChecker struct{}

func init() { Register("scalingo_deploy", scalingoDeployChecker{}) }

var (
	scalingoAppRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	scalingoRegionRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	// Testte değişir.
	scalingoAuthURL = "https://auth.scalingo.com"
	scalingoAPIURL  = func(region string) string { return "https://api." + region + ".scalingo.com" }
)

const scalingoAppMsg = "Scalingo uygulaması ad ya da panelde uygulama açıkken tarayıcı adresi (dashboard.scalingo.com/apps/<bölge>/<uygulama>) olmalı"

func (scalingoDeployChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ScalingoDeployConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	a := strings.TrimSpace(c.App)
	if strings.Contains(a, "://") {
		u, err := url.Parse(a)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
			return nil, invalid(scalingoAppMsg)
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 3 || parts[0] != "apps" {
			return nil, invalid(scalingoAppMsg)
		}
		c.Region, a = parts[1], parts[2]
	}
	if a == "" {
		return nil, invalid("Scalingo uygulama adı gerekli")
	}
	a = strings.ToLower(a)
	if !scalingoAppRe.MatchString(a) {
		return nil, invalid(scalingoAppMsg)
	}
	c.App = a
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if c.Region == "" {
		c.Region = "osc-fr1"
	}
	if len(c.Region) > 32 || !scalingoRegionRe.MatchString(c.Region) {
		return nil, invalid("Scalingo bölgesi geçersiz (ör. osc-fr1, osc-secnum-fr1)")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Scalingo API belirteci gerekli")
	}
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Scalingo API belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (scalingoDeployChecker) Target(raw json.RawMessage) string {
	var c ScalingoDeployConfig
	json.Unmarshal(raw, &c)
	return "scalingo:" + c.Region + "/" + c.App
}

type scalingoDeploy struct {
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
	Duration  int64  `json:"duration"`
	GitRef    string `json:"git_ref"`
}

// scalingoVerdict dağıtımları değerlendirir (saf; yeni önce).
func scalingoVerdict(ds []scalingoDeploy, c ScalingoDeployConfig, now time.Time) (bool, string) {
	name := c.App
	for _, d := range ds {
		var f [2]string // ref'li, ref'siz biçim
		st := strings.ToLower(d.Status)
		switch st {
		case "success":
		case "build-error", "crashed-error", "timeout-error", "hook-error":
			f = [2]string{"Scalingo: %s son dağıtımı başarısız (%s), %s önce: %s", "Scalingo: %s son dağıtımı başarısız (%s), %s önce"}
		case "aborted":
			if !c.CanceledDown {
				continue
			}
			f = [2]string{"Scalingo: %s son dağıtımı iptal edildi (%s), %s önce: %s", "Scalingo: %s son dağıtımı iptal edildi (%s), %s önce"}
		default:
			continue // queued, building, pushing, starting
		}
		var age time.Duration
		if at, err := time.Parse(time.RFC3339, d.CreatedAt); err == nil {
			if d.Duration > 0 {
				at = at.Add(time.Duration(d.Duration) * time.Second)
			}
			if age = now.Sub(at); age < 0 {
				age = 0
			}
		}
		if f[0] != "" {
			ref := strings.TrimSpace(d.GitRef)
			if len(ref) > 7 {
				ref = ref[:7]
			}
			if ref != "" && !strings.ContainsAny(ref, " \t\r\n") {
				return false, fmt.Sprintf(f[0], name, st, ghAgo(age), ref)
			}
			return false, fmt.Sprintf(f[1], name, st, ghAgo(age))
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Scalingo: %s son dağıtım %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Scalingo: %s dağıtımı başarılı, %s önce", name, ghAgo(age))
	}
	return false, fmt.Sprintf("Scalingo: %s için biten dağıtım yok", name)
}

type scalingoCachedToken struct {
	token string
	exp   time.Time
}

var (
	scalingoTokenMu    sync.Mutex
	scalingoTokenCache = map[[32]byte]scalingoCachedToken{}
)

type errScalingo string

func (e errScalingo) Error() string { return string(e) }

func scalingoKey(token string) [32]byte { return sha256.Sum256([]byte(scalingoAuthURL + "\x00" + token)) }

func scalingoForget(token string) {
	scalingoTokenMu.Lock()
	delete(scalingoTokenCache, scalingoKey(token))
	scalingoTokenMu.Unlock()
}

// scalingoBearer API belirtecini önbellekten ya da değişim ucundan Bearer'a çevirir.
func scalingoBearer(ctx context.Context, client *http.Client, token string) (string, error) {
	ck := scalingoKey(token)
	scalingoTokenMu.Lock()
	if t, ok := scalingoTokenCache[ck]; ok && time.Until(t.exp) > time.Minute {
		scalingoTokenMu.Unlock()
		return t.token, nil
	}
	scalingoTokenMu.Unlock()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, scalingoAuthURL+"/v1/tokens/exchange", nil)
	if err != nil {
		return "", err
	}
	req.SetBasicAuth("", token)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return "", errScalingo(fmt.Sprintf("Scalingo API belirteci reddedildi (HTTP %d): belirteci denetleyin", resp.StatusCode))
	case resp.StatusCode == http.StatusTooManyRequests:
		return "", errScalingo("Scalingo istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
	}
	var out struct {
		Token string `json:"token"`
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated || json.Unmarshal(b, &out) != nil || out.Token == "" {
		return "", errScalingo(fmt.Sprintf("Scalingo belirteç ucu beklenmeyen yanıt verdi (HTTP %d)", resp.StatusCode))
	}
	exp := time.Now().Add(time.Hour)
	if e := jwtExp(out.Token); !e.IsZero() && e.Before(exp) {
		exp = e
	}
	scalingoTokenMu.Lock()
	if len(scalingoTokenCache) > 1000 {
		scalingoTokenCache = map[[32]byte]scalingoCachedToken{}
	}
	scalingoTokenCache[ck] = scalingoCachedToken{token: out.Token, exp: exp}
	scalingoTokenMu.Unlock()
	return out.Token, nil
}

// jwtExp JWT gövdesindeki exp alanı (doğrulama yapılmaz; yalnız önbellek süresi).
func jwtExp(tok string) time.Time {
	p := strings.Split(tok, ".")
	if len(p) != 3 {
		return time.Time{}
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(p[1], "="))
	if err != nil {
		return time.Time{}
	}
	var c struct {
		Exp int64 `json:"exp"`
	}
	if json.Unmarshal(b, &c) != nil || c.Exp <= 0 {
		return time.Time{}
	}
	return time.Unix(c.Exp, 0)
}

func (scalingoDeployChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ScalingoDeployConfig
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
	bearer, err := scalingoBearer(ctx, client, c.Token)
	if err != nil {
		if e, ok := err.(errScalingo); ok {
			return res(false, string(e))
		}
		return res(false, describeErr(ctx, err))
	}
	u := scalingoAPIURL(c.Region) + "/v1/apps/" + url.PathEscape(c.App) + "/deployments?page=1&per_page=20"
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
		scalingoForget(c.Token)
		return res(false, "Scalingo yetki reddi (HTTP 401): belirteç bir sonraki denetimde yenilenecek")
	case resp.StatusCode == http.StatusForbidden:
		return res(false, "Scalingo yetki reddi (HTTP 403): belirtecin bu uygulamaya erişimi yok")
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Scalingo: uygulama bulunamadı (adı ve bölgeyi denetleyin)")
	case resp.StatusCode == http.StatusTooManyRequests:
		return res(false, "Scalingo istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Scalingo yönlendirme döndürdü (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		Deployments []scalingoDeploy `json:"deployments"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &out) != nil || out.Deployments == nil {
		return res(false, fmt.Sprintf("Yanıt Scalingo API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	up, msg := scalingoVerdict(out.Deployments, c, time.Now())
	return res(up, msg)
}

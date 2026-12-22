package check

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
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

// Google Cloud Build derleme sonucu izleyicisi.
// Hizmet hesabı JSON anahtarıyla RS256 imzalı JWT oluşturulur ve
// token_uri'den (oauth2.googleapis.com/token, jwt-bearer) erişim belirteci
// alınır (kapsam cloud-platform; belirteç süresince bellekte tutulur). Sonra
// GET cloudbuild.googleapis.com/v1/projects/{p}/locations/{l}/builds
// ?pageSize=20[&filter=trigger_id="..."] okunur; derlemeler yeni önce gelir.
// Biten ilk derleme değerlendirilir: SUCCESS başarılı; FAILURE, TIMEOUT,
// INTERNAL_ERROR çalışmıyor (failureInfo.detail ya da statusDetail iletide);
// CANCELLED cancelled_down açıksa çalışmıyor, değilse geçilir; PENDING,
// QUEUED, WORKING ve EXPIRED geçilir. branch verilirse substitutions.BRANCH_NAME
// süzülür. max_age_h > 0 ise son derleme o kadar saatten eskiyse bayat.
// Yalnız okunur (Cloud Build Görüntüleyici rolü yeter); yönlendirme izlenmez.

var (
	gcpProjectRe  = regexp.MustCompile(`^([a-z0-9.-]+:)?[a-z][a-z0-9-]{4,28}[a-z0-9]$`)
	gcpLocationRe = regexp.MustCompile(`^(global|[a-z]+-[a-z]+[0-9]{1,2})$`)
	gcbTriggerRe  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

const gcpDefaultTokenURI = "https://oauth2.googleapis.com/token"

type CloudBuildConfig struct {
	Project       string `json:"project"`
	Location      string `json:"location"`
	Trigger       string `json:"trigger,omitempty"`
	Branch        string `json:"branch,omitempty"`
	Credentials   string `json:"credentials"`
	CancelledDown bool   `json:"cancelled_down"`
	MaxAgeH       int    `json:"max_age_h"`
	APIURL        string `json:"api_url,omitempty"`
	IgnoreTLS     bool   `json:"ignore_tls"`
}

// gcpServiceAccount hizmet hesabı JSON anahtarının gereken alanları.
type gcpServiceAccount struct {
	Type         string `json:"type"`
	ProjectID    string `json:"project_id"`
	PrivateKeyID string `json:"private_key_id"`
	PrivateKey   string `json:"private_key"`
	ClientEmail  string `json:"client_email"`
	TokenURI     string `json:"token_uri"`
}

// parseGCPKey anahtarı ayrıştırır ve doğrular.
func parseGCPKey(s string) (gcpServiceAccount, *rsa.PrivateKey, error) {
	var sa gcpServiceAccount
	if len(s) > 16<<10 || json.Unmarshal([]byte(s), &sa) != nil {
		return sa, nil, invalid("Hizmet hesabı anahtarı JSON biçiminde olmalı")
	}
	if sa.Type != "service_account" || !strings.Contains(sa.ClientEmail, "@") {
		return sa, nil, invalid("Hizmet hesabı anahtarı geçersiz: type service_account ve client_email olmalı")
	}
	blk, _ := pem.Decode([]byte(sa.PrivateKey))
	if blk == nil {
		return sa, nil, invalid("Hizmet hesabı anahtarındaki private_key okunamadı")
	}
	var key *rsa.PrivateKey
	if k, err := x509.ParsePKCS8PrivateKey(blk.Bytes); err == nil {
		key, _ = k.(*rsa.PrivateKey)
	} else if k, err := x509.ParsePKCS1PrivateKey(blk.Bytes); err == nil {
		key = k
	}
	if key == nil {
		return sa, nil, invalid("Hizmet hesabı anahtarındaki private_key okunamadı")
	}
	if sa.TokenURI == "" {
		sa.TokenURI = gcpDefaultTokenURI
	}
	u, err := url.Parse(sa.TokenURI)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return sa, nil, invalid("Hizmet hesabı anahtarındaki token_uri geçersiz")
	}
	return sa, key, nil
}

type cloudBuildChecker struct{}

func init() { Register("gcp_cloudbuild", cloudBuildChecker{}) }

// gcbFromURL konsol adresinden (…/cloud-build/triggers;region=x/edit/{id}?project=p
// ya da …/cloud-build/builds;region=x?project=p) proje, konum ve tetikleyiciyi ayıklar.
func gcbFromURL(s string) (project, location, trigger string) {
	u, err := url.Parse(s)
	if err != nil {
		return
	}
	project = u.Query().Get("project")
	p := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i, seg := range p {
		name, params, _ := strings.Cut(seg, ";")
		for _, kv := range strings.Split(params, ";") {
			if v, ok := strings.CutPrefix(kv, "region="); ok {
				location = v
			}
		}
		if name == "triggers" && i+2 < len(p) && p[i+1] == "edit" && gcbTriggerRe.MatchString(p[i+2]) {
			trigger = p[i+2]
		}
	}
	return
}

func (cloudBuildChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CloudBuildConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Project = strings.TrimSpace(c.Project)
	if strings.Contains(c.Project, "://") {
		p, l, tr := gcbFromURL(c.Project)
		c.Project = p
		if strings.TrimSpace(c.Location) == "" {
			c.Location = l
		}
		if strings.TrimSpace(c.Trigger) == "" {
			c.Trigger = tr
		}
	}
	c.Credentials = strings.TrimSpace(c.Credentials)
	if c.Credentials == "" {
		return nil, invalid("Hizmet hesabı anahtarı gerekli")
	}
	sa, _, err := parseGCPKey(c.Credentials)
	if err != nil {
		return nil, err
	}
	if c.Project == "" {
		c.Project = sa.ProjectID
	}
	if !gcpProjectRe.MatchString(c.Project) {
		return nil, invalid("Google Cloud proje kimliği geçersiz")
	}
	c.Location = strings.ToLower(strings.TrimSpace(c.Location))
	if c.Location == "" {
		c.Location = "global"
	}
	if !gcpLocationRe.MatchString(c.Location) {
		return nil, invalid("Cloud Build konumu geçersiz (global ya da ör. europe-west1)")
	}
	c.Trigger = strings.TrimSpace(c.Trigger)
	if c.Trigger != "" && !gcbTriggerRe.MatchString(c.Trigger) {
		return nil, invalid("Cloud Build tetikleyici kimliği geçersiz")
	}
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, "\r\n\t") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("Cloud Build uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (cloudBuildChecker) Target(raw json.RawMessage) string {
	var c CloudBuildConfig
	json.Unmarshal(raw, &c)
	if c.Trigger != "" {
		return c.Project + " (" + c.Location + ", " + cpShortID(c.Trigger) + ")"
	}
	return c.Project + " (" + c.Location + ")"
}

type gcbBuild struct {
	ID           string            `json:"id"`
	Status       string            `json:"status"`
	StatusDetail string            `json:"statusDetail"`
	CreateTime   time.Time         `json:"createTime"`
	FinishTime   time.Time         `json:"finishTime"`
	Subst        map[string]string `json:"substitutions"`
	FailureInfo  *struct {
		Detail string `json:"detail"`
	} `json:"failureInfo"`
}

var gcbDownFmt = map[string][2]string{
	"failure":        {"Cloud Build: %s derleme %s başarısız, %s önce", "Cloud Build: %s derleme %s başarısız, %s önce: %s"},
	"timeout":        {"Cloud Build: %s derleme %s zaman aşımına uğradı, %s önce", "Cloud Build: %s derleme %s zaman aşımına uğradı, %s önce: %s"},
	"internal_error": {"Cloud Build: %s derleme %s iç hatayla bitti, %s önce", "Cloud Build: %s derleme %s iç hatayla bitti, %s önce: %s"},
	"cancelled":      {"Cloud Build: %s derleme %s iptal edildi, %s önce", "Cloud Build: %s derleme %s iptal edildi, %s önce: %s"},
}

// cloudBuildVerdict derlemeleri değerlendirir (saf; yeni önce).
func cloudBuildVerdict(bs []gcbBuild, c CloudBuildConfig, now time.Time) (bool, string) {
	for _, b := range bs {
		if c.Branch != "" && b.Subst["BRANCH_NAME"] != c.Branch {
			continue
		}
		st := strings.ToLower(b.Status)
		if st != "success" && st != "failure" && st != "timeout" && st != "internal_error" && !(st == "cancelled" && c.CancelledDown) {
			continue // süren, kuyrukta, süresi dolan, iptal
		}
		name := b.Subst["TRIGGER_NAME"]
		if name == "" {
			name = c.Project
		}
		t := b.FinishTime
		if t.IsZero() {
			t = b.CreateTime
		}
		var age time.Duration
		if !t.IsZero() {
			if age = now.Sub(t); age < 0 {
				age = 0
			}
		}
		id := cpShortID(b.ID)
		if st != "success" {
			detail := b.StatusDetail
			if b.FailureInfo != nil && strings.TrimSpace(b.FailureInfo.Detail) != "" {
				detail = b.FailureInfo.Detail
			}
			f := gcbDownFmt[st]
			if d := gcbLine(detail); d != "" {
				return false, fmt.Sprintf(f[1], name, id, ghAgo(age), d)
			}
			return false, fmt.Sprintf(f[0], name, id, ghAgo(age))
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Cloud Build: %s son derleme %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Cloud Build: %s derleme %s başarılı, %s önce", name, id, ghAgo(age))
	}
	return false, fmt.Sprintf("Cloud Build: %s için biten derleme yok", c.Project)
}

// gcpJWT hizmet hesabı için imzalı onay belgesi (RFC 7523).
func gcpJWT(sa gcpServiceAccount, key *rsa.PrivateKey, now time.Time) (string, error) {
	enc := base64.RawURLEncoding
	h, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": sa.PrivateKeyID})
	cl, _ := json.Marshal(map[string]any{
		"iss":   sa.ClientEmail,
		"scope": "https://www.googleapis.com/auth/cloud-platform",
		"aud":   sa.TokenURI,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	})
	in := enc.EncodeToString(h) + "." + enc.EncodeToString(cl)
	sum := sha256.Sum256([]byte(in))
	sig, err := rsa.SignPKCS1v15(nil, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return in + "." + enc.EncodeToString(sig), nil
}

type gcpCachedToken struct {
	token string
	exp   time.Time
}

var (
	gcpTokenMu    sync.Mutex
	gcpTokenCache = map[[32]byte]gcpCachedToken{}
)

// errGCPToken belirteç alınamadığında kullanıcıya gösterilecek ileti.
type errGCPToken string

func (e errGCPToken) Error() string { return string(e) }

// gcpAccessToken önbellekten ya da token_uri'den erişim belirteci verir.
func gcpAccessToken(ctx context.Context, client *http.Client, creds string) (string, error) {
	sa, key, err := parseGCPKey(creds)
	if err != nil {
		return "", errGCPToken(err.Error())
	}
	ck := sha256.Sum256([]byte(creds))
	gcpTokenMu.Lock()
	if t, ok := gcpTokenCache[ck]; ok && time.Until(t.exp) > time.Minute {
		gcpTokenMu.Unlock()
		return t.token, nil
	}
	gcpTokenMu.Unlock()
	assertion, err := gcpJWT(sa, key, time.Now())
	if err != nil {
		return "", errGCPToken("Hizmet hesabı anahtarıyla imzalanamadı")
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sa.TokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Error       string `json:"error"`
		Desc        string `json:"error_description"`
	}
	json.Unmarshal(b, &out)
	if resp.StatusCode != http.StatusOK || out.AccessToken == "" {
		if out.Error != "" {
			why := out.Error
			if d := cpFirstLine(out.Desc); d != "" {
				why = d
			}
			return "", errGCPToken(fmt.Sprintf("Google hizmet hesabı anahtarı reddedildi (%s): anahtar silinmiş ya da hesap devre dışı olabilir", why))
		}
		return "", errGCPToken(fmt.Sprintf("Google belirteç ucu beklenmeyen yanıt verdi (HTTP %d)", resp.StatusCode))
	}
	if out.ExpiresIn <= 0 {
		out.ExpiresIn = 3600
	}
	gcpTokenMu.Lock()
	if len(gcpTokenCache) > 1000 {
		gcpTokenCache = map[[32]byte]gcpCachedToken{}
	}
	gcpTokenCache[ck] = gcpCachedToken{out.AccessToken, time.Now().Add(time.Duration(out.ExpiresIn) * time.Second)}
	gcpTokenMu.Unlock()
	return out.AccessToken, nil
}

func (cloudBuildChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CloudBuildConfig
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
	tok, err := gcpAccessToken(ctx, client, c.Credentials)
	if err != nil {
		if e, ok := err.(errGCPToken); ok {
			return res(false, string(e))
		}
		return res(false, describeErr(ctx, err))
	}
	ep := c.APIURL
	if ep == "" {
		ep = "https://cloudbuild.googleapis.com"
	}
	q := url.Values{"pageSize": {"20"}}
	if c.Branch != "" {
		q.Set("pageSize", "50")
	}
	if c.Trigger != "" {
		q.Set("filter", `trigger_id="`+c.Trigger+`"`)
	}
	u := ep + "/v1/projects/" + url.PathEscape(c.Project) + "/locations/" + url.PathEscape(c.Location) + "/builds?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("Cloud Build yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error struct {
				Message string `json:"message"`
				Status  string `json:"status"`
			} `json:"error"`
		}
		json.Unmarshal(b, &e)
		switch {
		case resp.StatusCode == http.StatusUnauthorized:
			gcpTokenMu.Lock()
			delete(gcpTokenCache, sha256.Sum256([]byte(c.Credentials)))
			gcpTokenMu.Unlock()
			return res(false, "Google erişim belirteci reddedildi (HTTP 401): hizmet hesabı anahtarını denetleyin")
		case resp.StatusCode == http.StatusForbidden && (strings.Contains(string(b), "SERVICE_DISABLED") || strings.Contains(e.Error.Message, "has not been used")):
			return res(false, fmt.Sprintf("Cloud Build API %s projesinde etkin değil", c.Project))
		case resp.StatusCode == http.StatusForbidden:
			return res(false, "Google Cloud erişim reddi: hizmet hesabında cloudbuild.builds.list izni olmalı (Cloud Build Görüntüleyici rolü)")
		case resp.StatusCode == http.StatusNotFound && e.Error.Status != "":
			return res(false, fmt.Sprintf("Cloud Build: %s projesi ya da %s konumu bulunamadı", c.Project, c.Location))
		case resp.StatusCode == http.StatusBadRequest && e.Error.Message != "":
			return res(false, fmt.Sprintf("Cloud Build isteği reddedildi: %s", cpFirstLine(e.Error.Message)))
		case resp.StatusCode == http.StatusTooManyRequests:
			return res(false, "Google Cloud istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt Cloud Build API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		Builds []gcbBuild `json:"builds"`
	}
	if json.Unmarshal(b, &out) != nil || !strings.HasPrefix(strings.TrimSpace(string(b)), "{") {
		return res(false, fmt.Sprintf("Yanıt Cloud Build API'si gibi görünmüyor (HTTP %d)", 200))
	}
	up, m := cloudBuildVerdict(out.Builds, c, time.Now())
	return res(up, m)
}


// gcbLine derleme hata ayrıntısının ilk satırı (en çok 200 karakter).
func gcbLine(s string) string {
	s = strings.TrimSpace(strings.SplitN(strings.TrimSpace(s), "\n", 2)[0])
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200]) + "..."
	}
	return s
}

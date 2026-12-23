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
	"regexp"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS Secrets Manager sır döndürme izleyicisi. Her sır secretsmanager.
// DescribeSecret (JSON 1.1 POST, AWS imza sürümü 4, hizmet secretsmanager)
// ile okunur; sırrın değeri hiç istenmez. Döndürme açıkken sonraki döndürme
// zamanı (NextRotationDate) bir saatten fazla geçmişse döndürme başarısız
// sayılır ve izleyici düşer (AWS başarısız döndürmeyi bu alanı ilerletmeden
// bırakır). Silinmek üzere işaretli sır (DeletedDate) ve bulunamayan sır
// düşürür. require_rotation açıkken döndürmesi kapalı sır düşürür; max_age_d
// (0 = kapalı) son döndürmeden (yoksa oluşturmadan) bu yana geçen gün sınırıdır.
// AWSPENDING aşaması kalmışsa iletide not olur. Sırlar: satır başına bir ad,
// ARN ya da konsol adresi (…/secretsmanager/secret?name=<ad>&region=<bölge>);
// en çok 20. Yalnız okunur (secretsmanager:DescribeSecret).

var (
	secNameRe = regexp.MustCompile(`^[A-Za-z0-9/_+=.@-]{1,512}$`)
	secArnRe  = regexp.MustCompile(`^arn:aws[a-z-]*:secretsmanager:([a-z0-9-]+):([0-9]{12}):secret:([A-Za-z0-9/_+=.@-]{1,512})$`)
)

const secMaxSecrets = 20

type AWSSecretsConfig struct {
	Secrets         string `json:"secrets"` // satır başına bir ad ya da ARN
	Region          string `json:"region"`
	AccessKey       string `json:"access_key"`
	SecretKey       string `json:"secret_key"`
	SessionToken    string `json:"session_token,omitempty"`
	RequireRotation bool   `json:"require_rotation,omitempty"`
	MaxAgeDays      int    `json:"max_age_d,omitempty"`
	APIURL          string `json:"api_url,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type awsSecretsChecker struct{}

func init() { Register("aws_secrets", awsSecretsChecker{}) }

// secRef konsol adresinden sır adını ve bölgeyi ayıklar.
func secRef(s string) (name, region string, ok bool) {
	u, err := url.Parse(s)
	if err != nil || !strings.Contains(u.Hostname(), "console.aws.amazon.com") {
		return "", "", false
	}
	q := u.Query()
	if u.Fragment != "" {
		if _, frag, found := strings.Cut(u.Fragment, "?"); found {
			if fq, err := url.ParseQuery(frag); err == nil {
				for k, v := range fq {
					if q.Get(k) == "" {
						q[k] = v
					}
				}
			}
		}
	}
	name = q.Get("name")
	if !secNameRe.MatchString(name) {
		return "", "", false
	}
	region = q.Get("region")
	if region == "" {
		if h := strings.SplitN(u.Hostname(), ".", 2); len(h) == 2 && strings.HasPrefix(h[1], "console.aws.amazon.com") && awsRegionRe.MatchString(h[0]) {
			region = h[0]
		}
	}
	return name, region, true
}

func (awsSecretsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c AWSSecretsConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	var list []string
	seen := map[string]bool{}
	for _, p := range strings.FieldsFunc(c.Secrets, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' }) {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		switch {
		case strings.Contains(p, "://"):
			n, r, ok := secRef(p)
			if !ok {
				return nil, invalid("Sır adı konsol adresinden alınamadı (…/secretsmanager/secret?name=<ad>)")
			}
			p = n
			if strings.TrimSpace(c.Region) == "" {
				c.Region = r
			}
		case strings.HasPrefix(p, "arn:"):
			m := secArnRe.FindStringSubmatch(p)
			if m == nil {
				return nil, invalid("Secrets Manager ARN'si geçersiz (arn:aws:secretsmanager:<bölge>:<hesap>:secret:<ad>)")
			}
			if strings.TrimSpace(c.Region) == "" {
				c.Region = m[1]
			}
		case !secNameRe.MatchString(p):
			return nil, invalid("Sır adı geçersiz (1-512 harf, rakam ya da /_+=.@- işaretleri)")
		}
		if !seen[p] {
			seen[p] = true
			list = append(list, p)
		}
	}
	if len(list) == 0 {
		return nil, invalid("En az bir sır adı ya da ARN gerekli")
	}
	if len(list) > secMaxSecrets {
		return nil, invalid("En çok %d sır yazılabilir", secMaxSecrets)
	}
	c.Secrets = strings.Join(list, "\n")
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if !awsRegionRe.MatchString(c.Region) {
		return nil, invalid("AWS bölgesi geçersiz (ör. eu-central-1)")
	}
	c.AccessKey = strings.TrimSpace(c.AccessKey)
	if !awsAccessKeyRe.MatchString(c.AccessKey) {
		return nil, invalid("AWS erişim anahtarı geçersiz")
	}
	c.SecretKey = strings.TrimSpace(c.SecretKey)
	if c.SecretKey == "" {
		return nil, invalid("AWS gizli anahtarı gerekli")
	}
	if len(c.SecretKey) > 200 || strings.ContainsAny(c.SecretKey, " \t\r\n") {
		return nil, invalid("AWS gizli anahtarı geçersiz")
	}
	c.SessionToken = strings.TrimSpace(c.SessionToken)
	if len(c.SessionToken) > 4096 || strings.ContainsAny(c.SessionToken, " \t\r\n") {
		return nil, invalid("AWS oturum belirteci geçersiz")
	}
	if c.MaxAgeDays < 0 || c.MaxAgeDays > 3650 {
		return nil, invalid("En uzun sır yaşı 0 ile 3650 gün arasında olmalı")
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("Secrets Manager uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

// secShort ARN'den sır adını verir (AWS'nin eklediği -XXXXXX soneki kalır).
func secShort(s string) string {
	if m := secArnRe.FindStringSubmatch(s); m != nil {
		return m[3]
	}
	return s
}

func (awsSecretsChecker) Target(raw json.RawMessage) string {
	var c AWSSecretsConfig
	json.Unmarshal(raw, &c)
	l := strings.Split(c.Secrets, "\n")
	if len(l) == 1 {
		return "Secrets Manager " + secShort(l[0]) + " (" + c.Region + ")"
	}
	return fmt.Sprintf("Secrets Manager %s +%d (%s)", secShort(l[0]), len(l)-1, c.Region)
}

type secSecret struct {
	Name             string              `json:"Name"`
	RotationEnabled  bool                `json:"RotationEnabled"`
	LastRotatedDate  awsTime             `json:"LastRotatedDate"`
	NextRotationDate awsTime             `json:"NextRotationDate"`
	CreatedDate      awsTime             `json:"CreatedDate"`
	DeletedDate      awsTime             `json:"DeletedDate"`
	Versions         map[string][]string `json:"VersionIdsToStages"`
	missing          bool
}

// secOne tek sırrı değerlendirir (saf): sorun metni (boş = sağlıklı) ve not.
func secOne(s secSecret, c AWSSecretsConfig, now time.Time) (problem, note string) {
	if s.missing {
		return fmt.Sprintf("%s: bulunamadı", s.Name), ""
	}
	if !s.DeletedDate.T.IsZero() {
		return fmt.Sprintf("%s: silinmek üzere işaretli (%s)", s.Name, s.DeletedDate.T.UTC().Format("2006-01-02")), ""
	}
	pending := false
	for _, st := range s.Versions {
		cur := false
		pen := false
		for _, x := range st {
			cur = cur || x == "AWSCURRENT"
			pen = pen || x == "AWSPENDING"
		}
		if pen && !cur {
			pending = true
		}
	}
	if s.RotationEnabled {
		if n := s.NextRotationDate.T; !n.IsZero() && now.Sub(n) > time.Hour {
			return fmt.Sprintf("%s: döndürme gecikti (beklenen %s, %s önce)", s.Name, n.UTC().Format("2006-01-02 15:04"), secAge(now.Sub(n))), ""
		}
	} else if c.RequireRotation {
		return fmt.Sprintf("%s: döndürme kapalı", s.Name), ""
	}
	if c.MaxAgeDays > 0 {
		last := s.LastRotatedDate.T
		if last.IsZero() {
			last = s.CreatedDate.T
		}
		if !last.IsZero() && now.Sub(last) > time.Duration(c.MaxAgeDays)*24*time.Hour {
			return fmt.Sprintf("%s: %d gündür döndürülmedi (sınır %d)", s.Name, int(now.Sub(last).Hours()/24), c.MaxAgeDays), ""
		}
	}
	if pending {
		note = fmt.Sprintf("%s: AWSPENDING sürümü bekliyor", s.Name)
	}
	return "", note
}

// secAge kısa süre metni (saat ya da gün).
func secAge(d time.Duration) string {
	if d < 48*time.Hour {
		return fmt.Sprintf("%d sa", int(d.Hours()))
	}
	return fmt.Sprintf("%d gün", int(d.Hours()/24))
}

// secVerdict tüm sırları değerlendirir (saf).
func secVerdict(secrets []secSecret, c AWSSecretsConfig, now time.Time) (bool, string) {
	var bad, notes []string
	for _, s := range secrets {
		p, n := secOne(s, c, now)
		if p != "" {
			bad = append(bad, p)
		} else if n != "" {
			notes = append(notes, n)
		}
	}
	list := func(x []string) string {
		if len(x) > 3 {
			return strings.Join(x[:3], "; ") + fmt.Sprintf("; +%d", len(x)-3)
		}
		return strings.Join(x, "; ")
	}
	if len(bad) > 0 {
		return false, fmt.Sprintf("Secrets Manager: %d/%d sır sorunlu: %s", len(bad), len(secrets), list(bad))
	}
	if len(secrets) == 1 {
		s := secrets[0]
		pend := len(notes) > 0
		switch {
		case s.RotationEnabled && !s.LastRotatedDate.T.IsZero() && pend:
			return true, fmt.Sprintf("Secrets Manager: %s döndürme açık, son döndürme %s önce; AWSPENDING sürümü bekliyor", s.Name, secAge(now.Sub(s.LastRotatedDate.T)))
		case s.RotationEnabled && !s.LastRotatedDate.T.IsZero():
			return true, fmt.Sprintf("Secrets Manager: %s döndürme açık, son döndürme %s önce", s.Name, secAge(now.Sub(s.LastRotatedDate.T)))
		case s.RotationEnabled && pend:
			return true, fmt.Sprintf("Secrets Manager: %s döndürme açık; AWSPENDING sürümü bekliyor", s.Name)
		case s.RotationEnabled:
			return true, fmt.Sprintf("Secrets Manager: %s döndürme açık", s.Name)
		case pend:
			return true, fmt.Sprintf("Secrets Manager: %s erişilebilir, döndürme kapalı; AWSPENDING sürümü bekliyor", s.Name)
		}
		return true, fmt.Sprintf("Secrets Manager: %s erişilebilir, döndürme kapalı", s.Name)
	}
	if len(notes) > 0 {
		return true, fmt.Sprintf("Secrets Manager: %d sır sağlıklı; not: %s", len(secrets), list(notes))
	}
	return true, fmt.Sprintf("Secrets Manager: %d sırrın tümü sağlıklı", len(secrets))
}

func (awsSecretsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AWSSecretsConfig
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
	if !awsRegionRe.MatchString(c.Region) {
		return res(false, "AWS bölgesi geçersiz (ör. eu-central-1)")
	}
	ep := c.APIURL
	if ep == "" {
		ep = "https://secretsmanager." + c.Region + ".amazonaws.com"
		if strings.HasPrefix(c.Region, "cn-") {
			ep += ".cn"
		}
	}
	var out []secSecret
	for _, id := range strings.Split(c.Secrets, "\n") {
		if id == "" {
			continue
		}
		body, _ := json.Marshal(map[string]string{"SecretId": id})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		req.Header.Set("Content-Type", "application/x-amz-json-1.1")
		req.Header.Set("X-Amz-Target", "secretsmanager.DescribeSecret")
		awsSignV4(req, body, c.Region, "secretsmanager", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return res(false, fmt.Sprintf("Secrets Manager yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
		}
		if resp.StatusCode != http.StatusOK {
			switch typ := sfnErrType(resp, b); typ {
			case "ResourceNotFoundException":
				out = append(out, secSecret{Name: secShort(id), missing: true})
				continue
			case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException", "ExpiredTokenException", "InvalidClientTokenId", "MissingAuthenticationToken":
				return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
			case "AccessDeniedException":
				return res(false, "AWS erişim reddi: kimlikte secretsmanager:DescribeSecret izni olmalı")
			case "ThrottlingException":
				return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
			}
			return res(false, fmt.Sprintf("Yanıt Secrets Manager API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		var s secSecret
		if json.Unmarshal(b, &s) != nil || s.Name == "" {
			return res(false, fmt.Sprintf("Yanıt Secrets Manager API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		out = append(out, s)
	}
	return res(secVerdict(out, c, time.Now()))
}

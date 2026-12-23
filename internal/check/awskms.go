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

// AWS KMS anahtar durumu izleyicisi. Her anahtar kms.DescribeKey (JSON 1.1
// POST, AWS imza sürümü 4, hizmet kms) ile okunur; anahtarla hiçbir şifreleme
// işlemi yapılmaz. KeyState Enabled başarılıdır; Disabled (disabled_ok ile
// olağan), PendingDeletion (silme tarihiyle), PendingReplicaDeletion,
// PendingImport (anahtar malzemesi yok) ve Unavailable (özel anahtar deposu
// bağlantısı kopuk) düşürür; Creating/Updating beklenir. Dışarıdan alınmış
// anahtar malzemesinin bitişi (ValidTo) valid_days günden yakınsa düşürür
// (0 = kapalı). Bulunamayan anahtar düşürür. Anahtarlar: satır başına bir
// anahtar kimliği, ARN, alias/<ad>, alias ARN'si ya da konsol adresi
// (…/kms/home?region=<bölge>#/kms/keys/<kimlik>); en çok 20. Yalnız okunur
// (kms:DescribeKey).

var (
	kmsIDRe    = regexp.MustCompile(`^(?:[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}|mrk-[0-9a-fA-F]{32})$`)
	kmsAliasRe = regexp.MustCompile(`^alias/[A-Za-z0-9/_-]{1,250}$`)
	kmsArnRe   = regexp.MustCompile(`^arn:aws[a-z-]*:kms:([a-z0-9-]+):([0-9]{12}):(key/[A-Za-z0-9-]{1,64}|alias/[A-Za-z0-9/_-]{1,250})$`)
	kmsFragRe  = regexp.MustCompile(`/kms/(?:keys|defaultKeys)/([A-Za-z0-9-]{1,64})`)
)

const kmsMaxKeys = 20

type AWSKMSConfig struct {
	Keys         string `json:"keys"` // satır başına bir kimlik, ARN ya da alias
	Region       string `json:"region"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	DisabledOK   bool   `json:"disabled_ok,omitempty"`
	ValidDays    int    `json:"valid_days,omitempty"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type awsKMSChecker struct{}

func init() { Register("aws_kms", awsKMSChecker{}) }

// kmsRef konsol adresinden anahtar kimliğini ve bölgeyi ayıklar.
func kmsRef(s string) (id, region string, ok bool) {
	u, err := url.Parse(s)
	if err != nil || !strings.Contains(u.Hostname(), "console.aws.amazon.com") {
		return "", "", false
	}
	m := kmsFragRe.FindStringSubmatch(u.Fragment)
	if m == nil {
		m = kmsFragRe.FindStringSubmatch(u.Path)
	}
	if m == nil || !kmsIDRe.MatchString(m[1]) {
		return "", "", false
	}
	region = u.Query().Get("region")
	if region == "" {
		if h := strings.SplitN(u.Hostname(), ".", 2); len(h) == 2 && strings.HasPrefix(h[1], "console.aws.amazon.com") && awsRegionRe.MatchString(h[0]) {
			region = h[0]
		}
	}
	return strings.ToLower(m[1]), region, true
}

func (awsKMSChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c AWSKMSConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	var list []string
	seen := map[string]bool{}
	for _, p := range strings.FieldsFunc(c.Keys, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' }) {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		switch {
		case strings.Contains(p, "://"):
			id, r, ok := kmsRef(p)
			if !ok {
				return nil, invalid("Anahtar kimliği konsol adresinden alınamadı (…#/kms/keys/<kimlik>)")
			}
			p = id
			if strings.TrimSpace(c.Region) == "" {
				c.Region = r
			}
		case strings.HasPrefix(p, "arn:"):
			m := kmsArnRe.FindStringSubmatch(p)
			if m == nil {
				return nil, invalid("KMS ARN'si geçersiz (arn:aws:kms:<bölge>:<hesap>:key/<kimlik> ya da alias/<ad>)")
			}
			if strings.TrimSpace(c.Region) == "" {
				c.Region = m[1]
			}
		case strings.HasPrefix(p, "alias/"):
			if !kmsAliasRe.MatchString(p) {
				return nil, invalid("KMS takma adı geçersiz (alias/<ad>: harf, rakam ya da /_- işaretleri)")
			}
		case kmsIDRe.MatchString(p):
			p = strings.ToLower(p)
		default:
			return nil, invalid("Anahtar geçersiz: anahtar kimliği (UUID ya da mrk-…), ARN ya da alias/<ad> yazın")
		}
		if !seen[p] {
			seen[p] = true
			list = append(list, p)
		}
	}
	if len(list) == 0 {
		return nil, invalid("En az bir KMS anahtarı gerekli")
	}
	if len(list) > kmsMaxKeys {
		return nil, invalid("En çok %d KMS anahtarı yazılabilir", kmsMaxKeys)
	}
	c.Keys = strings.Join(list, "\n")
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
	if c.ValidDays < 0 || c.ValidDays > 3650 {
		return nil, invalid("Malzeme bitiş uyarısı 0 ile 3650 gün arasında olmalı")
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("KMS uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

// kmsShort ARN'den key/… ya da alias/… kısmını verir.
func kmsShort(s string) string {
	if m := kmsArnRe.FindStringSubmatch(s); m != nil {
		return strings.TrimPrefix(m[3], "key/")
	}
	return s
}

func (awsKMSChecker) Target(raw json.RawMessage) string {
	var c AWSKMSConfig
	json.Unmarshal(raw, &c)
	l := strings.Split(c.Keys, "\n")
	if len(l) == 1 {
		return "KMS " + kmsShort(l[0]) + " (" + c.Region + ")"
	}
	return fmt.Sprintf("KMS %s +%d (%s)", kmsShort(l[0]), len(l)-1, c.Region)
}

type kmsKey struct {
	ref          string  // yazılan ad (alias/… ise iletide o görünür)
	KeyID        string  `json:"KeyId"`
	KeyState     string  `json:"KeyState"`
	DeletionDate awsTime `json:"DeletionDate"`
	ValidTo      awsTime `json:"ValidTo"`
	KeyManager   string  `json:"KeyManager"`
	missing      bool
}

func (k kmsKey) name() string {
	if strings.HasPrefix(k.ref, "alias/") || k.KeyID == "" {
		return k.ref
	}
	return k.KeyID
}

// kmsOne tek anahtarı değerlendirir (saf): sorun, bekleyen not.
func kmsOne(k kmsKey, c AWSKMSConfig, now time.Time) (problem, wait string) {
	n := k.name()
	if k.missing {
		return fmt.Sprintf("%s: bulunamadı", n), ""
	}
	switch k.KeyState {
	case "Enabled":
	case "Disabled":
		if !c.DisabledOK {
			return fmt.Sprintf("%s: devre dışı", n), ""
		}
	case "PendingDeletion":
		if d := k.DeletionDate.T; !d.IsZero() {
			return fmt.Sprintf("%s: silinmeyi bekliyor (silme %s, %s sonra)", n, d.UTC().Format("2006-01-02"), secAge(d.Sub(now))), ""
		}
		return fmt.Sprintf("%s: silinmeyi bekliyor", n), ""
	case "PendingReplicaDeletion":
		return fmt.Sprintf("%s: kopya silinmeyi bekliyor", n), ""
	case "PendingImport":
		return fmt.Sprintf("%s: anahtar malzemesi yok (PendingImport)", n), ""
	case "Unavailable":
		return fmt.Sprintf("%s: kullanılamıyor (özel anahtar deposu bağlantısı kopuk)", n), ""
	case "Creating", "Updating":
		return "", fmt.Sprintf("%s: %s", n, k.KeyState)
	default:
		return fmt.Sprintf("%s: durum %s", n, k.KeyState), ""
	}
	if v := k.ValidTo.T; c.ValidDays > 0 && !v.IsZero() && v.Sub(now) < time.Duration(c.ValidDays)*24*time.Hour {
		if v.Before(now) {
			return fmt.Sprintf("%s: anahtar malzemesinin süresi doldu (%s)", n, v.UTC().Format("2006-01-02")), ""
		}
		return fmt.Sprintf("%s: anahtar malzemesi %s sonra bitiyor (%s)", n, secAge(v.Sub(now)), v.UTC().Format("2006-01-02")), ""
	}
	return "", ""
}

// kmsVerdict tüm anahtarları değerlendirir (saf).
func kmsVerdict(keys []kmsKey, c AWSKMSConfig, now time.Time) (bool, string) {
	var bad, waits []string
	disabled := 0
	for _, k := range keys {
		p, w := kmsOne(k, c, now)
		switch {
		case p != "":
			bad = append(bad, p)
		case w != "":
			waits = append(waits, w)
		case k.KeyState == "Disabled":
			disabled++
		}
	}
	list := func(x []string) string {
		if len(x) > 3 {
			return strings.Join(x[:3], "; ") + fmt.Sprintf("; +%d", len(x)-3)
		}
		return strings.Join(x, "; ")
	}
	if len(bad) > 0 {
		return false, fmt.Sprintf("KMS: %d/%d anahtar sorunlu: %s", len(bad), len(keys), list(bad))
	}
	if len(waits) > 0 {
		return true, fmt.Sprintf("KMS: %d anahtar işlemde: %s", len(waits), list(waits))
	}
	if len(keys) == 1 {
		k := keys[0]
		if k.KeyState == "Disabled" {
			return true, fmt.Sprintf("KMS: %s devre dışı (olağan sayılıyor)", k.name())
		}
		if v := k.ValidTo.T; !v.IsZero() {
			return true, fmt.Sprintf("KMS: %s etkin, anahtar malzemesi %s bitiyor", k.name(), v.UTC().Format("2006-01-02"))
		}
		return true, fmt.Sprintf("KMS: %s etkin", k.name())
	}
	if disabled > 0 {
		return true, fmt.Sprintf("KMS: %d anahtar etkin, %d devre dışı", len(keys)-disabled, disabled)
	}
	return true, fmt.Sprintf("KMS: %d anahtarın tümü etkin", len(keys))
}

func (awsKMSChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AWSKMSConfig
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
		ep = "https://kms." + c.Region + ".amazonaws.com"
		if strings.HasPrefix(c.Region, "cn-") {
			ep += ".cn"
		}
	}
	var out []kmsKey
	for _, id := range strings.Split(c.Keys, "\n") {
		if id == "" {
			continue
		}
		body, _ := json.Marshal(map[string]string{"KeyId": id})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		req.Header.Set("Content-Type", "application/x-amz-json-1.1")
		req.Header.Set("X-Amz-Target", "TrentService.DescribeKey")
		awsSignV4(req, body, c.Region, "kms", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return res(false, fmt.Sprintf("KMS yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
		}
		if resp.StatusCode != http.StatusOK {
			switch typ := sfnErrType(resp, b); typ {
			case "NotFoundException":
				out = append(out, kmsKey{ref: kmsShort(id), missing: true})
				continue
			case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException", "ExpiredTokenException", "InvalidClientTokenId", "MissingAuthenticationToken":
				return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
			case "AccessDeniedException":
				return res(false, "AWS erişim reddi: kimlikte kms:DescribeKey izni olmalı (anahtar ilkesi de izin vermeli)")
			case "ThrottlingException":
				return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
			}
			return res(false, fmt.Sprintf("Yanıt KMS API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		var r struct {
			KeyMetadata *kmsKey `json:"KeyMetadata"`
		}
		if json.Unmarshal(b, &r) != nil || r.KeyMetadata == nil || r.KeyMetadata.KeyState == "" {
			return res(false, fmt.Sprintf("Yanıt KMS API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		k := *r.KeyMetadata
		k.ref = kmsShort(id)
		out = append(out, k)
	}
	return res(kmsVerdict(out, c, time.Now()))
}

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

// AWS Storage Gateway durumu izleyicisi. Her ağ geçidi
// storagegateway.DescribeGatewayInformation (JSON 1.1 POST, AWS imza sürümü 4,
// hizmet storagegateway) ile okunur. GatewayState RUNNING başarılıdır;
// SHUTDOWN düşürür (shutdown_ok ile olağan), AWS'ye bağlanamayan ağ geçidi
// (GatewayNotConnected: çevrimdışı) ve bulunamayan ağ geçidi düşürür.
// Yazılım güncellemelerinin bitişi (SoftwareUpdatesEndDate) ya da kullanımdan
// kalkma tarihi (DeprecationDate) end_days günden yakınsa düşürür (0 = kapalı).
// Ağ geçitleri: satır başına ARN, sgw-… kimliği ya da konsol adresi
// (…/storagegateway/home?region=<bölge>#/gateways/sgw-…); kimlikler
// ListGateways ile ARN'ye çevrilir. En çok 20. Yalnız okunur
// (storagegateway:DescribeGatewayInformation, kimlik yazıldıysa ListGateways).

var (
	sgwIDRe   = regexp.MustCompile(`^(?i)sgw-[0-9a-z]{8}$`)
	sgwArnRe  = regexp.MustCompile(`^arn:aws[a-z-]*:storagegateway:([a-z0-9-]+):([0-9]{12}):gateway/((?i)sgw-[0-9a-z]{8})$`)
	sgwFragRe = regexp.MustCompile(`/gateways/((?i)sgw-[0-9a-z]{8})`)
)

const (
	sgwMaxGateways = 20
	sgwMaxPages    = 5
)

type AWSSGWConfig struct {
	Gateways     string `json:"gateways"` // satır başına ARN ya da sgw-… kimliği
	Region       string `json:"region"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	ShutdownOK   bool   `json:"shutdown_ok,omitempty"`
	EndDays      int    `json:"end_days,omitempty"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type awsSGWChecker struct{}

func init() { Register("aws_storage_gateway", awsSGWChecker{}) }

func sgwNormID(s string) string { return "sgw-" + strings.ToUpper(s[4:]) }

// sgwRef konsol adresinden ağ geçidi kimliğini ve bölgeyi ayıklar.
func sgwRef(s string) (id, region string, ok bool) {
	u, err := url.Parse(s)
	if err != nil || !strings.Contains(u.Hostname(), "console.aws.amazon.com") {
		return "", "", false
	}
	m := sgwFragRe.FindStringSubmatch(u.Fragment)
	if m == nil {
		m = sgwFragRe.FindStringSubmatch(u.Path)
	}
	if m == nil {
		return "", "", false
	}
	region = u.Query().Get("region")
	if region == "" {
		if h := strings.SplitN(u.Hostname(), ".", 2); len(h) == 2 && strings.HasPrefix(h[1], "console.aws.amazon.com") && awsRegionRe.MatchString(h[0]) {
			region = h[0]
		}
	}
	return sgwNormID(m[1]), region, true
}

func (awsSGWChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c AWSSGWConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	var list []string
	seen := map[string]bool{}
	for _, p := range strings.FieldsFunc(c.Gateways, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' }) {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		switch {
		case strings.Contains(p, "://"):
			id, r, ok := sgwRef(p)
			if !ok {
				return nil, invalid("Ağ geçidi kimliği konsol adresinden alınamadı (…#/gateways/sgw-…)")
			}
			p = id
			if strings.TrimSpace(c.Region) == "" {
				c.Region = r
			}
		case strings.HasPrefix(p, "arn:"):
			m := sgwArnRe.FindStringSubmatch(p)
			if m == nil {
				return nil, invalid("Storage Gateway ARN'si geçersiz (arn:aws:storagegateway:<bölge>:<hesap>:gateway/sgw-…)")
			}
			p = strings.TrimSuffix(p, m[3]) + sgwNormID(m[3])
			if strings.TrimSpace(c.Region) == "" {
				c.Region = m[1]
			}
		case sgwIDRe.MatchString(p):
			p = sgwNormID(p)
		default:
			return nil, invalid("Ağ geçidi geçersiz: ARN ya da sgw-… kimliği yazın")
		}
		if !seen[p] {
			seen[p] = true
			list = append(list, p)
		}
	}
	if len(list) == 0 {
		return nil, invalid("En az bir ağ geçidi gerekli")
	}
	if len(list) > sgwMaxGateways {
		return nil, invalid("En çok %d ağ geçidi yazılabilir", sgwMaxGateways)
	}
	c.Gateways = strings.Join(list, "\n")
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
	if c.EndDays < 0 || c.EndDays > 3650 {
		return nil, invalid("Destek bitiş uyarısı 0 ile 3650 gün arasında olmalı")
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("Storage Gateway uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

// sgwShort ARN'den sgw-… kimliğini verir.
func sgwShort(s string) string {
	if m := sgwArnRe.FindStringSubmatch(s); m != nil {
		return m[3]
	}
	return s
}

func (awsSGWChecker) Target(raw json.RawMessage) string {
	var c AWSSGWConfig
	json.Unmarshal(raw, &c)
	l := strings.Split(c.Gateways, "\n")
	if len(l) == 1 {
		return "Storage Gateway " + sgwShort(l[0]) + " (" + c.Region + ")"
	}
	return fmt.Sprintf("Storage Gateway %s +%d (%s)", sgwShort(l[0]), len(l)-1, c.Region)
}

// sgwDate AWS'nin tarih metnini (YYYY-MM-DD ya da RFC 3339) okur.
type sgwDate struct{ T time.Time }

func (d *sgwDate) UnmarshalJSON(b []byte) error {
	var a awsTime
	a.UnmarshalJSON(b)
	if a.T.IsZero() {
		if t, err := time.Parse("2006-01-02", strings.Trim(string(b), `"`)); err == nil {
			a.T = t
		}
	}
	d.T = a.T
	return nil
}

type sgwGateway struct {
	ref         string  // sgw-… kimliği
	Name        string  `json:"GatewayName"`
	State       string  `json:"GatewayState"`
	Type        string  `json:"GatewayType"`
	NextUpdate  string  `json:"NextUpdateAvailabilityDate"`
	UpdatesEnd  sgwDate `json:"SoftwareUpdatesEndDate"`
	Deprecation sgwDate `json:"DeprecationDate"`
	missing     bool
	errCode     string // GatewayNotConnected vb.
}

func (g sgwGateway) name() string {
	if g.Name != "" {
		return g.Name
	}
	return g.ref
}

// sgwEnd bitişe yakın tarih sorununu verir.
func sgwEnd(n string, d time.Time, days int, now time.Time, gone, soon string) string {
	if days <= 0 || d.IsZero() || d.Sub(now) >= time.Duration(days)*24*time.Hour {
		return ""
	}
	if d.Before(now) {
		return fmt.Sprintf(gone, n, d.UTC().Format("2006-01-02"))
	}
	return fmt.Sprintf(soon, n, secAge(d.Sub(now)), d.UTC().Format("2006-01-02"))
}

// sgwOne tek ağ geçidini değerlendirir (saf); boş = sorun yok.
func sgwOne(g sgwGateway, c AWSSGWConfig, now time.Time) string {
	n := g.name()
	switch {
	case g.missing:
		return fmt.Sprintf("%s: bulunamadı", n)
	case g.errCode == "GatewayNotConnected":
		return fmt.Sprintf("%s: AWS'ye bağlı değil (çevrimdışı)", n)
	case g.errCode != "":
		return fmt.Sprintf("%s: ağ geçidi hatası %s", n, g.errCode)
	}
	switch g.State {
	case "RUNNING":
	case "SHUTDOWN":
		if !c.ShutdownOK {
			return fmt.Sprintf("%s: kapalı (SHUTDOWN)", n)
		}
	default:
		return fmt.Sprintf("%s: durum %s", n, g.State)
	}
	if p := sgwEnd(n, g.Deprecation.T, c.EndDays, now, "%s: kullanımdan kalktı (%s)", "%s: %s sonra kullanımdan kalkıyor (%s)"); p != "" {
		return p
	}
	return sgwEnd(n, g.UpdatesEnd.T, c.EndDays, now, "%s: yazılım güncellemeleri bitti (%s)", "%s: yazılım güncellemeleri %s sonra bitiyor (%s)")
}

// sgwVerdict tüm ağ geçitlerini değerlendirir (saf).
func sgwVerdict(gws []sgwGateway, c AWSSGWConfig, now time.Time) (bool, string) {
	var bad []string
	shut := 0
	for _, g := range gws {
		if p := sgwOne(g, c, now); p != "" {
			bad = append(bad, p)
		} else if g.State == "SHUTDOWN" {
			shut++
		}
	}
	if len(bad) > 0 {
		l := strings.Join(bad, "; ")
		if len(bad) > 3 {
			l = strings.Join(bad[:3], "; ") + fmt.Sprintf("; +%d", len(bad)-3)
		}
		return false, fmt.Sprintf("Storage Gateway: %d/%d ağ geçidi sorunlu: %s", len(bad), len(gws), l)
	}
	if len(gws) == 1 {
		g := gws[0]
		if g.State == "SHUTDOWN" {
			return true, fmt.Sprintf("Storage Gateway: %s kapalı (olağan sayılıyor)", g.name())
		}
		if g.NextUpdate != "" {
			return true, fmt.Sprintf("Storage Gateway: %s çalışıyor (%s); yazılım güncellemesi var (%s)", g.name(), g.Type, g.NextUpdate)
		}
		return true, fmt.Sprintf("Storage Gateway: %s çalışıyor (%s)", g.name(), g.Type)
	}
	if shut > 0 {
		return true, fmt.Sprintf("Storage Gateway: %d ağ geçidi çalışıyor, %d kapalı", len(gws)-shut, shut)
	}
	return true, fmt.Sprintf("Storage Gateway: %d ağ geçidinin tümü çalışıyor", len(gws))
}

// sgwErr Storage Gateway hata gövdesi.
type sgwErr struct {
	Message string `json:"message"`
	Error   struct {
		Code string `json:"errorCode"`
	} `json:"error"`
}

func (awsSGWChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AWSSGWConfig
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
		ep = "https://storagegateway." + c.Region + ".amazonaws.com"
		if strings.HasPrefix(c.Region, "cn-") {
			ep += ".cn"
		}
	}
	// call bir işlemi çağırır; hata iletisi boşsa yanıt 200'dür.
	call := func(op string, in any) (b []byte, typ string, e sgwErr, msg string) {
		body, _ := json.Marshal(in)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
		if err != nil {
			return nil, "", e, describeErr(ctx, err)
		}
		req.Header.Set("Content-Type", "application/x-amz-json-1.1")
		req.Header.Set("X-Amz-Target", "StorageGateway_20130630."+op)
		awsSignV4(req, body, c.Region, "storagegateway", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return nil, "", e, describeErr(ctx, err)
		}
		b, _ = io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return nil, "", e, fmt.Sprintf("Storage Gateway yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode)
		}
		if resp.StatusCode == http.StatusOK {
			return b, "", e, ""
		}
		typ = sfnErrType(resp, b)
		json.Unmarshal(b, &e)
		switch typ {
		case "InvalidGatewayRequestException":
			if e.Error.Code != "" {
				return nil, typ, e, ""
			}
		case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException", "ExpiredTokenException", "InvalidClientTokenId", "MissingAuthenticationToken":
			return nil, typ, e, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ)
		case "AccessDeniedException":
			return nil, typ, e, "AWS erişim reddi: kimlikte storagegateway:DescribeGatewayInformation (kimlik yazıldıysa ListGateways da) izni olmalı"
		case "ThrottlingException":
			return nil, typ, e, "AWS istek sınırı aşıldı: denetim aralığını artırın"
		}
		return nil, typ, e, fmt.Sprintf("Yanıt Storage Gateway API'si gibi görünmüyor (HTTP %d)", resp.StatusCode)
	}
	refs := strings.Split(c.Gateways, "\n")
	// Kimlikle yazılanlar ListGateways ile ARN'ye çevrilir.
	arns := map[string]string{}
	needList := false
	for _, r := range refs {
		needList = needList || !strings.HasPrefix(r, "arn:")
	}
	for page, marker := 0, ""; needList && page < sgwMaxPages; page++ {
		in := map[string]any{"Limit": 100}
		if marker != "" {
			in["Marker"] = marker
		}
		b, _, _, msg := call("ListGateways", in)
		if msg != "" {
			return res(false, msg)
		}
		var l struct {
			Gateways []struct {
				ARN string `json:"GatewayARN"`
				ID  string `json:"GatewayId"`
			} `json:"Gateways"`
			Marker string `json:"Marker"`
		}
		if b == nil || json.Unmarshal(b, &l) != nil {
			return res(false, fmt.Sprintf("Yanıt Storage Gateway API'si gibi görünmüyor (HTTP %d)", http.StatusOK))
		}
		for _, g := range l.Gateways {
			if sgwIDRe.MatchString(g.ID) {
				arns[sgwNormID(g.ID)] = g.ARN
			}
		}
		if marker = l.Marker; marker == "" {
			break
		}
	}
	var out []sgwGateway
	for _, r := range refs {
		if r == "" {
			continue
		}
		arn := r
		if !strings.HasPrefix(r, "arn:") {
			if arn = arns[r]; arn == "" {
				out = append(out, sgwGateway{ref: r, missing: true})
				continue
			}
		}
		g := sgwGateway{ref: sgwShort(arn)}
		b, typ, e, msg := call("DescribeGatewayInformation", map[string]string{"GatewayARN": arn})
		if msg != "" {
			return res(false, msg)
		}
		if typ != "" {
			if e.Error.Code == "GatewayNotFound" {
				g.missing = true
			} else {
				g.errCode = e.Error.Code
			}
			out = append(out, g)
			continue
		}
		if json.Unmarshal(b, &g) != nil || g.State == "" {
			return res(false, fmt.Sprintf("Yanıt Storage Gateway API'si gibi görünmüyor (HTTP %d)", http.StatusOK))
		}
		g.ref = sgwShort(arn)
		out = append(out, g)
	}
	return res(sgwVerdict(out, c, time.Now()))
}

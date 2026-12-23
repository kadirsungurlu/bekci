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
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS Config kural uyumu izleyicisi. Kuralların uyum durumu
// StarlingDoveService.DescribeComplianceByConfigRule (JSON 1.1 POST, AWS imza
// sürümü 4, hizmet config) ile okunur. NON_COMPLIANT kural sayısı
// max_noncompliant (varsayılan 0) sınırını aşarsa izleyici düşer; iletide ilk
// uyumsuz kurallar ve uyumsuz kaynak sayıları (CappedCount, 100 üstü "100+")
// yazar. INSUFFICIENT_DATA varsayılan olarak yalnız not olur
// (insufficient_down açıkken uyumsuz sayılır); NOT_APPLICABLE sayılmaz.
// Kurallar: satır başına bir ad, sonu * ile biten satır önek süzgeci, konsol
// adresi (…#/rules/details?configRuleName=<ad>) adı ve bölgeyi verir; boşsa
// bölgedeki tüm kurallar (en çok 20 sayfa). Adlı ve bulunamayan kural düşürür.
// Yalnız okunur (config:DescribeComplianceByConfigRule); yönlendirme izlenmez.

var cfgRuleRe = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)

const cfgMaxRules = 100

type AWSConfigConfig struct {
	Rules            string `json:"rules,omitempty"` // satır başına bir ad ya da önek*; boş = tümü
	Region           string `json:"region"`
	AccessKey        string `json:"access_key"`
	SecretKey        string `json:"secret_key"`
	SessionToken     string `json:"session_token,omitempty"`
	MaxNonCompliant  int    `json:"max_noncompliant,omitempty"`
	InsufficientDown bool   `json:"insufficient_down,omitempty"`
	APIURL           string `json:"api_url,omitempty"`
	IgnoreTLS        bool   `json:"ignore_tls"`
}

type awsConfigChecker struct{}

func init() { Register("aws_config", awsConfigChecker{}) }

// cfgRef konsol adresinden kural adını ve bölgeyi ayıklar.
func cfgRef(s string) (name, region string, ok bool) {
	u, err := url.Parse(s)
	if err != nil || !strings.Contains(u.Hostname(), "console.aws.amazon.com") {
		return "", "", false
	}
	dec, _ := url.QueryUnescape(u.Fragment)
	for _, p := range nfwSepRe.Split(dec, -1) {
		if k, v, found := strings.Cut(p, "="); found && strings.EqualFold(k, "configRuleName") && cfgRuleRe.MatchString(v) {
			name = v
		}
	}
	if name == "" {
		if i := strings.Index(dec, "/rules/details/"); i >= 0 {
			v := strings.SplitN(dec[i+len("/rules/details/"):], "/", 2)[0]
			if cfgRuleRe.MatchString(v) {
				name = v
			}
		}
	}
	if name == "" {
		return "", "", false
	}
	region = u.Query().Get("region")
	if region == "" {
		if h := strings.SplitN(u.Hostname(), ".", 2); len(h) == 2 && strings.HasPrefix(h[1], "console.aws.amazon.com") && awsRegionRe.MatchString(h[0]) {
			region = h[0]
		}
	}
	return name, region, true
}

func (awsConfigChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c AWSConfigConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	var rules []string
	seen := map[string]bool{}
	for _, p := range strings.FieldsFunc(c.Rules, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' }) {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.Contains(p, "://") {
			n, r, ok := cfgRef(p)
			if !ok {
				return nil, invalid("AWS Config kural adı konsol adresinden alınamadı (…#/rules/details?configRuleName=<ad>)")
			}
			p = n
			if strings.TrimSpace(c.Region) == "" {
				c.Region = r
			}
		}
		if base, pre := strings.CutSuffix(p, "*"); pre {
			if base != "" && !cfgRuleRe.MatchString(base) {
				return nil, invalid("AWS Config kural adı geçersiz (1-128 harf, rakam, tire, alt çizgi, nokta ya da iki nokta)")
			}
		} else if !cfgRuleRe.MatchString(p) {
			return nil, invalid("AWS Config kural adı geçersiz (1-128 harf, rakam, tire, alt çizgi, nokta ya da iki nokta)")
		}
		if !seen[p] {
			seen[p] = true
			rules = append(rules, p)
		}
	}
	if len(rules) > cfgMaxRules {
		return nil, invalid("En çok %d AWS Config kuralı yazılabilir", cfgMaxRules)
	}
	c.Rules = strings.Join(rules, "\n")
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
	if c.MaxNonCompliant < 0 || c.MaxNonCompliant > 1000 {
		return nil, invalid("İzin verilen uyumsuz kural sayısı 0 ile 1000 arasında olmalı")
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("AWS Config uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (awsConfigChecker) Target(raw json.RawMessage) string {
	var c AWSConfigConfig
	json.Unmarshal(raw, &c)
	if c.Rules == "" {
		return "AWS Config (" + c.Region + ")"
	}
	r := strings.Split(c.Rules, "\n")
	if len(r) == 1 {
		return "AWS Config " + r[0] + " (" + c.Region + ")"
	}
	return fmt.Sprintf("AWS Config %s +%d (%s)", r[0], len(r)-1, c.Region)
}

type cfgRuleCompliance struct {
	ConfigRuleName string `json:"ConfigRuleName"`
	Compliance     *struct {
		ComplianceType string `json:"ComplianceType"`
		Contributors   *struct {
			CappedCount int  `json:"CappedCount"`
			CapExceeded bool `json:"CapExceeded"`
		} `json:"ComplianceContributorCount"`
	} `json:"Compliance"`
}

type cfgPage struct {
	Rules     []cfgRuleCompliance `json:"ComplianceByConfigRules"`
	NextToken string              `json:"NextToken"`
}

// cfgSelect adlı kuralları ve önek süzgecini uygular (saf). Dönen ikinci
// değer: adı verilip yanıtta olmayan kurallar.
func cfgSelect(all []cfgRuleCompliance, c AWSConfigConfig) ([]cfgRuleCompliance, []string) {
	if c.Rules == "" {
		return all, nil
	}
	var names, prefixes []string
	for _, r := range strings.Split(c.Rules, "\n") {
		if base, pre := strings.CutSuffix(r, "*"); pre {
			prefixes = append(prefixes, base)
		} else {
			names = append(names, r)
		}
	}
	got := map[string]bool{}
	var out []cfgRuleCompliance
	for _, r := range all {
		keep := false
		for _, n := range names {
			if r.ConfigRuleName == n {
				keep = true
				got[n] = true
			}
		}
		for _, p := range prefixes {
			if strings.HasPrefix(r.ConfigRuleName, p) {
				keep = true
			}
		}
		if keep {
			out = append(out, r)
		}
	}
	var missing []string
	for _, n := range names {
		if !got[n] {
			missing = append(missing, n)
		}
	}
	return out, missing
}

// cfgVerdict uyum durumunu değerlendirir (saf).
func cfgVerdict(rules []cfgRuleCompliance, missing []string, c AWSConfigConfig) (bool, string) {
	if len(missing) > 0 {
		return false, fmt.Sprintf("AWS Config: kural %s bölgesinde bulunamadı: %s", c.Region, strings.Join(missing, ", "))
	}
	if len(rules) == 0 {
		if c.Rules != "" {
			return false, fmt.Sprintf("AWS Config: %s bölgesinde süzgece uyan kural yok", c.Region)
		}
		return false, fmt.Sprintf("AWS Config: %s bölgesinde kural yok", c.Region)
	}
	sort.Slice(rules, func(i, j int) bool { return rules[i].ConfigRuleName < rules[j].ConfigRuleName })
	var bad, insuf []string
	compliant := 0
	for _, r := range rules {
		typ := ""
		if r.Compliance != nil {
			typ = strings.ToUpper(strings.TrimSpace(r.Compliance.ComplianceType))
		}
		switch typ {
		case "COMPLIANT":
			compliant++
		case "NON_COMPLIANT":
			s := r.ConfigRuleName
			if cc := r.Compliance.Contributors; cc != nil && cc.CappedCount > 0 {
				n := fmt.Sprint(cc.CappedCount)
				if cc.CapExceeded {
					n += "+"
				}
				s += " (" + n + ")"
			}
			bad = append(bad, s)
		case "NOT_APPLICABLE":
		default: // INSUFFICIENT_DATA ya da boş
			if c.InsufficientDown {
				bad = append(bad, r.ConfigRuleName+" (INSUFFICIENT_DATA)")
			} else {
				insuf = append(insuf, r.ConfigRuleName)
			}
		}
	}
	list := func(x []string) string {
		if len(x) > 5 {
			return strings.Join(x[:5], ", ") + fmt.Sprintf(" +%d", len(x)-5)
		}
		return strings.Join(x, ", ")
	}
	if len(bad) > c.MaxNonCompliant {
		return false, fmt.Sprintf("AWS Config: %d/%d kural uyumsuz: %s", len(bad), len(rules), list(bad))
	}
	switch {
	case len(bad) > 0 && len(insuf) > 0:
		return true, fmt.Sprintf("AWS Config: %d/%d kural uyumsuz (sınır %d): %s; veri yetersiz: %s", len(bad), len(rules), c.MaxNonCompliant, list(bad), list(insuf))
	case len(bad) > 0:
		return true, fmt.Sprintf("AWS Config: %d/%d kural uyumsuz (sınır %d): %s", len(bad), len(rules), c.MaxNonCompliant, list(bad))
	case len(insuf) > 0:
		return true, fmt.Sprintf("AWS Config: %d kural uyumlu, %d kural veri yetersiz: %s", compliant, len(insuf), list(insuf))
	case len(rules) == 1:
		return true, fmt.Sprintf("AWS Config: %s kuralı uyumlu", rules[0].ConfigRuleName)
	}
	return true, fmt.Sprintf("AWS Config: %d kuralın tümü uyumlu", len(rules))
}

func (awsConfigChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AWSConfigConfig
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
		ep = "https://config." + c.Region + ".amazonaws.com"
		if strings.HasPrefix(c.Region, "cn-") {
			ep += ".cn"
		}
	}
	// Yalnız tam adlar verildiyse en çok 25'lik gruplarla adla sorulur;
	// önek ya da boş liste tüm kuralları sayfalar.
	var batches [][]string
	if c.Rules != "" && !strings.Contains(c.Rules, "*") {
		names := strings.Split(c.Rules, "\n")
		for i := 0; i < len(names); i += 25 {
			batches = append(batches, names[i:min(i+25, len(names))])
		}
	} else {
		batches = [][]string{nil}
	}
	var all []cfgRuleCompliance
	for _, names := range batches {
		token := ""
		for page := 0; page < 20; page++ {
			in := map[string]any{}
			if names != nil {
				in["ConfigRuleNames"] = names
			}
			if token != "" {
				in["NextToken"] = token
			}
			body, _ := json.Marshal(in)
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
			if err != nil {
				return res(false, describeErr(ctx, err))
			}
			req.Header.Set("Content-Type", "application/x-amz-json-1.1")
			req.Header.Set("X-Amz-Target", "StarlingDoveService.DescribeComplianceByConfigRule")
			awsSignV4(req, body, c.Region, "config", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
			resp, err := client.Do(req)
			if err != nil {
				return res(false, describeErr(ctx, err))
			}
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
			resp.Body.Close()
			if resp.StatusCode >= 300 && resp.StatusCode < 400 {
				return res(false, fmt.Sprintf("AWS Config yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
			}
			if resp.StatusCode != http.StatusOK {
				switch typ := sfnErrType(resp, b); typ {
				case "NoSuchConfigRuleException":
					return res(false, fmt.Sprintf("AWS Config: kural %s bölgesinde bulunamadı: %s", c.Region, strings.Join(names, ", ")))
				case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException", "ExpiredTokenException", "InvalidClientTokenId", "MissingAuthenticationToken":
					return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
				case "AccessDeniedException":
					return res(false, "AWS erişim reddi: kimlikte config:DescribeComplianceByConfigRule izni olmalı")
				case "ThrottlingException":
					return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
				}
				return res(false, fmt.Sprintf("Yanıt AWS Config API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
			}
			var out cfgPage
			if json.Unmarshal(b, &out) != nil || out.Rules == nil {
				return res(false, fmt.Sprintf("Yanıt AWS Config API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
			}
			all = append(all, out.Rules...)
			if out.NextToken == "" {
				break
			}
			token = out.NextToken
		}
	}
	sel, missing := cfgSelect(all, c)
	return res(cfgVerdict(sel, missing, c))
}

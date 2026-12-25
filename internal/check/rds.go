package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS RDS DB örneği durumu izleyicisi. Sorgu API'si
// (GET https://rds.{bölge}.amazonaws.com/?Action=DescribeDBInstances
// &Version=2014-10-31) AWS imza sürümü 4 ile (hizmet rds) imzalanır; yanıt
// XML. Örnekler db-instance-id süzgeciyle istenir; liste boşsa bölgedeki tüm
// örnekler okunur (Marker ile en çok 5 sayfa x 100). available başarılıdır;
// failed, storage-full, incompatible-*, inaccessible-encryption-credentials*,
// restore-error, insufficient-capacity, deleting düşürür; stopped/stopping
// stopped_ok kapalıyken düşürür; diğer durumlar (backing-up, modifying,
// maintenance, rebooting, upgrading, starting, ...) geçicidir, beklenir ve
// iletide yazılır. Adı verilen ama bulunamayan örnek de düşürür. Örnek:
// kimlik, ARN (arn:aws:rds:<bölge>:<hesap>:db:<kimlik>) ya da konsol adresi
// (…/rds/home?region=x#database:id=<kimlik>;…). Yalnız okunur
// (rds:DescribeDBInstances izni yeter); yönlendirme izlenmez.

const (
	rdsMaxInstances = 100
	rdsPages        = 5
)

var rdsIDRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

type RDSConfig struct {
	Instances    string `json:"instances,omitempty"` // satır başına bir kimlik; boş = bölgedeki tümü
	Region       string `json:"region"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	StoppedOK    bool   `json:"stopped_ok"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type rdsChecker struct{}

func init() { Register("aws_rds", rdsChecker{}) }

// rdsFromRef ARN ya da konsol adresinden kimliği ve bölgeyi ayıklar.
func rdsFromRef(s string) (id, region string, ok bool) {
	if strings.HasPrefix(s, "arn:") {
		p := strings.Split(s, ":")
		if len(p) != 7 || p[2] != "rds" || p[5] != "db" {
			return "", "", false
		}
		return p[6], p[3], p[6] != ""
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", "", false
	}
	if m := amplifyConsoleRe.FindStringSubmatch(strings.ToLower(u.Hostname())); m != nil {
		region = m[1]
	}
	if r := u.Query().Get("region"); r != "" {
		region = r
	}
	f := u.Fragment
	i := strings.Index(f, "id=")
	if i < 0 {
		return "", "", false
	}
	f = f[i+len("id="):]
	if j := strings.IndexAny(f, ";&?"); j >= 0 {
		f = f[:j]
	}
	f = strings.TrimSpace(f)
	return f, region, f != ""
}

func rdsEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://rds." + region + ".amazonaws.com.cn"
	}
	return "https://rds." + region + ".amazonaws.com"
}

func (rdsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c RDSConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	var ids []string
	seen := map[string]bool{}
	for _, p := range strings.FieldsFunc(c.Instances, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' }) {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "arn:") || strings.Contains(p, "://") {
			n, r, ok := rdsFromRef(p)
			if !ok {
				return nil, invalid("RDS örnek kimliği ARN ya da konsol adresinden alınamadı (…#database:id=<kimlik>)")
			}
			p = n
			if strings.TrimSpace(c.Region) == "" {
				c.Region = r
			}
		}
		p = strings.ToLower(p)
		if !rdsIDRe.MatchString(p) || strings.HasSuffix(p, "-") || strings.Contains(p, "--") {
			return nil, invalid("RDS örnek kimliği geçersiz (harfle başlar, 1-63 harf, rakam ya da tire)")
		}
		if !seen[p] {
			seen[p] = true
			ids = append(ids, p)
		}
	}
	if len(ids) > rdsMaxInstances {
		return nil, invalid("En çok %d RDS örneği yazılabilir", rdsMaxInstances)
	}
	c.Instances = strings.Join(ids, "\n")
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
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("RDS uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func rdsIDs(c RDSConfig) []string {
	if c.Instances == "" {
		return nil
	}
	return strings.Split(c.Instances, "\n")
}

func (rdsChecker) Target(raw json.RawMessage) string {
	var c RDSConfig
	json.Unmarshal(raw, &c)
	ids := rdsIDs(c)
	switch len(ids) {
	case 0:
		return "RDS (" + c.Region + ")"
	case 1:
		return ids[0] + " (" + c.Region + ")"
	}
	return ids[0] + " +" + strconv.Itoa(len(ids)-1) + " (" + c.Region + ")"
}

type rdsInstance struct {
	ID     string `xml:"DBInstanceIdentifier"`
	Status string `xml:"DBInstanceStatus"`
	Engine string `xml:"Engine"`
}

// rdsClass durumu sınıflandırır: ok, down, stopped ya da wait (geçici).
func rdsClass(s string) string {
	switch {
	case s == "available":
		return "ok"
	case s == "stopped", s == "stopping":
		return "stopped"
	case s == "failed", s == "storage-full", s == "restore-error", s == "insufficient-capacity", s == "deleting",
		strings.HasPrefix(s, "incompatible-"), strings.HasPrefix(s, "inaccessible-encryption-credentials"):
		return "down"
	}
	return "wait"
}

func rdsList(is []rdsInstance) string {
	var parts []string
	for i, x := range is {
		if i == 3 {
			parts = append(parts, fmt.Sprintf("+%d", len(is)-3))
			break
		}
		parts = append(parts, x.ID+" ("+x.Status+")")
	}
	return strings.Join(parts, "; ")
}

// rdsVerdict örnek durumlarını değerlendirir (saf).
func rdsVerdict(insts []rdsInstance, c RDSConfig) (bool, string) {
	ids := rdsIDs(c)
	if len(insts) == 0 {
		if len(ids) == 0 {
			return false, fmt.Sprintf("RDS: %s bölgesinde DB örneği yok", c.Region)
		}
		return false, fmt.Sprintf("RDS: örnek %s bölgesinde bulunamadı: %s", c.Region, strings.Join(ids, ", "))
	}
	var missing []string
	if len(ids) > 0 {
		have := map[string]bool{}
		for _, x := range insts {
			have[x.ID] = true
		}
		for _, n := range ids {
			if !have[n] {
				missing = append(missing, n)
			}
		}
	}
	var bad, wait, stopped []rdsInstance
	for _, x := range insts {
		switch rdsClass(x.Status) {
		case "down":
			bad = append(bad, x)
		case "stopped":
			if c.StoppedOK {
				wait = append(wait, x)
				stopped = append(stopped, x)
			} else {
				bad = append(bad, x)
			}
		case "wait":
			wait = append(wait, x)
		}
	}
	switch {
	case len(bad) > 0:
		return false, fmt.Sprintf("RDS: %d/%d örnek sorunlu: %s", len(bad), len(insts), rdsList(bad))
	case len(missing) > 0:
		return false, fmt.Sprintf("RDS: örnek %s bölgesinde bulunamadı: %s", c.Region, strings.Join(missing, ", "))
	case len(wait) > 0 && len(wait) == len(stopped):
		return true, fmt.Sprintf("RDS: %d örnek available, %d örnek durdurulmuş (izinli): %s", len(insts)-len(wait), len(wait), rdsList(wait))
	case len(wait) > 0:
		return true, fmt.Sprintf("RDS: %d örnek available, %d örnek işlemde: %s", len(insts)-len(wait), len(wait), rdsList(wait))
	}
	if len(insts) == 1 {
		return true, fmt.Sprintf("RDS: %s available (%s)", insts[0].ID, insts[0].Engine)
	}
	return true, fmt.Sprintf("RDS: %d örneğin tümü available", len(insts))
}

func (rdsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c RDSConfig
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
	ep := c.APIURL
	if ep == "" {
		ep = rdsEndpoint(c.Region)
	}
	var insts []rdsInstance
	marker := ""
	for page := 0; page < rdsPages; page++ {
		q := url.Values{}
		q.Set("Action", "DescribeDBInstances")
		q.Set("Version", "2014-10-31")
		q.Set("MaxRecords", "100")
		if ids := rdsIDs(c); len(ids) > 0 {
			q.Set("Filters.Filter.1.Name", "db-instance-id")
			for i, n := range ids {
				q.Set("Filters.Filter.1.Values.Value."+strconv.Itoa(i+1), n)
			}
		}
		if marker != "" {
			q.Set("Marker", marker)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep+"/?"+strings.ReplaceAll(q.Encode(), "+", "%20"), nil)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		awsSignV4(req, nil, c.Region, "rds", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return res(false, fmt.Sprintf("RDS yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
		}
		if resp.StatusCode != http.StatusOK {
			var e struct {
				Code string `xml:"Error>Code"`
			}
			xml.Unmarshal(b, &e)
			typ := e.Code
			switch {
			case typ == "InvalidClientTokenId", typ == "SignatureDoesNotMatch", typ == "IncompleteSignature", typ == "ExpiredToken",
				typ == "UnrecognizedClientException", typ == "InvalidSignatureException", typ == "ExpiredTokenException":
				return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
			case typ == "AccessDenied", typ == "AccessDeniedException", typ == "UnauthorizedOperation",
				typ == "" && resp.StatusCode == http.StatusForbidden:
				return res(false, "AWS erişim reddi: kimlikte rds:DescribeDBInstances izni olmalı")
			case typ == "Throttling", typ == "ThrottlingException", typ == "RequestLimitExceeded", resp.StatusCode == http.StatusTooManyRequests:
				return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
			}
			return res(false, fmt.Sprintf("Yanıt RDS API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		var out struct {
			XMLName xml.Name `xml:"DescribeDBInstancesResponse"`
			Result  *struct {
				Instances []rdsInstance `xml:"DBInstances>DBInstance"`
				Marker    string        `xml:"Marker"`
			} `xml:"DescribeDBInstancesResult"`
		}
		if xml.Unmarshal(b, &out) != nil || out.Result == nil {
			return res(false, fmt.Sprintf("Yanıt RDS API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		insts = append(insts, out.Result.Instances...)
		marker = strings.TrimSpace(out.Result.Marker)
		if marker == "" {
			break
		}
	}
	return res(rdsVerdict(insts, c))
}

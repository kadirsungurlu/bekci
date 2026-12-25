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
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS RDS DB kümesi (Aurora, Multi-AZ DB kümesi, DocumentDB, Neptune) durumu
// izleyicisi. Sorgu API'si (GET https://rds.{bölge}.amazonaws.com/
// ?Action=DescribeDBClusters&Version=2014-10-31) AWS imza sürümü 4 ile
// (hizmet rds) imzalanır; yanıt XML. Kümeler db-cluster-id süzgeciyle
// istenir; liste boşsa bölgedeki tüm kümeler okunur (Marker ile en çok
// 5 sayfa x 100). available başarılıdır; failed, inaccessible-encryption-
// credentials*, incompatible-*, migration-failed, deleting düşürür;
// stopped/stopping stopped_ok kapalıyken düşürür; diğer durumlar
// (backing-up, modifying, maintenance, upgrading, starting, ...) geçicidir,
// beklenir. available ama yazıcı örneği olmayan (sunucusuz v1 hariç) küme
// düşürür. Adı verilen ama bulunamayan küme de düşürür. Küme: kimlik, ARN
// (arn:aws:rds:<bölge>:<hesap>:cluster:<kimlik>) ya da konsol adresi
// (…#database:id=<kimlik>;is-cluster=true). Yalnız okunur
// (rds:DescribeDBClusters izni yeter); yönlendirme izlenmez.

const rdsClusterMax = 100

type RDSClusterConfig struct {
	Clusters     string `json:"clusters,omitempty"` // satır başına bir kimlik; boş = bölgedeki tümü
	Region       string `json:"region"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	StoppedOK    bool   `json:"stopped_ok"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type rdsClusterChecker struct{}

func init() { Register("aws_rds_cluster", rdsClusterChecker{}) }

// rdsClusterFromRef ARN ya da konsol adresinden kimliği ve bölgeyi ayıklar.
func rdsClusterFromRef(s string) (id, region string, ok bool) {
	if strings.HasPrefix(s, "arn:") {
		p := strings.Split(s, ":")
		if len(p) != 7 || p[2] != "rds" || p[5] != "cluster" {
			return "", "", false
		}
		return p[6], p[3], p[6] != ""
	}
	return rdsFromRef(s)
}

func (rdsClusterChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c RDSClusterConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	var ids []string
	seen := map[string]bool{}
	for _, p := range strings.FieldsFunc(c.Clusters, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' }) {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "arn:") || strings.Contains(p, "://") {
			n, r, ok := rdsClusterFromRef(p)
			if !ok {
				return nil, invalid("RDS küme kimliği ARN ya da konsol adresinden alınamadı (…#database:id=<kimlik>)")
			}
			p = n
			if strings.TrimSpace(c.Region) == "" {
				c.Region = r
			}
		}
		p = strings.ToLower(p)
		if !rdsIDRe.MatchString(p) || strings.HasSuffix(p, "-") || strings.Contains(p, "--") {
			return nil, invalid("RDS küme kimliği geçersiz (harfle başlar, 1-63 harf, rakam ya da tire)")
		}
		if !seen[p] {
			seen[p] = true
			ids = append(ids, p)
		}
	}
	if len(ids) > rdsClusterMax {
		return nil, invalid("En çok %d RDS kümesi yazılabilir", rdsClusterMax)
	}
	c.Clusters = strings.Join(ids, "\n")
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

func rdsClusterIDs(c RDSClusterConfig) []string {
	if c.Clusters == "" {
		return nil
	}
	return strings.Split(c.Clusters, "\n")
}

func (rdsClusterChecker) Target(raw json.RawMessage) string {
	var c RDSClusterConfig
	json.Unmarshal(raw, &c)
	ids := rdsClusterIDs(c)
	switch len(ids) {
	case 0:
		return "RDS (" + c.Region + ")"
	case 1:
		return ids[0] + " (" + c.Region + ")"
	}
	return ids[0] + " +" + strconv.Itoa(len(ids)-1) + " (" + c.Region + ")"
}

type rdsCluster struct {
	ID         string `xml:"DBClusterIdentifier"`
	Status     string `xml:"Status"`
	Engine     string `xml:"Engine"`
	EngineMode string `xml:"EngineMode"`
	Members    []struct {
		ID     string `xml:"DBInstanceIdentifier"`
		Writer bool   `xml:"IsClusterWriter"`
	} `xml:"DBClusterMembers>DBClusterMember"`
}

// rdsClusterClass durumu sınıflandırır: ok, down, stopped ya da wait.
func rdsClusterClass(s string) string {
	switch {
	case s == "available":
		return "ok"
	case s == "stopped", s == "stopping":
		return "stopped"
	case s == "failed", s == "migration-failed", s == "deleting",
		strings.HasPrefix(s, "incompatible-"), strings.HasPrefix(s, "inaccessible-encryption-credentials"):
		return "down"
	}
	return "wait"
}

// rdsClusterNoWriter available kümede yazıcı örnek yoksa true döner.
// Sunucusuz v1 (EngineMode serverless) kümelerin örneği olmaz.
func rdsClusterNoWriter(x rdsCluster) bool {
	if x.EngineMode == "serverless" {
		return false
	}
	for _, m := range x.Members {
		if m.Writer {
			return false
		}
	}
	return true
}

func rdsClusterList(cs []rdsCluster, st func(rdsCluster) string) string {
	var parts []string
	for i, x := range cs {
		if i == 3 {
			parts = append(parts, fmt.Sprintf("+%d", len(cs)-3))
			break
		}
		parts = append(parts, x.ID+" ("+st(x)+")")
	}
	return strings.Join(parts, "; ")
}

// rdsClusterVerdict küme durumlarını değerlendirir (saf).
func rdsClusterVerdict(cs []rdsCluster, c RDSClusterConfig) (bool, string) {
	ids := rdsClusterIDs(c)
	if len(cs) == 0 {
		if len(ids) == 0 {
			return false, fmt.Sprintf("RDS: %s bölgesinde DB kümesi yok", c.Region)
		}
		return false, fmt.Sprintf("RDS: küme %s bölgesinde bulunamadı: %s", c.Region, strings.Join(ids, ", "))
	}
	var missing []string
	if len(ids) > 0 {
		have := map[string]bool{}
		for _, x := range cs {
			have[x.ID] = true
		}
		for _, n := range ids {
			if !have[n] {
				missing = append(missing, n)
			}
		}
	}
	noWriter := map[string]bool{}
	var bad, wait []rdsCluster
	stopped := 0
	for _, x := range cs {
		switch rdsClusterClass(x.Status) {
		case "ok":
			if rdsClusterNoWriter(x) {
				noWriter[x.ID] = true
				bad = append(bad, x)
			}
		case "down":
			bad = append(bad, x)
		case "stopped":
			if c.StoppedOK {
				wait = append(wait, x)
				stopped++
			} else {
				bad = append(bad, x)
			}
		case "wait":
			wait = append(wait, x)
		}
	}
	st := func(x rdsCluster) string {
		if noWriter[x.ID] {
			return "no-writer"
		}
		return x.Status
	}
	switch {
	case len(bad) > 0:
		return false, fmt.Sprintf("RDS: %d/%d küme sorunlu: %s", len(bad), len(cs), rdsClusterList(bad, st))
	case len(missing) > 0:
		return false, fmt.Sprintf("RDS: küme %s bölgesinde bulunamadı: %s", c.Region, strings.Join(missing, ", "))
	case len(wait) > 0 && len(wait) == stopped:
		return true, fmt.Sprintf("RDS: %d küme available, %d küme durdurulmuş (izinli): %s", len(cs)-len(wait), len(wait), rdsClusterList(wait, st))
	case len(wait) > 0:
		return true, fmt.Sprintf("RDS: %d küme available, %d küme işlemde: %s", len(cs)-len(wait), len(wait), rdsClusterList(wait, st))
	}
	if len(cs) == 1 {
		return true, fmt.Sprintf("RDS: %s kümesi available (%s, %d örnek)", cs[0].ID, cs[0].Engine, len(cs[0].Members))
	}
	return true, fmt.Sprintf("RDS: %d kümenin tümü available", len(cs))
}

func (rdsClusterChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c RDSClusterConfig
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
	var cs []rdsCluster
	marker := ""
	for page := 0; page < rdsPages; page++ {
		q := url.Values{}
		q.Set("Action", "DescribeDBClusters")
		q.Set("Version", "2014-10-31")
		q.Set("MaxRecords", "100")
		if ids := rdsClusterIDs(c); len(ids) > 0 {
			q.Set("Filters.Filter.1.Name", "db-cluster-id")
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
			case typ == "DBClusterNotFoundFault":
				return res(false, fmt.Sprintf("RDS: küme %s bölgesinde bulunamadı: %s", c.Region, strings.Join(rdsClusterIDs(c), ", ")))
			case typ == "InvalidClientTokenId", typ == "SignatureDoesNotMatch", typ == "IncompleteSignature", typ == "ExpiredToken",
				typ == "UnrecognizedClientException", typ == "InvalidSignatureException", typ == "ExpiredTokenException":
				return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
			case typ == "AccessDenied", typ == "AccessDeniedException", typ == "UnauthorizedOperation",
				typ == "" && resp.StatusCode == http.StatusForbidden:
				return res(false, "AWS erişim reddi: kimlikte rds:DescribeDBClusters izni olmalı")
			case typ == "Throttling", typ == "ThrottlingException", typ == "RequestLimitExceeded", resp.StatusCode == http.StatusTooManyRequests:
				return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
			}
			return res(false, fmt.Sprintf("Yanıt RDS API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		var out struct {
			XMLName xml.Name `xml:"DescribeDBClustersResponse"`
			Result  *struct {
				Clusters []rdsCluster `xml:"DBClusters>DBCluster"`
				Marker   string       `xml:"Marker"`
			} `xml:"DescribeDBClustersResult"`
		}
		if xml.Unmarshal(b, &out) != nil || out.Result == nil {
			return res(false, fmt.Sprintf("Yanıt RDS API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		cs = append(cs, out.Result.Clusters...)
		marker = strings.TrimSpace(out.Result.Marker)
		if marker == "" {
			break
		}
	}
	return res(rdsClusterVerdict(cs, c))
}

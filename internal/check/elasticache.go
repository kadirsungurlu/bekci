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

// AWS ElastiCache çoğaltma grubu (Redis OSS / Valkey) durumu izleyicisi.
// Sorgu API'si (GET https://elasticache.{bölge}.amazonaws.com/
// ?Action=DescribeReplicationGroups&Version=2015-02-02) AWS imza sürümü 4 ile
// (hizmet elasticache) imzalanır; yanıt XML. Grup adı verilirse her grup
// ReplicationGroupId ile ayrı istenir (en çok 20); liste boşsa bölgedeki tüm
// gruplar okunur (Marker ile en çok 5 sayfa x 100). available başarılıdır,
// ama bir düğüm grubu (parça) available değilse grup işlemde sayılır;
// create-failed ve deleting düşürür; creating, modifying, snapshotting gibi
// durumlar geçicidir, beklenir ve iletide yazılır. Bulunamayan grup
// (ReplicationGroupNotFoundFault) düşürür. Grup: kimlik, ARN
// (arn:aws:elasticache:<bölge>:<hesap>:replicationgroup:<kimlik>) ya da konsol
// adresi (…/elasticache/home?region=x#/redis/<kimlik>). Yalnız okunur
// (elasticache:DescribeReplicationGroups izni yeter); yönlendirme izlenmez.

const (
	ecacheMaxGroups = 20
	ecachePages     = 5
)

var ecacheIDRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

type ElastiCacheConfig struct {
	Groups       string `json:"groups,omitempty"` // satır başına bir grup; boş = bölgedeki tümü
	Region       string `json:"region"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type ecacheChecker struct{}

func init() { Register("aws_elasticache", ecacheChecker{}) }

// ecacheFromRef ARN ya da konsol adresinden grup kimliğini ve bölgeyi ayıklar.
func ecacheFromRef(s string) (id, region string, ok bool) {
	if strings.HasPrefix(s, "arn:") {
		p := strings.Split(s, ":")
		if len(p) != 7 || p[2] != "elasticache" || p[5] != "replicationgroup" {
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
	f := strings.TrimPrefix(u.Fragment, "/")
	if i := strings.IndexAny(f, "?;&"); i >= 0 {
		f = f[:i]
	}
	p := strings.Split(f, "/")
	if len(p) < 2 {
		return "", "", false
	}
	switch p[0] {
	case "redis", "valkey", "replication-groups":
	default:
		return "", "", false
	}
	id = strings.TrimSpace(p[1])
	return id, region, id != ""
}

func ecacheEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://elasticache." + region + ".amazonaws.com.cn"
	}
	return "https://elasticache." + region + ".amazonaws.com"
}

func (ecacheChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ElastiCacheConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	var ids []string
	seen := map[string]bool{}
	for _, p := range strings.FieldsFunc(c.Groups, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' }) {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "arn:") || strings.Contains(p, "://") {
			n, r, ok := ecacheFromRef(p)
			if !ok {
				return nil, invalid("ElastiCache grup kimliği ARN ya da konsol adresinden alınamadı (…#/redis/<kimlik>)")
			}
			p = n
			if strings.TrimSpace(c.Region) == "" {
				c.Region = r
			}
		}
		p = strings.ToLower(p)
		if !ecacheIDRe.MatchString(p) || strings.HasSuffix(p, "-") || strings.Contains(p, "--") {
			return nil, invalid("ElastiCache grup kimliği geçersiz (harfle başlar, 1-40 harf, rakam ya da tire)")
		}
		if !seen[p] {
			seen[p] = true
			ids = append(ids, p)
		}
	}
	if len(ids) > ecacheMaxGroups {
		return nil, invalid("En çok %d ElastiCache grubu yazılabilir", ecacheMaxGroups)
	}
	c.Groups = strings.Join(ids, "\n")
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
			return nil, invalid("ElastiCache uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func ecacheIDs(c ElastiCacheConfig) []string {
	if c.Groups == "" {
		return nil
	}
	return strings.Split(c.Groups, "\n")
}

func (ecacheChecker) Target(raw json.RawMessage) string {
	var c ElastiCacheConfig
	json.Unmarshal(raw, &c)
	ids := ecacheIDs(c)
	switch len(ids) {
	case 0:
		return "ElastiCache (" + c.Region + ")"
	case 1:
		return ids[0] + " (" + c.Region + ")"
	}
	return ids[0] + " +" + strconv.Itoa(len(ids)-1) + " (" + c.Region + ")"
}

type ecacheGroup struct {
	ID     string `xml:"ReplicationGroupId"`
	Status string `xml:"Status"`
	Engine string `xml:"Engine"`
	Nodes  []struct {
		ID     string `xml:"NodeGroupId"`
		Status string `xml:"Status"`
	} `xml:"NodeGroups>NodeGroup"`
}

// ecacheState grubun etkin durumunu verir: düğüm grubu available değilse
// "available" yerine "<grup durumu>, parça <kimlik>: <durum>".
func ecacheState(g ecacheGroup) (class, label string) {
	s := strings.ToLower(strings.TrimSpace(g.Status))
	switch s {
	case "available":
		for _, n := range g.Nodes {
			if ns := strings.ToLower(strings.TrimSpace(n.Status)); ns != "" && ns != "available" {
				return "wait", s + ", " + n.ID + ": " + ns
			}
		}
		return "ok", s
	case "create-failed", "deleting", "deleted":
		return "down", s
	}
	return "wait", s
}

func ecacheList(gs []ecacheGroup) string {
	var parts []string
	for i, g := range gs {
		if i == 3 {
			parts = append(parts, fmt.Sprintf("+%d", len(gs)-3))
			break
		}
		_, l := ecacheState(g)
		parts = append(parts, g.ID+" ("+l+")")
	}
	return strings.Join(parts, "; ")
}

// ecacheVerdict grup durumlarını değerlendirir (saf). missing: adı verilip
// bulunamayan gruplar.
func ecacheVerdict(gs []ecacheGroup, missing []string, c ElastiCacheConfig) (bool, string) {
	if len(gs) == 0 {
		if len(ecacheIDs(c)) == 0 {
			return false, fmt.Sprintf("ElastiCache: %s bölgesinde çoğaltma grubu yok", c.Region)
		}
		return false, fmt.Sprintf("ElastiCache: grup %s bölgesinde bulunamadı: %s", c.Region, strings.Join(missing, ", "))
	}
	var bad, wait []ecacheGroup
	for _, g := range gs {
		switch cl, _ := ecacheState(g); cl {
		case "down":
			bad = append(bad, g)
		case "wait":
			wait = append(wait, g)
		}
	}
	switch {
	case len(bad) > 0:
		return false, fmt.Sprintf("ElastiCache: %d/%d grup sorunlu: %s", len(bad), len(gs), ecacheList(bad))
	case len(missing) > 0:
		return false, fmt.Sprintf("ElastiCache: grup %s bölgesinde bulunamadı: %s", c.Region, strings.Join(missing, ", "))
	case len(wait) > 0:
		return true, fmt.Sprintf("ElastiCache: %d grup available, %d grup işlemde: %s", len(gs)-len(wait), len(wait), ecacheList(wait))
	}
	if len(gs) == 1 {
		eng := gs[0].Engine
		if eng == "" {
			eng = "redis"
		}
		return true, fmt.Sprintf("ElastiCache: %s available (%s, %d parça)", gs[0].ID, eng, len(gs[0].Nodes))
	}
	return true, fmt.Sprintf("ElastiCache: %d grubun tümü available", len(gs))
}

func (ecacheChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ElastiCacheConfig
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
		ep = ecacheEndpoint(c.Region)
	}
	// fetch tek sayfa okur; notFound true ise grup yok.
	fetch := func(id, marker string) (gs []ecacheGroup, next string, notFound bool, fail string) {
		q := url.Values{}
		q.Set("Action", "DescribeReplicationGroups")
		q.Set("Version", "2015-02-02")
		if id != "" {
			q.Set("ReplicationGroupId", id)
		} else {
			q.Set("MaxRecords", "100")
		}
		if marker != "" {
			q.Set("Marker", marker)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep+"/?"+strings.ReplaceAll(q.Encode(), "+", "%20"), nil)
		if err != nil {
			return nil, "", false, describeErr(ctx, err)
		}
		awsSignV4(req, nil, c.Region, "elasticache", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return nil, "", false, describeErr(ctx, err)
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return nil, "", false, fmt.Sprintf("ElastiCache yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode)
		}
		if resp.StatusCode != http.StatusOK {
			var e struct {
				Code string `xml:"Error>Code"`
			}
			xml.Unmarshal(b, &e)
			typ := e.Code
			switch {
			case typ == "ReplicationGroupNotFoundFault" && id != "":
				return nil, "", true, ""
			case typ == "InvalidClientTokenId", typ == "SignatureDoesNotMatch", typ == "IncompleteSignature", typ == "ExpiredToken",
				typ == "UnrecognizedClientException", typ == "InvalidSignatureException", typ == "ExpiredTokenException":
				return nil, "", false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ)
			case typ == "AccessDenied", typ == "AccessDeniedException", typ == "UnauthorizedOperation",
				typ == "" && resp.StatusCode == http.StatusForbidden:
				return nil, "", false, "AWS erişim reddi: kimlikte elasticache:DescribeReplicationGroups izni olmalı"
			case typ == "Throttling", typ == "ThrottlingException", typ == "RequestLimitExceeded", resp.StatusCode == http.StatusTooManyRequests:
				return nil, "", false, "AWS istek sınırı aşıldı: denetim aralığını artırın"
			}
			return nil, "", false, fmt.Sprintf("Yanıt ElastiCache API'si gibi görünmüyor (HTTP %d)", resp.StatusCode)
		}
		var out struct {
			XMLName xml.Name `xml:"DescribeReplicationGroupsResponse"`
			Result  *struct {
				Groups []ecacheGroup `xml:"ReplicationGroups>ReplicationGroup"`
				Marker string        `xml:"Marker"`
			} `xml:"DescribeReplicationGroupsResult"`
		}
		if xml.Unmarshal(b, &out) != nil || out.Result == nil {
			return nil, "", false, fmt.Sprintf("Yanıt ElastiCache API'si gibi görünmüyor (HTTP %d)", resp.StatusCode)
		}
		return out.Result.Groups, strings.TrimSpace(out.Result.Marker), false, ""
	}
	var gs []ecacheGroup
	var missing []string
	if ids := ecacheIDs(c); len(ids) > 0 {
		for _, id := range ids {
			got, _, nf, fail := fetch(id, "")
			if fail != "" {
				return res(false, fail)
			}
			found := false
			for _, g := range got {
				if strings.EqualFold(g.ID, id) {
					found = true
					gs = append(gs, g)
				}
			}
			if nf || !found {
				missing = append(missing, id)
			}
		}
		return res(ecacheVerdict(gs, missing, c))
	}
	marker := ""
	for page := 0; page < ecachePages; page++ {
		got, next, _, fail := fetch("", marker)
		if fail != "" {
			return res(false, fail)
		}
		gs = append(gs, got...)
		if marker = next; marker == "" {
			break
		}
	}
	return res(ecacheVerdict(gs, nil, c))
}

package check

import (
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

// AWS EKS küme ve düğüm grubu sağlığı izleyicisi. Küme DescribeCluster
// (GET /clusters/{ad}, AWS imza sürümü 4, hizmet eks) ile okunur: ACTIVE ve
// sağlık sorunu yoksa başarılı; FAILED ya da DELETING düşürür, CREATING,
// UPDATING ve PENDING beklenir; ACTIVE kümede health.issues varsa düşer
// (ilk sorunun kodu ve iletisi). Ardından yönetilen düğüm grupları okunur:
// nodegroups boşsa ListNodegroups ile ilk 20 grup, doluysa yalnız verilenler
// (DescribeNodegroup). DEGRADED, CREATE_FAILED, DELETE_FAILED ya da sağlık
// sorunu olan grup düşürür; adıyla verilen grup bulunamazsa ya da siliniyorsa
// da düşer. Küme: ad, ARN (arn:aws:eks:<bölge>:<hesap>:cluster/<ad>) ya da
// konsol adresi. Yalnız okunur (eks:DescribeCluster, eks:ListNodegroups,
// eks:DescribeNodegroup); yönlendirme izlenmez.

var eksNameRe = regexp.MustCompile(`^[0-9A-Za-z][A-Za-z0-9_-]{0,99}$`)

type EKSConfig struct {
	Region       string `json:"region"`
	Cluster      string `json:"cluster"`
	Nodegroups   string `json:"nodegroups,omitempty"` // virgülle ayrılmış, boş = tümü
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type eksChecker struct{}

func init() { Register("aws_eks", eksChecker{}) }

// eksFromRef ARN'den ya da konsol adresinden (…/eks/clusters/<ad>?region=x
// ya da …/eks/home?region=x#/clusters/<ad>) küme adını ve bölgeyi ayıklar.
func eksFromRef(s string) (name, region string, ok bool) {
	if strings.HasPrefix(s, "arn:") {
		p := strings.Split(s, ":")
		if len(p) != 6 || p[2] != "eks" || !strings.HasPrefix(p[5], "cluster/") {
			return "", "", false
		}
		n := strings.TrimPrefix(p[5], "cluster/")
		if !eksNameRe.MatchString(n) {
			return "", "", false
		}
		return n, p[3], true
	}
	u, err := url.Parse(s)
	if err != nil || !strings.Contains(u.Hostname(), "console.aws.amazon.com") {
		return "", "", false
	}
	path := u.Path
	if f := u.Fragment; strings.HasPrefix(strings.TrimLeft(f, "/"), "clusters/") {
		if i := strings.IndexByte(f, '?'); i >= 0 {
			f = f[:i]
		}
		path = "/eks/" + strings.TrimLeft(f, "/")
	}
	i := strings.Index(path, "/clusters/")
	if i < 0 {
		return "", "", false
	}
	n, _ := url.PathUnescape(strings.SplitN(path[i+len("/clusters/"):], "/", 2)[0])
	if !eksNameRe.MatchString(n) {
		return "", "", false
	}
	region = u.Query().Get("region")
	if region == "" {
		if h := strings.SplitN(u.Hostname(), ".", 2); len(h) == 2 && strings.HasPrefix(h[1], "console.aws.amazon.com") && awsRegionRe.MatchString(h[0]) {
			region = h[0]
		}
	}
	return n, region, true
}

func eksGroups(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func (eksChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c EKSConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Cluster = strings.TrimSpace(c.Cluster)
	if c.Cluster == "" {
		return nil, invalid("EKS küme adı gerekli")
	}
	if strings.HasPrefix(c.Cluster, "arn:") || strings.Contains(c.Cluster, "://") {
		n, r, ok := eksFromRef(c.Cluster)
		if !ok {
			return nil, invalid("EKS küme ARN'si ya da konsol adresinden alınamadı")
		}
		c.Cluster = n
		if strings.TrimSpace(c.Region) == "" {
			c.Region = r
		}
	}
	if !eksNameRe.MatchString(c.Cluster) {
		return nil, invalid("EKS küme adı geçersiz")
	}
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if !awsRegionRe.MatchString(c.Region) {
		return nil, invalid("AWS bölgesi geçersiz (ör. eu-central-1)")
	}
	g := eksGroups(c.Nodegroups)
	if len(g) > 20 {
		return nil, invalid("En çok 20 düğüm grubu verilebilir")
	}
	for _, n := range g {
		if !eksNameRe.MatchString(n) {
			return nil, invalid("Düğüm grubu adı geçersiz")
		}
	}
	c.Nodegroups = strings.Join(g, ",")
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
			return nil, invalid("EKS uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (eksChecker) Target(raw json.RawMessage) string {
	var c EKSConfig
	json.Unmarshal(raw, &c)
	return "EKS " + c.Cluster + " (" + c.Region + ")"
}

type eksIssue struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type eksHealth struct {
	Issues []eksIssue `json:"issues"`
}

type eksCluster struct {
	Name    string     `json:"name"`
	Status  string     `json:"status"`
	Version string     `json:"version"`
	Health  *eksHealth `json:"health"`
}

type eksNodegroup struct {
	Name    string     `json:"nodegroupName"`
	Status  string     `json:"status"`
	Health  *eksHealth `json:"health"`
	missing bool
}

func eksIssueText(h *eksHealth) string {
	if h == nil || len(h.Issues) == 0 {
		return ""
	}
	is := h.Issues[0]
	s := strings.TrimSpace(is.Code)
	if m := firstLine(is.Message); m != "" {
		if s != "" {
			s += ": "
		}
		s += m
	}
	if len(h.Issues) > 1 {
		s += fmt.Sprintf(" (+%d)", len(h.Issues)-1)
	}
	return s
}

var eksClusterWait = map[string]string{
	"CREATING": "oluşturuluyor",
	"UPDATING": "güncelleniyor",
	"PENDING":  "bekliyor",
}

// eksVerdict küme ve düğüm gruplarını değerlendirir (saf). explicit: gruplar
// adıyla verildi; more: liste 20'den uzundu.
func eksVerdict(k eksCluster, groups []eksNodegroup, explicit, more bool) (bool, string) {
	st := strings.ToUpper(strings.TrimSpace(k.Status))
	name := k.Name
	switch {
	case eksClusterWait[st] != "":
		return true, fmt.Sprintf("EKS: %s kümesi %s (%s), bekleniyor", name, eksClusterWait[st], st)
	case st != "ACTIVE":
		return false, fmt.Sprintf("EKS: %s kümesi %s durumunda", name, st)
	}
	if t := eksIssueText(k.Health); t != "" {
		return false, fmt.Sprintf("EKS: %s kümesinde sağlık sorunu (%s)", name, t)
	}
	ok := 0
	for _, g := range groups {
		gs := strings.ToUpper(strings.TrimSpace(g.Status))
		switch {
		case g.missing:
			return false, fmt.Sprintf("EKS: %s düğüm grubu bulunamadı", g.Name)
		case gs == "DEGRADED" || gs == "CREATE_FAILED" || gs == "DELETE_FAILED":
			if t := eksIssueText(g.Health); t != "" {
				return false, fmt.Sprintf("EKS: %s düğüm grubu %s durumunda (%s)", g.Name, gs, t)
			}
			return false, fmt.Sprintf("EKS: %s düğüm grubu %s durumunda", g.Name, gs)
		case gs == "DELETING":
			if explicit {
				return false, fmt.Sprintf("EKS: %s düğüm grubu siliniyor", g.Name)
			}
			continue
		}
		if t := eksIssueText(g.Health); t != "" {
			return false, fmt.Sprintf("EKS: %s düğüm grubunda sağlık sorunu (%s)", g.Name, t)
		}
		ok++
	}
	ver := ""
	if k.Version != "" {
		ver = fmt.Sprintf(" (Kubernetes %s)", k.Version)
	}
	switch {
	case ok == 0:
		return true, fmt.Sprintf("EKS: %s kümesi etkin%s, yönetilen düğüm grubu yok", name, ver)
	case more:
		return true, fmt.Sprintf("EKS: %s kümesi etkin%s, ilk %d düğüm grubu sağlıklı", name, ver, ok)
	}
	return true, fmt.Sprintf("EKS: %s kümesi etkin%s, %d düğüm grubu sağlıklı", name, ver, ok)
}

func (eksChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c EKSConfig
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
		ep = "https://eks." + c.Region + ".amazonaws.com"
		if strings.HasPrefix(c.Region, "cn-") {
			ep += ".cn"
		}
	}
	base := ep + "/clusters/" + url.PathEscape(c.Cluster)
	// get yolu okur; 404 notFound=true döner, diğer hatalar ileti olur.
	get := func(rawURL string, out any) (notFound bool, msg string) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return false, describeErr(ctx, err)
		}
		awsSignV4(req, nil, c.Region, "eks", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return false, describeErr(ctx, err)
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return false, fmt.Sprintf("EKS yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode)
		}
		if resp.StatusCode != http.StatusOK {
			typ := sfnErrType(resp, b)
			switch {
			case typ == "ResourceNotFoundException" || typ == "NotFoundException" || (typ == "" && resp.StatusCode == http.StatusNotFound):
				return true, ""
			case typ == "UnrecognizedClientException", typ == "InvalidSignatureException", typ == "SignatureDoesNotMatch", typ == "IncompleteSignatureException",
				typ == "ExpiredTokenException", typ == "InvalidClientTokenId", typ == "UnauthorizedException" || (typ == "" && resp.StatusCode == http.StatusUnauthorized):
				return false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ)
			case typ == "AccessDeniedException", typ == "ForbiddenException", typ == "" && resp.StatusCode == http.StatusForbidden:
				return false, "AWS erişim reddi: kimlikte eks:DescribeCluster, eks:ListNodegroups ve eks:DescribeNodegroup izinleri olmalı"
			case typ == "TooManyRequestsException", typ == "ThrottlingException", resp.StatusCode == http.StatusTooManyRequests:
				return false, "AWS istek sınırı aşıldı: denetim aralığını artırın"
			}
			return false, fmt.Sprintf("Yanıt EKS API'si gibi görünmüyor (HTTP %d)", resp.StatusCode)
		}
		if json.Unmarshal(b, out) != nil {
			return false, fmt.Sprintf("Yanıt EKS API'si gibi görünmüyor (HTTP %d)", resp.StatusCode)
		}
		return false, ""
	}

	var cl struct {
		Cluster *eksCluster `json:"cluster"`
	}
	if nf, m := get(base, &cl); nf {
		return res(false, "EKS kümesi bulunamadı: adı ve bölgeyi denetleyin")
	} else if m != "" {
		return res(false, m)
	}
	if cl.Cluster == nil || cl.Cluster.Status == "" {
		return res(false, "Yanıt EKS API'si gibi görünmüyor (HTTP 200)")
	}
	if cl.Cluster.Name == "" {
		cl.Cluster.Name = c.Cluster
	}
	if st := strings.ToUpper(cl.Cluster.Status); st != "ACTIVE" {
		return res(eksVerdict(*cl.Cluster, nil, false, false))
	}
	names := eksGroups(c.Nodegroups)
	explicit := len(names) > 0
	more := false
	if !explicit {
		var ls struct {
			Nodegroups []string `json:"nodegroups"`
			NextToken  string   `json:"nextToken"`
		}
		if _, m := get(base+"/node-groups?maxResults=20", &ls); m != "" {
			return res(false, m)
		}
		names = ls.Nodegroups
		if len(names) > 20 {
			names = names[:20]
		}
		more = ls.NextToken != ""
	}
	var groups []eksNodegroup
	for _, n := range names {
		var ng struct {
			Nodegroup *eksNodegroup `json:"nodegroup"`
		}
		nf, m := get(base+"/node-groups/"+url.PathEscape(n), &ng)
		switch {
		case nf && explicit:
			groups = append(groups, eksNodegroup{Name: n, missing: true})
			continue
		case nf:
			continue // listelendikten sonra silindi
		case m != "":
			return res(false, m)
		case ng.Nodegroup == nil || ng.Nodegroup.Status == "":
			return res(false, "Yanıt EKS API'si gibi görünmüyor (HTTP 200)")
		}
		if ng.Nodegroup.Name == "" {
			ng.Nodegroup.Name = n
		}
		groups = append(groups, *ng.Nodegroup)
	}
	return res(eksVerdict(*cl.Cluster, groups, explicit, more))
}

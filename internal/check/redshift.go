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
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS Redshift (sağlanan küme) durumu izleyicisi. Sorgu API'si
// (GET https://redshift.{bölge}.amazonaws.com/?Action=DescribeClusters
// &Version=2012-12-01&ClusterIdentifier=…) AWS imza sürümü 4 ile (hizmet
// redshift) imzalanır; yanıt XML. ClusterStatus available ve
// ClusterAvailabilityStatus Available başarılı. hardware-failure,
// storage-full, incompatible-*, deleting, final-snapshot ve
// ClusterAvailabilityStatus Failed/Unavailable düşürür; paused yalnız
// paused_ok kapalıyken düşer. creating, modifying, resizing, rebooting,
// renaming, rotating-keys … ve Maintenance/Modifying beklenir;
// transient_max_min verilirse (dakika) bu süreden uzun geçici durum düşer
// (süre bellekte, mskClock). Bekleyen değişiklik (PendingModifiedValues) ve
// bakım ertelemesi iletide yazılır. Sunucusuz çalışma grupları kapsam dışı.
// Küme: tanımlayıcı, ARN (arn:aws:redshift:<bölge>:<hesap>:cluster:<ad>) ya da
// konsol adresi. Yalnız okunur (redshift:DescribeClusters); yönlendirme izlenmez.

var rsClusterRe = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

type RedshiftConfig struct {
	Cluster         string `json:"cluster"`
	Region          string `json:"region"`
	AccessKey       string `json:"access_key"`
	SecretKey       string `json:"secret_key"`
	SessionToken    string `json:"session_token,omitempty"`
	PausedOK        bool   `json:"paused_ok,omitempty"`
	TransientMaxMin int    `json:"transient_max_min,omitempty"`
	APIURL          string `json:"api_url,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type redshiftChecker struct{}

func init() { Register("aws_redshift", redshiftChecker{}) }

// redshiftFromRef ARN'den ya da konsol adresinden
// (…/redshiftv2/home?region=x#cluster-details?cluster=<ad>) küme adını ve
// bölgeyi ayıklar.
func redshiftFromRef(s string) (name, region string, ok bool) {
	if strings.HasPrefix(s, "arn:") {
		p := strings.SplitN(s, ":", 7)
		if len(p) != 7 || p[2] != "redshift" || p[5] != "cluster" {
			return "", "", false
		}
		return strings.ToLower(p[6]), p[3], true
	}
	u, err := url.Parse(s)
	if err != nil || !strings.Contains(u.Hostname(), "console.aws.amazon.com") {
		return "", "", false
	}
	q := u.Query()
	if i := strings.IndexByte(u.Fragment, '?'); i >= 0 {
		if fq, err := url.ParseQuery(u.Fragment[i+1:]); err == nil {
			for k, v := range fq {
				q[k] = v
			}
		}
	}
	name = q.Get("cluster")
	if name == "" {
		name = q.Get("clusterId")
	}
	if name == "" {
		return "", "", false
	}
	region = u.Query().Get("region")
	if m := amplifyConsoleRe.FindStringSubmatch(strings.ToLower(u.Hostname())); region == "" && m != nil {
		region = m[1]
	}
	return strings.ToLower(name), region, true
}

func redshiftEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://redshift." + region + ".amazonaws.com.cn"
	}
	return "https://redshift." + region + ".amazonaws.com"
}

func (redshiftChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c RedshiftConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Cluster = strings.TrimSpace(c.Cluster)
	if c.Cluster == "" {
		return nil, invalid("Redshift küme tanımlayıcısı gerekli")
	}
	if strings.HasPrefix(c.Cluster, "arn:") || strings.Contains(c.Cluster, "://") {
		n, r, ok := redshiftFromRef(c.Cluster)
		if !ok {
			return nil, invalid("Redshift küme ARN'si ya da konsol adresinden alınamadı")
		}
		c.Cluster = n
		if strings.TrimSpace(c.Region) == "" {
			c.Region = r
		}
	}
	c.Cluster = strings.ToLower(c.Cluster)
	if len(c.Cluster) > 63 || !rsClusterRe.MatchString(c.Cluster) {
		return nil, invalid("Redshift küme tanımlayıcısı geçersiz (küçük harf, rakam ve tire; harfle başlar)")
	}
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
	if c.TransientMaxMin < 0 || c.TransientMaxMin > 10080 {
		return nil, invalid("Geçici durum sınırı 0-10080 dakika olmalı")
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("Redshift uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (redshiftChecker) Target(raw json.RawMessage) string {
	var c RedshiftConfig
	json.Unmarshal(raw, &c)
	return c.Cluster + " (" + c.Region + ")"
}

type rsCluster struct {
	ClusterIdentifier         string `xml:"ClusterIdentifier"`
	ClusterStatus             string `xml:"ClusterStatus"`
	ClusterAvailabilityStatus string `xml:"ClusterAvailabilityStatus"`
	NodeType                  string `xml:"NodeType"`
	NumberOfNodes             int    `xml:"NumberOfNodes"`
	Pending                   *struct {
		NodeType      string `xml:"NodeType"`
		NumberOfNodes int    `xml:"NumberOfNodes"`
		ClusterType   string `xml:"ClusterType"`
	} `xml:"PendingModifiedValues"`
	DeferredEnd []string `xml:"DeferredMaintenanceWindows>DeferredMaintenanceWindow>DeferMaintenanceEndTime"`
}

// rsTransient geçici (beklenen) küme durumları.
var rsTransient = map[string]string{
	"creating":          "oluşturuluyor",
	"modifying":         "değiştiriliyor",
	"resizing":          "boyutlandırılıyor",
	"prep-for-resize":   "boyutlandırmaya hazırlanıyor",
	"resize-cleanup":    "boyutlandırma temizliği",
	"cancelling-resize": "boyutlandırma iptal ediliyor",
	"rebooting":         "yeniden başlatılıyor",
	"renaming":          "yeniden adlandırılıyor",
	"rotating-keys":     "anahtarlar döndürülüyor",
	"updating-hsm":      "HSM güncelleniyor",
	"resuming":          "sürdürülüyor",
	"pausing":           "duraklatılıyor",
}

// rsIsTransient küme durumu ya da erişilebilirlik durumu geçiciyse doğru.
func rsIsTransient(k rsCluster) bool {
	st := strings.ToLower(k.ClusterStatus)
	if st == "available" {
		av := strings.ToLower(k.ClusterAvailabilityStatus)
		return av == "maintenance" || av == "modifying"
	}
	return rsTransient[st] != ""
}

func rsExtra(k rsCluster) string {
	var p []string
	if k.Pending != nil {
		var q []string
		if k.Pending.NodeType != "" {
			q = append(q, k.Pending.NodeType)
		}
		if k.Pending.NumberOfNodes > 0 {
			q = append(q, fmt.Sprintf("%d düğüm", k.Pending.NumberOfNodes))
		}
		if len(q) > 0 {
			p = append(p, fmt.Sprintf("bekleyen değişiklik: %s", strings.Join(q, ", ")))
		}
	}
	if len(k.DeferredEnd) > 0 {
		p = append(p, fmt.Sprintf("bakım ertelendi: %s", k.DeferredEnd[0]))
	}
	if len(p) == 0 {
		return ""
	}
	return "; " + strings.Join(p, "; ")
}

// redshiftVerdict küme durumunu değerlendirir (saf). since: geçici durumun ilk
// görüldüğü an (sıfırsa süre denetlenmez).
func redshiftVerdict(k rsCluster, c RedshiftConfig, since, now time.Time) (bool, string) {
	name := k.ClusterIdentifier
	if name == "" {
		name = c.Cluster
	}
	st := strings.ToLower(strings.TrimSpace(k.ClusterStatus))
	av := k.ClusterAvailabilityStatus
	ex := rsExtra(k)
	switch {
	case st == "paused" && c.PausedOK:
		return true, fmt.Sprintf("Redshift: %s kümesi duraklatılmış, başarılı sayılıyor", name)
	case st == "paused":
		return false, fmt.Sprintf("Redshift: %s kümesi duraklatılmış", name)
	case rsIsTransient(k):
		label := rsTransient[st]
		if label == "" {
			label = strings.ToLower(av)
			if label == "maintenance" {
				label = "bakımda"
			} else {
				label = "değiştiriliyor"
			}
		}
		if c.TransientMaxMin > 0 && !since.IsZero() {
			if d := now.Sub(since); d >= time.Duration(c.TransientMaxMin)*time.Minute {
				return false, fmt.Sprintf("Redshift: %s kümesi %d dakikadır %s durumunda (%s)", name, int(d.Minutes()), st, label)
			}
		}
		return true, fmt.Sprintf("Redshift: %s kümesi %s (%s), bekleniyor", name, label, st) + ex
	case strings.EqualFold(av, "Failed") || strings.EqualFold(av, "Unavailable"):
		return false, fmt.Sprintf("Redshift: %s kümesi erişilemez (%s), durum %s", name, av, st) + ex
	case st == "available":
		if k.NumberOfNodes > 0 && k.NodeType != "" {
			return true, fmt.Sprintf("Redshift: %s kümesi kullanılabilir, %d x %s", name, k.NumberOfNodes, k.NodeType) + ex
		}
		return true, fmt.Sprintf("Redshift: %s kümesi kullanılabilir", name) + ex
	}
	return false, fmt.Sprintf("Redshift: %s kümesi %s durumunda", name, st) + ex
}

var rsSince = &mskClock{m: map[string]mskSeen{}}

func (redshiftChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c RedshiftConfig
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
		ep = redshiftEndpoint(c.Region)
	}
	q := url.Values{}
	q.Set("Action", "DescribeClusters")
	q.Set("Version", "2012-12-01")
	q.Set("ClusterIdentifier", c.Cluster)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep+"/?"+strings.ReplaceAll(q.Encode(), "+", "%20"), nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	awsSignV4(req, nil, c.Region, "redshift", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("Redshift yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Code string `xml:"Error>Code"`
		}
		xml.Unmarshal(b, &e)
		typ := e.Code
		switch {
		case typ == "ClusterNotFound", typ == "ClusterNotFoundFault":
			rsSince.mark(c.Region+"/"+c.Cluster, "", false, time.Now())
			return res(false, fmt.Sprintf("Redshift: %s kümesi %s bölgesinde bulunamadı", c.Cluster, c.Region))
		case typ == "InvalidClientTokenId", typ == "SignatureDoesNotMatch", typ == "IncompleteSignature", typ == "ExpiredToken":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case typ == "AccessDenied", typ == "AccessDeniedException", typ == "UnauthorizedOperation",
			typ == "" && resp.StatusCode == http.StatusForbidden:
			return res(false, "AWS erişim reddi: kimlikte redshift:DescribeClusters izni olmalı")
		case typ == "Throttling", typ == "ThrottlingException", typ == "RequestLimitExceeded", resp.StatusCode == http.StatusTooManyRequests:
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt Redshift API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		XMLName xml.Name `xml:"DescribeClustersResponse"`
		Result  *struct {
			Clusters []rsCluster `xml:"Clusters>Cluster"`
		} `xml:"DescribeClustersResult"`
	}
	if xml.Unmarshal(b, &out) != nil || out.Result == nil {
		return res(false, fmt.Sprintf("Yanıt Redshift API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	if len(out.Result.Clusters) == 0 {
		return res(false, fmt.Sprintf("Redshift: %s kümesi %s bölgesinde bulunamadı", c.Cluster, c.Region))
	}
	k := out.Result.Clusters[0]
	now := time.Now()
	since := rsSince.mark(c.Region+"/"+c.Cluster, strings.ToLower(k.ClusterStatus)+"/"+k.ClusterAvailabilityStatus, rsIsTransient(k), now)
	return res(redshiftVerdict(k, c, since, now))
}

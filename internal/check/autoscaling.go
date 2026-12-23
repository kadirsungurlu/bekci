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
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS EC2 Auto Scaling grubu sağlığı izleyicisi. Sorgu API'si
// (GET https://autoscaling.{bölge}.amazonaws.com/?Action=DescribeAutoScalingGroups
// &Version=2011-01-01&AutoScalingGroupNames.member.1=…) ve ardından
// DescribeScalingActivities (MaxRecords=10, en yeni önce) AWS imza sürümü 4
// ile (hizmet autoscaling) imzalanır; yanıt XML. Sağlıklı örnek = InService
// ve HealthStatus Healthy. Sağlıklı örnek sayısı min_healthy'nin (0 = istenen
// kapasite) altındaysa düşer; o sırada örnek başlatılıyor/sonlandırılıyorsa
// ya da etkinlik sürüyorsa beklenir, transient_max_min verilirse (dakika) bu
// süreden uzun bekleme düşer (süre bellekte, mskClock). Biten en yeni
// etkinlik Failed ve max_age_h (varsayılan 24) içindeyse StatusMessage ile
// düşer (failed_ok kapatır). Grup siliniyorsa (Status) ya da bulunamazsa
// düşer. Askıya alınmış süreçler iletide yazılır. Grup: ad, ARN
// (arn:aws:autoscaling:<bölge>:<hesap>:autoScalingGroup:<uuid>:autoScalingGroupName/<ad>)
// ya da konsol adresi. Yalnız okunur (autoscaling:DescribeAutoScalingGroups,
// autoscaling:DescribeScalingActivities); yönlendirme izlenmez.

type AutoScalingConfig struct {
	Group           string `json:"group"`
	Region          string `json:"region"`
	AccessKey       string `json:"access_key"`
	SecretKey       string `json:"secret_key"`
	SessionToken    string `json:"session_token,omitempty"`
	MinHealthy      int    `json:"min_healthy,omitempty"`
	FailedOK        bool   `json:"failed_ok,omitempty"`
	MaxAgeH         int    `json:"max_age_h,omitempty"`
	TransientMaxMin int    `json:"transient_max_min,omitempty"`
	APIURL          string `json:"api_url,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type autoScalingChecker struct{}

func init() { Register("aws_autoscaling", autoScalingChecker{}) }

// asgFromRef ARN'den ya da konsol adresinden
// (…/ec2/home?region=x#AutoScalingGroupDetails:id=<ad>;view=details) grup
// adını ve bölgeyi ayıklar.
func asgFromRef(s string) (name, region string, ok bool) {
	if strings.HasPrefix(s, "arn:") {
		p := strings.SplitN(s, ":", 8)
		if len(p) != 8 || p[2] != "autoscaling" || p[5] != "autoScalingGroup" || !strings.HasPrefix(p[7], "autoScalingGroupName/") {
			return "", "", false
		}
		return strings.TrimPrefix(p[7], "autoScalingGroupName/"), p[3], true
	}
	u, err := url.Parse(s)
	if err != nil || !strings.Contains(u.Hostname(), "console.aws.amazon.com") {
		return "", "", false
	}
	f := u.Fragment
	if i := strings.IndexByte(f, ':'); i >= 0 && strings.HasPrefix(f, "AutoScalingGroupDetails") {
		for _, kv := range strings.Split(f[i+1:], ";") {
			if v, ok := strings.CutPrefix(kv, "id="); ok {
				name, _ = url.PathUnescape(v)
			}
		}
	}
	if name == "" {
		return "", "", false
	}
	region = u.Query().Get("region")
	if m := amplifyConsoleRe.FindStringSubmatch(strings.ToLower(u.Hostname())); region == "" && m != nil {
		region = m[1]
	}
	return name, region, true
}

func autoScalingEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://autoscaling." + region + ".amazonaws.com.cn"
	}
	return "https://autoscaling." + region + ".amazonaws.com"
}

func (autoScalingChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c AutoScalingConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Group = strings.TrimSpace(c.Group)
	if c.Group == "" {
		return nil, invalid("Auto Scaling grubu adı gerekli")
	}
	if strings.HasPrefix(c.Group, "arn:") || strings.Contains(c.Group, "://") {
		n, r, ok := asgFromRef(c.Group)
		if !ok {
			return nil, invalid("Auto Scaling grubu ARN'si ya da konsol adresinden alınamadı")
		}
		c.Group = n
		if strings.TrimSpace(c.Region) == "" {
			c.Region = r
		}
	}
	if len(c.Group) > 255 || strings.ContainsAny(c.Group, ":\t\r\n") {
		return nil, invalid("Auto Scaling grubu adı geçersiz (en çok 255 karakter, iki nokta içermez)")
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
	if c.MinHealthy < 0 || c.MinHealthy > 10000 {
		return nil, invalid("En az sağlıklı örnek 0-10000 olmalı")
	}
	if c.MaxAgeH == 0 {
		c.MaxAgeH = 24
	}
	if c.MaxAgeH < 1 || c.MaxAgeH > 720 {
		return nil, invalid("Başarısız etkinlik penceresi 1-720 saat olmalı")
	}
	if c.TransientMaxMin < 0 || c.TransientMaxMin > 10080 {
		return nil, invalid("Geçici durum sınırı 0-10080 dakika olmalı")
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("Auto Scaling uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (autoScalingChecker) Target(raw json.RawMessage) string {
	var c AutoScalingConfig
	json.Unmarshal(raw, &c)
	return c.Group + " (" + c.Region + ")"
}

type asgInstance struct {
	InstanceID     string `xml:"InstanceId"`
	LifecycleState string `xml:"LifecycleState"`
	HealthStatus   string `xml:"HealthStatus"`
}

type asgGroup struct {
	Name      string        `xml:"AutoScalingGroupName"`
	MinSize   int           `xml:"MinSize"`
	MaxSize   int           `xml:"MaxSize"`
	Desired   int           `xml:"DesiredCapacity"`
	Status    string        `xml:"Status"`
	Instances []asgInstance `xml:"Instances>member"`
	Suspended []string      `xml:"SuspendedProcesses>member>ProcessName"`
}

type asgActivity struct {
	StatusCode    string `xml:"StatusCode"`
	StatusMessage string `xml:"StatusMessage"`
	Description   string `xml:"Description"`
	StartTime     string `xml:"StartTime"`
	EndTime       string `xml:"EndTime"`
}

// asgActivityDone biten etkinlik durumları.
func asgActivityDone(code string) bool {
	switch code {
	case "Successful", "Failed", "Cancelled":
		return true
	}
	return false
}

// asgInstanceTransient örneğin başlatılma/sonlandırılma sürecinde olup
// olmadığı (sağlıksız sayılmaz, beklenir).
func asgInstanceTransient(st string) bool {
	return strings.HasPrefix(st, "Pending") || strings.HasPrefix(st, "Terminating") ||
		strings.HasPrefix(st, "Detaching") || strings.HasPrefix(st, "EnteringStandby") ||
		strings.HasPrefix(st, "Warmed:Pending")
}

type asgState struct {
	healthy, unhealthy, transient, standby int
	firstBad                               string
}

func asgCount(g asgGroup) asgState {
	var s asgState
	for _, in := range g.Instances {
		st := in.LifecycleState
		switch {
		case st == "InService" && strings.EqualFold(in.HealthStatus, "Healthy"):
			s.healthy++
		case asgInstanceTransient(st):
			s.transient++
		case st == "Standby":
			s.standby++
		default:
			s.unhealthy++
			if s.firstBad == "" {
				s.firstBad = in.InstanceID + " " + st + "/" + in.HealthStatus
			}
		}
	}
	return s
}

func asgExtra(g asgGroup, s asgState) string {
	var p []string
	if s.standby > 0 {
		p = append(p, fmt.Sprintf("%d örnek bekleme kipinde", s.standby))
	}
	if len(g.Suspended) > 0 {
		sp := append([]string(nil), g.Suspended...)
		sort.Strings(sp)
		p = append(p, "askıya alınan süreçler: "+strings.Join(sp, ", "))
	}
	if len(p) == 0 {
		return ""
	}
	return "; " + strings.Join(p, "; ")
}

func asgTrim(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 200 {
		return string(r[:200]) + "…"
	}
	return s
}

// asgBusy grubun ölçeklenme sürecinde olup olmadığı.
func asgBusy(s asgState, acts []asgActivity) bool {
	if s.transient > 0 {
		return true
	}
	return len(acts) > 0 && !asgActivityDone(acts[0].StatusCode)
}

// autoScalingVerdict grubu değerlendirir (saf). since: eksik kapasitenin
// beklenmeye başladığı an (sıfırsa süre denetlenmez).
func autoScalingVerdict(g asgGroup, acts []asgActivity, c AutoScalingConfig, since, now time.Time) (bool, string) {
	name := g.Name
	if name == "" {
		name = c.Group
	}
	s := asgCount(g)
	ex := asgExtra(g, s)
	if g.Status != "" {
		return false, fmt.Sprintf("Auto Scaling: %s grubu %s durumunda", name, g.Status)
	}
	if !c.FailedOK {
		for _, a := range acts {
			if !asgActivityDone(a.StatusCode) {
				continue
			}
			if a.StatusCode == "Failed" {
				t, err := time.Parse(time.RFC3339, a.StartTime)
				if err != nil || now.Sub(t) <= time.Duration(c.MaxAgeH)*time.Hour {
					msg := asgTrim(a.StatusMessage)
					if msg == "" {
						msg = asgTrim(a.Description)
					}
					return false, fmt.Sprintf("Auto Scaling: %s grubunda son ölçekleme etkinliği başarısız: %s", name, msg)
				}
			}
			break
		}
	}
	need := c.MinHealthy
	if need == 0 {
		need = g.Desired
	}
	if s.healthy < need {
		if asgBusy(s, acts) {
			if c.TransientMaxMin > 0 && !since.IsZero() {
				if d := now.Sub(since); d >= time.Duration(c.TransientMaxMin)*time.Minute {
					return false, fmt.Sprintf("Auto Scaling: %s grubunda %d dakikadır sağlıklı örnek %d/%d", name, int(d.Minutes()), s.healthy, need) + ex
				}
			}
			return true, fmt.Sprintf("Auto Scaling: %s grubu ölçekleniyor, sağlıklı örnek %d/%d, bekleniyor", name, s.healthy, need) + ex
		}
		if s.firstBad != "" {
			return false, fmt.Sprintf("Auto Scaling: %s grubunda sağlıklı örnek %d/%d (%s)", name, s.healthy, need, s.firstBad) + ex
		}
		return false, fmt.Sprintf("Auto Scaling: %s grubunda sağlıklı örnek %d/%d", name, s.healthy, need) + ex
	}
	if g.Desired == 0 && s.healthy == 0 {
		return true, fmt.Sprintf("Auto Scaling: %s grubunun istenen kapasitesi 0", name) + ex
	}
	return true, fmt.Sprintf("Auto Scaling: %s grubu sağlıklı, %d/%d örnek (en az %d, en çok %d)", name, s.healthy, g.Desired, g.MinSize, g.MaxSize) + ex
}

var asgSince = &mskClock{m: map[string]mskSeen{}}

func (autoScalingChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AutoScalingConfig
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
		ep = autoScalingEndpoint(c.Region)
	}
	call := func(q url.Values) ([]byte, *Result) {
		q.Set("Version", "2011-01-01")
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep+"/?"+strings.ReplaceAll(q.Encode(), "+", "%20"), nil)
		if err != nil {
			r := res(false, describeErr(ctx, err))
			return nil, &r
		}
		awsSignV4(req, nil, c.Region, "autoscaling", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			r := res(false, describeErr(ctx, err))
			return nil, &r
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			r := res(false, fmt.Sprintf("Auto Scaling yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
			return nil, &r
		}
		if resp.StatusCode != http.StatusOK {
			var e struct {
				Code string `xml:"Error>Code"`
			}
			xml.Unmarshal(b, &e)
			typ := e.Code
			var r Result
			switch {
			case typ == "InvalidClientTokenId", typ == "SignatureDoesNotMatch", typ == "IncompleteSignature", typ == "ExpiredToken":
				r = res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
			case typ == "AccessDenied", typ == "AccessDeniedException", typ == "UnauthorizedOperation",
				typ == "" && resp.StatusCode == http.StatusForbidden:
				r = res(false, "AWS erişim reddi: kimlikte autoscaling:DescribeAutoScalingGroups ve autoscaling:DescribeScalingActivities izni olmalı")
			case typ == "Throttling", typ == "ThrottlingException", typ == "RequestLimitExceeded", resp.StatusCode == http.StatusTooManyRequests:
				r = res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
			default:
				r = res(false, fmt.Sprintf("Yanıt Auto Scaling API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
			}
			return nil, &r
		}
		return b, nil
	}
	q := url.Values{}
	q.Set("Action", "DescribeAutoScalingGroups")
	q.Set("AutoScalingGroupNames.member.1", c.Group)
	b, bad := call(q)
	if bad != nil {
		return *bad
	}
	var out struct {
		XMLName xml.Name `xml:"DescribeAutoScalingGroupsResponse"`
		Result  *struct {
			Groups []asgGroup `xml:"AutoScalingGroups>member"`
		} `xml:"DescribeAutoScalingGroupsResult"`
	}
	if xml.Unmarshal(b, &out) != nil || out.Result == nil {
		return res(false, "Yanıt Auto Scaling API'si gibi görünmüyor (HTTP 200)")
	}
	key := c.Region + "/" + c.Group
	if len(out.Result.Groups) == 0 {
		asgSince.mark(key, "", false, time.Now())
		return res(false, fmt.Sprintf("Auto Scaling: %s grubu %s bölgesinde bulunamadı", c.Group, c.Region))
	}
	g := out.Result.Groups[0]
	q = url.Values{}
	q.Set("Action", "DescribeScalingActivities")
	q.Set("AutoScalingGroupName", c.Group)
	q.Set("MaxRecords", "10")
	b, bad = call(q)
	if bad != nil {
		return *bad
	}
	var ao struct {
		XMLName xml.Name `xml:"DescribeScalingActivitiesResponse"`
		Result  *struct {
			Activities []asgActivity `xml:"Activities>member"`
		} `xml:"DescribeScalingActivitiesResult"`
	}
	if xml.Unmarshal(b, &ao) != nil || ao.Result == nil {
		return res(false, "Yanıt Auto Scaling API'si gibi görünmüyor (HTTP 200)")
	}
	acts := ao.Result.Activities
	sort.SliceStable(acts, func(i, j int) bool { return acts[i].StartTime > acts[j].StartTime })
	now := time.Now()
	s := asgCount(g)
	need := c.MinHealthy
	if need == 0 {
		need = g.Desired
	}
	waiting := s.healthy < need && asgBusy(s, acts)
	since := asgSince.mark(key, "wait", waiting, now)
	return res(autoScalingVerdict(g, acts, c, since, now))
}

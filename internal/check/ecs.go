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

// AWS ECS hizmet dağıtımı izleyicisi.
// POST https://ecs.{bölge}.amazonaws.com/ (JSON 1.1, AWS imza sürümü 4),
// X-Amz-Target AmazonEC2ContainerServiceV20141113.DescribeServices ile tek
// hizmet okunur. Hizmet bulunamazsa, INACTIVE ya da DRAINING ise çalışmıyor;
// PRIMARY dağıtımın rolloutState değeri FAILED ise çalışmıyor (neden iletide);
// IN_PROGRESS ise beklenir (rollout_max_min > 0 ve dağıtım o kadar dakikadan
// uzun sürüyorsa çalışmıyor); dağıtım bitmişken runningCount < desiredCount
// ise çalışmıyor (son hizmet olayı iletide). Yalnız okunur
// (ecs:DescribeServices izni yeter); yönlendirme izlenmez.

var ecsNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,254}$`)

type ECSConfig struct {
	Region        string `json:"region"`
	Cluster       string `json:"cluster"`
	Service       string `json:"service"`
	AccessKey     string `json:"access_key"`
	SecretKey     string `json:"secret_key"`
	SessionToken  string `json:"session_token,omitempty"`
	RolloutMaxMin int    `json:"rollout_max_min"`
	APIURL        string `json:"api_url,omitempty"`
	IgnoreTLS     bool   `json:"ignore_tls"`
}

type ecsChecker struct{}

func init() { Register("aws_ecs", ecsChecker{}) }

// ecsFromRef hizmet ARN'sinden (arn:aws:ecs:{bölge}:{hesap}:service/{küme}/{hizmet})
// ya da konsol adresinden (…/ecs/v2/clusters/{küme}/services/{hizmet}/…?region=x)
// küme, hizmet ve bölgeyi ayıklar.
func ecsFromRef(s string) (cluster, service, region string, ok bool) {
	if strings.HasPrefix(s, "arn:") {
		p := strings.SplitN(s, ":", 6)
		if len(p) != 6 || p[2] != "ecs" {
			return "", "", "", false
		}
		r := strings.Split(p[5], "/")
		if len(r) == 3 && r[0] == "service" && ecsNameRe.MatchString(r[1]) && ecsNameRe.MatchString(r[2]) {
			return r[1], r[2], p[3], true
		}
		return "", "", "", false
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", "", "", false
	}
	p := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i := 0; i+3 < len(p); i++ {
		if p[i] == "clusters" && p[i+2] == "services" && ecsNameRe.MatchString(p[i+1]) && ecsNameRe.MatchString(p[i+3]) {
			region = u.Query().Get("region")
			if region == "" {
				if h := strings.SplitN(u.Hostname(), ".", 2); len(h) == 2 && strings.HasPrefix(h[1], "console.aws.amazon.com") && awsRegionRe.MatchString(h[0]) {
					region = h[0]
				}
			}
			return p[i+1], p[i+3], region, true
		}
	}
	return "", "", "", false
}

func ecsEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://ecs." + region + ".amazonaws.com.cn"
	}
	return "https://ecs." + region + ".amazonaws.com"
}

func (ecsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ECSConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Service = strings.TrimSpace(c.Service)
	if strings.HasPrefix(c.Service, "arn:") || strings.Contains(c.Service, "://") {
		if cl, sv, r, ok := ecsFromRef(c.Service); ok {
			c.Service = sv
			c.Cluster = cl
			if strings.TrimSpace(c.Region) == "" {
				c.Region = r
			}
		}
	}
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if !awsRegionRe.MatchString(c.Region) {
		return nil, invalid("AWS bölgesi geçersiz (ör. eu-central-1)")
	}
	c.Cluster = strings.TrimSpace(c.Cluster)
	if c.Cluster == "" {
		c.Cluster = "default"
	}
	if !ecsNameRe.MatchString(c.Cluster) {
		return nil, invalid("ECS küme adı geçersiz")
	}
	if !ecsNameRe.MatchString(c.Service) {
		return nil, invalid("ECS hizmet adı geçersiz")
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
			return nil, invalid("ECS uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	if c.RolloutMaxMin < 0 || c.RolloutMaxMin > 10080 {
		return nil, invalid("En uzun dağıtım süresi 0-10080 dakika arasında olmalı")
	}
	return encode(c), nil
}

func (ecsChecker) Target(raw json.RawMessage) string {
	var c ECSConfig
	json.Unmarshal(raw, &c)
	return c.Cluster + "/" + c.Service + " (" + c.Region + ")"
}

type ecsDeployment struct {
	Status             string  `json:"status"`
	RolloutState       string  `json:"rolloutState"`
	RolloutStateReason string  `json:"rolloutStateReason"`
	TaskDefinition     string  `json:"taskDefinition"`
	DesiredCount       int     `json:"desiredCount"`
	RunningCount       int     `json:"runningCount"`
	FailedTasks        int     `json:"failedTasks"`
	CreatedAt          awsTime `json:"createdAt"`
}

type ecsService struct {
	ServiceName  string          `json:"serviceName"`
	Status       string          `json:"status"`
	DesiredCount int             `json:"desiredCount"`
	RunningCount int             `json:"runningCount"`
	Deployments  []ecsDeployment `json:"deployments"`
	Events       []struct {
		CreatedAt awsTime `json:"createdAt"`
		Message   string  `json:"message"`
	} `json:"events"`
}

// ecsTaskDef görev tanımı ARN'sinden "aile:sürüm" kısmını döndürür.
func ecsTaskDef(s string) string {
	if i := strings.LastIndex(s, "/"); i >= 0 {
		return s[i+1:]
	}
	return s
}

// ecsVerdict hizmeti değerlendirir (saf).
func ecsVerdict(s ecsService, c ECSConfig, now time.Time) (bool, string) {
	name := c.Service
	switch strings.ToUpper(s.Status) {
	case "INACTIVE":
		return false, fmt.Sprintf("ECS: %s hizmeti etkin değil (INACTIVE, silinmiş)", name)
	case "DRAINING":
		return false, fmt.Sprintf("ECS: %s hizmeti kapatılıyor (DRAINING)", name)
	}
	var primary *ecsDeployment
	for i := range s.Deployments {
		if strings.EqualFold(s.Deployments[i].Status, "PRIMARY") {
			primary = &s.Deployments[i]
			break
		}
	}
	td := ""
	if primary != nil {
		td = ecsTaskDef(primary.TaskDefinition)
		switch strings.ToUpper(primary.RolloutState) {
		case "FAILED":
			why := cpFirstLine(primary.RolloutStateReason)
			if why == "" {
				return false, fmt.Sprintf("ECS: %s dağıtımı başarısız (%s)", name, td)
			}
			return false, fmt.Sprintf("ECS: %s dağıtımı başarısız (%s): %s", name, td, why)
		case "IN_PROGRESS":
			var age time.Duration
			if !primary.CreatedAt.T.IsZero() {
				if age = now.Sub(primary.CreatedAt.T); age < 0 {
					age = 0
				}
			}
			if c.RolloutMaxMin > 0 && age > time.Duration(c.RolloutMaxMin)*time.Minute {
				return false, fmt.Sprintf("ECS: %s dağıtımı %s süredir bitmedi (%s, %d/%d görev), en fazla %d dk olmalı", name, ghAgo(age), td, primary.RunningCount, primary.DesiredCount, c.RolloutMaxMin)
			}
			return true, fmt.Sprintf("ECS: %s dağıtımı sürüyor (%s, %d/%d görev)", name, td, primary.RunningCount, primary.DesiredCount)
		}
	}
	if s.RunningCount < s.DesiredCount {
		ev := ""
		if len(s.Events) > 0 {
			ev = cpFirstLine(s.Events[0].Message)
		}
		if ev == "" {
			return false, fmt.Sprintf("ECS: %s hizmetinde %d/%d görev çalışıyor", name, s.RunningCount, s.DesiredCount)
		}
		return false, fmt.Sprintf("ECS: %s hizmetinde %d/%d görev çalışıyor: %s", name, s.RunningCount, s.DesiredCount, ev)
	}
	if td == "" {
		return true, fmt.Sprintf("ECS: %s hizmetinde %d/%d görev çalışıyor", name, s.RunningCount, s.DesiredCount)
	}
	return true, fmt.Sprintf("ECS: %s hizmetinde %d/%d görev çalışıyor (%s)", name, s.RunningCount, s.DesiredCount, td)
}

func (ecsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ECSConfig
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
		ep = ecsEndpoint(c.Region)
	}
	body, _ := json.Marshal(map[string]any{"cluster": c.Cluster, "services": []string{c.Service}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "AmazonEC2ContainerServiceV20141113.DescribeServices")
	awsSignV4(req, body, c.Region, "ecs", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("ECS yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Type string `json:"__type"`
		}
		json.Unmarshal(b, &e)
		typ := e.Type
		if i := strings.LastIndex(typ, "#"); i >= 0 {
			typ = typ[i+1:]
		}
		switch typ {
		case "ClusterNotFoundException":
			return res(false, fmt.Sprintf("ECS: %s kümesi %s bölgesinde bulunamadı", c.Cluster, c.Region))
		case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "ExpiredTokenException", "InvalidClientTokenId":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case "AccessDeniedException":
			return res(false, "AWS erişim reddi: kimlikte ecs:DescribeServices izni olmalı")
		case "ThrottlingException":
			return res(false, "AWS istek sınırı aşıldı (ThrottlingException): denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt ECS API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var got struct {
		Services *[]ecsService `json:"services"`
		Failures []struct {
			Reason string `json:"reason"`
		} `json:"failures"`
	}
	if json.Unmarshal(b, &got) != nil || got.Services == nil {
		return res(false, fmt.Sprintf("Yanıt ECS API'si gibi görünmüyor (HTTP %d)", 200))
	}
	for _, s := range *got.Services {
		if s.ServiceName == c.Service {
			up, m := ecsVerdict(s, c, time.Now())
			return res(up, m)
		}
	}
	if len(*got.Services) == 1 {
		up, m := ecsVerdict((*got.Services)[0], c, time.Now())
		return res(up, m)
	}
	return res(false, fmt.Sprintf("ECS: %s hizmeti %s kümesinde bulunamadı", c.Service, c.Cluster))
}

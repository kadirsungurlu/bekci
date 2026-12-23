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

// AWS App Runner hizmet durumu izleyicisi. Hizmet AppRunner.DescribeService
// (JSON 1.0 POST, AWS imza sürümü 4, hizmet apprunner) ile okunur. RUNNING
// başarılı; OPERATION_IN_PROGRESS beklenir; CREATE_FAILED, DELETE_FAILED ve
// DELETED düşürür; PAUSED varsayılan düşürür (paused_ok ile başarılı). RUNNING
// iken AppRunner.ListOperations ile en yeni işlem okunur: FAILED ya da
// ROLLBACK_FAILED düşürür, ROLLBACK_SUCCEEDED (dağıtım başarısız, önceki sürüm
// çalışıyor) varsayılan düşürür (rollback_ok ile başarılı). Hizmet: ARN
// (arn:aws:apprunner:<bölge>:<hesap>:service/<ad>/<kimlik>) ya da service_arn
// içeren konsol adresi. Yalnız okunur (apprunner:DescribeService,
// apprunner:ListOperations); yönlendirme izlenmez.

var appRunnerARNRe = regexp.MustCompile(`^arn:aws[a-z-]*:apprunner:([a-z]{2}(-[a-z]+)+-[0-9]{1,2}):[0-9]{12}:service/[A-Za-z0-9][A-Za-z0-9_-]{3,39}/[0-9a-f]{32}$`)

type AppRunnerConfig struct {
	Service      string `json:"service"`
	PausedOK     bool   `json:"paused_ok,omitempty"`
	RollbackOK   bool   `json:"rollback_ok,omitempty"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
	Region       string `json:"region,omitempty"` // ARN'den doldurulur
}

type appRunnerChecker struct{}

func init() { Register("aws_apprunner", appRunnerChecker{}) }

// appRunnerFromRef ARN'yi ya da konsol adresindeki service_arn değerini döndürür.
func appRunnerFromRef(s string) (string, bool) {
	if strings.HasPrefix(s, "arn:") {
		return s, appRunnerARNRe.MatchString(s)
	}
	u, err := url.Parse(s)
	if err != nil || !strings.Contains(u.Hostname(), "console.aws.amazon.com") {
		return "", false
	}
	for _, q := range []string{u.RawQuery, u.Fragment} {
		if i := strings.IndexByte(q, '?'); i >= 0 {
			q = q[i+1:]
		}
		v, _ := url.ParseQuery(q)
		if a := v.Get("service_arn"); appRunnerARNRe.MatchString(a) {
			return a, true
		}
	}
	return "", false
}

func (appRunnerChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c AppRunnerConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Service = strings.TrimSpace(c.Service)
	if c.Service == "" {
		return nil, invalid("App Runner hizmet ARN'si gerekli")
	}
	a, ok := appRunnerFromRef(c.Service)
	if !ok {
		return nil, invalid("App Runner hizmet ARN'si geçersiz (arn:aws:apprunner:<bölge>:<hesap>:service/<ad>/<kimlik>)")
	}
	c.Service = a
	c.Region = appRunnerARNRe.FindStringSubmatch(a)[1]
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
			return nil, invalid("App Runner uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

// appRunnerName ARN'deki hizmet adını döndürür.
func appRunnerName(arn string) string {
	if i := strings.Index(arn, ":service/"); i >= 0 {
		return strings.SplitN(arn[i+9:], "/", 2)[0]
	}
	return arn
}

func (appRunnerChecker) Target(raw json.RawMessage) string {
	var c AppRunnerConfig
	json.Unmarshal(raw, &c)
	return "App Runner " + appRunnerName(c.Service) + " (" + c.Region + ")"
}

type appRunnerOp struct {
	Type   string `json:"Type"`
	Status string `json:"Status"`
}

// appRunnerVerdict hizmet durumunu ve en yeni işlemi değerlendirir (saf).
// op: nil = işlem okunmadı ya da yok.
func appRunnerVerdict(name, status string, op *appRunnerOp, pausedOK, rollbackOK bool) (bool, string) {
	st := strings.ToUpper(strings.TrimSpace(status))
	switch st {
	case "RUNNING":
	case "OPERATION_IN_PROGRESS":
		if op != nil && op.Type != "" {
			return true, fmt.Sprintf("App Runner: %s hizmetinde %s işlemi sürüyor, bekleniyor", name, op.Type)
		}
		return true, fmt.Sprintf("App Runner: %s hizmetinde işlem sürüyor, bekleniyor", name)
	case "PAUSED":
		if pausedOK {
			return true, fmt.Sprintf("App Runner: %s hizmeti duraklatılmış", name)
		}
		return false, fmt.Sprintf("App Runner: %s hizmeti duraklatılmış (PAUSED)", name)
	default:
		return false, fmt.Sprintf("App Runner: %s hizmeti %s durumunda", name, st)
	}
	if op != nil {
		switch strings.ToUpper(op.Status) {
		case "FAILED", "ROLLBACK_FAILED":
			return false, fmt.Sprintf("App Runner: %s hizmetinin son %s işlemi %s", name, op.Type, strings.ToUpper(op.Status))
		case "ROLLBACK_SUCCEEDED":
			if !rollbackOK {
				return false, fmt.Sprintf("App Runner: %s hizmetinin son %s işlemi başarısız, önceki sürüme geri dönüldü", name, op.Type)
			}
			return true, fmt.Sprintf("App Runner: %s hizmeti çalışıyor, son %s işlemi geri alındı", name, op.Type)
		}
		return true, fmt.Sprintf("App Runner: %s hizmeti çalışıyor, son işlem %s %s", name, op.Type, strings.ToUpper(op.Status))
	}
	return true, fmt.Sprintf("App Runner: %s hizmeti çalışıyor", name)
}

func (appRunnerChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AppRunnerConfig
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
		ep = "https://apprunner." + c.Region + ".amazonaws.com"
	}
	name := appRunnerName(c.Service)
	call := func(op string, in any, out any) (notFound bool, msg string) {
		body, _ := json.Marshal(in)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
		if err != nil {
			return false, describeErr(ctx, err)
		}
		req.Header.Set("Content-Type", "application/x-amz-json-1.0")
		req.Header.Set("X-Amz-Target", "AppRunner."+op)
		awsSignV4(req, body, c.Region, "apprunner", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return false, describeErr(ctx, err)
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return false, fmt.Sprintf("App Runner yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode)
		}
		if resp.StatusCode != http.StatusOK {
			switch typ := sfnErrType(resp, b); typ {
			case "ResourceNotFoundException":
				return true, ""
			case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException", "ExpiredTokenException", "InvalidClientTokenId", "MissingAuthenticationToken":
				return false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ)
			case "AccessDeniedException":
				return false, "AWS erişim reddi: kimlikte apprunner:DescribeService ve apprunner:ListOperations izni olmalı"
			case "ThrottlingException", "RequestLimitExceeded", "LimitExceededException":
				return false, "AWS istek sınırı aşıldı: denetim aralığını artırın"
			}
			return false, fmt.Sprintf("Yanıt App Runner API'si gibi görünmüyor (HTTP %d)", resp.StatusCode)
		}
		if json.Unmarshal(b, out) != nil {
			return false, fmt.Sprintf("Yanıt App Runner API'si gibi görünmüyor (HTTP %d)", resp.StatusCode)
		}
		return false, ""
	}
	var ds struct {
		Service *struct {
			ServiceName string `json:"ServiceName"`
			Status      string `json:"Status"`
		} `json:"Service"`
	}
	if nf, m := call("DescribeService", map[string]string{"ServiceArn": c.Service}, &ds); nf {
		return res(false, fmt.Sprintf("App Runner: %s hizmeti %s bölgesinde bulunamadı", name, c.Region))
	} else if m != "" {
		return res(false, m)
	}
	if ds.Service == nil || ds.Service.Status == "" {
		return res(false, "Yanıt App Runner API'si gibi görünmüyor (HTTP 200)")
	}
	if ds.Service.ServiceName != "" {
		name = ds.Service.ServiceName
	}
	st := strings.ToUpper(ds.Service.Status)
	if st != "RUNNING" && st != "OPERATION_IN_PROGRESS" {
		return res(appRunnerVerdict(name, st, nil, c.PausedOK, c.RollbackOK))
	}
	var lo struct {
		List []appRunnerOp `json:"OperationSummaryList"`
	}
	if nf, m := call("ListOperations", map[string]any{"ServiceArn": c.Service, "MaxResults": 1}, &lo); nf {
		return res(false, fmt.Sprintf("App Runner: %s hizmeti %s bölgesinde bulunamadı", name, c.Region))
	} else if m != "" {
		return res(false, m)
	}
	var op *appRunnerOp
	if len(lo.List) > 0 {
		op = &lo.List[0]
	}
	return res(appRunnerVerdict(name, st, op, c.PausedOK, c.RollbackOK))
}

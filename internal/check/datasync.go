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

// AWS DataSync görev yürütme sonucu izleyicisi.
// POST https://datasync.{bölge}.amazonaws.com/ (JSON 1.1, X-Amz-Target
// FmrsService.*, AWS imza sürümü 4, hizmet datasync): DescribeTask görevin
// kendi durumunu (UNAVAILABLE = aracı çevrimdışı) verir; ListTaskExecutions
// yürütmeleri sırasız ve zamansız döndürdüğünden listenin iki ucundaki en çok
// datasyncDescribe yürütme DescribeTaskExecution ile okunup başlangıç zamanına
// göre sıralanır. Biten en yeni yürütme ERROR ise çalışmıyor (ErrorCode +
// ErrorDetail iletide); iptal seçimli; süren yürütmeler beklenmez. max_age_h
// verilirse son başarılı yürütme o süreden eskiyse çalışmıyor. Yalnız okunur.

var (
	datasyncArnRe  = regexp.MustCompile(`^arn:aws[a-z-]*:datasync:([a-z0-9-]+):([0-9]{12}):task/(task-[0-9a-f]{17})$`)
	datasyncTaskRe = regexp.MustCompile(`^task-[0-9a-f]{17}$`)
	datasyncAcctRe = regexp.MustCompile(`^[0-9]{12}$`)
)

const (
	datasyncPageSize = 100
	datasyncMaxPages = 10
	datasyncDescribe = 3 // listenin her ucundan
)

type DataSyncConfig struct {
	Task         string `json:"task"`
	Account      string `json:"account,omitempty"`
	Region       string `json:"region"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	CancelOK     bool   `json:"cancel_ok"`
	MaxAgeH      int    `json:"max_age_h"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type dataSyncChecker struct{}

func init() { Register("aws_datasync", dataSyncChecker{}) }

// datasyncFromRef görev ARN'sinden ya da konsol adresinden
// (…/datasync/home?region=x#/tasks/task-…) görev kimliği, bölge ve hesabı alır.
func datasyncFromRef(s string) (task, region, account string, ok bool) {
	s = strings.TrimSpace(s)
	if m := datasyncArnRe.FindStringSubmatch(s); m != nil {
		return m[3], m[1], m[2], true
	}
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil {
			return "", "", "", false
		}
		region = u.Query().Get("region")
		if region == "" {
			if h := u.Hostname(); strings.HasSuffix(h, ".console.aws.amazon.com") {
				region = strings.TrimSuffix(h, ".console.aws.amazon.com")
			}
		}
		frag := u.Fragment
		i := strings.Index(frag, "/tasks/")
		if i < 0 {
			return "", "", "", false
		}
		frag = frag[i+len("/tasks/"):]
		if j := strings.IndexAny(frag, "/?#&"); j >= 0 {
			frag = frag[:j]
		}
		s = frag
	}
	if !datasyncTaskRe.MatchString(s) {
		return "", "", "", false
	}
	return s, strings.ToLower(region), "", true
}

func datasyncEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://datasync." + region + ".amazonaws.com.cn"
	}
	return "https://datasync." + region + ".amazonaws.com"
}

func datasyncPartition(region string) string {
	switch {
	case strings.HasPrefix(region, "cn-"):
		return "aws-cn"
	case strings.HasPrefix(region, "us-gov-"):
		return "aws-us-gov"
	}
	return "aws"
}

func (c DataSyncConfig) arn() string {
	return "arn:" + datasyncPartition(c.Region) + ":datasync:" + c.Region + ":" + c.Account + ":task/" + c.Task
}

func (dataSyncChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c DataSyncConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.Task) == "" {
		return nil, invalid("DataSync görev ARN'si gerekli")
	}
	task, region, account, ok := datasyncFromRef(c.Task)
	if !ok {
		return nil, invalid("DataSync görevi ARN ya da konsol adresinden alınamadı (ör. arn:aws:datasync:eu-central-1:123456789012:task/task-…)")
	}
	c.Task = task
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if c.Region == "" {
		c.Region = region
	}
	if !awsRegionRe.MatchString(c.Region) {
		return nil, invalid("AWS bölgesi geçersiz (ör. eu-central-1)")
	}
	c.Account = strings.TrimSpace(c.Account)
	if account != "" {
		c.Account = account
	}
	if !datasyncAcctRe.MatchString(c.Account) {
		return nil, invalid("AWS hesap kimliği 12 haneli olmalı (konsol adresi ya da görev kimliği verildiyse gerekli)")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("Son başarılı yürütme süresi 0 ile 8760 saat arasında olmalı")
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
			return nil, invalid("DataSync uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (dataSyncChecker) Target(raw json.RawMessage) string {
	var c DataSyncConfig
	json.Unmarshal(raw, &c)
	return c.Task + " (" + c.Region + ")"
}

type datasyncExec struct {
	ARN       string  `json:"TaskExecutionArn"`
	Status    string  `json:"Status"`
	StartTime awsTime `json:"StartTime"`
	Result    struct {
		ErrorCode   string `json:"ErrorCode"`
		ErrorDetail string `json:"ErrorDetail"`
	} `json:"Result"`
}

func datasyncExecID(arn string) string {
	if i := strings.LastIndex(arn, "/"); i >= 0 {
		return arn[i+1:]
	}
	return arn
}

func datasyncCanceled(code string) bool {
	return strings.Contains(strings.ToLower(code), "cancel")
}

// datasyncVerdict yürütmeleri değerlendirir (saf).
func datasyncVerdict(execs []datasyncExec, c DataSyncConfig, now time.Time) (bool, string) {
	sort.SliceStable(execs, func(a, b int) bool { return execs[a].StartTime.T.After(execs[b].StartTime.T) })
	var lastOK time.Time
	var bad *datasyncExec
	fails, running := 0, 0
	for i := range execs {
		e := &execs[i]
		failed := false
		switch strings.ToUpper(e.Status) {
		case "SUCCESS":
			lastOK = e.StartTime.T
		case "ERROR":
			failed = !(c.CancelOK && datasyncCanceled(e.Result.ErrorCode))
		default: // QUEUED, LAUNCHING, PREPARING, TRANSFERRING, VERIFYING, CANCELLING
			running++
		}
		if failed {
			if bad == nil {
				bad = e
			}
			fails++
		}
		if !lastOK.IsZero() {
			break
		}
	}
	if bad != nil {
		id, age := datasyncExecID(bad.ARN), ghAgo(now.Sub(bad.StartTime.T))
		why := strings.TrimSpace(bad.Result.ErrorCode)
		if d := glueWhy(bad.Result.ErrorDetail); d != "" {
			if why != "" {
				why += ": "
			}
			why += d
		}
		switch {
		case fails > 1 && why != "":
			return false, fmt.Sprintf("AWS DataSync: %s yürütmesi %s başarısız, %s önce başladı: %s (art arda %d)", c.Task, id, age, why, fails)
		case fails > 1:
			return false, fmt.Sprintf("AWS DataSync: %s yürütmesi %s başarısız, %s önce başladı (art arda %d)", c.Task, id, age, fails)
		case why != "":
			return false, fmt.Sprintf("AWS DataSync: %s yürütmesi %s başarısız, %s önce başladı: %s", c.Task, id, age, why)
		}
		return false, fmt.Sprintf("AWS DataSync: %s yürütmesi %s başarısız, %s önce başladı", c.Task, id, age)
	}
	if c.MaxAgeH > 0 {
		if lastOK.IsZero() {
			return false, fmt.Sprintf("AWS DataSync: %s için son yürütmeler arasında başarılı yok (en fazla %d sa olmalı)", c.Task, c.MaxAgeH)
		}
		if age := now.Sub(lastOK); age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("AWS DataSync: %s son başarılı yürütme %s önce başladı, en fazla %d sa olmalı", c.Task, ghAgo(age), c.MaxAgeH)
		}
	}
	if lastOK.IsZero() {
		if running > 0 {
			return false, fmt.Sprintf("AWS DataSync: %s için %d yürütme sürüyor, biten yok", c.Task, running)
		}
		return false, fmt.Sprintf("AWS DataSync: %s için biten yürütme yok", c.Task)
	}
	return true, fmt.Sprintf("AWS DataSync: %s son yürütme başarılı, %s önce başladı", c.Task, ghAgo(now.Sub(lastOK)))
}

// datasyncPick listenin iki ucundan en çok n'er yürütme ARN'si seçer (sıra
// belgelenmediği için en yeni her iki uçta da olabilir).
func datasyncPick(arns []string, n int) []string {
	if len(arns) <= 2*n {
		return arns
	}
	out := append([]string{}, arns[:n]...)
	return append(out, arns[len(arns)-n:]...)
}

func (dataSyncChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c DataSyncConfig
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
		ep = datasyncEndpoint(c.Region)
	}
	call := func(op string, in map[string]any, out any) (string, bool) {
		body, _ := json.Marshal(in)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
		if err != nil {
			return describeErr(ctx, err), false
		}
		req.Header.Set("Content-Type", "application/x-amz-json-1.1")
		req.Header.Set("X-Amz-Target", "FmrsService."+op)
		awsSignV4(req, body, c.Region, "datasync", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return describeErr(ctx, err), false
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return fmt.Sprintf("DataSync yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode), false
		}
		if resp.StatusCode != http.StatusOK {
			switch typ := sfnErrType(resp, b); typ {
			case "InvalidRequestException":
				var e struct {
					Message string `json:"message"`
				}
				json.Unmarshal(b, &e)
				if strings.Contains(strings.ToLower(e.Message), "not found") || strings.Contains(strings.ToLower(e.Message), "does not exist") {
					return fmt.Sprintf("AWS DataSync: %s görevi %s bölgesinde bulunamadı", c.Task, c.Region), false
				}
				return "AWS DataSync isteği reddetti (InvalidRequestException): görev ARN'sini denetleyin", false
			case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException",
				"ExpiredTokenException", "InvalidClientTokenId":
				return fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ), false
			case "AccessDeniedException":
				return "AWS erişim reddi: kimlikte datasync:DescribeTask, datasync:ListTaskExecutions ve datasync:DescribeTaskExecution izinleri olmalı", false
			case "ThrottlingException", "TooManyRequestsException":
				return "AWS istek sınırı aşıldı: denetim aralığını artırın", false
			}
			return fmt.Sprintf("Yanıt AWS DataSync API'si gibi görünmüyor (HTTP %d)", resp.StatusCode), false
		}
		if json.Unmarshal(b, out) != nil {
			return fmt.Sprintf("Yanıt AWS DataSync API'si gibi görünmüyor (HTTP %d)", resp.StatusCode), false
		}
		return "", true
	}
	arn := c.arn()

	var task struct {
		Status      *string `json:"Status"`
		Name        string  `json:"Name"`
		ErrorCode   string  `json:"ErrorCode"`
		ErrorDetail string  `json:"ErrorDetail"`
	}
	if m, ok := call("DescribeTask", map[string]any{"TaskArn": arn}, &task); !ok {
		return res(false, m)
	}
	if task.Status == nil {
		return res(false, "Yanıt AWS DataSync API'si gibi görünmüyor (HTTP 200)")
	}
	if strings.EqualFold(*task.Status, "UNAVAILABLE") {
		why := strings.TrimSpace(task.ErrorCode)
		if d := glueWhy(task.ErrorDetail); d != "" {
			if why != "" {
				why += ": "
			}
			why += d
		}
		if why != "" {
			return res(false, fmt.Sprintf("AWS DataSync: %s görevi kullanılamıyor (aracı çevrimdışı olabilir): %s", c.Task, why))
		}
		return res(false, fmt.Sprintf("AWS DataSync: %s görevi kullanılamıyor (aracı çevrimdışı olabilir)", c.Task))
	}

	var arns []string
	next := ""
	for page := 0; page < datasyncMaxPages; page++ {
		in := map[string]any{"TaskArn": arn, "MaxResults": datasyncPageSize}
		if next != "" {
			in["NextToken"] = next
		}
		var out struct {
			Execs *[]struct {
				ARN string `json:"TaskExecutionArn"`
			} `json:"TaskExecutions"`
			NextToken string `json:"NextToken"`
		}
		if m, ok := call("ListTaskExecutions", in, &out); !ok {
			return res(false, m)
		}
		if out.Execs == nil {
			return res(false, "Yanıt AWS DataSync API'si gibi görünmüyor (HTTP 200)")
		}
		for _, e := range *out.Execs {
			arns = append(arns, e.ARN)
		}
		if next = out.NextToken; next == "" {
			break
		}
	}
	var execs []datasyncExec
	for _, a := range datasyncPick(arns, datasyncDescribe) {
		var e datasyncExec
		if m, ok := call("DescribeTaskExecution", map[string]any{"TaskExecutionArn": a}, &e); !ok {
			return res(false, m)
		}
		if e.ARN == "" {
			e.ARN = a
		}
		execs = append(execs, e)
	}
	up, m := datasyncVerdict(execs, c, time.Now())
	return res(up, m)
}

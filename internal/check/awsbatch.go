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

// AWS Batch iş kuyruğu izleyicisi.
// POST https://batch.{bölge}.amazonaws.com/v1/describejobqueues ile kuyruğun
// durumu (state ENABLED/DISABLED, status VALID/INVALID), ardından
// /v1/listjobs jobStatus=FAILED ile başarısız işler okunur (REST JSON, AWS
// imza sürümü 4, hizmet batch). Kuyruk geçersizse (INVALID) ya da seçilmediyse
// kapalıysa (DISABLED) çalışmıyor; window_h saat içinde biten başarısız iş
// varsa çalışmıyor (en yeni işin adı ve AWS nedeni iletide). Yalnız okunur;
// yönlendirme izlenmez.

var (
	batchArnRe   = regexp.MustCompile(`arn:aws[a-z-]*:batch:([a-z0-9-]+):([0-9]{12}):job-queue/([A-Za-z0-9_-]{1,128})`)
	batchQueueRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	batchJobRe   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}\*?$`)
)

const (
	batchPageSize = 100
	batchMaxPages = 5
)

type AWSBatchConfig struct {
	JobQueue     string `json:"job_queue"`
	Region       string `json:"region"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	WindowH      int    `json:"window_h"`
	JobName      string `json:"job_name,omitempty"`
	DisabledOK   bool   `json:"disabled_ok"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type awsBatchChecker struct{}

func init() { Register("aws_batch", awsBatchChecker{}) }

// batchFromRef kuyruk adını; kuyruk ARN'sinden ya da konsol adresinden
// (…/batch/home?region=x#queues/detail/<arn>) kuyruk adı ve bölgeyi çıkarır.
func batchFromRef(s string) (queue, region string, ok bool) {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil {
			return "", "", false
		}
		frag, err := url.PathUnescape(u.Fragment)
		if err != nil {
			return "", "", false
		}
		if m := batchArnRe.FindStringSubmatch(frag); m != nil {
			return m[3], m[1], true
		}
		region = u.Query().Get("region")
		if region == "" {
			if h := u.Hostname(); strings.HasSuffix(h, ".console.aws.amazon.com") {
				region = strings.TrimSuffix(h, ".console.aws.amazon.com")
			}
		}
		i := strings.Index(frag, "queues/detail/")
		if i < 0 {
			return "", "", false
		}
		s = frag[i+len("queues/detail/"):]
		if j := strings.IndexAny(s, "/?#&"); j >= 0 {
			s = s[:j]
		}
	} else if strings.HasPrefix(s, "arn:") {
		m := batchArnRe.FindStringSubmatch(s)
		if m == nil || m[0] != s {
			return "", "", false
		}
		return m[3], m[1], true
	}
	if !batchQueueRe.MatchString(s) {
		return "", "", false
	}
	return s, strings.ToLower(region), true
}

func batchEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://batch." + region + ".amazonaws.com.cn"
	}
	return "https://batch." + region + ".amazonaws.com"
}

func (awsBatchChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	c := AWSBatchConfig{WindowH: 24}
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.JobQueue) == "" {
		return nil, invalid("AWS Batch iş kuyruğu gerekli")
	}
	q, region, ok := batchFromRef(c.JobQueue)
	if !ok {
		return nil, invalid("AWS Batch iş kuyruğu ad, ARN ya da konsol adresinden alınamadı")
	}
	c.JobQueue = q
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if c.Region == "" {
		c.Region = region
	}
	if !awsRegionRe.MatchString(c.Region) {
		return nil, invalid("AWS bölgesi geçersiz (ör. eu-central-1)")
	}
	if c.WindowH < 1 || c.WindowH > 168 {
		return nil, invalid("Başarısız iş penceresi 1 ile 168 saat arasında olmalı")
	}
	c.JobName = strings.TrimSpace(c.JobName)
	if c.JobName != "" && !batchJobRe.MatchString(c.JobName) {
		return nil, invalid("İş adı süzgeci geçersiz (harf, rakam, tire, alt çizgi; sonda * önek demektir)")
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
			return nil, invalid("AWS Batch uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (awsBatchChecker) Target(raw json.RawMessage) string {
	var c AWSBatchConfig
	json.Unmarshal(raw, &c)
	return c.JobQueue + " (" + c.Region + ")"
}

type batchQueue struct {
	Name         string `json:"jobQueueName"`
	State        string `json:"state"`
	Status       string `json:"status"`
	StatusReason string `json:"statusReason"`
}

type batchJob struct {
	ID           string `json:"jobId"`
	Name         string `json:"jobName"`
	CreatedAt    int64  `json:"createdAt"`
	StoppedAt    int64  `json:"stoppedAt"`
	StatusReason string `json:"statusReason"`
	Container    struct {
		ExitCode *int   `json:"exitCode"`
		Reason   string `json:"reason"`
	} `json:"container"`
}

func (j batchJob) when() time.Time {
	if j.StoppedAt > 0 {
		return time.UnixMilli(j.StoppedAt)
	}
	return time.UnixMilli(j.CreatedAt)
}

func (j batchJob) why() string {
	m := j.Container.Reason
	if m == "" {
		m = j.StatusReason
	}
	m = strings.TrimSpace(strings.SplitN(strings.TrimSpace(m), "\n", 2)[0])
	if r := []rune(m); len(r) > 160 {
		m = string(r[:160]) + "…"
	}
	if j.Container.ExitCode != nil && *j.Container.ExitCode != 0 {
		if m == "" {
			return fmt.Sprintf("exitCode=%d", *j.Container.ExitCode)
		}
		return fmt.Sprintf("%s (exitCode=%d)", m, *j.Container.ExitCode)
	}
	return m
}

func batchNameMatch(filter, name string) bool {
	if filter == "" {
		return true
	}
	if p, ok := strings.CutSuffix(filter, "*"); ok {
		return strings.HasPrefix(name, p)
	}
	return name == filter
}

// batchVerdict kuyruk durumunu ve başarısız işleri değerlendirir (saf).
func batchVerdict(q batchQueue, failed []batchJob, c AWSBatchConfig, now time.Time) (bool, string) {
	if strings.EqualFold(q.Status, "INVALID") {
		if why := glueWhy(q.StatusReason); why != "" {
			return false, fmt.Sprintf("AWS Batch: %s kuyruğu geçersiz (INVALID): %s", c.JobQueue, why)
		}
		return false, fmt.Sprintf("AWS Batch: %s kuyruğu geçersiz (INVALID)", c.JobQueue)
	}
	if strings.EqualFold(q.Status, "DELETING") || strings.EqualFold(q.Status, "DELETED") {
		return false, fmt.Sprintf("AWS Batch: %s kuyruğu siliniyor (%s)", c.JobQueue, strings.ToUpper(q.Status))
	}
	if strings.EqualFold(q.State, "DISABLED") && !c.DisabledOK {
		return false, fmt.Sprintf("AWS Batch: %s kuyruğu kapalı (DISABLED), yeni iş almıyor", c.JobQueue)
	}
	since := now.Add(-time.Duration(c.WindowH) * time.Hour)
	var bad *batchJob
	n := 0
	for i := range failed {
		j := &failed[i]
		if !batchNameMatch(c.JobName, j.Name) || j.when().Before(since) {
			continue
		}
		n++
		if bad == nil || j.when().After(bad.when()) {
			bad = j
		}
	}
	if bad != nil {
		name, age, why := bad.Name, ghAgo(now.Sub(bad.when())), bad.why()
		if name == "" {
			name = glueShortID(bad.ID)
		}
		switch {
		case n > 1 && why != "":
			return false, fmt.Sprintf("AWS Batch: %s kuyruğunda son %d sa içinde %d iş başarısız; en yenisi %s, %s önce: %s", c.JobQueue, c.WindowH, n, name, age, why)
		case n > 1:
			return false, fmt.Sprintf("AWS Batch: %s kuyruğunda son %d sa içinde %d iş başarısız; en yenisi %s, %s önce", c.JobQueue, c.WindowH, n, name, age)
		case why != "":
			return false, fmt.Sprintf("AWS Batch: %s kuyruğunda %s işi başarısız, %s önce: %s", c.JobQueue, name, age, why)
		}
		return false, fmt.Sprintf("AWS Batch: %s kuyruğunda %s işi başarısız, %s önce", c.JobQueue, name, age)
	}
	if strings.EqualFold(q.State, "DISABLED") {
		return true, fmt.Sprintf("AWS Batch: %s kuyruğu kapalı (DISABLED), son %d sa içinde başarısız iş yok", c.JobQueue, c.WindowH)
	}
	return true, fmt.Sprintf("AWS Batch: %s kuyruğu etkin, son %d sa içinde başarısız iş yok", c.JobQueue, c.WindowH)
}

func (awsBatchChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AWSBatchConfig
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
		ep = batchEndpoint(c.Region)
	}
	call := func(path, perm string, in any, out any) (string, bool) {
		body, _ := json.Marshal(in)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+path, bytes.NewReader(body))
		if err != nil {
			return describeErr(ctx, err), false
		}
		req.Header.Set("Content-Type", "application/json")
		awsSignV4(req, body, c.Region, "batch", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return describeErr(ctx, err), false
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return fmt.Sprintf("AWS Batch yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode), false
		}
		if resp.StatusCode != http.StatusOK {
			switch typ := sfnErrType(resp, b); typ {
			case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException",
				"ExpiredTokenException", "InvalidClientTokenId":
				return fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ), false
			case "AccessDeniedException":
				return "AWS erişim reddi: kimlikte " + perm + " izni olmalı", false
			case "ThrottlingException", "TooManyRequestsException":
				return "AWS istek sınırı aşıldı: denetim aralığını artırın", false
			case "ClientException":
				var e struct {
					Message string `json:"message"`
				}
				json.Unmarshal(b, &e)
				if m := glueWhy(e.Message); m != "" {
					return "AWS Batch isteği reddetti (ClientException): " + m, false
				}
				return "AWS Batch isteği reddetti (ClientException)", false
			}
			return fmt.Sprintf("Yanıt AWS Batch API'si gibi görünmüyor (HTTP %d)", resp.StatusCode), false
		}
		if json.Unmarshal(b, out) != nil {
			return fmt.Sprintf("Yanıt AWS Batch API'si gibi görünmüyor (HTTP %d)", resp.StatusCode), false
		}
		return "", true
	}
	var qs struct {
		Queues *[]batchQueue `json:"jobQueues"`
	}
	if m, ok := call("/v1/describejobqueues", "batch:DescribeJobQueues", map[string]any{"jobQueues": []string{c.JobQueue}}, &qs); !ok {
		return res(false, m)
	}
	if qs.Queues == nil {
		return res(false, "Yanıt AWS Batch API'si gibi görünmüyor (HTTP 200)")
	}
	var q *batchQueue
	for i := range *qs.Queues {
		if (*qs.Queues)[i].Name == c.JobQueue {
			q = &(*qs.Queues)[i]
		}
	}
	if q == nil {
		return res(false, fmt.Sprintf("AWS Batch: %s kuyruğu %s bölgesinde bulunamadı", c.JobQueue, c.Region))
	}
	since := time.Now().Add(-time.Duration(c.WindowH) * time.Hour)
	var failed []batchJob
	token := ""
	for page := 0; page < batchMaxPages; page++ {
		in := map[string]any{"jobQueue": c.JobQueue, "jobStatus": "FAILED", "maxResults": batchPageSize}
		if token != "" {
			in["nextToken"] = token
		}
		var out struct {
			Jobs      *[]batchJob `json:"jobSummaryList"`
			NextToken string      `json:"nextToken"`
		}
		if m, ok := call("/v1/listjobs", "batch:ListJobs", in, &out); !ok {
			return res(false, m)
		}
		if out.Jobs == nil {
			return res(false, "Yanıt AWS Batch API'si gibi görünmüyor (HTTP 200)")
		}
		failed = append(failed, *out.Jobs...)
		// Sayfa bütünüyle pencereden eskiyse devam etmeye gerek yok.
		recent := false
		for _, j := range *out.Jobs {
			if !j.when().Before(since) {
				recent = true
				break
			}
		}
		token = out.NextToken
		if token == "" || !recent {
			break
		}
	}
	up, m := batchVerdict(*q, failed, c, time.Now())
	return res(up, m)
}

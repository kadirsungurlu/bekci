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

// AWS DMS çoğaltma görevi durumu izleyicisi. Görev
// AmazonDMSv20160101.DescribeReplicationTasks (JSON 1.1 POST, AWS imza sürümü
// 4, hizmet dms) ile okunur. running başarılı (hata durumundaki tablo varsa
// düşer); failed, failed-move ve deleting düşürür, ileti LastFailureMessage'ı
// verir. stopped: tam yüklemesi biten görev (FULL_LOAD_ONLY_FINISHED)
// başarılı, hata nedeniyle duran görev düşer, kullanıcının durdurduğu görev ve
// hiç başlatılmamış (ready) görev stopped_ok yoksa düşer. creating, starting,
// stopping, modifying, moving, testing beklenir (transient_max_min). Görev:
// tanımlayıcı + bölge, ARN (arn:aws:dms:<bölge>:<hesap>:task:<KİMLİK>) ya da
// konsol adresi. Yalnız okunur (dms:DescribeReplicationTasks).

var (
	dmsIDRe  = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)
	dmsARNRe = regexp.MustCompile(`^arn:aws[a-z-]*:dms:([a-z]{2}(?:-[a-z]+)+-[0-9]{1,2}):[0-9]{12}:task:[A-Z0-9]{1,64}$`)
	dmsURLRe = regexp.MustCompile(`#/?taskDetails/([A-Za-z][A-Za-z0-9-]{0,254})(?:[/?&]|$)`)
)

type DMSConfig struct {
	Task            string `json:"task"`
	Region          string `json:"region"`
	AccessKey       string `json:"access_key"`
	SecretKey       string `json:"secret_key"`
	SessionToken    string `json:"session_token,omitempty"`
	StoppedOK       bool   `json:"stopped_ok,omitempty"`
	TransientMaxMin int    `json:"transient_max_min,omitempty"`
	APIURL          string `json:"api_url,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type dmsChecker struct{}

func init() { Register("aws_dms", dmsChecker{}) }

// dmsRef görev tanımlayıcısını ya da ARN'sini ve (varsa) bölgeyi döndürür.
func dmsRef(s string) (task, region string, ok bool) {
	switch {
	case strings.HasPrefix(s, "arn:"):
		m := dmsARNRe.FindStringSubmatch(s)
		if m == nil {
			return "", "", false
		}
		return s, m[1], true
	case strings.Contains(s, "://"):
		if !strings.Contains(s, ".console.aws.amazon.com/") && !strings.Contains(s, "://console.aws.amazon.com/") {
			return "", "", false
		}
		if d, err := url.QueryUnescape(s); err == nil {
			s = d
		}
		m := dmsURLRe.FindStringSubmatch(s)
		if m == nil {
			return "", "", false
		}
		region = dmsRegionOf(s)
		id := strings.ToLower(m[1])
		if !dmsIDRe.MatchString(id) {
			return "", "", false
		}
		return id, region, true
	}
	s = strings.ToLower(s)
	if len(s) <= 255 && dmsIDRe.MatchString(s) {
		return s, "", true
	}
	return "", "", false
}

// dmsRegionOf konsol adresinden bölgeyi alır.
func dmsRegionOf(s string) string {
	if r := mqRegionQS.FindStringSubmatch(s); r != nil {
		return r[1]
	}
	if r := mqRegionHo.FindStringSubmatch(s); r != nil {
		return r[1]
	}
	return ""
}

func (dmsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c DMSConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Task = strings.TrimSpace(c.Task)
	if c.Task == "" {
		return nil, invalid("DMS çoğaltma görevi gerekli")
	}
	task, region, ok := dmsRef(c.Task)
	if !ok {
		return nil, invalid("DMS görev tanımlayıcısı, ARN ya da konsol adresinden alınamadı (ör. siparis-cdc)")
	}
	c.Task = task
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if c.Region == "" {
		c.Region = region
	}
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
		return nil, invalid("Geçici durum sınırı 0 ile 10080 dakika arasında olmalı")
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("DMS uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (dmsChecker) Target(raw json.RawMessage) string {
	var c DMSConfig
	json.Unmarshal(raw, &c)
	return "DMS " + c.Task + " (" + c.Region + ")"
}

type dmsTask struct {
	ReplicationTaskIdentifier string `json:"ReplicationTaskIdentifier"`
	ReplicationTaskArn        string `json:"ReplicationTaskArn"`
	Status                    string `json:"Status"`
	StopReason                string `json:"StopReason"`
	LastFailureMessage        string `json:"LastFailureMessage"`
	MigrationType             string `json:"MigrationType"`
	ReplicationTaskStats      *struct {
		FullLoadProgressPercent int `json:"FullLoadProgressPercent"`
		TablesErrored           int `json:"TablesErrored"`
	} `json:"ReplicationTaskStats"`
}

// dmsTransient beklenen geçici durumlar.
var dmsTransient = map[string]string{
	"creating":  "oluşturuluyor",
	"starting":  "başlatılıyor",
	"stopping":  "durduruluyor",
	"modifying": "değiştiriliyor",
	"moving":    "taşınıyor",
	"testing":   "deneniyor",
}

// dmsVerdict görev durumunu değerlendirir (saf). since: geçici durumun ilk
// görülme anı (sıfır = bilinmiyor).
func dmsVerdict(t dmsTask, c DMSConfig, since, now time.Time) (bool, string) {
	name := t.ReplicationTaskIdentifier
	if name == "" {
		name = c.Task
	}
	if typ := strings.TrimSpace(t.MigrationType); typ != "" {
		name += " [" + typ + "]"
	}
	st := strings.ToLower(strings.TrimSpace(t.Status))
	why := smReason(t.LastFailureMessage)
	stop := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t.StopReason), "Stop Reason"))
	errored := 0
	progress := -1
	if t.ReplicationTaskStats != nil {
		errored = t.ReplicationTaskStats.TablesErrored
		progress = t.ReplicationTaskStats.FullLoadProgressPercent
	}
	finished := st == "stopped" && strings.Contains(stop, "FULL_LOAD_ONLY_FINISHED")
	if (st == "running" || finished) && errored > 0 {
		return false, fmt.Sprintf("DMS: %s görevinde %d tablo hata durumunda", name, errored)
	}
	switch {
	case st == "running":
		if t.MigrationType != "cdc" && progress >= 0 && progress < 100 {
			return true, fmt.Sprintf("DMS: %s görevi çalışıyor (tam yükleme %%%d)", name, progress)
		}
		return true, fmt.Sprintf("DMS: %s görevi çalışıyor", name)
	case finished:
		return true, fmt.Sprintf("DMS: %s görevinin tam yüklemesi tamamlandı", name)
	case st == "stopped" && strings.Contains(stop, "ERROR"):
		if why != "" {
			return false, fmt.Sprintf("DMS: %s görevi hata nedeniyle durdu (%s): %s", name, stop, why)
		}
		return false, fmt.Sprintf("DMS: %s görevi hata nedeniyle durdu (%s)", name, stop)
	case st == "stopped":
		if c.StoppedOK {
			return true, fmt.Sprintf("DMS: %s görevi durduruldu, hata sayılmıyor", name)
		}
		if stop != "" {
			return false, fmt.Sprintf("DMS: %s görevi durduruldu (%s)", name, stop)
		}
		return false, fmt.Sprintf("DMS: %s görevi durduruldu", name)
	case st == "ready":
		if c.StoppedOK {
			return true, fmt.Sprintf("DMS: %s görevi hazır, başlatılmamış; hata sayılmıyor", name)
		}
		return false, fmt.Sprintf("DMS: %s görevi hazır ama başlatılmamış", name)
	case dmsTransient[st] != "":
		if c.TransientMaxMin > 0 && !since.IsZero() {
			if d := now.Sub(since); d >= time.Duration(c.TransientMaxMin)*time.Minute {
				return false, fmt.Sprintf("DMS: %s görevi %d dakikadır %s durumunda (%s)", name, int(d.Minutes()), st, dmsTransient[st])
			}
		}
		return true, fmt.Sprintf("DMS: %s görevi %s (%s), bekleniyor", name, dmsTransient[st], st)
	}
	if why != "" {
		return false, fmt.Sprintf("DMS: %s görevi %s durumunda: %s", name, st, why)
	}
	return false, fmt.Sprintf("DMS: %s görevi %s durumunda", name, st)
}

var dmsSince = &mskClock{m: map[string]mskSeen{}}

func (dmsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c DMSConfig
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
	byARN := strings.HasPrefix(c.Task, "arn:")
	if (byARN && !dmsARNRe.MatchString(c.Task)) || (!byARN && !dmsIDRe.MatchString(c.Task)) || !awsRegionRe.MatchString(c.Region) {
		return res(false, "DMS görev tanımlayıcısı geçersiz")
	}
	ep := c.APIURL
	if ep == "" {
		ep = "https://dms." + c.Region + ".amazonaws.com"
	}
	filter := "replication-task-id"
	if byARN {
		filter = "replication-task-arn"
	}
	type flt struct {
		Name   string   `json:"Name"`
		Values []string `json:"Values"`
	}
	body, _ := json.Marshal(struct {
		Filters         []flt `json:"Filters"`
		WithoutSettings bool  `json:"WithoutSettings"`
	}{[]flt{{filter, []string{c.Task}}}, true})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "AmazonDMSv20160101.DescribeReplicationTasks")
	awsSignV4(req, body, c.Region, "dms", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	notFound := fmt.Sprintf("DMS: %s görevi %s bölgesinde bulunamadı", c.Task, c.Region)
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("DMS yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		switch typ := sfnErrType(resp, b); typ {
		case "ResourceNotFoundFault", "ResourceNotFoundException":
			return res(false, notFound)
		case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException", "ExpiredTokenException", "InvalidClientTokenId", "MissingAuthenticationToken":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case "AccessDeniedException", "AccessDeniedFault":
			return res(false, "AWS erişim reddi: kimlikte dms:DescribeReplicationTasks izni olmalı")
		case "ThrottlingException", "RequestLimitExceeded", "LimitExceededException":
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt DMS API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		ReplicationTasks *[]dmsTask `json:"ReplicationTasks"`
	}
	if json.Unmarshal(b, &out) != nil || out.ReplicationTasks == nil {
		return res(false, fmt.Sprintf("Yanıt DMS API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var task *dmsTask
	for i := range *out.ReplicationTasks {
		tk := &(*out.ReplicationTasks)[i]
		if (byARN && tk.ReplicationTaskArn == c.Task) || (!byARN && strings.EqualFold(tk.ReplicationTaskIdentifier, c.Task)) {
			task = tk
			break
		}
	}
	if task == nil {
		return res(false, notFound)
	}
	if strings.TrimSpace(task.Status) == "" {
		return res(false, fmt.Sprintf("Yanıt DMS API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	now := time.Now()
	st := strings.ToLower(strings.TrimSpace(task.Status))
	since := dmsSince.mark(c.Region+"/"+c.Task, st, dmsTransient[st] != "", now)
	return res(dmsVerdict(*task, c, since, now))
}

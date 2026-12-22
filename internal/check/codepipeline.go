package check

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS CodePipeline boru hattı sonucu izleyicisi.
// POST https://codepipeline.{bölge}.amazonaws.com/ (JSON 1.1,
// X-Amz-Target: CodePipeline_20150709.ListPipelineExecutions, maxResults 20)
// AWS imza sürümü 4 ile imzalanır. Yürütmeler yeni önce gelir; biten ilk
// yürütme değerlendirilir: Succeeded başarılı, Failed çalışmıyor; Stopped
// stopped_down açıksa çalışmıyor, değilse geçilir; InProgress, Stopping,
// Superseded ve Cancelled geçilir. max_age_h > 0 ise son yürütme o kadar
// saatten eskiyse bayat. Yalnız okunur (codepipeline:ListPipelineExecutions
// izni yeter); yönlendirme izlenmez.

var (
	awsRegionRe    = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$`)
	cpNameRe       = regexp.MustCompile(`^[A-Za-z0-9.@_-]{1,100}$`)
	awsAccessKeyRe = regexp.MustCompile(`^[A-Z0-9]{16,128}$`)
)

type CodePipelineConfig struct {
	Region       string `json:"region"`
	Pipeline     string `json:"pipeline"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	StoppedDown  bool   `json:"stopped_down"`
	MaxAgeH      int    `json:"max_age_h"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type codePipelineChecker struct{}

func init() { Register("aws_codepipeline", codePipelineChecker{}) }

// cpFromURL konsol adresinden (…/codesuite/codepipeline/pipelines/{ad}/view?region=x)
// boru hattı adını ve bölgeyi ayıklar.
func cpFromURL(s string) (name, region string, ok bool) {
	u, err := url.Parse(s)
	if err != nil {
		return "", "", false
	}
	p := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i := 0; i+1 < len(p); i++ {
		if p[i] == "pipelines" && cpNameRe.MatchString(p[i+1]) {
			return p[i+1], u.Query().Get("region"), true
		}
	}
	return "", "", false
}

func cpEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://codepipeline." + region + ".amazonaws.com.cn"
	}
	return "https://codepipeline." + region + ".amazonaws.com"
}

func (codePipelineChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CodePipelineConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Pipeline = strings.TrimSpace(c.Pipeline)
	if strings.Contains(c.Pipeline, "://") {
		if n, r, ok := cpFromURL(c.Pipeline); ok {
			c.Pipeline = n
			if strings.TrimSpace(c.Region) == "" {
				c.Region = r
			}
		}
	}
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if !awsRegionRe.MatchString(c.Region) {
		return nil, invalid("AWS bölgesi geçersiz (ör. eu-central-1)")
	}
	if !cpNameRe.MatchString(c.Pipeline) {
		return nil, invalid("CodePipeline boru hattı adı geçersiz")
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
			return nil, invalid("CodePipeline uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (codePipelineChecker) Target(raw json.RawMessage) string {
	var c CodePipelineConfig
	json.Unmarshal(raw, &c)
	return c.Pipeline + " (" + c.Region + ")"
}

// awsTime JSON 1.1 zamanı: epoch saniye (kesirli) sayı ya da metin.
type awsTime struct{ T time.Time }

func (a *awsTime) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		return nil
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		sec, frac := math.Modf(f)
		a.T = time.Unix(int64(sec), int64(frac*1e9))
		return nil
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		a.T = t
	}
	return nil
}

type cpExecution struct {
	ID              string  `json:"pipelineExecutionId"`
	Status          string  `json:"status"`
	StartTime       awsTime `json:"startTime"`
	LastUpdateTime  awsTime `json:"lastUpdateTime"`
	SourceRevisions []struct {
		RevisionSummary string `json:"revisionSummary"`
	} `json:"sourceRevisions"`
	StopTrigger *struct {
		Reason string `json:"reason"`
	} `json:"stopTrigger"`
}

func cpShortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func cpFirstLine(s string) string {
	s = strings.TrimSpace(s)
	// CodeCommit/GitHub özeti JSON olabilir: {"ProviderType":"GitHub","CommitMessage":"..."}
	if strings.HasPrefix(s, "{") {
		var j struct {
			CommitMessage string `json:"CommitMessage"`
		}
		if json.Unmarshal([]byte(s), &j) == nil {
			s = strings.TrimSpace(j.CommitMessage)
		}
	}
	s = strings.TrimSpace(strings.SplitN(s, "\n", 2)[0])
	if len([]rune(s)) > 100 {
		s = string([]rune(s)[:100]) + "..."
	}
	return s
}

// codePipelineVerdict yürütmeleri değerlendirir (saf; yeni önce).
func codePipelineVerdict(es []cpExecution, c CodePipelineConfig, now time.Time) (bool, string) {
	name := c.Pipeline
	for _, e := range es {
		st := strings.ToLower(e.Status)
		if st != "succeeded" && st != "failed" && !(st == "stopped" && c.StoppedDown) {
			continue // süren, durdurulan, yerini yeniye bırakan, iptal
		}
		t := e.LastUpdateTime.T
		if t.IsZero() {
			t = e.StartTime.T
		}
		var age time.Duration
		if !t.IsZero() {
			if age = now.Sub(t); age < 0 {
				age = 0
			}
		}
		id := cpShortID(e.ID)
		if st == "stopped" {
			reason := ""
			if e.StopTrigger != nil {
				reason = cpFirstLine(e.StopTrigger.Reason)
			}
			if reason == "" {
				return false, fmt.Sprintf("CodePipeline: %s yürütme %s durduruldu, %s önce", name, id, ghAgo(age))
			}
			return false, fmt.Sprintf("CodePipeline: %s yürütme %s durduruldu, %s önce: %s", name, id, ghAgo(age), reason)
		}
		if st == "failed" {
			msg := ""
			for _, r := range e.SourceRevisions {
				if msg = cpFirstLine(r.RevisionSummary); msg != "" {
					break
				}
			}
			if msg == "" {
				return false, fmt.Sprintf("CodePipeline: %s yürütme %s başarısız, %s önce", name, id, ghAgo(age))
			}
			return false, fmt.Sprintf("CodePipeline: %s yürütme %s başarısız, %s önce: %s", name, id, ghAgo(age), msg)
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("CodePipeline: %s son yürütme %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("CodePipeline: %s yürütme %s başarılı, %s önce", name, id, ghAgo(age))
	}
	return false, fmt.Sprintf("CodePipeline: %s için biten yürütme yok", name)
}

// awsURIEncode SigV4 URI kodlaması: harf, rakam ve -_.~ dışında her bayt %XX;
// slash=false iken / korunur.
func awsURIEncode(s string, slash bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' || c == '~' || (c == '/' && !slash) {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}

// awsSignV4 isteği AWS imza sürümü 4 ile imzalar (S3 dışı hizmetler).
func awsSignV4(req *http.Request, body []byte, region, service, akid, secret, token string, now time.Time) {
	amzDate := now.UTC().Format("20060102T150405Z")
	day := amzDate[:8]
	req.Header.Set("X-Amz-Date", amzDate)
	if token != "" {
		req.Header.Set("X-Amz-Security-Token", token)
	}
	hdr := map[string]string{
		"host":       req.URL.Host,
		"x-amz-date": amzDate,
	}
	// Boş başlık imzaya girmez (GET isteklerinde Content-Type ve X-Amz-Target yok).
	if v := req.Header.Get("Content-Type"); v != "" {
		hdr["content-type"] = v
	}
	if v := req.Header.Get("X-Amz-Target"); v != "" {
		hdr["x-amz-target"] = v
	}
	if token != "" {
		hdr["x-amz-security-token"] = token
	}
	names := make([]string, 0, len(hdr))
	for k := range hdr {
		names = append(names, k)
	}
	sort.Strings(names)
	var ch strings.Builder
	for _, k := range names {
		ch.WriteString(k + ":" + strings.TrimSpace(hdr[k]) + "\n")
	}
	signed := strings.Join(names, ";")
	// S3 dışı hizmetlerde kanonik yol kaçışlı yolun yeniden kaçışlanmış biçimidir
	// (dal adındaki %2F -> %252F); sorgu anahtara göre sıralı ve kaçışlı.
	path := awsURIEncode(req.URL.EscapedPath(), false)
	if path == "" {
		path = "/"
	}
	var qs []string
	q, _ := url.ParseQuery(req.URL.RawQuery)
	for k, vs := range q {
		for _, v := range vs {
			qs = append(qs, awsURIEncode(k, true)+"="+awsURIEncode(v, true))
		}
	}
	sort.Strings(qs)
	ph := sha256.Sum256(body)
	canon := req.Method + "\n" + path + "\n" + strings.Join(qs, "&") + "\n" + ch.String() + "\n" + signed + "\n" + hex.EncodeToString(ph[:])
	scope := day + "/" + region + "/" + service + "/aws4_request"
	h := sha256.Sum256([]byte(canon))
	sts := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hex.EncodeToString(h[:])
	mac := func(k []byte, s string) []byte {
		m := hmac.New(sha256.New, k)
		m.Write([]byte(s))
		return m.Sum(nil)
	}
	k := mac(mac(mac(mac([]byte("AWS4"+secret), day), region), service), "aws4_request")
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+akid+"/"+scope+", SignedHeaders="+signed+", Signature="+hex.EncodeToString(mac(k, sts)))
}

func (codePipelineChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CodePipelineConfig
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
		ep = cpEndpoint(c.Region)
	}
	body, _ := json.Marshal(map[string]any{"pipelineName": c.Pipeline, "maxResults": 20})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "CodePipeline_20150709.ListPipelineExecutions")
	awsSignV4(req, body, c.Region, "codepipeline", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("CodePipeline yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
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
		case "PipelineNotFoundException":
			return res(false, fmt.Sprintf("CodePipeline: %s boru hattı %s bölgesinde bulunamadı", c.Pipeline, c.Region))
		case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "ExpiredTokenException", "InvalidClientTokenId":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case "AccessDeniedException":
			return res(false, "AWS erişim reddi: kimlikte codepipeline:ListPipelineExecutions izni olmalı")
		case "ThrottlingException":
			return res(false, "AWS istek sınırı aşıldı (ThrottlingException): denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt CodePipeline API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		Summaries *[]cpExecution `json:"pipelineExecutionSummaries"`
	}
	if json.Unmarshal(b, &out) != nil {
		return res(false, fmt.Sprintf("Yanıt CodePipeline API'si gibi görünmüyor (HTTP %d)", 200))
	}
	var es []cpExecution
	if out.Summaries != nil {
		es = *out.Summaries
	}
	up, m := codePipelineVerdict(es, c, time.Now())
	return res(up, m)
}

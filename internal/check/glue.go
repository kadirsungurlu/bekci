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

// AWS Glue iş çalıştırma sonucu izleyicisi.
// POST https://glue.{bölge}.amazonaws.com/ (JSON 1.1, X-Amz-Target
// AWSGlue.GetJobRuns, AWS imza sürümü 4, hizmet glue) ile işin son
// çalıştırmaları okunur. Biten en yeni çalıştırma FAILED, TIMEOUT, ERROR ya da
// EXPIRED ise çalışmıyor (Glue'nun ErrorMessage'ı iletide); STOPPED seçimli;
// süren çalıştırmalar beklenmez. max_age_h verilirse son başarılı çalıştırma o
// süreden eskiyse çalışmıyor. Yalnız okunur; yönlendirme izlenmez.

var glueArnRe = regexp.MustCompile(`^arn:aws[a-z-]*:glue:([a-z0-9-]+):([0-9]{12}):job/(.+)$`)

const gluePageSize = 50

type GlueConfig struct {
	Job          string `json:"job"`
	Region       string `json:"region"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	StoppedOK    bool   `json:"stopped_ok"`
	MaxAgeH      int    `json:"max_age_h"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type glueChecker struct{}

func init() { Register("aws_glue", glueChecker{}) }

// glueFromRef iş adını; iş ARN'sinden ya da Glue Studio konsol adresinden
// (…/gluestudio/home?region=x#/editor/job/<ad>/runs) iş adı ve bölgeyi çıkarır.
func glueFromRef(s string) (job, region string, ok bool) {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil {
			return "", "", false
		}
		region = u.Query().Get("region")
		if region == "" {
			if h := u.Hostname(); strings.HasSuffix(h, ".console.aws.amazon.com") {
				region = strings.TrimSuffix(h, ".console.aws.amazon.com")
			}
		}
		frag := u.Fragment
		i := strings.Index(frag, "/job/")
		if i < 0 {
			return "", "", false
		}
		frag = frag[i+len("/job/"):]
		if j := strings.IndexAny(frag, "/?#&"); j >= 0 {
			frag = frag[:j]
		}
		name, err := url.PathUnescape(frag)
		if err != nil {
			return "", "", false
		}
		s = name
	} else if m := glueArnRe.FindStringSubmatch(s); m != nil {
		s, region = m[3], m[1]
	} else if strings.HasPrefix(s, "arn:") {
		return "", "", false
	}
	if s == "" || len(s) > 255 || strings.ContainsAny(s, "\r\n\t") || strings.TrimSpace(s) != s {
		return "", "", false
	}
	return s, strings.ToLower(region), true
}

func glueEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://glue." + region + ".amazonaws.com.cn"
	}
	return "https://glue." + region + ".amazonaws.com"
}

func (glueChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GlueConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.Job) == "" {
		return nil, invalid("Glue iş adı gerekli")
	}
	job, region, ok := glueFromRef(c.Job)
	if !ok {
		return nil, invalid("Glue iş adı, ARN ya da konsol adresinden alınamadı")
	}
	c.Job = job
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if c.Region == "" {
		c.Region = region
	}
	if !awsRegionRe.MatchString(c.Region) {
		return nil, invalid("AWS bölgesi geçersiz (ör. eu-central-1)")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("Son başarılı çalıştırma süresi 0 ile 8760 saat arasında olmalı")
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
			return nil, invalid("Glue uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (glueChecker) Target(raw json.RawMessage) string {
	var c GlueConfig
	json.Unmarshal(raw, &c)
	return c.Job + " (" + c.Region + ")"
}

type glueRun struct {
	ID           string  `json:"Id"`
	Attempt      int     `json:"Attempt"`
	State        string  `json:"JobRunState"`
	StartedOn    awsTime `json:"StartedOn"`
	CompletedOn  awsTime `json:"CompletedOn"`
	ErrorMessage string  `json:"ErrorMessage"`
}

func (r glueRun) when() time.Time {
	if !r.CompletedOn.T.IsZero() {
		return r.CompletedOn.T
	}
	return r.StartedOn.T
}

func glueShortID(id string) string {
	if r := []rune(id); len(r) > 14 {
		return string(r[:14]) + "…"
	}
	return id
}

func glueWhy(m string) string {
	m = strings.TrimSpace(strings.SplitN(strings.TrimSpace(m), "\n", 2)[0])
	if r := []rune(m); len(r) > 160 {
		m = string(r[:160]) + "…"
	}
	return m
}

// glueVerdict çalıştırmaları değerlendirir (saf).
func glueVerdict(runs []glueRun, c GlueConfig, now time.Time) (bool, string) {
	sort.SliceStable(runs, func(a, b int) bool { return runs[a].when().After(runs[b].when()) })
	var lastOK time.Time
	var bad *glueRun
	fails, running := 0, 0
	for i := range runs {
		r := &runs[i]
		failed := false
		switch strings.ToUpper(r.State) {
		case "SUCCEEDED":
			if lastOK.IsZero() {
				lastOK = r.when()
			}
		case "FAILED", "TIMEOUT", "ERROR", "EXPIRED":
			failed = true
		case "STOPPED":
			failed = !c.StoppedOK
		default: // STARTING, RUNNING, STOPPING, WAITING
			running++
		}
		if failed && lastOK.IsZero() {
			if bad == nil {
				bad = r
			}
			fails++
		}
		if !lastOK.IsZero() {
			break
		}
	}
	if bad != nil {
		id, st, age := glueShortID(bad.ID), strings.ToUpper(bad.State), ghAgo(now.Sub(bad.when()))
		why := glueWhy(bad.ErrorMessage)
		switch {
		case fails > 1 && why != "":
			return false, fmt.Sprintf("AWS Glue: %s çalıştırması %s %s, %s önce: %s (art arda %d)", c.Job, id, st, age, why, fails)
		case fails > 1:
			return false, fmt.Sprintf("AWS Glue: %s çalıştırması %s %s, %s önce (art arda %d)", c.Job, id, st, age, fails)
		case why != "":
			return false, fmt.Sprintf("AWS Glue: %s çalıştırması %s %s, %s önce: %s", c.Job, id, st, age, why)
		}
		return false, fmt.Sprintf("AWS Glue: %s çalıştırması %s %s, %s önce", c.Job, id, st, age)
	}
	if c.MaxAgeH > 0 {
		if lastOK.IsZero() {
			return false, fmt.Sprintf("AWS Glue: %s için son çalıştırmalar arasında başarılı yok (en fazla %d sa olmalı)", c.Job, c.MaxAgeH)
		}
		if age := now.Sub(lastOK); age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("AWS Glue: %s son başarılı çalıştırma %s önce, en fazla %d sa olmalı", c.Job, ghAgo(age), c.MaxAgeH)
		}
	}
	if lastOK.IsZero() {
		if running > 0 {
			return false, fmt.Sprintf("AWS Glue: %s için %d çalıştırma sürüyor, biten yok", c.Job, running)
		}
		return false, fmt.Sprintf("AWS Glue: %s için biten çalıştırma yok", c.Job)
	}
	return true, fmt.Sprintf("AWS Glue: %s son çalıştırma başarılı, %s önce", c.Job, ghAgo(now.Sub(lastOK)))
}

func (glueChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GlueConfig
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
		ep = glueEndpoint(c.Region)
	}
	body, _ := json.Marshal(map[string]any{"JobName": c.Job, "MaxResults": gluePageSize})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "AWSGlue.GetJobRuns")
	awsSignV4(req, body, c.Region, "glue", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("Glue yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		switch typ := sfnErrType(resp, b); typ {
		case "EntityNotFoundException":
			return res(false, fmt.Sprintf("AWS Glue: %s işi %s bölgesinde bulunamadı", c.Job, c.Region))
		case "InvalidInputException":
			return res(false, "AWS Glue iş adını reddetti (InvalidInputException)")
		case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException",
			"ExpiredTokenException", "InvalidClientTokenId":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case "AccessDeniedException":
			return res(false, "AWS erişim reddi: kimlikte glue:GetJobRuns izni olmalı")
		case "ThrottlingException", "TooManyRequestsException":
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt AWS Glue API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		JobRuns *[]glueRun `json:"JobRuns"`
	}
	if json.Unmarshal(b, &out) != nil || out.JobRuns == nil {
		return res(false, fmt.Sprintf("Yanıt AWS Glue API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	up, m := glueVerdict(*out.JobRuns, c, time.Now())
	return res(up, m)
}

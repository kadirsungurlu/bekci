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

// AWS Step Functions yürütme sonucu izleyicisi.
// POST https://states.{bölge}.amazonaws.com/ (JSON 1.0, X-Amz-Target
// AWSStepFunctions.ListExecutions, AWS imza sürümü 4, hizmet states) ile durum
// makinesinin son yürütmeleri okunur. Biten en yeni yürütme FAILED, TIMED_OUT
// ya da ABORTED ise çalışmıyor; süren yürütmeler beklenmez. Hatanın adı ve
// nedeni için DescribeExecution denenir (izin yoksa yalnız durum yazılır).
// max_age_h verilirse son başarılı yürütme o süreden eskiyse çalışmıyor.
// Yalnız okunur; yönlendirme izlenmez.

var sfnArnRe = regexp.MustCompile(`^arn:aws[a-z-]*:states:([a-z0-9-]+):([0-9]{12}):stateMachine:([A-Za-z0-9_-]{1,80})(:[A-Za-z0-9_.-]{1,80})?$`)

const sfnPageSize = 50

type StepFunctionsConfig struct {
	StateMachine string `json:"state_machine"`
	Region       string `json:"region"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	AbortedOK    bool   `json:"aborted_ok"`
	MaxAgeH      int    `json:"max_age_h"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type stepFunctionsChecker struct{}

func init() { Register("aws_stepfunctions", stepFunctionsChecker{}) }

// sfnFromRef durum makinesi ARN'sini (sürüm/takma ad ekiyle), yürütme ARN'sinden
// ya da konsol adresinden (…/states/home?region=x#/statemachines/view/<ARN>)
// durum makinesi ARN'sini çıkarır.
func sfnFromRef(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil {
			return "", false
		}
		frag, _ := url.PathUnescape(u.Fragment)
		i := strings.Index(frag, "arn:aws")
		if i < 0 {
			return "", false
		}
		s = frag[i:]
		if j := strings.IndexAny(s, "/?#&"); j >= 0 {
			s = s[:j]
		}
	}
	if p := strings.Split(s, ":"); len(p) >= 8 && p[5] == "execution" {
		s = strings.Join(append(append([]string{}, p[:5]...), "stateMachine", p[6]), ":")
	}
	if !sfnArnRe.MatchString(s) {
		return "", false
	}
	return s, true
}

func sfnEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://states." + region + ".amazonaws.com.cn"
	}
	return "https://states." + region + ".amazonaws.com"
}

func (stepFunctionsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c StepFunctionsConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.StateMachine) == "" {
		return nil, invalid("Durum makinesi ARN gerekli")
	}
	arn, ok := sfnFromRef(c.StateMachine)
	if !ok {
		return nil, invalid("Durum makinesi ARN, yürütme ARN ya da konsol adresinden alınamadı")
	}
	c.StateMachine = arn
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if c.Region == "" {
		c.Region = sfnArnRe.FindStringSubmatch(arn)[1]
	}
	if !awsRegionRe.MatchString(c.Region) {
		return nil, invalid("AWS bölgesi geçersiz (ör. eu-central-1)")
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
			return nil, invalid("Step Functions uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func sfnName(arn string) string {
	if m := sfnArnRe.FindStringSubmatch(arn); m != nil {
		return m[3] + m[4]
	}
	return arn
}

func (stepFunctionsChecker) Target(raw json.RawMessage) string {
	var c StepFunctionsConfig
	json.Unmarshal(raw, &c)
	return sfnName(c.StateMachine) + " (" + c.Region + ")"
}

type sfnExecution struct {
	ExecutionArn string  `json:"executionArn"`
	Name         string  `json:"name"`
	Status       string  `json:"status"`
	StartDate    awsTime `json:"startDate"`
	StopDate     awsTime `json:"stopDate"`
}

func (e sfnExecution) when() time.Time {
	if !e.StopDate.T.IsZero() {
		return e.StopDate.T
	}
	return e.StartDate.T
}

// sfnCause DescribeExecution hata ve nedeninden kısa metin üretir. Neden
// çoğunlukla Lambda'nın JSON hata gövdesidir: errorMessage alınır.
func sfnCause(errName, cause string) string {
	cause = strings.TrimSpace(cause)
	if strings.HasPrefix(cause, "{") {
		var j struct {
			ErrorMessage string `json:"errorMessage"`
			Message      string `json:"message"`
		}
		if json.Unmarshal([]byte(cause), &j) == nil {
			if j.ErrorMessage != "" {
				cause = j.ErrorMessage
			} else if j.Message != "" {
				cause = j.Message
			}
		}
	}
	cause = strings.TrimSpace(strings.SplitN(cause, "\n", 2)[0])
	if r := []rune(cause); len(r) > 140 {
		cause = string(r[:140]) + "…"
	}
	errName = strings.TrimSpace(errName)
	switch {
	case errName != "" && cause != "" && cause != errName:
		return errName + ": " + cause
	case errName != "":
		return errName
	}
	return cause
}

// sfnVerdict yürütmeleri değerlendirir (saf). why ilk sorunlu yürütmenin nedeni.
func sfnVerdict(execs []sfnExecution, c StepFunctionsConfig, now time.Time, why string) (bool, string) {
	name := sfnName(c.StateMachine)
	sort.SliceStable(execs, func(a, b int) bool { return execs[a].when().After(execs[b].when()) })
	var lastOK time.Time
	var bad, aborted *sfnExecution
	fails, running := 0, 0
	for i := range execs {
		e := &execs[i]
		switch strings.ToUpper(e.Status) {
		case "SUCCEEDED":
			if lastOK.IsZero() {
				lastOK = e.when()
			}
		case "FAILED", "TIMED_OUT":
			if lastOK.IsZero() {
				if bad == nil {
					bad = e
				}
				fails++
			}
		case "ABORTED":
			if lastOK.IsZero() && c.AbortedOK && aborted == nil {
				aborted = e
			}
			if lastOK.IsZero() && !c.AbortedOK {
				if bad == nil {
					bad = e
				}
				fails++
			}
		default: // RUNNING, PENDING_REDRIVE
			running++
		}
		if !lastOK.IsZero() && bad == nil {
			break
		}
	}
	if bad != nil && (lastOK.IsZero() || bad.when().After(lastOK)) {
		age := ghAgo(now.Sub(bad.when()))
		switch {
		case fails > 1 && why != "":
			return false, fmt.Sprintf("Step Functions: %s yürütmesi %s %s, %s önce: %s (art arda %d)", name, bad.Name, bad.Status, age, why, fails)
		case fails > 1:
			return false, fmt.Sprintf("Step Functions: %s yürütmesi %s %s, %s önce (art arda %d)", name, bad.Name, bad.Status, age, fails)
		case why != "":
			return false, fmt.Sprintf("Step Functions: %s yürütmesi %s %s, %s önce: %s", name, bad.Name, bad.Status, age, why)
		}
		return false, fmt.Sprintf("Step Functions: %s yürütmesi %s %s, %s önce", name, bad.Name, bad.Status, age)
	}
	if c.MaxAgeH > 0 {
		if lastOK.IsZero() {
			return false, fmt.Sprintf("Step Functions: %s için son yürütmeler arasında başarılı yok (en fazla %d sa olmalı)", name, c.MaxAgeH)
		}
		if age := now.Sub(lastOK); age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Step Functions: %s son başarılı yürütme %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
	}
	if lastOK.IsZero() && aborted != nil {
		// Yalnız izinli iptaller: "biten yok" yanıltıcı (moto denemesi, SAĞLAM-79).
		return true, fmt.Sprintf("Step Functions: %s son yürütme %s iptal edildi (izinli), %s önce", name, aborted.Name, ghAgo(now.Sub(aborted.when())))
	}
	if lastOK.IsZero() {
		if running > 0 {
			return false, fmt.Sprintf("Step Functions: %s için %d yürütme sürüyor, biten yok", name, running)
		}
		return false, fmt.Sprintf("Step Functions: %s için biten yürütme yok", name)
	}
	return true, fmt.Sprintf("Step Functions: %s son yürütme başarılı, %s önce", name, ghAgo(now.Sub(lastOK)))
}

// sfnErrType AWS JSON 1.0 hata türünü kısaltır.
func sfnErrType(resp *http.Response, b []byte) string {
	typ := resp.Header.Get("X-Amzn-Errortype")
	if typ == "" {
		var e struct {
			Type string `json:"__type"`
		}
		json.Unmarshal(b, &e)
		typ = e.Type
	}
	if i := strings.IndexByte(typ, ':'); i >= 0 {
		typ = typ[:i]
	}
	if i := strings.LastIndex(typ, "#"); i >= 0 {
		typ = typ[i+1:]
	}
	return typ
}

func (stepFunctionsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c StepFunctionsConfig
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
		ep = sfnEndpoint(c.Region)
	}
	call := func(action string, in any) (*http.Response, []byte, error) {
		body, _ := json.Marshal(in)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
		if err != nil {
			return nil, nil, err
		}
		req.Header.Set("Content-Type", "application/x-amz-json-1.0")
		req.Header.Set("X-Amz-Target", "AWSStepFunctions."+action)
		awsSignV4(req, body, c.Region, "states", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return nil, nil, err
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		return resp, b, nil
	}
	resp, b, err := call("ListExecutions", map[string]any{"stateMachineArn": c.StateMachine, "maxResults": sfnPageSize})
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("Step Functions yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		switch typ := sfnErrType(resp, b); typ {
		case "StateMachineDoesNotExist", "ResourceNotFound":
			return res(false, fmt.Sprintf("Step Functions: %s durum makinesi %s bölgesinde bulunamadı", sfnName(c.StateMachine), c.Region))
		case "StateMachineTypeNotSupported":
			return res(false, fmt.Sprintf("Step Functions: %s bir Express durum makinesi; yürütme geçmişi API ile listelenemez", sfnName(c.StateMachine)))
		case "InvalidArn":
			return res(false, "Step Functions durum makinesi ARN'sini reddetti (InvalidArn)")
		case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException",
			"ExpiredTokenException", "InvalidClientTokenId":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case "AccessDeniedException":
			return res(false, "AWS erişim reddi: kimlikte states:ListExecutions izni olmalı")
		case "ThrottlingException", "TooManyRequestsException":
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt Step Functions API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		Executions *[]sfnExecution `json:"executions"`
	}
	if json.Unmarshal(b, &out) != nil || out.Executions == nil {
		return res(false, fmt.Sprintf("Yanıt Step Functions API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	execs := *out.Executions
	now := time.Now()
	up, m := sfnVerdict(append([]sfnExecution(nil), execs...), c, now, "")
	if !up {
		// Biten en yeni sorunlu yürütmenin nedeni (states:DescribeExecution; yoksa atlanır).
		sorted := append([]sfnExecution(nil), execs...)
		sort.SliceStable(sorted, func(a, b int) bool { return sorted[a].when().After(sorted[b].when()) })
		for _, e := range sorted {
			st := strings.ToUpper(e.Status)
			if st == "SUCCEEDED" {
				break
			}
			if (st == "FAILED" || st == "TIMED_OUT" || (st == "ABORTED" && !c.AbortedOK)) && e.ExecutionArn != "" {
				if r2, b2, err := call("DescribeExecution", map[string]any{"executionArn": e.ExecutionArn}); err == nil && r2.StatusCode == http.StatusOK {
					var d struct {
						Error string `json:"error"`
						Cause string `json:"cause"`
					}
					if json.Unmarshal(b2, &d) == nil {
						if why := sfnCause(d.Error, d.Cause); why != "" {
							_, m = sfnVerdict(append([]sfnExecution(nil), execs...), c, now, why)
						}
					}
				}
				break
			}
		}
	}
	return res(up, m)
}

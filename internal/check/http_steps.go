package check

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/tidwall/gjson"
)

// Çok adımlı HTTP denetimi (ÜRÜN-15, tasarım docs/API-ADIMLI-TASARIM.md).
// Adımlar sırayla, tek istemci + çerez kabıyla çalışır; bir adımın yanıtından
// çekilen değer sonraki adımlarda {{ad}} ile kullanılır; ilk hatada durur.

const (
	stepsMax          = 10
	stepNameMax       = 40
	stepExtractMax    = 10
	stepVarsTotalMax  = 20
	stepVarValueMax   = 4 << 10
	stepSecretsMax    = 10
	stepRegexMax      = 200
	stepRegexBody     = 64 << 10
	stepCaptureMax    = 1 << 20 // json/başlık çekimi için okunan gövde başı
	stepExtractJSON   = "json"
	stepExtractHeader = "header"
	stepExtractRegex  = "regex"
)

// StepExtract adım yanıtından değişken çekme kuralı (D4).
type StepExtract struct {
	Var  string `json:"var"`
	From string `json:"from"` // json | header | regex
	Path string `json:"path"`
}

// HTTPStep tek adım: HTTPConfig'in istek + doğrulama alt kümesi (D2).
type HTTPStep struct {
	Name          string         `json:"name"`
	Method        string         `json:"method"`
	URL           string         `json:"url"`
	Headers       string         `json:"headers,omitempty"`
	Body          string         `json:"body,omitempty"`
	AcceptedCodes []string       `json:"accepted_codes"`
	Keyword       string         `json:"keyword,omitempty"`
	KeywordInvert bool           `json:"keyword_invert,omitempty"`
	KeywordCase   bool           `json:"keyword_case,omitempty"`
	JSONPath      string         `json:"json_path,omitempty"`
	JSONOp        string         `json:"json_op,omitempty"`
	JSONExpected  string         `json:"json_expected,omitempty"`
	HeaderAsserts []HeaderAssert `json:"header_asserts,omitempty"`
	MaxMs         int            `json:"max_ms,omitempty"`
	Extract       []StepExtract  `json:"extract,omitempty"`
}

// HTTPStepsConfig http_steps türünün ayarı; monitör düzeyi alanlar tüm adımlara ortak (D3).
type HTTPStepsConfig struct {
	Steps        []HTTPStep        `json:"steps"`
	Secrets      map[string]string `json:"secrets,omitempty"`
	IgnoreTLS    bool              `json:"ignore_tls,omitempty"`
	IPFamily     string            `json:"ip_family,omitempty"`
	MaxRedirects *int              `json:"max_redirects"`
	CertExpiry   *bool             `json:"cert_expiry"`
}

// StepVar ayrıntıda çekilen değişken: değer GÖSTERİLMEZ (D6), yalnız ad ve uzunluk.
type StepVar struct {
	Name string `json:"name"`
	Len  int    `json:"len"`
}

// StepDetail olay ayrıntısında adım özeti (D9).
type StepDetail struct {
	Name string    `json:"name"`
	Code int       `json:"code,omitempty"`
	Ms   int64     `json:"ms"`
	OK   bool      `json:"ok"`
	Vars []StepVar `json:"vars,omitempty"`
}

type httpStepsChecker struct{}

func init() { Register("http_steps", httpStepsChecker{}) }

// stepHTTPConfig adımı tek istek çekirdeğinin (http.go) ayarına çevirir.
func (c *HTTPStepsConfig) stepHTTPConfig(s *HTTPStep) HTTPConfig {
	return HTTPConfig{
		URL: s.URL, Method: s.Method, Headers: s.Headers, Body: s.Body,
		AcceptedCodes: s.AcceptedCodes, MaxRedirects: c.MaxRedirects, IgnoreTLS: c.IgnoreTLS,
		Keyword: s.Keyword, KeywordInvert: s.KeywordInvert, KeywordCase: s.KeywordCase,
		JSONPath: s.JSONPath, JSONOp: s.JSONOp, JSONExpected: s.JSONExpected,
		HeaderAsserts: s.HeaderAsserts, MaxMs: s.MaxMs, IPFamily: c.IPFamily,
	}
}

func (httpStepsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c HTTPStepsConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if len(c.Steps) == 0 {
		return nil, invalid("En az bir adım gerekli")
	}
	if len(c.Steps) > stepsMax {
		return nil, invalid("En fazla %d adım olabilir", stepsMax)
	}
	if len(c.Secrets) > stepSecretsMax {
		return nil, invalid("En fazla %d gizli değer olabilir", stepSecretsMax)
	}
	for name, v := range c.Secrets {
		if !stepVarNameRe.MatchString(name) {
			return nil, invalid("Geçersiz gizli değer adı: %s", name)
		}
		if len(v) > stepVarValueMax {
			return nil, invalid("Gizli değer çok uzun: %s", name)
		}
	}
	names := map[string]bool{}
	defined := map[string]bool{}
	total := 0
	for i := range c.Steps {
		s := &c.Steps[i]
		if err := c.normalizeStep(i, s, names, defined, &total); err != nil {
			return nil, err
		}
	}
	if c.MaxRedirects == nil {
		n := 10
		c.MaxRedirects = &n
	}
	if *c.MaxRedirects < 0 || *c.MaxRedirects > 30 {
		return nil, invalid("Yönlendirme sayısı 0-30 arasında olmalı")
	}
	if c.CertExpiry == nil {
		t := true
		c.CertExpiry = &t
	}
	var err error
	if c.IPFamily, err = normIPFamily(c.IPFamily); err != nil {
		return nil, err
	}
	return encode(c), nil
}

func (c *HTTPStepsConfig) normalizeStep(i int, s *HTTPStep, names, defined map[string]bool, total *int) error {
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" {
		s.Name = fmt.Sprintf("Adım %d", i+1)
	}
	if utf8.RuneCountInString(s.Name) > stepNameMax {
		return invalid("Adım adı en fazla %d karakter olabilir", stepNameMax)
	}
	if names[s.Name] {
		return invalid("Adım adları benzersiz olmalı: %s", s.Name)
	}
	names[s.Name] = true
	fail := func(err error) error {
		var ve ValidationError
		if errors.As(err, &ve) {
			return invalid("Adım %d: %s", i+1, string(ve))
		}
		return err
	}

	// Yer tutucular: yalnız önceki adımların değişkenleri ve tanımlı gizli değerler.
	for _, field := range []string{s.URL, s.Headers, s.Body} {
		refs, bad := stepRefs(field)
		if bad != "" {
			return fail(invalid("Geçersiz yer tutucu: %s", bad))
		}
		for _, r := range refs {
			if r.secret {
				if _, ok := c.Secrets[r.name]; !ok {
					return fail(invalid("Gizli değer tanımlı değil: %s", r.name))
				}
			} else if !defined[r.name] {
				return fail(invalid("Değişken önceki adımlarda çekilmiyor: %s", r.name))
			}
		}
	}

	s.URL = strings.TrimSpace(s.URL)
	s.Method = strings.ToUpper(strings.TrimSpace(s.Method))
	if s.Method == "" {
		s.Method = "GET"
	}
	// Tek istek doğrulaması yer tutucular örnek değerle çözülmüş kopyada yapılır.
	hc := c.stepHTTPConfig(s)
	hc.URL, hc.Headers = stepDummy(s.URL), stepDummy(s.Headers)
	hc.MaxRedirects, hc.IPFamily = nil, ""
	out, err := httpChecker{}.Normalize(encode(hc))
	if err != nil {
		return fail(err)
	}
	var n HTTPConfig
	json.Unmarshal(out, &n)
	s.AcceptedCodes, s.JSONOp, s.JSONExpected, s.HeaderAsserts = n.AcceptedCodes, n.JSONOp, n.JSONExpected, n.HeaderAsserts
	s.JSONPath = n.JSONPath

	if len(s.Extract) > stepExtractMax {
		return fail(invalid("Adım başına en fazla %d değişken çekilebilir", stepExtractMax))
	}
	for j := range s.Extract {
		e := &s.Extract[j]
		e.Var = strings.TrimSpace(e.Var)
		e.From = strings.ToLower(strings.TrimSpace(e.From))
		e.Path = strings.TrimSpace(e.Path)
		if !stepVarNameRe.MatchString(e.Var) {
			return fail(invalid("Geçersiz değişken adı: %s (küçük harf, rakam ve _, en fazla 32)", e.Var))
		}
		if defined[e.Var] {
			return fail(invalid("Değişken adı iki kez çekiliyor: %s", e.Var))
		}
		if e.Path == "" {
			return fail(invalid("Değişken için yol/desen gerekli: %s", e.Var))
		}
		switch e.From {
		case stepExtractJSON, stepExtractRegex:
			if s.Method == "HEAD" {
				return fail(invalid("HEAD isteği gövde döndürmez; gövdeden değişken çekmek için GET kullanın"))
			}
			if e.From == stepExtractRegex {
				if len(e.Path) > stepRegexMax {
					return fail(invalid("Desen en fazla %d karakter olabilir", stepRegexMax))
				}
				if _, err := regexp.Compile(e.Path); err != nil {
					return fail(invalid("Geçersiz düzenli ifade: %s", e.Var))
				}
			}
		case stepExtractHeader:
		default:
			return fail(invalid("Geçersiz çekme kaynağı: %s (json, header, regex)", e.From))
		}
		defined[e.Var] = true
		*total++
	}
	if *total > stepVarsTotalMax {
		return invalid("Toplam en fazla %d değişken çekilebilir", stepVarsTotalMax)
	}
	return nil
}

func (httpStepsChecker) Target(raw json.RawMessage) string {
	var c HTTPStepsConfig
	json.Unmarshal(raw, &c)
	if len(c.Steps) == 0 {
		return ""
	}
	if u, err := url.Parse(stepDummy(c.Steps[0].URL)); err == nil && u.Host != "" {
		return fmt.Sprintf("%s (%d)", u.Host, len(c.Steps))
	}
	return c.Steps[0].URL
}

// CertExpiryEnabled yalnız ilk adımın sertifikası değerlendirilir (D3).
func (httpStepsChecker) CertExpiryEnabled(raw json.RawMessage) bool {
	var c HTTPStepsConfig
	json.Unmarshal(raw, &c)
	return c.CertExpiry == nil || *c.CertExpiry
}

// captureBody okunan gövdenin ilk max baytını saklar (değişken çekimi için).
type captureBody struct {
	io.ReadCloser
	buf bytes.Buffer
	max int
}

func (b *captureBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if room := b.max - b.buf.Len(); room > 0 && n > 0 {
		b.buf.Write(p[:min(n, room)])
	}
	return n, err
}

func (httpStepsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c HTTPStepsConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	if len(c.Steps) == 0 {
		return down("En az bir adım gerekli")
	}
	base := HTTPConfig{IgnoreTLS: c.IgnoreTLS, IPFamily: c.IPFamily, MaxRedirects: c.MaxRedirects}
	client, closeClient, err := newHTTPClient(&base)
	if err != nil {
		return down(err.Error())
	}
	defer closeClient()
	// D8: adımlar arası keep-alive ve yalnız bu çalıştırmaya ait çerez kabı.
	if tr, ok := client.Transport.(*http.Transport); ok {
		tr.DisableKeepAlives = false
	}
	client.Jar, _ = cookiejar.New(nil)

	r := stepResolver{vars: map[string]string{}, secrets: c.Secrets}
	n := len(c.Steps)
	steps := make([]StepDetail, 0, n)
	var total int64
	var cert *CertInfo

	// fail i. adımın hatasını iletiye ve ayrıntıya yazar.
	fail := func(i int, res Result, d *Detail) Result {
		s := &c.Steps[i]
		res.Up = false
		res.PingMs = -1
		res.Message = fmt.Sprintf("Adım %d/%d '%s': %s", i+1, n, s.Name, res.Message)
		if d == nil {
			d = &Detail{Method: s.Method, URL: s.URL, Error: res.Message}
		}
		d.Kind = "http_steps"
		d.Steps = append(steps, StepDetail{Name: s.Name, Code: d.Status, Ms: max(res.PingMs, 0)})
		maskStepsDetail(d, &c, r.vars)
		d.Sanitize()
		res.Detail = d
		res.Cert = cert
		return res
	}

	for i := range c.Steps {
		s := &c.Steps[i]
		hc := c.stepHTTPConfig(s)
		var verr error
		if hc.URL, verr = r.url(s.URL); verr == nil {
			if hc.Headers, verr = r.headers(s.Headers); verr == nil {
				hc.Body, verr = r.body(s.Body)
			}
		}
		if verr != nil {
			return fail(i, Result{Message: verr.Error()}, nil)
		}
		if u, err := url.Parse(hc.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fail(i, Result{Message: "Geçerli bir http:// veya https:// adresi değil"}, nil)
		}
		req, err := buildHTTPRequest(ctx, &hc)
		if err != nil {
			return fail(i, Result{Message: "İstek oluşturulamadı: " + err.Error()}, nil)
		}
		detail := func(resp *http.Response, msg string, data []byte, size int64) *Detail {
			d := &Detail{Method: req.Method, URL: hc.URL, RequestHeaders: headerList(req.Header)}
			if req.Host != "" {
				d.RequestHeaders = append([]Header{{Name: "Host", Value: req.Host}}, d.RequestHeaders...)
			}
			if resp == nil {
				d.Error = msg
				return d
			}
			d.Status, d.StatusText, d.Proto = resp.StatusCode, http.StatusText(resp.StatusCode), resp.Proto
			d.ResponseHeaders = headerList(resp.Header)
			d.ContentType = resp.Header.Get("Content-Type")
			if resp.StatusCode >= 400 { // http türüyle aynı kural: 2xx gövdesi saklanmaz
				d.setBody(resp, data, size)
			}
			return d
		}

		resp, ping, err := doHTTP(client, req)
		if errors.Is(err, errTooManyRedirects) {
			msg := fmt.Sprintf("Çok fazla yönlendirme (en fazla %d)", httpMaxRedirects(&hc))
			return fail(i, Result{Message: msg}, detail(nil, msg, nil, -1))
		}
		if err != nil {
			msg := describeHTTPErr(ctx, hc, err)
			return fail(i, Result{Message: msg}, detail(nil, msg, nil, -1))
		}
		cb := &captureBody{ReadCloser: resp.Body, max: stepCaptureMax}
		resp.Body = cb
		res, data, size, ok := assertResponse(ctx, resp, ping, &hc)
		if i == 0 {
			cert = res.Cert
		}
		if !ok {
			resp.Body.Close()
			return fail(i, Result{Message: res.Message, PingMs: ping}, detail(resp, res.Message, data, size))
		}
		var vars []StepVar
		if len(s.Extract) > 0 {
			io.Copy(io.Discard, io.LimitReader(resp.Body, stepCaptureMax))
			for _, e := range s.Extract {
				v, found := stepExtract(e, resp.Header, cb.buf.Bytes())
				if !found {
					resp.Body.Close()
					msg := fmt.Sprintf("'%s' değişkeni bulunamadı (%s)", e.Var, e.Path)
					return fail(i, Result{Message: msg, PingMs: ping}, detail(resp, msg, nil, -1))
				}
				if len(v) > stepVarValueMax {
					resp.Body.Close()
					msg := fmt.Sprintf("'%s' değişkeninin değeri çok uzun", e.Var)
					return fail(i, Result{Message: msg, PingMs: ping}, detail(resp, msg, nil, -1))
				}
				r.vars[e.Var] = v
				vars = append(vars, StepVar{Name: e.Var, Len: len(v)})
			}
		}
		resp.Body.Close()
		total += ping
		steps = append(steps, StepDetail{Name: s.Name, Code: resp.StatusCode, Ms: ping, OK: true, Vars: vars})
	}
	return Result{Up: true, PingMs: total, Message: fmt.Sprintf("%d adım, %d ms", n, total), Cert: cert}
}

// stepExtract tek değişkeni çeker (D4).
func stepExtract(e StepExtract, h http.Header, body []byte) (string, bool) {
	switch e.From {
	case stepExtractHeader:
		vals := h.Values(e.Path)
		if len(vals) == 0 {
			return "", false
		}
		return vals[0], true
	case stepExtractJSON:
		if !gjson.ValidBytes(body) {
			return "", false
		}
		v := gjson.GetBytes(body, e.Path)
		if !v.Exists() {
			return "", false
		}
		return v.String(), true
	case stepExtractRegex:
		re, err := regexp.Compile(e.Path)
		if err != nil {
			return "", false
		}
		if len(body) > stepRegexBody {
			body = body[:stepRegexBody]
		}
		m := re.FindSubmatch(body)
		if m == nil {
			return "", false
		}
		if len(m) > 1 {
			return string(m[1]), true
		}
		return string(m[0]), true
	}
	return "", false
}

// maskStepsDetail adım ayrıntısındaki gizli değerleri maskeler: tüm adımların
// yapılandırılmış başlıkları, gizli değerler ve (biliniyorsa) çekilen değişkenler.
func maskStepsDetail(d *Detail, c *HTTPStepsConfig, vars map[string]string) {
	var hs []string
	for i := range c.Steps {
		if c.Steps[i].Headers != "" {
			hs = append(hs, c.Steps[i].Headers)
		}
	}
	var extra []string
	for _, v := range c.Secrets {
		extra = append(extra, v)
	}
	for _, v := range vars {
		extra = append(extra, v, url.QueryEscape(v))
	}
	maskHTTPDetail(d, HTTPConfig{Headers: stepDummy(strings.Join(hs, "\n"))}, extra...)
}

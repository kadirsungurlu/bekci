package check

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/kadirsungurlu/bekci/internal/netguard"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

var errTooManyRedirects = errors.New("çok fazla yönlendirme")

// maxBody keyword/JSON kontrolü için okunacak en fazla gövde boyutu.
const maxBody = 10 << 20

type HTTPConfig struct {
	URL       string `json:"url"`
	Method    string `json:"method"`
	Headers   string `json:"headers"` // her satır "Ad: değer"
	Body      string `json:"body"`
	BasicUser string `json:"basic_user"`
	BasicPass string `json:"basic_pass"`
	// AuthMethod "" (temel) | "ntlm" (ÜRÜN-47, ntlm.go): kullanıcı adı ALAN\kullanıcı olabilir.
	AuthMethod    string   `json:"auth_method,omitempty"`
	AcceptedCodes []string `json:"accepted_codes"`
	MaxRedirects  *int     `json:"max_redirects"`
	IgnoreTLS     bool     `json:"ignore_tls"`
	CertExpiry    *bool    `json:"cert_expiry"` // SSL bitiş uyarısı
	// CertChange sertifika değişince bildirim (ÜRÜN-133, CertChangeMode).
	CertChange string `json:"cert_change,omitempty"`

	Keyword       string `json:"keyword"`
	KeywordInvert bool   `json:"keyword_invert"` // kelime VARSA hata
	KeywordCase   bool   `json:"keyword_case"`   // büyük/küçük harf duyarlı

	// Sayfa içeriği değişti (ÜRÜN-26, bkz. content.go): gövdenin ya da
	// ContentRegex eşleşmesinin özeti değişince bir kez bildirim.
	ContentChange bool   `json:"content_change,omitempty"`
	ContentRegex  string `json:"content_regex,omitempty"`

	// GraphQL (ÜRÜN-91, graphql.go): sorgu doluysa istek POST + JSON gövde
	// {"query","variables"} olur, Body yok sayılır; 2xx yanıtta errors[] doluysa kapalı.
	GraphQLQuery     string `json:"graphql_query,omitempty"`
	GraphQLVariables string `json:"graphql_variables,omitempty"` // JSON nesnesi metni

	JSONPath     string `json:"json_path"`
	JSONOp       string `json:"json_op"`
	JSONExpected string `json:"json_expected"`

	// Prometheus/OpenMetrics metrik eşiği (ÜRÜN-100, prom.go).
	PromMetric string `json:"prom_metric,omitempty"`
	PromOp     string `json:"prom_op,omitempty"`
	PromValue  string `json:"prom_value,omitempty"`

	// Yanıt başlığı doğrulamaları ve süre sınırı (ÜRÜN-5). MaxMs, yavaş uyarısından
	// (SlowMs) ayrıdır: aşılınca monitör çalışmıyor sayılır. 0 = sınır yok.
	HeaderAsserts []HeaderAssert `json:"header_asserts,omitempty"`
	MaxMs         int            `json:"max_ms,omitempty"`

	// IPFamily "" (auto) | "4" | "6": hedefe (vekil varsa vekile) bağlantı sürümü.
	IPFamily string `json:"ip_family,omitempty"`

	// CacheBust (ÜRÜN-111): her istekte adrese rastgele _bekci sorgu parametresi
	// eklenir ve Cache-Control/Pragma no-cache gönderilir; CDN/önbellek arkasında
	// bayat yanıtın "çalışıyor" göstermesini önler.
	CacheBust bool `json:"cache_bust,omitempty"`

	// Gelişmiş: proxy, istemci sertifikası (mTLS), OAuth2 (bkz. http_extras.go).
	// Boşken kayıtlı ayara yazılmaz; eski kayıtlar olduğu gibi geçerli kalır.
	ProxyURL  string `json:"proxy_url,omitempty"` // http://, https://, socks5://, socks5h:// (kimlik bilgisi ayrı alanlarda)
	ProxyUser string `json:"proxy_user,omitempty"`
	ProxyPass string `json:"proxy_pass,omitempty"` // gizli

	TLSCert string `json:"tls_cert,omitempty"` // PEM istemci sertifikası
	TLSKey  string `json:"tls_key,omitempty"`  // PEM özel anahtar (gizli)
	TLSCA   string `json:"tls_ca,omitempty"`   // PEM özel kök sertifika(lar)

	OAuthTokenURL     string `json:"oauth_token_url,omitempty"`
	OAuthClientID     string `json:"oauth_client_id,omitempty"`
	OAuthClientSecret string `json:"oauth_client_secret,omitempty"` // gizli
	OAuthScopes       string `json:"oauth_scopes,omitempty"`        // boşlukla ayrılmış
	OAuthAuthStyle    string `json:"oauth_auth_style,omitempty"`    // header (varsayılan) | body
}

var httpMethods = map[string]bool{"GET": true, "HEAD": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "OPTIONS": true}

var jsonOps = map[string]bool{"exists": true, "==": true, "!=": true, "contains": true, ">": true, ">=": true, "<": true, "<=": true}

type httpChecker struct{}

func init() { Register("http", httpChecker{}) }

func (httpChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c HTTPConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimSpace(c.URL)
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Geçerli bir http:// veya https:// adresi girin")
	}
	// GET varsayılan: HEAD'i desteklemeyen uygulamalar (405) yanlış alarm üretmesin.
	c.Method = strings.ToUpper(strings.TrimSpace(c.Method))
	if c.Method == "" {
		c.Method = "GET"
	}
	if !httpMethods[c.Method] {
		return nil, invalid("Desteklenmeyen HTTP metodu: %s", c.Method)
	}
	if _, err := parseHeaders(c.Headers); err != nil {
		return nil, err
	}
	if len(c.AcceptedCodes) == 0 {
		c.AcceptedCodes = []string{"200-399"}
	}
	for i, code := range c.AcceptedCodes {
		c.AcceptedCodes[i] = strings.TrimSpace(code)
		if _, _, err := parseCodeRange(c.AcceptedCodes[i]); err != nil {
			return nil, err
		}
	}
	if c.MaxRedirects == nil {
		n := 10
		c.MaxRedirects = &n
	}
	switch c.AuthMethod {
	case "", "basic":
		c.AuthMethod = ""
	case "ntlm":
		if c.BasicUser == "" || c.BasicPass == "" {
			return nil, invalid("NTLM için kullanıcı adı ve şifre gerekli")
		}
		if c.OAuthTokenURL != "" {
			return nil, invalid("NTLM ile OAuth2 birlikte kullanılamaz")
		}
	default:
		return nil, invalid("Kimlik doğrulama yöntemi basic veya ntlm olmalı")
	}
	if *c.MaxRedirects < 0 || *c.MaxRedirects > 30 {
		return nil, invalid("Yönlendirme sayısı 0-30 arasında olmalı")
	}
	switch c.CertChange {
	case "", "unexpected", "any":
	default:
		return nil, invalid("Sertifika değişikliği seçimi '', unexpected ya da any olmalı")
	}
	if c.CertExpiry == nil {
		t := true
		c.CertExpiry = &t
	}
	c.JSONPath = strings.TrimSpace(c.JSONPath)
	if c.JSONPath != "" {
		if c.JSONOp == "" {
			c.JSONOp = "=="
		}
		if !jsonOps[c.JSONOp] {
			return nil, invalid("Geçersiz JSON karşılaştırması: %s", c.JSONOp)
		}
	} else {
		c.JSONOp, c.JSONExpected = "", ""
	}
	if err := normalizePrometheus(&c); err != nil {
		return nil, err
	}
	if err := normalizeGraphQL(&c); err != nil {
		return nil, err
	}
	if err := normalizeHeaderAsserts(&c); err != nil {
		return nil, err
	}
	if c.MaxMs < 0 || c.MaxMs > 300000 {
		return nil, invalid("Yanıt süresi sınırı 0-300000 ms arasında olmalı")
	}
	c.ContentRegex = strings.TrimSpace(c.ContentRegex)
	if !c.ContentChange {
		c.ContentRegex = ""
	}
	if len(c.ContentRegex) > ContentRegexMax {
		return nil, invalid("İçerik ifadesi en fazla %d karakter olabilir", ContentRegexMax)
	}
	if c.ContentRegex != "" {
		if _, err := regexp.Compile(c.ContentRegex); err != nil {
			return nil, invalid("İçerik ifadesi geçersiz: %s", err)
		}
	}
	if c.Method == "HEAD" && c.ContentChange {
		return nil, invalid("HEAD isteği gövde döndürmez; içerik değişikliği için GET kullanın")
	}
	if c.Method == "HEAD" && (c.Keyword != "" || c.JSONPath != "" || c.PromMetric != "") {
		return nil, invalid("HEAD isteği gövde döndürmez; kelime/JSON kontrolü için GET kullanın")
	}
	if err := normalizeHTTPExtras(&c); err != nil {
		return nil, err
	}
	if c.IPFamily, err = normIPFamily(c.IPFamily); err != nil {
		return nil, err
	}
	return encode(c), nil
}

func (httpChecker) Target(raw json.RawMessage) string {
	var c HTTPConfig
	json.Unmarshal(raw, &c)
	return c.URL
}

// HTTPConfigOf kayıtlı ayarı çözer (motorun SSL uyarısı kararı için).
func HTTPConfigOf(raw json.RawMessage) HTTPConfig {
	var c HTTPConfig
	json.Unmarshal(raw, &c)
	return c
}

// CertExpiryEnabled CertExpiryChecker arayüzünü uygular.
func (httpChecker) CertExpiryEnabled(raw json.RawMessage) bool {
	c := HTTPConfigOf(raw)
	return c.CertExpiry == nil || *c.CertExpiry
}

func (httpChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c HTTPConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	req, err := buildHTTPRequest(ctx, &c)
	if err != nil {
		return down("İstek oluşturulamadı: " + err.Error())
	}

	// capture başarısız sonuca isteğin ve (varsa) yanıtın maskeli kopyasını
	// ekler (olay sayfası için; başarılı kontrolde çağrılmaz).
	var bearer string
	capture := func(res Result, resp *http.Response, data []byte, total int64) Result {
		d := &Detail{Method: req.Method, URL: c.URL, RequestHeaders: headerList(req.Header)}
		if req.Host != "" {
			d.RequestHeaders = append([]Header{{Name: "Host", Value: req.Host}}, d.RequestHeaders...)
		}
		if resp == nil {
			d.Error = res.Message
		} else {
			d.Status, d.StatusText, d.Proto = resp.StatusCode, http.StatusText(resp.StatusCode), resp.Proto
			if resp.Request != nil && resp.Request.URL != nil {
				if final := resp.Request.URL.String(); final != c.URL {
					d.FinalURL = final
				}
			}
			d.ResponseHeaders = headerList(resp.Header)
			d.ContentType = resp.Header.Get("Content-Type")
			// Gövde yalnızca GERÇEK başarısızlıkta yakalanır: HTTP durum kodunun
			// kendisi hata (>=400) olduğunda. Durum <400 iken kontrol yalnızca
			// accepted_codes/keyword/json eşleşmediği için "başarısız" sayıldıysa
			// gerçek bir 2xx yanıtının gövdesi (hedeften iç veri sızdırabilir)
			// alınmaz; durum ve (izin listeli) başlıklar yine tutulur.
			if resp.StatusCode >= 400 {
				d.setBody(resp, data, total)
			}
		}
		maskHTTPDetail(d, c, bearer)
		d.Sanitize()
		res.Detail = d
		return res
	}

	client, closeClient, err := newHTTPClient(&c)
	if err != nil {
		return capture(down(err.Error()), nil, nil, -1)
	}
	defer closeClient()

	// OAuth2 token'ı ölçülen süreye dahil değildir (çoğu zaman önbellekten gelir).
	oauthCached := false
	if c.OAuthTokenURL != "" {
		token, cached, err := oauthToken(ctx, client, c)
		if err != nil {
			return capture(down("OAuth2 token alınamadı: "+err.Error()), nil, nil, -1)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		bearer = token
		oauthCached = cached
	}

	resp, ping, err := doHTTP(client, req)
	if err != nil && c.CacheBust {
		err = redactURL(err) // rastgele _bekci iletiye girmesin (olay iletisi her turda değişmesin)
	}
	if errors.Is(err, errTooManyRedirects) {
		return capture(down(fmt.Sprintf("Çok fazla yönlendirme (en fazla %d)", httpMaxRedirects(&c))), nil, nil, -1)
	}
	if err != nil {
		return capture(down(describeHTTPErr(ctx, c, err)), nil, nil, -1)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized && oauthCached {
		// Token sunucu tarafında iptal edilmiş olabilir; sonraki kontrol yenisini alır.
		forgetOAuthToken(c)
	}

	res, data, total, ok := assertResponse(ctx, resp, ping, &c)
	if !ok {
		return capture(res, resp, data, total)
	}
	return res
}

// httpMaxRedirects izlenecek en fazla yönlendirme sayısı (varsayılan 10).
func httpMaxRedirects(c *HTTPConfig) int {
	if c.MaxRedirects != nil {
		return *c.MaxRedirects
	}
	return 10
}

// buildHTTPRequest tek isteği kurar: yöntem, adres, gövde, başlıklar (Host ayrı),
// varsayılan User-Agent ve Content-Type, temel kimlik. http ve (ÜRÜN-15)
// http_steps adımları ortak kullanır.
func buildHTTPRequest(ctx context.Context, c *HTTPConfig) (*http.Request, error) {
	var body io.Reader
	if c.GraphQLQuery != "" {
		body = strings.NewReader(graphQLBody(c))
	} else if c.Body != "" {
		body = strings.NewReader(c.Body)
	}
	req, err := http.NewRequestWithContext(ctx, c.Method, c.URL, body)
	if err != nil {
		return nil, err
	}
	if c.CacheBust {
		cacheBustURL(req.URL)
	}
	headers, _ := parseHeaders(c.Headers)
	for _, h := range headers {
		if strings.EqualFold(h[0], "Host") {
			req.Host = h[1]
			continue
		}
		req.Header.Add(h[0], h[1])
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", UserAgent())
	}
	if c.GraphQLQuery != "" {
		req.Header.Set("Content-Type", "application/json")
		if req.Header.Get("Accept") == "" {
			req.Header.Set("Accept", "application/graphql-response+json, application/json")
		}
	} else if c.Body != "" && req.Header.Get("Content-Type") == "" {
		if json.Valid([]byte(c.Body)) {
			req.Header.Set("Content-Type", "application/json")
		} else {
			req.Header.Set("Content-Type", "text/plain; charset=utf-8")
		}
	}
	if c.CacheBust {
		if req.Header.Get("Cache-Control") == "" {
			req.Header.Set("Cache-Control", "no-cache")
		}
		if req.Header.Get("Pragma") == "" {
			req.Header.Set("Pragma", "no-cache")
		}
	}
	if c.AuthMethod != "ntlm" && (c.BasicUser != "" || c.BasicPass != "") {
		req.SetBasicAuth(c.BasicUser, c.BasicPass)
	}
	return req, nil
}

// newHTTPClient izleyici düzeyi ayarlardan (TLS, vekil, IP sürümü, yönlendirme)
// istemci kurar; dönen işlev boşta kalan bağlantıları kapatır.
func newHTTPClient(c *HTTPConfig) (*http.Client, func(), error) {
	tlsConfig, err := clientTLSConfig(*c)
	if err != nil {
		return nil, nil, err
	}
	proxy, err := proxyFunc(*c)
	if err != nil {
		return nil, nil, err
	}
	maxRedirects := httpMaxRedirects(c)
	// Her kontrol yeni bağlantıyla yapılır: ölçülen süre gerçek bir ziyaretçininkine
	// benzer ve kopan bağlantılar bir sonraki kontrolü etkilemez.
	transport := &http.Transport{
		Proxy:                  proxy,
		DialContext:            familyDial(netguard.Dialer(net.Dialer{KeepAlive: -1}).DialContext, c.IPFamily),
		TLSClientConfig:        tlsConfig,
		DisableKeepAlives:      true,
		ForceAttemptHTTP2:      true,
		MaxResponseHeaderBytes: 1 << 20,
	}
	var rt http.RoundTripper = transport
	if c.AuthMethod == "ntlm" {
		// NTLM el sıkışması aynı bağlantıda yürür: HTTP/1.1, tek bağlantı,
		// kontrol bitince closer bağlantıyı kapatır.
		transport.DisableKeepAlives = false
		transport.ForceAttemptHTTP2 = false
		transport.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
		transport.MaxConnsPerHost = 1
		dom, user := ntlmSplitUser(c.BasicUser)
		rt = &ntlmTransport{base: transport, user: user, pass: c.BasicPass, dom: dom}
	}
	client := &http.Client{
		Transport: rt,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if maxRedirects == 0 {
				return http.ErrUseLastResponse // yönlendirme takip edilmez, 3xx'in kendisi değerlendirilir
			}
			if len(via) > maxRedirects {
				return errTooManyRedirects
			}
			return nil
		},
	}
	return client, transport.CloseIdleConnections, nil
}

// doHTTP isteği gönderir ve yanıt başlıklarına kadar geçen süreyi (ms) ölçer.
// Hata yoksa resp.Body çağıranın kapatmasındadır.
func doHTTP(client *http.Client, req *http.Request) (*http.Response, int64, error) {
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	return resp, msSince(start), nil
}

// assertResponse yanıtı doğrular: kabul edilen kodlar, başlık doğrulamaları,
// süre sınırı, anahtar kelime ve JSON yolu. ok=false ise res.Message nedeni,
// data/total olay ayrıntısına eklenecek gövde başıdır (yoksa nil, -1).
func assertResponse(ctx context.Context, resp *http.Response, ping int64, c *HTTPConfig) (res Result, data []byte, total int64, ok bool) {
	res = Result{PingMs: ping, Message: statusLine(resp.StatusCode)}
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		leaf := resp.TLS.PeerCertificates[0]
		res.Cert = &CertInfo{NotAfter: leaf.NotAfter, Issuer: issuerName(leaf.Issuer.Organization, leaf.Issuer.CommonName), Subject: leaf.Subject.CommonName, FP: certFP(leaf.Raw)}
	}

	if !codeAccepted(resp.StatusCode, c.AcceptedCodes) {
		res.Message = "HTTP " + statusLine(resp.StatusCode)
		data, err := io.ReadAll(io.LimitReader(resp.Body, DetailBodyMax+1))
		total := int64(-1)
		if err == nil && len(data) <= DetailBodyMax {
			total = int64(len(data))
		}
		return res, data, total, false
	}

	if msg := checkHeaderAsserts(resp.Header, c.HeaderAsserts); msg != "" {
		res.Message = msg
		return res, nil, -1, false
	}
	if c.MaxMs > 0 && ping > int64(c.MaxMs) {
		res.Message = fmt.Sprintf("Yanıt süresi sınırı aşıldı: %d ms (en fazla %d ms)", ping, c.MaxMs)
		return res, nil, -1, false
	}

	if c.Keyword == "" && c.JSONPath == "" && c.PromMetric == "" && !c.ContentChange && c.GraphQLQuery == "" {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		res.Up = true
		return res, nil, -1, true
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		res.Message = "Yanıt gövdesi okunamadı: " + describeErr(ctx, err)
		return res, body, -1, false
	}
	// Olay ayrıntısı için gövdenin başı (tamamı okundu; boyut kesin).
	head, size := body, int64(-1)
	if len(body) < maxBody {
		size = int64(len(body))
	}
	if len(head) > DetailBodyMax {
		head = head[:DetailBodyMax+1]
	}

	if c.GraphQLQuery != "" {
		if msg := graphQLErrors(body); msg != "" {
			res.Message = msg
			return res, head, size, false
		}
	}

	if c.Keyword != "" {
		found := containsKeyword(body, c.Keyword, c.KeywordCase)
		if found == c.KeywordInvert {
			if found {
				res.Message = fmt.Sprintf("Kelime bulundu (olmaması gerekiyordu): %q", c.Keyword)
			} else {
				res.Message = fmt.Sprintf("Kelime bulunamadı: %q", c.Keyword)
			}
			return res, head, size, false
		}
	}

	if c.JSONPath != "" {
		ok, msg := evalJSON(body, c.JSONPath, c.JSONOp, c.JSONExpected)
		if !ok {
			res.Message = msg
			return res, head, size, false
		}
	}

	if c.PromMetric != "" {
		if ok, msg := evalProm(body, c.PromMetric, c.PromOp, c.PromValue); !ok {
			res.Message = msg
			return res, head, size, false
		}
	}

	if c.ContentChange {
		res.Content = contentSum(body, c.ContentRegex)
	}
	res.Up = true
	return res, nil, -1, true
}

func statusLine(code int) string {
	if t := http.StatusText(code); t != "" {
		return fmt.Sprintf("%d %s", code, t)
	}
	return strconv.Itoa(code)
}

func issuerName(org []string, cn string) string {
	if len(org) > 0 && org[0] != "" {
		return org[0]
	}
	return cn
}

// parseHeaders "Ad: değer" satırlarını çözer; boş satırlar atlanır.
func parseHeaders(s string) ([][2]string, error) {
	var out [][2]string
	for i, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		name = strings.TrimSpace(name)
		if !ok || name == "" || strings.ContainsAny(name, " \t") {
			return nil, invalid("Başlık satırı %d geçersiz; biçim \"Ad: değer\" olmalı", i+1)
		}
		out = append(out, [2]string{name, strings.TrimSpace(value)})
	}
	return out, nil
}

// parseCodeRange "200", "200-299" veya "2xx" biçimini [min, max] aralığına çevirir.
func parseCodeRange(s string) (int, int, error) {
	bad := invalid("Geçersiz durum kodu: %q (örnek: 200, 200-299, 2xx)", s)
	if len(s) == 3 && strings.HasSuffix(strings.ToLower(s), "xx") {
		d, err := strconv.Atoi(s[:1])
		if err != nil || d < 1 || d > 5 {
			return 0, 0, bad
		}
		return d * 100, d*100 + 99, nil
	}
	lo, hi, isRange := strings.Cut(s, "-")
	a, err := strconv.Atoi(strings.TrimSpace(lo))
	if err != nil || a < 100 || a > 599 {
		return 0, 0, bad
	}
	if !isRange {
		return a, a, nil
	}
	b, err := strconv.Atoi(strings.TrimSpace(hi))
	if err != nil || b < a || b > 599 {
		return 0, 0, bad
	}
	return a, b, nil
}

func codeAccepted(code int, accepted []string) bool {
	if len(accepted) == 0 {
		return code >= 200 && code < 400
	}
	for _, s := range accepted {
		if lo, hi, err := parseCodeRange(s); err == nil && code >= lo && code <= hi {
			return true
		}
	}
	return false
}

func containsKeyword(body []byte, kw string, caseSensitive bool) bool {
	if caseSensitive {
		return bytes.Contains(body, []byte(kw))
	}
	return strings.Contains(strings.ToLower(string(body)), strings.ToLower(kw))
}

// evalJSON gjson yolunu (ör. "data.status", "items.0.name") değerlendirir.
func evalJSON(data []byte, path, op, expected string) (bool, string) {
	if !gjson.ValidBytes(data) {
		return false, "Yanıt geçerli bir JSON değil"
	}
	v := gjson.GetBytes(data, path)
	if op == "exists" {
		if v.Exists() {
			return true, ""
		}
		return false, fmt.Sprintf("JSON alanı yok: %s", path)
	}
	if !v.Exists() {
		return false, fmt.Sprintf("JSON alanı yok: %s", path)
	}
	got := v.String()
	// Hedeften okunan gerçek değer mesaja YAZILMAZ: bu mesaj izleyici rolüne
	// kadar ulaşır ve hedef verisini (ör. iç bir sırrı) sızdırabilir. Yalnızca
	// yolun beklenenle eşleşmediği ve kullanıcının kendi girdiği beklenen değer
	// gösterilir.
	fail := fmt.Sprintf("JSON: %s beklenen değerle eşleşmedi (beklenen: %s %s)", path, op, expected)

	gotNum, errA := strconv.ParseFloat(strings.TrimSpace(got), 64)
	expNum, errB := strconv.ParseFloat(strings.TrimSpace(expected), 64)
	numeric := errA == nil && errB == nil

	var ok bool
	switch op {
	case "==":
		ok = got == expected || (numeric && gotNum == expNum)
	case "!=":
		ok = got != expected && !(numeric && gotNum == expNum)
	case "contains":
		ok = strings.Contains(got, expected)
	case ">", ">=", "<", "<=":
		if !numeric {
			// Gerçek değer sızdırmamak için yalnızca yolun sayısal olmadığı bildirilir.
			return false, fmt.Sprintf("JSON: %s sayısal değil", path)
		}
		switch op {
		case ">":
			ok = gotNum > expNum
		case ">=":
			ok = gotNum >= expNum
		case "<":
			ok = gotNum < expNum
		case "<=":
			ok = gotNum <= expNum
		}
	}
	if !ok {
		return false, fail
	}
	return true, ""
}

// cacheBustURL adrese her istekte değişen _bekci sorgu parametresi ekler
// (varsa değiştirir); diğer parametrelerin sırası ve yazımı korunur.
func cacheBustURL(u *url.URL) {
	var b [6]byte
	_, _ = rand.Read(b[:])
	v := "_bekci=" + hex.EncodeToString(b[:])
	parts := []string{}
	if u.RawQuery != "" {
		for _, p := range strings.Split(u.RawQuery, "&") {
			if p == "_bekci" || strings.HasPrefix(p, "_bekci=") {
				continue
			}
			parts = append(parts, p)
		}
	}
	u.RawQuery = strings.Join(append(parts, v), "&")
}

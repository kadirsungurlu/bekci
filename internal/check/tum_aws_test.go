package check

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestTumAWSTurleri SAĞLAM-82: moto denemelerinde (77-82) tür tür bulunan
// ortak kusurları bütün AWS türlerinde tek seferde arar. Tür kaydını gezer;
// ayarında access_key kalan her tür AWS türü sayılır, yeni tür kendiliğinden
// kapsanır. Sahte uç her isteği bağımsız bir SigV4 doğrulayıcısıyla sınar
// (imzadan sonra değişen başlık/gövde/yol, oturum belirteci, bölge) ve
// gerçek AWS'nin kimlik reddi zarfını döndürür: tür bunu "API gibi
// görünmüyor" diye değil kimlik hatası olarak yazmalı.
func TestTumAWSTurleri(t *testing.T) {
	for _, kip := range []int{awsKipKimlik, awsKipSinir} {
		awsTumTurKip(t, kip)
	}
}

const (
	awsKipKimlik = iota
	awsKipSinir
)

func awsTumTurKip(t *testing.T, kip int) {
	const secret = "gizli"
	var mu sync.Mutex
	sorun := map[string][]string{}
	isabet := map[string]int{}
	tokenli := map[string]bool{}
	ekle := func(ty, s string) {
		mu.Lock()
		defer mu.Unlock()
		for _, x := range sorun[ty] {
			if x == s {
				return
			}
		}
		sorun[ty] = append(sorun[ty], s)
	}
	var turler []string
	var wg sync.WaitGroup
	for _, ty := range Types() {
		ty := ty
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			isabet[ty]++
			tok := tokenli[ty]
			mu.Unlock()
			service := awsDenetleImza(r, body, secret, tok, func(s string) { ekle(ty, s) })
			awsKimlikReddi(w, r, body, service, kip)
		}))
		defer srv.Close()
		host, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
		cfg := turAyar(ty, srv.URL, host, port)
		cfg["session_token"] = "OTURUM"
		cfg["path_style"] = true // s3: sahte uç alan adı çözmez
		c, _ := Get(ty)
		n, err := turNormalize(c, cfg)
		if err != nil {
			continue
		}
		var m map[string]any
		if json.Unmarshal(n, &m) != nil || m["access_key"] == nil || awsDisi[ty] {
			continue
		}
		turler = append(turler, ty)
		mu.Lock()
		tokenli[ty] = m["session_token"] == "OTURUM"
		mu.Unlock()
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			r := c.Check(ctx, n)
			cancel()
			ad := [...]string{"kimlik reddi", "istek sınırı"}[kip]
			if r.Up {
				ekle(ty, ad+" yanıtında up: "+r.Message)
			}
			tanindi := awsKimlikIletisi(r.Message)
			if kip == awsKipSinir {
				tanindi = strings.Contains(strings.ToLower(r.Message), "sınır")
			}
			if strings.Contains(r.Message, "gibi görünmüyor") || !tanindi {
				ekle(ty, ad+" tanınmadı: "+r.Message)
			}
		}()
	}
	wg.Wait()
	if len(turler) < 40 {
		t.Fatalf("yalnız %d AWS türü bulundu, tür kaydı ya da ortak ayar bozuk", len(turler))
	}
	for _, ty := range turler {
		if isabet[ty] == 0 {
			ekle(ty, "sahte uca hiç istek gelmedi (api_url yok sayılıyor)")
		}
	}
	sort.Strings(turler)
	if os.Getenv("BEKCI_TUR_RAPOR") != "" {
		f, _ := os.Create(os.Getenv("BEKCI_TUR_RAPOR"))
		f.WriteString(strings.Join(turler, " ") + "\n")
		f.Close()
	}
	for _, ty := range turler {
		if _, ok := awsIstisna[ty]; ok {
			if len(sorun[ty]) == 0 {
				t.Errorf("%s artık sorunsuz: awsIstisna listesinden çıkarın", ty)
			}
			continue
		}
		for _, s := range sorun[ty] {
			t.Errorf("%s: %s", ty, s)
		}
	}
}

// awsDisi: access_key alanı olan ama AWS imzası kullanmayan türler.
var awsDisi = map[string]bool{"hestia": true}

// awsIstisna: gerekçeli açık istisnalar (boş kalması hedef).
var awsIstisna = map[string]string{}

// awsKimlikIletisi kimlik reddinin kullanıcıya söylendiğini anlar.
func awsKimlikIletisi(m string) bool {
	m = strings.ToLower(m)
	for _, s := range []string{"kimlik", "anahtar", "imza", "credential", "signature"} {
		if strings.Contains(m, s) {
			return true
		}
	}
	return false
}

// awsDenetleImza isteği SigV4 kurallarına göre bağımsızca doğrular; hizmet
// adını döner.
func awsDenetleImza(r *http.Request, body []byte, secret string, tokenli bool, hata func(string)) string {
	auth := r.Header.Get("Authorization")
	const pre = "AWS4-HMAC-SHA256 Credential="
	if !strings.HasPrefix(auth, pre) {
		hata("Authorization SigV4 değil: " + auth)
		return ""
	}
	parts := map[string]string{}
	for _, p := range strings.Split(auth[len("AWS4-HMAC-SHA256 "):], ",") {
		if k, v, ok := strings.Cut(strings.TrimSpace(p), "="); ok {
			parts[k] = v
		}
	}
	scope := strings.Split(parts["Credential"], "/")
	if len(scope) != 5 || scope[4] != "aws4_request" {
		hata("Credential kapsamı bozuk: " + parts["Credential"])
		return ""
	}
	day, region, service := scope[1], scope[2], scope[3]
	amzDate := r.Header.Get("X-Amz-Date")
	if !strings.HasPrefix(amzDate, day) {
		hata("X-Amz-Date kapsam günüyle uyuşmuyor: " + amzDate)
	}
	if region != "eu-west-1" && region != "us-east-1" {
		hata("imza bölgesi ayardaki bölge değil: " + region)
	}
	if tokenli && r.Header.Get("X-Amz-Security-Token") != "OTURUM" {
		hata("oturum belirteci gönderilmedi")
	}
	signed := strings.Split(parts["SignedHeaders"], ";")
	need := map[string]bool{"host": true, "x-amz-date": true}
	if tokenli {
		need["x-amz-security-token"] = true
	}
	for _, h := range []string{"Content-Type", "X-Amz-Target"} {
		if r.Header.Get(h) != "" {
			need[strings.ToLower(h)] = true
		}
	}
	var ch strings.Builder
	for _, h := range signed {
		delete(need, h)
		v := r.Header.Get(h)
		if h == "host" {
			v = r.Host
		}
		ch.WriteString(h + ":" + strings.TrimSpace(v) + "\n")
	}
	for h := range need {
		hata("imzaya girmeyen başlık: " + h)
	}
	ph := sha256.Sum256(body)
	payload := hex.EncodeToString(ph[:])
	if v := r.Header.Get("X-Amz-Content-Sha256"); v != "" && v != "UNSIGNED-PAYLOAD" {
		if v != payload {
			hata("X-Amz-Content-Sha256 gövdeyle uyuşmuyor")
		}
	}
	if service == "s3" && r.Header.Get("X-Amz-Content-Sha256") != "" {
		payload = r.Header.Get("X-Amz-Content-Sha256")
	}
	path := r.URL.EscapedPath()
	if service != "s3" {
		path = awsURIEncode(path, false)
	}
	if path == "" {
		path = "/"
	}
	var qs []string
	q, _ := url.ParseQuery(r.URL.RawQuery)
	for k, vs := range q {
		for _, v := range vs {
			qs = append(qs, awsURIEncode(k, true)+"="+awsURIEncode(v, true))
		}
	}
	sort.Strings(qs)
	canon := r.Method + "\n" + path + "\n" + strings.Join(qs, "&") + "\n" + ch.String() + "\n" + parts["SignedHeaders"] + "\n" + payload
	h := sha256.Sum256([]byte(canon))
	sts := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + strings.Join(scope[1:], "/") + "\n" + hex.EncodeToString(h[:])
	mac := func(k []byte, s string) []byte {
		m := hmac.New(sha256.New, k)
		m.Write([]byte(s))
		return m.Sum(nil)
	}
	k := mac(mac(mac(mac([]byte("AWS4"+secret), day), region), service), "aws4_request")
	if hex.EncodeToString(mac(k, sts)) != parts["Signature"] {
		hata("imza doğrulanmadı (" + r.Method + " " + r.URL.RequestURI() + ")")
	}
	return service
}

// awsKimlikReddi gerçek AWS'nin geçersiz anahtar yanıtını protokole göre
// döndürür (AWS API Reference ortak hatalar; S3 ve EC2 kendi zarfı).
func awsKimlikReddi(w http.ResponseWriter, r *http.Request, body []byte, service string, kip int) {
	if kip == awsKipSinir {
		awsSinirYaniti(w, r, service)
		return
	}
	form := strings.Contains(r.Header.Get("Content-Type"), "x-www-form-urlencoded") || r.URL.Query().Get("Action") != ""
	switch {
	case service == "s3":
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>InvalidAccessKeyId</Code><Message>The AWS Access Key Id you provided does not exist in our records.</Message></Error>`)
	case service == "ec2":
		w.Header().Set("Content-Type", "text/xml;charset=UTF-8")
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><Response><Errors><Error><Code>AuthFailure</Code><Message>AWS was not able to validate the provided access credentials</Message></Error></Errors><RequestID>x</RequestID></Response>`)
	case form:
		w.Header().Set("Content-Type", "text/xml")
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, `<ErrorResponse xmlns="https://iam.amazonaws.com/doc/2010-05-08/"><Error><Type>Sender</Type><Code>InvalidClientTokenId</Code><Message>The security token included in the request is invalid.</Message></Error><RequestId>x</RequestId></ErrorResponse>`)
	default:
		w.Header().Set("Content-Type", "application/x-amz-json-1.1")
		w.Header().Set("X-Amzn-Errortype", "UnrecognizedClientException:http://internal.amazon.com/coral/com.amazon.coral.service/")
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, `{"__type":"UnrecognizedClientException","message":"The security token included in the request is invalid."}`)
	}
	_ = body
}

// awsSinirYaniti AWS'nin istek sınırı yanıtı (JSON: ThrottlingException;
// sorgu: Throttling; EC2: RequestLimitExceeded; S3: SlowDown 503).
func awsSinirYaniti(w http.ResponseWriter, r *http.Request, service string) {
	form := strings.Contains(r.Header.Get("Content-Type"), "x-www-form-urlencoded") || r.URL.Query().Get("Action") != ""
	switch {
	case service == "s3":
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>SlowDown</Code><Message>Please reduce your request rate.</Message></Error>`)
	case service == "ec2":
		w.Header().Set("Content-Type", "text/xml;charset=UTF-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><Response><Errors><Error><Code>RequestLimitExceeded</Code><Message>Request limit exceeded.</Message></Error></Errors><RequestID>x</RequestID></Response>`)
	case form:
		w.Header().Set("Content-Type", "text/xml")
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `<ErrorResponse><Error><Type>Sender</Type><Code>Throttling</Code><Message>Rate exceeded</Message></Error><RequestId>x</RequestId></ErrorResponse>`)
	default:
		w.Header().Set("Content-Type", "application/x-amz-json-1.1")
		w.Header().Set("X-Amzn-Errortype", "ThrottlingException:http://internal.amazon.com/coral/com.amazon.coral.service/")
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, `{"__type":"ThrottlingException","message":"Rate exceeded"}`)
	}
}

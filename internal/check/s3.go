package check

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// S3 yedek tazeliği izleyicisi: S3 uyumlu depoda (AWS, Cloudflare R2, MinIO,
// Backblaze B2, Wasabi, Hetzner...) önek altındaki EN YENİ nesnenin yaşı ve boyutu.
//   - ListObjectsV2 (GET ?list-type=2&prefix=), AWS imza sürümü 4 (bağımlılıksız);
//   - anahtar boşsa imzasız (genel okunur kova);
//   - en yeni nesne max_age_h saatten eskiyse ya da min_size_kb altındaysa çalışmıyor;
//   - önek altında nesne yoksa çalışmıyor; "klasör" işaretleri (/ ile biten 0 bayt) sayılmaz.
// Nesneler ada göre sıralı döner, en yeniyi bulmak için tümü taranır (en çok s3MaxPages sayfa).

// S3MinInterval en kısa kontrol aralığı (saniye); her kontrol liste isteği (ücretli) yapar.
const S3MinInterval = 300

const s3MaxPages = 20 // 20 x 1000 nesne

type S3Config struct {
	Endpoint  string `json:"endpoint"` // ör. https://s3.eu-central-1.amazonaws.com
	Region    string `json:"region"`   // boş = us-east-1 (R2: auto)
	Bucket    string `json:"bucket"`
	Prefix    string `json:"prefix"`
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key"`
	PathStyle bool   `json:"path_style"` // true: endpoint/bucket; false: bucket.endpoint
	MaxAgeH   int    `json:"max_age_h"`
	MinSizeKB int64  `json:"min_size_kb"` // 0 = denetlenmez
	IgnoreTLS bool   `json:"ignore_tls"`
}

type s3Checker struct{}

func init() { Register("s3", s3Checker{}) }

func (s3Checker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c S3Config
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Endpoint = strings.TrimRight(strings.TrimSpace(c.Endpoint), "/")
	if c.Endpoint == "" {
		return nil, invalid("Uç nokta adresi gerekli")
	}
	u, err := url.Parse(c.Endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Uç nokta adresi http:// ya da https:// ile başlamalı")
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Uç nokta adresi yalnız şema ve sunucu adı içermeli (kova adı ayrı alanda)")
	}
	c.Region = strings.TrimSpace(c.Region)
	if c.Region == "" {
		c.Region = "us-east-1"
	}
	if len(c.Region) > 64 || strings.ContainsAny(c.Region, " /\t") {
		return nil, invalid("Bölge geçersiz")
	}
	c.Bucket = strings.TrimSpace(c.Bucket)
	if c.Bucket == "" {
		return nil, invalid("Kova adı gerekli")
	}
	if len(c.Bucket) > 63 || strings.ContainsAny(c.Bucket, " /\\?#\t") {
		return nil, invalid("Kova adı geçersiz")
	}
	c.Prefix = strings.TrimLeft(c.Prefix, "/")
	if len(c.Prefix) > 1024 {
		return nil, invalid("Önek en çok 1024 karakter olabilir")
	}
	c.AccessKey = strings.TrimSpace(c.AccessKey)
	if c.AccessKey == "" {
		c.SecretKey = ""
	} else if c.SecretKey == "" {
		return nil, invalid("Erişim anahtarıyla birlikte gizli anahtar gerekli")
	}
	if c.MaxAgeH < 1 || c.MaxAgeH > 8760 {
		return nil, invalid("En yeni nesnenin en büyük yaşı 1 ile 8760 saat arasında olmalı")
	}
	if c.MinSizeKB < 0 || c.MinSizeKB > 1<<30 {
		return nil, invalid("En küçük boyut geçersiz")
	}
	return encode(c), nil
}

func (s3Checker) Target(raw json.RawMessage) string {
	var c S3Config
	json.Unmarshal(raw, &c)
	if c.Prefix != "" {
		return c.Bucket + "/" + c.Prefix
	}
	return c.Bucket
}

type s3List struct {
	XMLName  xml.Name `xml:"ListBucketResult"`
	Contents []struct {
		Key          string    `xml:"Key"`
		LastModified time.Time `xml:"LastModified"`
		Size         int64     `xml:"Size"`
	} `xml:"Contents"`
	IsTruncated           bool   `xml:"IsTruncated"`
	NextContinuationToken string `xml:"NextContinuationToken"`
}

type s3Error struct {
	Code    string `xml:"Code"`
	Message string `xml:"Message"`
}

type s3Obj struct {
	key  string
	mod  time.Time
	size int64
}

func (s3Checker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c S3Config
	json.Unmarshal(raw, &c)
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			DialContext:       netguard.DialContext,
			DisableKeepAlives: false,
			TLSClientConfig:   &tls.Config{InsecureSkipVerify: c.IgnoreTLS},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer client.CloseIdleConnections()
	start := time.Now()
	var newest *s3Obj
	count, token := 0, ""
	partial := false
	for page := 0; ; page++ {
		if page == s3MaxPages {
			partial = true
			break
		}
		req, err := s3Request(ctx, c, token, time.Now().UTC())
		if err != nil {
			return down(describeErr(ctx, err))
		}
		resp, err := client.Do(req)
		if err != nil {
			return down(describeErr(ctx, err))
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if err != nil {
			return down(describeErr(ctx, err))
		}
		ping := time.Since(start).Milliseconds()
		if resp.StatusCode != http.StatusOK {
			return Result{Up: false, PingMs: ping, Message: s3ErrMessage(resp.StatusCode, body, c.AccessKey != "")}
		}
		var l s3List
		if err := xml.Unmarshal(body, &l); err != nil {
			return Result{Up: false, PingMs: ping, Message: "Yanıt S3 nesne listesi gibi görünmüyor"}
		}
		for _, o := range l.Contents {
			if strings.HasSuffix(o.Key, "/") && o.Size == 0 {
				continue
			}
			count++
			if newest == nil || o.LastModified.After(newest.mod) {
				newest = &s3Obj{key: o.Key, mod: o.LastModified, size: o.Size}
			}
		}
		if !l.IsTruncated || l.NextContinuationToken == "" {
			break
		}
		token = l.NextContinuationToken
	}
	return s3Verdict(c, newest, count, partial, time.Now(), time.Since(start).Milliseconds())
}

// s3Verdict en yeni nesneyi yapılandırmaya göre değerlendirir (saf).
func s3Verdict(c S3Config, newest *s3Obj, count int, partial bool, now time.Time, ping int64) Result {
	if newest == nil {
		if c.Prefix == "" {
			return Result{Up: false, PingMs: ping, Message: "Kovada nesne yok"}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Önek altında nesne yok: %s", c.Prefix)}
	}
	age := now.Sub(newest.mod).Hours()
	if age < 0 {
		age = 0
	}
	if age > float64(c.MaxAgeH) {
		if partial {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Taranan ilk %d nesnenin en yenisi %.1f saat önce yüklendi (sınır %d saat): %s", count, age, c.MaxAgeH, newest.key)}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("En yeni nesne %.1f saat önce yüklendi (sınır %d saat): %s", age, c.MaxAgeH, newest.key)}
	}
	if c.MinSizeKB > 0 && newest.size < c.MinSizeKB*1024 {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("En yeni nesne çok küçük: %s (%s, en az %d KB)", newest.key, s3Size(newest.size), c.MinSizeKB)}
	}
	if partial {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("En yeni nesne %.1f saat önce: %s (%s), ilk %d nesne tarandı", age, newest.key, s3Size(newest.size), count)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("En yeni nesne %.1f saat önce: %s (%s), %d nesne", age, newest.key, s3Size(newest.size), count)}
}

func s3Size(n int64) string {
	const k = 1024
	switch {
	case n >= k*k*k:
		return fmt.Sprintf("%.1f GB", float64(n)/(k*k*k))
	case n >= k*k:
		return fmt.Sprintf("%.1f MB", float64(n)/(k*k))
	case n >= k:
		return fmt.Sprintf("%.1f KB", float64(n)/k)
	}
	return fmt.Sprintf("%d B", n)
}

func s3ErrMessage(status int, body []byte, signed bool) string {
	var e s3Error
	xml.Unmarshal(body, &e)
	switch {
	case e.Code == "NoSuchBucket" || (status == http.StatusNotFound && e.Code == ""):
		return "Kova bulunamadı (adı, bölgeyi ya da adresleme biçimini denetleyin)"
	case e.Code == "SignatureDoesNotMatch" || e.Code == "InvalidAccessKeyId" || e.Code == "AuthorizationHeaderMalformed":
		return fmt.Sprintf("Kimlik doğrulama başarısız: %s (anahtarlar ya da bölge)", e.Code)
	case e.Code == "SlowDown" || e.Code == "Throttling" || e.Code == "ThrottlingException":
		return fmt.Sprintf("S3 istek sınırı aşıldı (%s): denetim aralığını artırın", e.Code)
	case e.Code == "RequestTimeTooSkewed":
		return "S3 isteği reddetti: bu sunucunun saati depo saatinden çok farklı (RequestTimeTooSkewed), saat eşitlemesini denetleyin"
	case !signed && (e.Code == "AccessDenied" || status == http.StatusForbidden):
		return "Kova herkese açık değil: erişim anahtarı girin"
	case e.Code == "AccessDenied" || status == http.StatusForbidden:
		return "Erişim reddedildi: anahtarın kovayı listeleme (s3:ListBucket) izni yok"
	case status >= 300 && status < 400:
		return fmt.Sprintf("Yönlendirme yanıtı: %d (bölge ya da adresleme biçimi yanlış olabilir)", status)
	case e.Code != "":
		return fmt.Sprintf("S3 hatası: %s", e.Code)
	}
	return fmt.Sprintf("Beklenmeyen HTTP yanıtı: %d", status)
}

// s3Request imzalı (anahtar varsa) ListObjectsV2 isteği kurar.
func s3Request(ctx context.Context, c S3Config, token string, now time.Time) (*http.Request, error) {
	u, err := url.Parse(c.Endpoint)
	if err != nil {
		return nil, err
	}
	path := "/"
	if c.PathStyle {
		path = "/" + c.Bucket
	} else {
		u.Host = c.Bucket + "." + u.Host
	}
	q := map[string]string{"list-type": "2"}
	if c.Prefix != "" {
		q["prefix"] = c.Prefix
	}
	if token != "" {
		q["continuation-token"] = token
	}
	query := s3CanonicalQuery(q)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.Scheme+"://"+u.Host+s3EscapePath(path)+"?"+query, nil)
	if err != nil {
		return nil, err
	}
	if c.AccessKey == "" {
		return req, nil
	}
	s3Sign(req, c, path, query, now)
	return req, nil
}

const s3EmptyHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// s3Sign AWS imza sürümü 4 (yalnız gövdesiz GET).
func s3Sign(req *http.Request, c S3Config, path, query string, now time.Time) {
	amzDate := now.Format("20060102T150405Z")
	day := now.Format("20060102")
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", s3EmptyHash)
	host := req.URL.Host
	canonical := strings.Join([]string{
		http.MethodGet,
		s3EscapePath(path),
		query,
		"host:" + host + "\nx-amz-content-sha256:" + s3EmptyHash + "\nx-amz-date:" + amzDate + "\n",
		"host;x-amz-content-sha256;x-amz-date",
		s3EmptyHash,
	}, "\n")
	scope := day + "/" + c.Region + "/s3/aws4_request"
	h := sha256.Sum256([]byte(canonical))
	toSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hex.EncodeToString(h[:])
	k := s3HMAC([]byte("AWS4"+c.SecretKey), day)
	k = s3HMAC(k, c.Region)
	k = s3HMAC(k, "s3")
	k = s3HMAC(k, "aws4_request")
	sig := hex.EncodeToString(s3HMAC(k, toSign))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+c.AccessKey+"/"+scope+
		", SignedHeaders=host;x-amz-content-sha256;x-amz-date, Signature="+sig)
}

func s3HMAC(key []byte, s string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(s))
	return m.Sum(nil)
}

// s3Escape RFC 3986 ayrılmamış karakterler dışındakileri %XX yapar (AWS kuralı).
func s3Escape(s string, keepSlash bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' ||
			ch == '-' || ch == '_' || ch == '.' || ch == '~' || (keepSlash && ch == '/') {
			b.WriteByte(ch)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", ch)
	}
	return b.String()
}

func s3EscapePath(p string) string { return s3Escape(p, true) }

func s3CanonicalQuery(q map[string]string) string {
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = s3Escape(k, false) + "=" + s3Escape(q[k], false)
	}
	return strings.Join(parts, "&")
}

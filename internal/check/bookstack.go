package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// BookStack (wiki). Kimliksiz GET /status: {"database":true,"cache":true,"session":true};
// biri false ise BookStack HTTP 500 döner. Düşen bileşenler iletiye yazılır.
// Alt yolda yayınlanıyorsa yol adrese yazılır. Yönlendirme izlenmez.

type BookStackConfig struct {
	URL       string `json:"url"` // ör. https://wiki.ornek.com
	IgnoreTLS bool   `json:"ignore_tls"`
}

type bookstackChecker struct{}

func init() { Register("bookstack", bookstackChecker{}) }

func (bookstackChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c BookStackConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "login", "status", "shelves", "books", "settings", "search", "my-account", "register", "api")
	if c.URL == "" {
		return nil, invalid("BookStack adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("BookStack adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	return encode(c), nil
}

func (bookstackChecker) Target(raw json.RawMessage) string {
	var c BookStackConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// bookstackParts sabit sırada denetlenen bileşenler.
var bookstackParts = []string{"database", "cache", "session"}

func (bookstackChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c BookStackConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/status", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	code := resp.StatusCode
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }

	switch {
	case code == http.StatusNotFound:
		return fail("BookStack durum ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("BookStack yönlendirdi (HTTP %d): adresi denetleyin", code))
	}
	bozuk := "BookStack durum yanıtı okunamadı: adres BookStack değil olabilir"
	if code >= 500 {
		// Veritabanı kapalıyken durum ucu hiç çalışmaz: {"message":"Server Error"}.
		bozuk = fmt.Sprintf("BookStack sunucu hatası (HTTP %d): veritabanına ulaşamıyor olabilir", code)
	}
	var st map[string]json.RawMessage
	if json.Unmarshal(body, &st) != nil || st == nil {
		if code != http.StatusOK && code < 500 {
			return fail(fmt.Sprintf("BookStack yanıtı HTTP %d", code))
		}
		return fail(bozuk)
	}
	var bad []string
	seen := 0
	for _, k := range bookstackParts {
		v, ok := st[k]
		if !ok {
			continue
		}
		seen++
		var b bool
		if json.Unmarshal(v, &b) != nil || !b {
			bad = append(bad, k)
		}
	}
	switch {
	case seen == 0:
		return fail(bozuk)
	case len(bad) > 0:
		return fail(fmt.Sprintf("BookStack sağlıksız (HTTP %d): %s", code, strings.Join(bad, ", ")))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("BookStack yanıtı HTTP %d", code))
	}
	return Result{Up: true, PingMs: ping, Message: "BookStack sağlıklı (veritabanı, önbellek, oturum)"}
}

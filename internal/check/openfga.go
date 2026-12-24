package check

import (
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

// OpenFGA yetkilendirme sunucusu (HTTP varsayılan 8080). Kimliksiz GET /healthz
// {"status":"SERVING"} döner; 200 değilse ya da durum SERVING değilse down.
// store_id verilirse GET /stores/{id} okunur (isteğe bağlı Bearer ön paylaşımlı
// anahtar): mağaza yoksa, kimlik reddedilirse ya da mağaza silinmişse down,
// çalışırken mağaza adı iletiye yazılır. Yönlendirme izlenmez.

type OpenFGAConfig struct {
	URL       string `json:"url"` // ör. http://10.0.0.5:8080
	StoreID   string `json:"store_id,omitempty"`
	Token     string `json:"token,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type openfgaChecker struct{}

func init() { Register("openfga", openfgaChecker{}) }

var openfgaStoreRe = regexp.MustCompile(`^[0-9A-Za-z]{1,64}$`)

func (openfgaChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c OpenFGAConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(c.URL, "/playground", "/healthz", "/stores")
	if c.URL == "" {
		return nil, invalid("OpenFGA adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("OpenFGA adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.StoreID = strings.TrimSpace(c.StoreID)
	if c.StoreID != "" && !openfgaStoreRe.MatchString(c.StoreID) {
		return nil, invalid("OpenFGA mağaza kimliği yalnız harf ve rakam içermeli (ör. 01HVMMBCMGZNT3SED4Z17ECXCA)")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n") {
		return nil, invalid("OpenFGA anahtarı geçersiz")
	}
	return encode(c), nil
}

func (openfgaChecker) Target(raw json.RawMessage) string {
	var c OpenFGAConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (openfgaChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c OpenFGAConfig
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
	get := func(path string, auth bool) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		if auth && c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return resp.StatusCode, body, nil
	}
	fail := func(msg string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: msg}
	}

	code, body, err := get("/healthz", false)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	ping := time.Since(start).Milliseconds()
	var h struct {
		Status  string `json:"status"`
		Message string `json:"message"`
	}
	parsed := json.Unmarshal(body, &h) == nil
	state := h.Status
	if state == "" {
		state = h.Message
	}
	state = truncate(strings.TrimSpace(state), 160)
	switch {
	case code == http.StatusNotFound:
		return fail("OpenFGA sağlık ucu bulunamadı (HTTP 404): adresi ve HTTP portunu denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("OpenFGA yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code != http.StatusOK && state != "":
		return fail(fmt.Sprintf("%s sağlıksız (HTTP %d): %s", "OpenFGA", code, state))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("OpenFGA yanıtı HTTP %d", code))
	case !parsed:
		return fail(fmt.Sprintf("%s yanıtı okunamadı", "OpenFGA"))
	case !strings.EqualFold(state, "SERVING"):
		return fail(fmt.Sprintf("%s durumu: %s", "OpenFGA", state))
	}
	if c.StoreID == "" {
		// /healthz kimlik istemez; belirteç girildiyse ayrıca sınanır.
		if c.Token != "" {
			code, _, err = get("/stores?page_size=1", true)
			switch {
			case err != nil:
				return fail(describeErr(ctx, err))
			case code == http.StatusUnauthorized:
				return fail(fmt.Sprintf("OpenFGA anahtarı reddedildi (HTTP %d)", code))
			case code >= 500:
				return fail(fmt.Sprintf("OpenFGA mağaza yanıtı HTTP %d", code))
			}
		}
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s sağlıklı", "OpenFGA")}
	}

	code, body, err = get("/stores/"+url.PathEscape(c.StoreID), true)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	var s struct {
		Name      string `json:"name"`
		DeletedAt string `json:"deleted_at"`
		Message   string `json:"message"`
	}
	sParsed := json.Unmarshal(body, &s) == nil
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fail(fmt.Sprintf("OpenFGA anahtarı reddedildi (HTTP %d)", code))
	case code == http.StatusNotFound || (code == http.StatusBadRequest && strings.Contains(strings.ToLower(s.Message), "store")):
		return fail(fmt.Sprintf("OpenFGA mağazası bulunamadı: %s", c.StoreID))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("OpenFGA mağaza yanıtı HTTP %d", code))
	case !sParsed:
		return fail("OpenFGA mağaza yanıtı okunamadı")
	case s.DeletedAt != "":
		return fail(fmt.Sprintf("OpenFGA mağazası silinmiş: %s", c.StoreID))
	}
	name := truncate(strings.TrimSpace(s.Name), 80)
	if name == "" {
		name = c.StoreID
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("OpenFGA sağlıklı (mağaza %s)", name)}
}

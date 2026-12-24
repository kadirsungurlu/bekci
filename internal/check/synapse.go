package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Matrix Synapse. Kimliksiz GET /health gövdesi "OK" değilse down; sürüm
// /_matrix/federation/v1/version (federasyon kapalıysa yok sayılır). Yönetici
// belirteci verilirse /_synapse/admin/v1/federation/destinations sayfalı
// okunur; failure_ts dolu hedefler hatalı sayılır, max_failing > 0 iken
// sayı bunu aşarsa down (0 = yalnız iletide). Yalnız okuma.

type SynapseConfig struct {
	URL        string `json:"url"` // ör. https://matrix.ornek.com
	AdminToken string `json:"admin_token,omitempty"`
	MaxFailing int    `json:"max_failing"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type synapseChecker struct{}

func init() { Register("synapse", synapseChecker{}) }

func (synapseChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SynapseConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "_matrix", "_synapse", "health")
	if c.URL == "" {
		return nil, invalid("Synapse adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Synapse adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.AdminToken = strings.TrimSpace(c.AdminToken)
	if len(c.AdminToken) > 512 || strings.ContainsAny(c.AdminToken, " \r\n") {
		return nil, invalid("Synapse yönetici belirteci geçersiz")
	}
	if c.MaxFailing < 0 || c.MaxFailing > 10000 {
		return nil, invalid("Synapse hatalı sunucu sınırı 0-10000 olmalı")
	}
	if c.MaxFailing > 0 && c.AdminToken == "" {
		return nil, invalid("Synapse hatalı sunucu sınırı için yönetici belirteci gerekli")
	}
	return encode(c), nil
}

func (synapseChecker) Target(raw json.RawMessage) string {
	var c SynapseConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type synapseDest struct {
	Destination string `json:"destination"`
	FailureTS   *int64 `json:"failure_ts"`
}

// synapseEval federasyon hedeflerini değerlendirir (saf). checked=false ise
// yönetici belirteci yoktur, yalnız çalışıyor iletisi.
func synapseEval(c SynapseConfig, version string, checked bool, dests []synapseDest) (bool, string) {
	ver := ""
	if version != "" {
		ver = " (Synapse " + version + ")"
	}
	if !checked {
		return true, "Synapse sağlıklı" + ver
	}
	var bad []string
	for _, d := range dests {
		if d.FailureTS != nil && *d.FailureTS > 0 {
			n := gatusClip(strings.TrimSpace(d.Destination), 80)
			if n == "" {
				n = "?"
			}
			bad = append(bad, n)
		}
	}
	if len(bad) == 0 {
		return true, "Synapse çalışıyor, federasyonda hatalı sunucu yok" + ver
	}
	list := bad
	more := ""
	if len(list) > 5 {
		more = fmt.Sprintf(" (+%d)", len(list)-5)
		list = list[:5]
	}
	names := strings.Join(list, ", ")
	if c.MaxFailing == 0 {
		return true, fmt.Sprintf("Synapse çalışıyor, federasyonda %d hatalı sunucu: %s%s%s", len(bad), names, more, ver)
	}
	if len(bad) > c.MaxFailing {
		return false, fmt.Sprintf("Synapse: federasyonda %d hatalı sunucu (sınır %d): %s%s%s", len(bad), c.MaxFailing, names, more, ver)
	}
	return true, fmt.Sprintf("Synapse çalışıyor, federasyonda %d hatalı sunucu (sınır %d): %s%s%s", len(bad), c.MaxFailing, names, more, ver)
}

func (synapseChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c SynapseConfig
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
	get := func(path string, auth bool) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		if auth {
			req.Header.Set("Authorization", "Bearer "+c.AdminToken)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, body, nil
	}
	start := time.Now()
	code, body, err := get("/health", false)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	switch {
	case code == http.StatusNotFound:
		return fail("Synapse sağlık ucu bulunamadı (HTTP 404): adres Synapse değil olabilir")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Synapse yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Synapse sağlık ucu HTTP %d", code))
	}
	if b := strings.TrimSpace(string(body)); b != "OK" {
		return fail("Synapse sağlık yanıtı OK değil: " + gatusClip(b, 60))
	}
	version := ""
	if vc, vb, err := get("/_matrix/federation/v1/version", false); err == nil && vc == http.StatusOK {
		var v struct {
			Server struct {
				Version string `json:"version"`
			} `json:"server"`
		}
		if json.Unmarshal(vb, &v) == nil {
			version = gatusClip(strings.TrimSpace(v.Server.Version), 40)
		}
	}
	if c.AdminToken == "" {
		up, msg := synapseEval(c, version, false, nil)
		return Result{Up: up, PingMs: ping, Message: msg}
	}
	var all []synapseDest
	from := "0"
	for page := 0; page < 20; page++ {
		ac, ab, err := get("/_synapse/admin/v1/federation/destinations?limit=500&from="+url.QueryEscape(from), true)
		if err != nil {
			return fail(describeErr(ctx, err))
		}
		switch {
		case ac == http.StatusUnauthorized || ac == http.StatusForbidden:
			return fail(fmt.Sprintf("Synapse yönetici belirtecini reddetti (HTTP %d): sunucu yöneticisi hesabının erişim belirteci gerekli", ac))
		case ac == http.StatusNotFound:
			return fail("Synapse yönetici API'si bulunamadı (HTTP 404): ters vekil /_synapse/admin yolunu engelliyor olabilir")
		case ac != http.StatusOK:
			return fail(fmt.Sprintf("Synapse yönetici API yanıtı HTTP %d", ac))
		}
		var d struct {
			Destinations *[]synapseDest  `json:"destinations"`
			NextToken    json.RawMessage `json:"next_token"`
		}
		if json.Unmarshal(ab, &d) != nil || d.Destinations == nil {
			return fail("Synapse federasyon listesi okunamadı")
		}
		all = append(all, *d.Destinations...)
		next := strings.Trim(strings.TrimSpace(string(d.NextToken)), `"`)
		if next == "" || next == "null" || next == from {
			break
		}
		if _, err := strconv.Atoi(next); err != nil {
			break
		}
		from = next
	}
	up, msg := synapseEval(c, version, true, all)
	return Result{Up: up, PingMs: ping, Message: msg}
}

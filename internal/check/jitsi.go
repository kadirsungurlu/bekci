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

// Jitsi Videobridge izleyicisi: JVB'nin özel HTTP adresi (varsayılan
// 8080). /about/health 200 değilse down. /colibri/stats (REST açıksa)
// okunur: stress_level sınırı, XMPP (MUC) bağlantısı
// (muc_clients_connected < muc_clients_configured: Jicofo köprüyü
// göremez, yeni konferans gelmez), drain / shutting_down. Stats ucu
// kapalıysa (404) yalnız sağlık sonucu verilir. Uçlarda kimlik yoktur;
// önünde Basic kimlik isteyen vekil varsa kullanıcı adı ve parola girilir.

type JitsiConfig struct {
	URL       string  `json:"url"` // ör. http://10.0.0.5:8080
	MaxStress float64 `json:"max_stress,omitempty"`
	DrainDown bool    `json:"drain_down,omitempty"`
	Username  string  `json:"username,omitempty"`
	Password  string  `json:"password,omitempty"`
	IgnoreTLS bool    `json:"ignore_tls"`
}

type jitsiChecker struct{}

func init() { Register("jitsi", jitsiChecker{}) }

func (jitsiChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c JitsiConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "about", "colibri", "metrics", "debug")
	if c.URL == "" {
		return nil, invalid("Jitsi Videobridge adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Jitsi Videobridge adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Jitsi Videobridge adresinde sorgu ya da kimlik olmamalı")
	}
	if c.MaxStress < 0 || c.MaxStress > 100 {
		return nil, invalid("Yük düzeyi sınırı 0-100 arasında olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	return encode(c), nil
}

func (jitsiChecker) Target(raw json.RawMessage) string {
	var c JitsiConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type jitsiStats struct {
	Stress        *float64 `json:"stress_level"`
	Conferences   int      `json:"conferences"`
	Participants  int      `json:"participants"`
	MucConnected  *int     `json:"muc_clients_connected"`
	MucConfigured *int     `json:"muc_clients_configured"`
	MucsJoined    *int     `json:"mucs_joined"` // girilen oda; eski sürümlerde yok
	MucsExpected  *int     `json:"mucs_configured"`
	Drain         bool     `json:"drain"`
	ShuttingDown  bool     `json:"shutting_down"`
	Version       string   `json:"version"`
}

func (jitsiChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c JitsiConfig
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
	get := func(path string) (int, []byte, *Result) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return 0, nil, &r
		}
		req.Header.Set("Accept", "application/json")
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return 0, nil, &r
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return 0, nil, &Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: describeErr(ctx, err)}
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return 0, nil, &Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("Jitsi Videobridge yetki reddi (HTTP %d): vekilin kullanıcı adı ve parolasını denetleyin", resp.StatusCode)}
		}
		return resp.StatusCode, body, nil
	}
	code, body, r := get("/about/health")
	if r != nil {
		return *r
	}
	if code == http.StatusNotFound {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Yanıt Jitsi Videobridge gibi görünmüyor (HTTP 404): adres JVB özel HTTP portu (8080) olmalı, Jitsi Meet web adresi değil"}
	}
	if code != http.StatusOK {
		msg := fmt.Sprintf("Jitsi Videobridge sağlıksız (HTTP %d)", code)
		if s := jitsiSnippet(body); s != "" {
			msg += ": " + s
		}
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: msg}
	}
	if htmlPage(body) {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: htmlPageMsg("Jitsi Videobridge")}
	}
	code, body, r = get("/colibri/stats")
	if r != nil {
		return *r
	}
	ping := time.Since(start).Milliseconds()
	var st jitsiStats
	if code != http.StatusOK || json.Unmarshal(body, &st) != nil || st.Stress == nil {
		return Result{Up: true, PingMs: ping, Message: "Jitsi Videobridge sağlıklı (istatistik ucu kapalı: yük ve XMPP bağlantısı için colibri REST açılmalı)"}
	}
	return jitsiVerdict(c, st, ping)
}

func jitsiSnippet(b []byte) string {
	s := strings.Join(strings.Fields(string(b)), " ")
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

// jitsiVerdict köprü istatistiklerini değerlendirir (saf).
func jitsiVerdict(c JitsiConfig, st jitsiStats, ping int64) Result {
	stress := strconv.FormatFloat(*st.Stress, 'f', 2, 64)
	var bad []string
	if c.MaxStress > 0 && *st.Stress > c.MaxStress {
		bad = append(bad, fmt.Sprintf("yük düzeyi %s (en çok %s)", stress, strconv.FormatFloat(c.MaxStress, 'f', -1, 64)))
	}
	if st.MucConnected != nil && st.MucConfigured != nil && *st.MucConfigured > 0 && *st.MucConnected < *st.MucConfigured {
		bad = append(bad, fmt.Sprintf("XMPP bağlantısı %d/%d (Jicofo köprüyü göremez)", *st.MucConnected, *st.MucConfigured))
	} else if st.MucsJoined != nil && st.MucsExpected != nil && *st.MucsJoined < *st.MucsExpected {
		// Bağlantı ve parola doğru ama oda adı (JVB_BREWERY_MUC, XMPP_INTERNAL_MUC_DOMAIN) yanlış.
		bad = append(bad, fmt.Sprintf("XMPP odasına girilemedi %d/%d (Jicofo köprüyü göremez)", *st.MucsJoined, *st.MucsExpected))
	}
	if c.DrainDown && (st.Drain || st.ShuttingDown) {
		bad = append(bad, "boşaltma kipinde")
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Jitsi Videobridge sağlıksız: " + strings.Join(bad, ", ")}
	}
	msg := fmt.Sprintf("Jitsi Videobridge sağlıklı: yük düzeyi %s, %d konferans, %d katılımcı", stress, st.Conferences, st.Participants)
	if st.ShuttingDown {
		msg += ", kapanıyor"
	} else if st.Drain {
		msg += ", boşaltma kipinde"
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}

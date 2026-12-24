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
	"slices"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// FlareSolverr izleyicisi. GET <adres>/ JSON {msg, version}: msg "ready"
// içermezse down. POST <adres>/v1 {"cmd":"sessions.list"}: açık tarayıcı
// oturumu sayısı max_sessions (0 = kapalı) değerini aşarsa down (unutulan
// oturumlar bellek tüketir). browser_test açıksa sessions.create +
// sessions.destroy ile tarayıcı gerçekten başlatılır: Chrome bozulunca GET /
// ve sessions.list "hazır" demeyi sürdürür. Kimlik yok; yönlendirme izlenmez;
// çözüm isteği (request.get) gönderilmez.

type FlareSolverrConfig struct {
	URL         string `json:"url"`
	MaxSessions int    `json:"max_sessions"`
	BrowserTest bool   `json:"browser_test,omitempty"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type flareSolverrChecker struct{}

func init() { Register("flaresolverr", flareSolverrChecker{}) }

func (flareSolverrChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c FlareSolverrConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(c.URL, "/v1", "/health")
	if c.URL == "" {
		return nil, invalid("FlareSolverr adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("FlareSolverr adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if c.MaxSessions < 0 || c.MaxSessions > 1000 {
		return nil, invalid("FlareSolverr oturum sınırı 0-1000 olmalı")
	}
	return encode(c), nil
}

func (flareSolverrChecker) Target(raw json.RawMessage) string {
	var c FlareSolverrConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func flareSolverrStatus(code int) string {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("FlareSolverr erişimi reddetti (HTTP %d)", code)
	case code == http.StatusNotFound:
		return "FlareSolverr ucu bulunamadı (HTTP 404): adresi denetleyin"
	case code >= 300 && code < 400:
		return fmt.Sprintf("FlareSolverr yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("FlareSolverr yanıtı HTTP %d", code)
}

// flareSolverrNote çok satırlı hata iletisini tek satıra indirir: "Error:" öneki ve
// çizgi satırları düşer.
func flareSolverrNote(m string) string {
	var parts []string
	for _, l := range strings.Split(m, "\n") {
		l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "Error:"))
		if strings.Trim(l, "-") != "" {
			parts = append(parts, l)
		}
	}
	return truncate(strings.Join(parts, " "), 120)
}

// flareSolverrTestSession tarayıcı denemesinin oturum adı: sabit, çünkü silinemeyen
// oturum bir sonraki denemede yeniden kullanılıp silinir, birikmez.
const flareSolverrTestSession = "bekci-test"

// flareSolverrVerdict oturum sayısını değerlendirir (saf).
func flareSolverrVerdict(c FlareSolverrConfig, version string, sessions []string) (bool, string) {
	ver := ""
	if version != "" {
		ver = fmt.Sprintf(" (FlareSolverr %s)", truncate(version, 30))
	}
	if c.MaxSessions > 0 && len(sessions) > c.MaxSessions {
		return false, fmt.Sprintf("FlareSolverr: %d açık tarayıcı oturumu, sınır %d%s", len(sessions), c.MaxSessions, ver)
	}
	return true, fmt.Sprintf("FlareSolverr hazır: %d açık tarayıcı oturumu%s", len(sessions), ver)
}

func (flareSolverrChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c FlareSolverrConfig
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
	fail := func(m string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	const unreadable = "FlareSolverr yanıtı okunamadı: adres FlareSolverr değil olabilir"
	do := func(method, p string, body []byte, out any) (string, bool) {
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.URL+p, rd)
		if err != nil {
			return describeErr(ctx, err), false
		}
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := client.Do(req)
		if err != nil {
			return describeErr(ctx, err), false
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			// FlareSolverr hata yanıtını 500 + {"status":"error","message":...} ile döner.
			var e struct {
				Status  string `json:"status"`
				Message string `json:"message"`
			}
			if json.Unmarshal(b, &e) == nil && e.Status == "error" && e.Message != "" {
				return fmt.Sprintf("FlareSolverr hatası: %s", flareSolverrNote(e.Message)), false
			}
			return flareSolverrStatus(resp.StatusCode), false
		}
		if json.Unmarshal(b, out) != nil {
			return unreadable, false
		}
		return "", true
	}
	var idx struct {
		Msg     string `json:"msg"`
		Version string `json:"version"`
	}
	if m, ok := do(http.MethodGet, "/", nil, &idx); !ok {
		return fail(m)
	}
	if idx.Msg == "" {
		return fail(unreadable)
	}
	version := strings.TrimSpace(idx.Version)
	if !strings.Contains(strings.ToLower(idx.Msg), "ready") {
		return fail(fmt.Sprintf("FlareSolverr hazır değil: %s", truncate(idx.Msg, 120)))
	}
	var sl struct {
		Status   string   `json:"status"`
		Message  string   `json:"message"`
		Sessions []string `json:"sessions"`
		Version  string   `json:"version"`
	}
	if m, ok := do(http.MethodPost, "/v1", []byte(`{"cmd":"sessions.list"}`), &sl); !ok {
		return fail(m)
	}
	if sl.Status != "ok" {
		if sl.Message != "" {
			return fail(fmt.Sprintf("FlareSolverr hatası: %s", flareSolverrNote(sl.Message)))
		}
		return fail(unreadable)
	}
	if version == "" {
		version = strings.TrimSpace(sl.Version)
	}
	ping := time.Since(start).Milliseconds()
	sessions := slices.DeleteFunc(sl.Sessions, func(s string) bool { return s == flareSolverrTestSession })
	up, msg := flareSolverrVerdict(c, version, sessions)
	if up && c.BrowserTest {
		var st struct {
			Status string `json:"status"`
		}
		for _, cmd := range []string{"sessions.create", "sessions.destroy"} {
			b, _ := json.Marshal(map[string]string{"cmd": cmd, "session": flareSolverrTestSession})
			if m, ok := do(http.MethodPost, "/v1", b, &st); !ok {
				return fail(fmt.Sprintf("FlareSolverr tarayıcı denemesi başarısız: %s", m))
			}
			if st.Status != "ok" {
				return fail(unreadable)
			}
		}
	}
	// Tarayıcının açılması saniyeler sürer; gecikmeye katılmaz.
	return Result{Up: up, PingMs: ping, Message: msg}
}

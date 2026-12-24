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
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// NZBGet izleyicisi (JSON-RPC). POST <adres>/jsonrpc; kullanıcı verilirse
// Basic kimlik (ControlUsername ya da salt okunur RestrictedUsername).
// version sürüm, status DownloadPaused + FreeDiskSpaceMB + RemainingSizeMB,
// history: son window_h saatte Status FAILURE/* olan indirme sayısı
// max_failed değerini aşarsa down, ilk 5 ad iletide. paused_down açıksa
// duraklatılmış indirme, min_free_mb > 0 ise az boş disk down. Yalnız
// okuma; yönlendirme izlenmez, parola iletiye girmez.

type NZBGetConfig struct {
	URL        string `json:"url"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	MaxFailed  int    `json:"max_failed"`
	WindowH    int    `json:"window_h"`
	MinFreeMB  int64  `json:"min_free_mb"`
	PausedDown bool   `json:"paused_down"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type nzbgetChecker struct{}

func init() { Register("nzbget", nzbgetChecker{}) }

func (nzbgetChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c NZBGetConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "jsonrpc", "xmlrpc", "index.html")
	if c.URL == "" {
		return nil, invalid("NZBGet adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("NZBGet adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	path := strings.TrimRight(u.Path, "/")
	// Sunucu adresi ya da web arayüzü yolu verildiyse RPC yolu eklenir.
	if !strings.HasSuffix(path, "/jsonrpc") {
		path += "/jsonrpc"
	}
	u.Path, u.RawPath = path, ""
	c.URL = u.String()
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 256 || strings.ContainsAny(c.Username, "\r\n:") || len(c.Password) > 1024 {
		return nil, invalid("NZBGet kullanıcı adı ya da parolası geçersiz")
	}
	if c.Username == "" && c.Password != "" {
		return nil, invalid("NZBGet parolası için kullanıcı adı gerekli")
	}
	if c.MaxFailed < 0 || c.MaxFailed > 100000 {
		return nil, invalid("NZBGet sınırı 0-100000 olmalı")
	}
	if c.WindowH == 0 {
		c.WindowH = 24
	}
	if c.WindowH < 1 || c.WindowH > 720 {
		return nil, invalid("NZBGet zaman penceresi 1-720 saat olmalı")
	}
	if c.MinFreeMB < 0 || c.MinFreeMB > 100000000 {
		return nil, invalid("NZBGet boş disk sınırı 0-100000000 MB olmalı")
	}
	return encode(c), nil
}

func (nzbgetChecker) Target(raw json.RawMessage) string {
	var c NZBGetConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func nzbgetStatus(code int) string {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("NZBGet erişimi reddetti (HTTP %d): kullanıcı adı ve parolayı denetleyin", code)
	case code == http.StatusNotFound:
		return "NZBGet JSON-RPC ucu bulunamadı (HTTP 404): adresi denetleyin"
	case code >= 300 && code < 400:
		return fmt.Sprintf("NZBGet yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("NZBGet yanıtı HTTP %d", code)
}

type nzbStatus struct {
	DownloadPaused  bool  `json:"DownloadPaused"`
	FreeDiskSpaceMB int64 `json:"FreeDiskSpaceMB"`
	// İndirme klasörü yoksa ikisi de 0 döner; eski sürümlerde alan yok (nil).
	TotalDiskSpaceMB *int64 `json:"TotalDiskSpaceMB"`
	RemainingSizeMB  int64  `json:"RemainingSizeMB"`
}

type nzbHistory struct {
	Name        string `json:"Name"`
	Status      string `json:"Status"`
	HistoryTime int64  `json:"HistoryTime"`
}

// nzbgetVerdict durum ve geçmişi değerlendirir (saf).
func nzbgetVerdict(c NZBGetConfig, version string, st nzbStatus, hist []nzbHistory, now time.Time) (bool, string) {
	ver := ""
	if version != "" {
		ver = fmt.Sprintf(" (NZBGet %s)", truncate(version, 30))
	}
	since := now.Add(-time.Duration(c.WindowH) * time.Hour).Unix()
	total := 0
	var failed []string
	for _, h := range hist {
		if h.HistoryTime < since {
			continue
		}
		total++
		if strings.HasPrefix(strings.ToUpper(h.Status), "FAILURE") {
			failed = append(failed, truncate(h.Name, 60))
		}
	}
	if len(failed) > c.MaxFailed {
		sort.Strings(failed)
		first := failed
		if len(first) > 5 {
			first = first[:5]
		}
		return false, fmt.Sprintf("NZBGet: son %d saatte %d/%d indirme başarısız: %s%s", c.WindowH, len(failed), total, strings.Join(first, ", "), ver)
	}
	if c.PausedDown && st.DownloadPaused {
		return false, fmt.Sprintf("NZBGet: indirme duraklatılmış, kuyrukta %d MB%s", st.RemainingSizeMB, ver)
	}
	if c.MinFreeMB > 0 && st.TotalDiskSpaceMB != nil && *st.TotalDiskSpaceMB == 0 {
		return false, fmt.Sprintf("NZBGet boş disk bilgisi vermedi: indirme klasörünü (DestDir) denetleyin%s", ver)
	}
	if c.MinFreeMB > 0 && st.FreeDiskSpaceMB < c.MinFreeMB {
		return false, fmt.Sprintf("NZBGet: boş disk %d MB, sınır %d MB%s", st.FreeDiskSpaceMB, c.MinFreeMB, ver)
	}
	if st.DownloadPaused {
		return true, fmt.Sprintf("NZBGet: son %d saatte %d indirme, %d başarısız (sınır %d), indirme duraklatılmış, kuyruk %d MB, boş disk %d MB%s", c.WindowH, total, len(failed), c.MaxFailed, st.RemainingSizeMB, st.FreeDiskSpaceMB, ver)
	}
	return true, fmt.Sprintf("NZBGet: son %d saatte %d indirme, %d başarısız (sınır %d), kuyruk %d MB, boş disk %d MB%s", c.WindowH, total, len(failed), c.MaxFailed, st.RemainingSizeMB, st.FreeDiskSpaceMB, ver)
}

func (nzbgetChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c NZBGetConfig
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
	const unreadable = "NZBGet yanıtı okunamadı: adres NZBGet JSON-RPC değil olabilir"
	rpc := func(method string, params []any, out any) (string, bool) {
		body, _ := json.Marshal(map[string]any{"version": "1.1", "id": 1, "method": method, "params": params})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
		if err != nil {
			return describeErr(ctx, err), false
		}
		req.Header.Set("Content-Type", "application/json")
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			return describeErr(ctx, err), false
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nzbgetStatus(resp.StatusCode), false
		}
		var env struct {
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(b, &env) != nil {
			return unreadable, false
		}
		if env.Error != nil {
			return fmt.Sprintf("NZBGet RPC hatası: %s", truncate(env.Error.Message, 120)), false
		}
		if len(env.Result) == 0 || json.Unmarshal(env.Result, out) != nil {
			return unreadable, false
		}
		return "", true
	}
	var version string
	if m, ok := rpc("version", []any{}, &version); !ok {
		return fail(m)
	}
	var st nzbStatus
	if m, ok := rpc("status", []any{}, &st); !ok {
		return fail(m)
	}
	var hist []nzbHistory
	if m, ok := rpc("history", []any{false}, &hist); !ok {
		return fail(m)
	}
	up, msg := nzbgetVerdict(c, strings.TrimSpace(version), st, hist, time.Now())
	r := fail(msg)
	r.Up = up
	return r
}

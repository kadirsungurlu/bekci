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
	"path"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// aria2 izleyicisi (JSON-RPC 2.0). POST <adres>/jsonrpc; gizli anahtar
// verilirse ilk parametre "token:<anahtar>". aria2.getVersion (sürüm),
// aria2.getGlobalStat (etkin/bekleyen/durmuş sayısı), aria2.tellStopped son
// N durmuş indirme: status "error" olanların sayısı max_errors değerini
// aşarsa down, ilk 5 ad + hata kodu iletide. Yalnız okuma; yönlendirme
// izlenmez, anahtar iletiye girmez.

type Aria2Config struct {
	URL       string `json:"url"`
	Secret    string `json:"secret,omitempty"`
	MaxErrors int    `json:"max_errors"`
	LastN     int    `json:"last_n"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type aria2Checker struct{}

func init() { Register("aria2", aria2Checker{}) }

func (aria2Checker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c Aria2Config
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("aria2 adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("aria2 adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	p := strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(p, "/jsonrpc") {
		p += "/jsonrpc"
	}
	u.Path, u.RawPath = p, ""
	c.URL = u.String()
	if len(c.Secret) > 1024 {
		return nil, invalid("aria2 gizli anahtarı en çok 1024 karakter olmalı")
	}
	if c.MaxErrors < 0 || c.MaxErrors > 1000 {
		return nil, invalid("aria2 sınırı 0-1000 olmalı")
	}
	if c.LastN == 0 {
		c.LastN = 100
	}
	if c.LastN < 1 || c.LastN > 1000 {
		return nil, invalid("aria2 incelenecek indirme sayısı 1-1000 olmalı")
	}
	return encode(c), nil
}

func (aria2Checker) Target(raw json.RawMessage) string {
	var c Aria2Config
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func aria2Status(code int) string {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("aria2 erişimi reddetti (HTTP %d)", code)
	case code == http.StatusNotFound:
		return "aria2 JSON-RPC ucu bulunamadı (HTTP 404): adresi denetleyin"
	case code >= 300 && code < 400:
		return fmt.Sprintf("aria2 yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("aria2 yanıtı HTTP %d", code)
}

type aria2Download struct {
	GID        string `json:"gid"`
	Status     string `json:"status"`
	ErrorCode  string `json:"errorCode"`
	Bittorrent *struct {
		Info *struct {
			Name string `json:"name"`
		} `json:"info"`
	} `json:"bittorrent"`
	Files []struct {
		Path string `json:"path"`
		URIs []struct {
			URI string `json:"uri"`
		} `json:"uris"`
	} `json:"files"`
}

func (d aria2Download) name() string {
	if d.Bittorrent != nil && d.Bittorrent.Info != nil && d.Bittorrent.Info.Name != "" {
		return d.Bittorrent.Info.Name
	}
	for _, f := range d.Files {
		if f.Path != "" {
			return path.Base(strings.ReplaceAll(f.Path, "\\", "/"))
		}
		for _, u := range f.URIs {
			if pu, err := url.Parse(u.URI); err == nil && pu.Path != "" && pu.Path != "/" {
				return path.Base(pu.Path)
			}
		}
	}
	return d.GID
}

type aria2Stat struct {
	NumActive  string `json:"numActive"`
	NumWaiting string `json:"numWaiting"`
	NumStopped string `json:"numStopped"`
}

// aria2Verdict durmuş indirmeleri değerlendirir (saf).
func aria2Verdict(c Aria2Config, version string, st aria2Stat, stopped []aria2Download) (bool, string) {
	ver := ""
	if version != "" {
		ver = fmt.Sprintf(" (aria2 %s)", truncate(version, 30))
	}
	var errs []string
	for _, d := range stopped {
		if d.Status == "error" {
			n := truncate(d.name(), 60)
			if d.ErrorCode != "" && d.ErrorCode != "0" {
				n += " #" + truncate(d.ErrorCode, 4)
			}
			errs = append(errs, n)
		}
	}
	if len(errs) > c.MaxErrors {
		sort.Strings(errs)
		first := errs
		if len(first) > 5 {
			first = first[:5]
		}
		return false, fmt.Sprintf("aria2: son %d durmuş indirmeden %d hatalı: %s%s", len(stopped), len(errs), strings.Join(first, ", "), ver)
	}
	num := func(s string) string {
		if s == "" {
			return "0"
		}
		return truncate(s, 10)
	}
	return true, fmt.Sprintf("aria2: %s etkin, %s bekleyen, son %d durmuştan %d hatalı (sınır %d)%s",
		num(st.NumActive), num(st.NumWaiting), len(stopped), len(errs), c.MaxErrors, ver)
}

func (aria2Checker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c Aria2Config
	json.Unmarshal(raw, &c)
	if c.LastN <= 0 {
		c.LastN = 100
	}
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
	const unreadable = "aria2 yanıtı okunamadı: adres aria2 RPC ucu değil olabilir"
	id := 0
	rpc := func(method string, params []any, out any) (string, bool) {
		id++
		if c.Secret != "" {
			params = append([]any{"token:" + c.Secret}, params...)
		}
		body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": fmt.Sprint(id), "method": method, "params": params})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
		if err != nil {
			return describeErr(ctx, err), false
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return describeErr(ctx, err), false
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		resp.Body.Close()
		var env struct {
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		decErr := json.Unmarshal(b, &env)
		// aria2 hata yanıtlarını HTTP 400 ile döner; gövde JSON-RPC ise onu kullan.
		if decErr == nil && env.Error != nil {
			if strings.Contains(strings.ToLower(env.Error.Message), "unauthorized") {
				return "aria2 gizli anahtarı reddedildi", false
			}
			return fmt.Sprintf("aria2 RPC hatası: %s", truncate(env.Error.Message, 120)), false
		}
		if resp.StatusCode != http.StatusOK {
			return aria2Status(resp.StatusCode), false
		}
		if decErr != nil || len(env.Result) == 0 || json.Unmarshal(env.Result, out) != nil {
			return unreadable, false
		}
		return "", true
	}
	var ver struct {
		Version string `json:"version"`
	}
	if m, ok := rpc("aria2.getVersion", []any{}, &ver); !ok {
		return fail(m)
	}
	var st aria2Stat
	if m, ok := rpc("aria2.getGlobalStat", []any{}, &st); !ok {
		return fail(m)
	}
	var stopped []aria2Download
	keys := []string{"gid", "status", "errorCode", "bittorrent", "files"}
	if m, ok := rpc("aria2.tellStopped", []any{-1, c.LastN, keys}, &stopped); !ok {
		return fail(m)
	}
	up, msg := aria2Verdict(c, strings.TrimSpace(ver.Version), st, stopped)
	r := fail(msg)
	r.Up = up
	return r
}

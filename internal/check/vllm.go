package check

import (
	"bufio"
	"bytes"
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

// vLLM izleyicisi (OpenAI uyumlu sunucu, varsayılan 8000). GET /health 200
// değilse down (motor öldüyse vLLM 503 verir). model girilirse GET /v1/models
// listesinde aranır; yoksa down. max_waiting > 0 ise GET /metrics içindeki
// vllm:num_requests_waiting toplamı bu sınırı aşarsa down. Kimlik: isteğe
// bağlı Bearer (vLLM --api-key yalnız /v1 uçlarını korur); belirteç girilmişse
// model boşken de /v1/models ile sınanır, yoksa yanlış belirteç fark edilmez.

type VLLMConfig struct {
	URL        string `json:"url"` // ör. http://10.0.0.5:8000
	Model      string `json:"model,omitempty"`
	MaxWaiting int    `json:"max_waiting,omitempty"`
	Token      string `json:"token,omitempty"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type vllmChecker struct{}

func init() { Register("vllm", vllmChecker{}) }

func (vllmChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c VLLMConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// istemcilere verilen adres /v1 ile biter; kopyalanan uç adresi de köke iner
	c.URL = panoKoku(c.URL, "v1", "docs", "redoc", "openapi.json", "health", "metrics", "version", "load", "ping")
	if c.URL == "" {
		return nil, invalid("vLLM adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("vLLM adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Model = strings.TrimSpace(c.Model)
	if len(c.Model) > 256 || strings.ContainsAny(c.Model, "\r\n") {
		return nil, invalid("Model adı geçersiz: %s", truncate(c.Model, 60))
	}
	if c.MaxWaiting < 0 || c.MaxWaiting > 100000 {
		return nil, invalid("En çok bekleyen istek 0 ile 100000 arasında olmalı")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n") {
		return nil, invalid("vLLM belirteci geçersiz")
	}
	return encode(c), nil
}

func (vllmChecker) Target(raw json.RawMessage) string {
	var c VLLMConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// vllmMetric Prometheus metin biçiminde adı name olan örneklerin toplamını
// verir (etiketli birden çok model toplanır). found=false: metrik yok.
func vllmMetric(body []byte, name string) (sum float64, found bool) {
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, name) {
			continue
		}
		rest := line[len(name):]
		if rest == "" || (rest[0] != '{' && rest[0] != ' ') {
			continue // ör. vllm:num_requests_waiting_total
		}
		if i := strings.LastIndexByte(rest, '}'); i >= 0 {
			rest = rest[i+1:]
		}
		f := strings.Fields(rest)
		if len(f) == 0 {
			continue
		}
		v, err := strconv.ParseFloat(f[0], 64)
		if err != nil {
			continue
		}
		sum += v
		found = true
	}
	return sum, found
}

// vllmHasModel /v1/models yanıtında id ya da root alanı model olan kayıt var mı.
func vllmHasModel(body []byte, model string) (bool, []string, error) {
	var r struct {
		Data []struct {
			ID   string `json:"id"`
			Root string `json:"root"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return false, nil, err
	}
	var ids []string
	for _, d := range r.Data {
		if d.ID == model || d.Root == model {
			return true, nil, nil
		}
		ids = append(ids, d.ID)
	}
	return false, ids, nil
}

func (vllmChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c VLLMConfig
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
	get := func(path string, limit int64) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, b, err
	}
	fail := func(err error) Result {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	httpMsg := func(code int) string {
		switch {
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			return fmt.Sprintf("vLLM kimlik reddedildi (HTTP %d)", code)
		case code == http.StatusNotFound:
			return "vLLM ucu bulunamadı (HTTP 404): adresi denetleyin"
		case code >= 300 && code < 400:
			return fmt.Sprintf("vLLM yönlendirdi (HTTP %d): adresi denetleyin", code)
		case code == http.StatusServiceUnavailable:
			return "vLLM motoru hazır değil (HTTP 503)"
		}
		return fmt.Sprintf("vLLM yanıtı HTTP %d", code)
	}

	code, hb, err := get("/health", 64*1024)
	if err != nil {
		return fail(err)
	}
	ping := time.Since(start).Milliseconds()
	if code != http.StatusOK {
		return Result{Up: false, PingMs: ping, Message: httpMsg(code)}
	}
	if htmlPage(hb) {
		return Result{Up: false, PingMs: ping, Message: htmlPageMsg("vLLM")}
	}
	if c.Model != "" {
		code, body, err := get("/v1/models", 1<<20)
		if err != nil {
			return fail(err)
		}
		if code != http.StatusOK {
			return Result{Up: false, PingMs: ping, Message: httpMsg(code)}
		}
		ok, ids, err := vllmHasModel(body, c.Model)
		if err != nil {
			return Result{Up: false, PingMs: ping, Message: "vLLM model listesi okunamadı"}
		}
		if !ok {
			have := strings.Join(ids, ", ")
			if have == "" {
				have = "-"
			}
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Model sunulmuyor: %s (sunulan: %s)", truncate(c.Model, 80), truncate(have, 200))}
		}
	}
	if c.Model == "" && c.Token != "" {
		code, _, err := get("/v1/models", 1<<20)
		if err != nil {
			return fail(err)
		}
		if code == http.StatusUnauthorized || code == http.StatusForbidden {
			return Result{Up: false, PingMs: ping, Message: httpMsg(code)}
		}
	}
	if c.MaxWaiting > 0 {
		code, body, err := get("/metrics", 4<<20)
		if err != nil {
			return fail(err)
		}
		if code != http.StatusOK {
			return Result{Up: false, PingMs: ping, Message: httpMsg(code)}
		}
		waiting, found := vllmMetric(body, "vllm:num_requests_waiting")
		if !found {
			return Result{Up: false, PingMs: ping, Message: "vLLM metriklerinde vllm:num_requests_waiting yok"}
		}
		running, _ := vllmMetric(body, "vllm:num_requests_running")
		if int(waiting) > c.MaxWaiting {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("vLLM kuyruğu dolu: %d istek bekliyor (sınır %d, çalışan %d)", int(waiting), c.MaxWaiting, int(running))}
		}
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("vLLM çalışıyor (çalışan %d, bekleyen %d)", int(running), int(waiting))}
	}
	return Result{Up: true, PingMs: ping, Message: "vLLM çalışıyor"}
}

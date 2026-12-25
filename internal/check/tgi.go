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

// Hugging Face Text Generation Inference (TGI) izleyicisi (varsayılan 8080
// ya da 3000). GET /health 200 değilse down (model yüklenirken ya da sağlıksız
// iken TGI 503 verir). Model ve sürüm GET /info ile okunur; model girilirse
// /info model_id eşleşmezse down (yanlış model yüklenmiş). Kimlik: isteğe
// bağlı Bearer (TGI --api-key ya da önündeki vekil). TGI --api-key yalnız
// üretim uçlarını korur (/health, /info açık); belirteç girilmişse POST
// /tokenize boş gövdeyle sınanır: 401/403 down, 422 (gövde eksik) geçer, üretim
// yapılmaz. Gerçek serviste denendi: TGI 3.3.6 (docs/TUR-DENEME.md).

type TGIConfig struct {
	URL       string `json:"url"` // ör. http://10.0.0.5:8080
	Model     string `json:"model,omitempty"`
	Token     string `json:"token,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type tgiChecker struct{}

func init() { Register("tgi", tgiChecker{}) }

func (tgiChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TGIConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// kopyalanan uç ya da belge adresi (/v1, /docs, /health ...) köke iner
	c.URL = panoKoku(c.URL, "v1", "docs", "api-doc", "health", "info", "metrics", "generate", "generate_stream", "tokenize", "invocations", "ping")
	if c.URL == "" {
		return nil, invalid("TGI adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("TGI adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Model = strings.TrimSpace(c.Model)
	if len(c.Model) > 256 || strings.ContainsAny(c.Model, "\r\n") {
		return nil, invalid("Model adı geçersiz: %s", truncate(c.Model, 60))
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n") {
		return nil, invalid("TGI belirteci geçersiz")
	}
	return encode(c), nil
}

func (tgiChecker) Target(raw json.RawMessage) string {
	var c TGIConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (tgiChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TGIConfig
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
	do := func(method, path string, body io.Reader) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, method, c.URL+path, body)
		if err != nil {
			return 0, nil, err
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
		return resp.StatusCode, b, err
	}
	get := func(path string) (int, []byte, error) { return do(http.MethodGet, path, nil) }
	httpMsg := func(code int) string {
		switch {
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			return fmt.Sprintf("TGI kimlik reddedildi (HTTP %d)", code)
		case code == http.StatusNotFound:
			return "TGI ucu bulunamadı (HTTP 404): adresi denetleyin"
		case code >= 300 && code < 400:
			return fmt.Sprintf("TGI yönlendirdi (HTTP %d): adresi denetleyin", code)
		}
		return fmt.Sprintf("TGI yanıtı HTTP %d", code)
	}

	code, hb, err := get("/health")
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	ping := time.Since(start).Milliseconds()
	switch {
	case code == http.StatusServiceUnavailable:
		return Result{Up: false, PingMs: ping, Message: "TGI hazır değil (HTTP 503): model yükleniyor ya da sağlıksız"}
	case code != http.StatusOK:
		return Result{Up: false, PingMs: ping, Message: httpMsg(code)}
	case htmlPage(hb):
		return Result{Up: false, PingMs: ping, Message: htmlPageMsg("TGI")}
	}
	var info struct {
		ModelID string `json:"model_id"`
		Version string `json:"version"`
	}
	icode, body, ierr := get("/info")
	infoOK := ierr == nil && icode == http.StatusOK && json.Unmarshal(body, &info) == nil
	if c.Model != "" {
		switch {
		case ierr != nil:
			return Result{Up: false, PingMs: ping, Message: describeErr(ctx, ierr)}
		case icode != http.StatusOK:
			return Result{Up: false, PingMs: ping, Message: httpMsg(icode)}
		case !infoOK:
			return Result{Up: false, PingMs: ping, Message: "TGI /info yanıtı okunamadı"}
		case !strings.EqualFold(strings.TrimSpace(info.ModelID), c.Model):
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("TGI beklenen modeli sunmuyor: %s (yüklü: %s)", truncate(c.Model, 100), truncate(info.ModelID, 100))}
		}
	}
	if c.Token != "" {
		// 404/405: eski sürüm ya da vekil ucu kapatmış, belirteç sınanamaz
		tcode, _, terr := do(http.MethodPost, "/tokenize", strings.NewReader("{}"))
		switch {
		case terr != nil:
			return Result{Up: false, PingMs: ping, Message: describeErr(ctx, terr)}
		case tcode == http.StatusUnauthorized || tcode == http.StatusForbidden:
			return Result{Up: false, PingMs: ping, Message: httpMsg(tcode)}
		}
	}
	model := truncate(strings.TrimSpace(info.ModelID), 100)
	ver := truncate(strings.TrimSpace(info.Version), 40)
	switch {
	case infoOK && model != "" && ver != "":
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("TGI hazır: %s (sürüm %s)", model, ver)}
	case infoOK && model != "":
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("TGI hazır: %s", model)}
	}
	return Result{Up: true, PingMs: ping, Message: "TGI hazır"}
}

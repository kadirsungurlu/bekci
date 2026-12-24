package check

import (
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

// Frigate NVR. GET /api/stats (iç port 5000 kimliksiz; 8971 kimlikli port 401 verir):
// cameras.<ad>.camera_fps 0 ise kamera görüntü vermiyor (down); detectors.<ad>.inference_speed
// (ms) max_inference_ms üstündeyse down; service.version iletiye. cameras süzgeci verilirse
// yalnız o kameralar denetlenir, yanıtta olmayan süzgeç kamerası down. Yönlendirme izlenmez.
// Kapatılan kamera istatistikte kalır (camera_fps 0 ya da son değerinde donmuş); bu yüzden
// GET /api/config ile cameras.<ad>.enabled okunur: kapalı kamera sayılmaz, süzgeçte adı
// geçiyorsa down. Yapılandırma okunamazsa yalnız istatistiğe bakılır.

type FrigateConfig struct {
	URL            string  `json:"url"`                        // ör. http://10.0.0.5:5000
	Cameras        string  `json:"cameras,omitempty"`          // virgülle ayrılmış kamera adı
	MaxInferenceMs float64 `json:"max_inference_ms,omitempty"` // 0 = kapalı
	IgnoreTLS      bool    `json:"ignore_tls"`
}

type frigateChecker struct{}

func init() { Register("frigate", frigateChecker{}) }

func (frigateChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c FrigateConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "api", "review", "explore", "export", "exports", "live", "settings", "system", "logs",
		"config", "faces", "classification", "replay", "chat", "login")
	if c.URL == "" {
		return nil, invalid("Frigate adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Frigate adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	cams := bsTubes(c.Cameras)
	if len(cams) > 100 {
		return nil, invalid("En çok 100 kamera girilebilir")
	}
	for _, s := range cams {
		if len(s) > 100 || strings.ContainsAny(s, " \t\r\n") {
			return nil, invalid("Frigate kamera adı geçersiz")
		}
	}
	c.Cameras = strings.Join(cams, ",")
	if c.MaxInferenceMs < 0 || c.MaxInferenceMs > 100000 {
		return nil, invalid("En çok çıkarım süresi 0-100000 ms olmalı")
	}
	return encode(c), nil
}

func (frigateChecker) Target(raw json.RawMessage) string {
	var c FrigateConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type frigateStats struct {
	Cameras map[string]struct {
		CameraFPS *float64 `json:"camera_fps"`
	} `json:"cameras"`
	Detectors map[string]struct {
		InferenceSpeed *float64 `json:"inference_speed"`
	} `json:"detectors"`
	Service struct {
		Version string `json:"version"`
	} `json:"service"`
}

// frigateEval /api/stats yanıtını değerlendirir (saf). off: Frigate'te kapatılmış kameralar.
func frigateEval(c FrigateConfig, st frigateStats, off map[string]bool) (bool, string) {
	var down, missing, disabled []string
	skipped := 0
	names := bsTubes(c.Cameras)
	if len(names) == 0 {
		for n := range st.Cameras {
			if off[n] {
				skipped++
				continue
			}
			names = append(names, n)
		}
		sort.Strings(names)
	}
	if len(names) == 0 && skipped == 0 {
		return false, "Frigate kamera bildirmiyor"
	}
	for _, n := range names {
		cam, ok := st.Cameras[n]
		switch {
		case !ok:
			missing = append(missing, n)
		case off[n]:
			disabled = append(disabled, n)
		case cam.CameraFPS == nil || *cam.CameraFPS <= 0:
			down = append(down, n)
		}
	}
	var slow []string
	if c.MaxInferenceMs > 0 {
		dets := make([]string, 0, len(st.Detectors))
		for n := range st.Detectors {
			dets = append(dets, n)
		}
		sort.Strings(dets)
		for _, n := range dets {
			if v := st.Detectors[n].InferenceSpeed; v != nil && *v > c.MaxInferenceMs {
				slow = append(slow, fmt.Sprintf("%s %.1f ms", n, *v))
			}
		}
	}
	ver := strings.TrimSpace(st.Service.Version)
	if len(ver) > 40 {
		ver = ver[:40]
	}
	switch {
	case len(missing) > 0:
		return false, fmt.Sprintf("Frigate yanıtında olmayan kamera: %s", strings.Join(missing, ", "))
	case len(disabled) > 0:
		return false, fmt.Sprintf("Frigate'te kapatılmış kamera: %s", strings.Join(disabled, ", "))
	case len(down) > 0 && len(slow) > 0:
		return false, fmt.Sprintf("Frigate kamera görüntü vermiyor: %s; yavaş dedektör: %s", strings.Join(down, ", "), strings.Join(slow, ", "))
	case len(down) > 0:
		return false, fmt.Sprintf("Frigate kamera görüntü vermiyor: %s", strings.Join(down, ", "))
	case len(slow) > 0:
		return false, fmt.Sprintf("Frigate dedektör yavaş (sınır %.0f ms): %s", c.MaxInferenceMs, strings.Join(slow, ", "))
	case ver != "" && skipped > 0:
		return true, fmt.Sprintf("Frigate %s sağlıklı: %d kamera (%d kapalı), %d dedektör", ver, len(names), skipped, len(st.Detectors))
	case ver != "":
		return true, fmt.Sprintf("Frigate %s sağlıklı: %d kamera, %d dedektör", ver, len(names), len(st.Detectors))
	}
	return true, fmt.Sprintf("Frigate sağlıklı: %d kamera, %d dedektör", len(names), len(st.Detectors))
}

func (frigateChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c FrigateConfig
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
	get := func(path string, limit int64) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, body, err
	}
	start := time.Now()
	code, body, err := get("/api/stats", 512*1024)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fail(fmt.Sprintf("Frigate kimlik istiyor (HTTP %d): kimliksiz iç portu (5000) kullanın", code))
	case code == http.StatusNotFound:
		return fail("Frigate istatistik ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Frigate yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code == http.StatusBadRequest && strings.Contains(string(body), "sent to HTTPS port"):
		return fail("Frigate bu portta yalnız HTTPS dinliyor: kimliksiz iç portu (5000) kullanın")
	case code == http.StatusInternalServerError || code == http.StatusBadGateway || code == http.StatusServiceUnavailable:
		return fail(fmt.Sprintf("Frigate yanıtı HTTP %d: web sunucusu ayakta ama Frigate süreci yanıt vermiyor ya da açılıyor", code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Frigate yanıtı HTTP %d", code))
	}
	var st frigateStats
	if json.Unmarshal(body, &st) != nil || (st.Cameras == nil && st.Detectors == nil) {
		return fail("Frigate istatistik yanıtı okunamadı: adres Frigate değil olabilir")
	}
	off := map[string]bool{}
	if code, body, err := get("/api/config", 16<<20); err == nil && code == http.StatusOK {
		var conf struct {
			Cameras map[string]struct {
				Enabled *bool `json:"enabled"`
			} `json:"cameras"`
		}
		if json.Unmarshal(body, &conf) == nil {
			for n, cam := range conf.Cameras {
				off[n] = cam.Enabled != nil && !*cam.Enabled
			}
		}
	}
	ok, msg := frigateEval(c, st, off)
	return Result{Up: ok, PingMs: ping, Message: msg}
}

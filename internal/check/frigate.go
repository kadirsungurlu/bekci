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
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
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

// frigateEval /api/stats yanıtını değerlendirir (saf).
func frigateEval(c FrigateConfig, st frigateStats) (bool, string) {
	var down, missing []string
	names := bsTubes(c.Cameras)
	if len(names) == 0 {
		for n := range st.Cameras {
			names = append(names, n)
		}
		sort.Strings(names)
	}
	if len(names) == 0 {
		return false, "Frigate kamera bildirmiyor"
	}
	for _, n := range names {
		cam, ok := st.Cameras[n]
		switch {
		case !ok:
			missing = append(missing, n)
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
	case len(down) > 0 && len(slow) > 0:
		return false, fmt.Sprintf("Frigate kamera görüntü vermiyor: %s; yavaş dedektör: %s", strings.Join(down, ", "), strings.Join(slow, ", "))
	case len(down) > 0:
		return false, fmt.Sprintf("Frigate kamera görüntü vermiyor: %s", strings.Join(down, ", "))
	case len(slow) > 0:
		return false, fmt.Sprintf("Frigate dedektör yavaş (sınır %.0f ms): %s", c.MaxInferenceMs, strings.Join(slow, ", "))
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
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/stats", nil)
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
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	code := resp.StatusCode
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fail(fmt.Sprintf("Frigate kimlik istiyor (HTTP %d): kimliksiz iç portu (5000) kullanın", code))
	case code == http.StatusNotFound:
		return fail("Frigate istatistik ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Frigate yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Frigate yanıtı HTTP %d", code))
	}
	var st frigateStats
	if json.Unmarshal(body, &st) != nil || (st.Cameras == nil && st.Detectors == nil) {
		return fail("Frigate istatistik yanıtı okunamadı: adres Frigate değil olabilir")
	}
	ok, msg := frigateEval(c, st)
	return Result{Up: ok, PingMs: ping, Message: msg}
}

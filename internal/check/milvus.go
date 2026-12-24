package check

import (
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

// Milvus vektör veritabanı izleyicisi. Metrik portundaki (varsayılan 9091)
// GET /healthz "Content-Type: application/json" ile istenir; Milvus bu
// başlıkla {"state":"OK","detail":[{"name":"rootcoord","code":1},...]}
// döner, sağlıksızken HTTP 500 ve state "Not all components are healthy, x/y".
// Bileşen kodları commonpb.StateCode: 0 Initializing, 1 Healthy, 2 Abnormal,
// 3 StandBy, 4 Stopping; Healthy ve StandBy sağlıklı sayılır. components
// verilirse yalnız o bileşenlere bakılır ve listede olmayan bileşen down.
// /healthz 404 dönerse proxy REST portu (19530) /api/v1/health denenir.

type MilvusConfig struct {
	URL        string `json:"url"`                  // ör. http://10.0.0.5:9091
	Components string `json:"components,omitempty"` // virgülle ayrılmış
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type milvusChecker struct{}

func init() { Register("milvus", milvusChecker{}) }

func (milvusChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c MilvusConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.URL) == "" {
		return nil, invalid("Milvus adresi gerekli")
	}
	// Tarayıcıdan kopyalanan WebUI adresi (:9091/webui/...) köke iner.
	c.URL = panoKoku(c.URL, "webui")
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Milvus adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	comps := bsTubes(strings.ToLower(c.Components))
	if len(comps) > 30 {
		return nil, invalid("En çok 30 bileşen girilebilir")
	}
	for _, s := range comps {
		if len(s) > 100 || strings.ContainsAny(s, " \t\r\n/") {
			return nil, invalid("Milvus bileşen adı geçersiz")
		}
	}
	c.Components = strings.Join(comps, ",")
	return encode(c), nil
}

func (milvusChecker) Target(raw json.RawMessage) string {
	var c MilvusConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type milvusHealth struct {
	State  string `json:"state"`
	Detail []struct {
		Name string          `json:"name"`
		Code json.RawMessage `json:"code"`
	} `json:"detail"`
}

var milvusCodes = map[string]string{"0": "Initializing", "1": "Healthy", "2": "Abnormal", "3": "StandBy", "4": "Stopping"}

// milvusCode sayı ya da ad olarak gelen durum kodunu adına çevirir.
func milvusCode(raw json.RawMessage) string {
	s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if n, ok := milvusCodes[s]; ok {
		return n
	}
	if s == "" || s == "null" {
		return "?"
	}
	return s
}

// milvusOldCoords Milvus 2.6'da tek mixcoord bileşenine birleşen koordinatörler.
var milvusOldCoords = map[string]bool{"rootcoord": true, "datacoord": true, "querycoord": true, "indexcoord": true}

// milvusWant yanıtta yalnız mixcoord varsa (2.6+) eski koordinatör adlarını
// mixcoord'a çevirir; yoksa 2.5'ten yükselen panelde süzgeçli izleyici hep down olurdu.
func milvusWant(want []string, h milvusHealth) []string {
	seen := map[string]bool{}
	for _, d := range h.Detail {
		seen[strings.ToLower(d.Name)] = true
	}
	if !seen["mixcoord"] {
		return want
	}
	var out []string
	for _, w := range want {
		if milvusOldCoords[w] && !seen[w] {
			w = "mixcoord"
		}
		if !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// milvusVerdict /healthz yanıtını değerlendirir (saf).
func milvusVerdict(c MilvusConfig, h milvusHealth) (bool, string) {
	want := milvusWant(bsTubes(c.Components), h)
	short := func(l []string) string {
		if len(l) > 5 {
			l = append(l[:5:5], fmt.Sprintf("+%d", len(l)-5))
		}
		return strings.Join(l, ", ")
	}
	seen := map[string]bool{}
	var bad []string
	total := 0
	for _, d := range h.Detail {
		name := strings.ToLower(d.Name)
		seen[name] = true
		if len(want) > 0 && !milvusHas(want, name) {
			continue
		}
		total++
		switch st := milvusCode(d.Code); st {
		case "Healthy", "StandBy":
		default:
			bad = append(bad, d.Name+" "+st)
		}
	}
	var missing []string
	for _, w := range want {
		if !seen[w] {
			missing = append(missing, w)
		}
	}
	if len(missing) > 0 {
		return false, "Milvus bileşeni bulunamadı: " + short(missing)
	}
	if len(bad) > 0 {
		return false, fmt.Sprintf("Milvus sağlıksız bileşen %d: %s", len(bad), short(bad))
	}
	if len(want) == 0 && h.State != "" && !strings.EqualFold(h.State, "OK") {
		return false, "Milvus sağlıklı değil: " + h.State
	}
	if total == 0 {
		return true, "Milvus sağlıklı"
	}
	return true, fmt.Sprintf("Milvus sağlıklı: %d bileşen", total)
}

func milvusHas(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func (milvusChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c MilvusConfig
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
	fail := func(msg string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: msg}
	}
	get := func(path string) (int, []byte, *Result) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return 0, nil, &r
		}
		// Milvus JSON ayrıntıyı Accept değil Content-Type başlığına göre verir.
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			r := fail(describeErr(ctx, err))
			return 0, nil, &r
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			r := fail(describeErr(ctx, err))
			return 0, nil, &r
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			r := fail(fmt.Sprintf("Milvus yönlendirdi (HTTP %d): adresi denetleyin", resp.StatusCode))
			return 0, nil, &r
		}
		return resp.StatusCode, b, nil
	}
	code, body, r := get("/healthz")
	if r != nil {
		return *r
	}
	if code == http.StatusNotFound {
		code, body, r = get("/api/v1/health")
		if r != nil {
			return *r
		}
		if code == http.StatusNotFound {
			return fail("Milvus /healthz bulunamadı (HTTP 404): metrik portunu (varsayılan 9091) denetleyin")
		}
	}
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		return fail(fmt.Sprintf("Milvus erişimi reddetti (HTTP %d)", code))
	}
	var h milvusHealth
	jsonErr := json.Unmarshal(body, &h)
	if jsonErr != nil || (h.State == "" && h.Detail == nil) {
		// Düz metin yanıt ("OK" ya da durum cümlesi): ayrıntı yok.
		txt := strings.TrimSpace(string(body))
		if len(txt) > 200 {
			txt = txt[:200]
		}
		if code == http.StatusOK && strings.EqualFold(txt, "OK") {
			if c.Components != "" {
				return fail("Milvus bileşen ayrıntısı vermedi: adresin metrik portu (9091) olduğunu denetleyin")
			}
			return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: "Milvus sağlıklı"}
		}
		if code == http.StatusOK && jsonErr == nil {
			return fail("Milvus beklenmeyen yanıt verdi: durum bilgisi yok")
		}
		if txt == "" {
			return fail(fmt.Sprintf("Milvus yanıtı HTTP %d", code))
		}
		return fail(fmt.Sprintf("Milvus yanıtı HTTP %d: %s", code, txt))
	}
	ok, msg := milvusVerdict(c, h)
	if ok && code != http.StatusOK && c.Components == "" {
		ok, msg = false, fmt.Sprintf("Milvus yanıtı HTTP %d", code)
	}
	if !ok {
		return fail(msg)
	}
	return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: msg}
}

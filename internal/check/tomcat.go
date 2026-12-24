package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Apache Tomcat izleyicisi: Manager uygulamasının durum ucu
// /manager/status?XML=true okunur (manager-status rolü olan kullanıcı,
// Basic kimlik). Bağlayıcı (connector) başına meşgul iş parçacığı oranı
// currentThreadsBusy / maxThreads hesaplanır; max_busy_pct'yi aşan bağlayıcı
// varsa çalışmıyor sayılır. İsteğe bağlı JVM yığın doluluğu
// (total - free) / max sınırı. Manager varsayılan olarak yalnız yerel
// adreslere açıktır (RemoteAddrValve); uzaktan istek 403 alır.

const tomcatStatusPath = "/manager/status?XML=true"

type TomcatConfig struct {
	URL        string `json:"url"`                  // ör. http://10.0.0.5:8080 (yol öneki olabilir)
	Connectors string `json:"connectors,omitempty"` // virgülle ayrılmış bağlayıcı adları
	MaxBusyPct int    `json:"max_busy_pct,omitempty"`
	MaxHeapPct int    `json:"max_heap_pct,omitempty"` // 0 = kapalı
	Username   string `json:"username"`
	Password   string `json:"password,omitempty"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type tomcatChecker struct{}

func init() { Register("tomcat", tomcatChecker{}) }

func (tomcatChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TomcatConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Tomcat adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Tomcat adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Tomcat adresinde sorgu ya da kimlik olmamalı")
	}
	// tarayıcıdan kopyalanan Manager adresleri de kabul edilir
	for _, s := range []string{"/manager/status/all", "/manager/status", "/manager/html", "/manager/text", "/manager"} {
		if strings.HasSuffix(c.URL, s) {
			c.URL = strings.TrimSuffix(c.URL, s)
			break
		}
	}
	list := caddyList(strings.ReplaceAll(c.Connectors, `"`, ""))
	if len(list) > 20 {
		return nil, invalid("En çok 20 bağlayıcı adı girilebilir")
	}
	for _, n := range list {
		if len(n) > 100 || strings.IndexFunc(n, unicode.IsControl) >= 0 {
			return nil, invalid("Geçersiz bağlayıcı adı: %s", n)
		}
	}
	c.Connectors = strings.Join(list, ",")
	if c.MaxBusyPct == 0 {
		c.MaxBusyPct = 90
	}
	if c.MaxBusyPct < 1 || c.MaxBusyPct > 100 {
		return nil, invalid("Meşgul iş parçacığı sınırı 1-100 arasında olmalı")
	}
	if c.MaxHeapPct < 0 || c.MaxHeapPct > 100 {
		return nil, invalid("Yığın doluluğu sınırı 0-100 arasında olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" {
		return nil, invalid("Tomcat kullanıcı adı gerekli (manager-status rolü)")
	}
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	return encode(c), nil
}

func (tomcatChecker) Target(raw json.RawMessage) string {
	var c TomcatConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (tomcatChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TomcatConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+tomcatStatusPath, nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "text/xml")
	req.SetBasicAuth(c.Username, c.Password)
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	return tomcatVerdict(c, resp.StatusCode, body, time.Since(start).Milliseconds())
}

type tomcatStatus struct {
	XMLName xml.Name `xml:"status"`
	JVM     struct {
		Memory *struct {
			Free  int64 `xml:"free,attr"`
			Total int64 `xml:"total,attr"`
			Max   int64 `xml:"max,attr"`
		} `xml:"memory"`
	} `xml:"jvm"`
	Connectors []struct {
		Name       string `xml:"name,attr"`
		ThreadInfo *struct {
			Max  int `xml:"maxThreads,attr"`
			Cur  int `xml:"currentThreadCount,attr"`
			Busy int `xml:"currentThreadsBusy,attr"`
		} `xml:"threadInfo"`
	} `xml:"connector"`
}

// tomcatVerdict yanıtı değerlendirir (saf).
func tomcatVerdict(c TomcatConfig, code int, body []byte, ping int64) Result {
	switch {
	case code == http.StatusUnauthorized:
		return Result{Up: false, PingMs: ping, Message: "Tomcat yetki reddi (HTTP 401): kullanıcı adı, parola ve manager-status rolünü denetleyin"}
	case code == http.StatusForbidden:
		return Result{Up: false, PingMs: ping, Message: "Tomcat erişimi reddetti (HTTP 403): kullanıcıda manager-status rolü yok ya da denetleyen IP manager/META-INF/context.xml RemoteAddrValve izin listesinde değil"}
	case code == http.StatusNotFound:
		return Result{Up: false, PingMs: ping, Message: "Tomcat durum ucu bulunamadı (HTTP 404): Manager uygulaması kurulu değil ya da yol öneki yanlış"}
	case code >= 300 && code < 400:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Tomcat durum ucu yönlendirdi (HTTP %d): adres ya da yol öneki yanlış", code)}
	}
	var st tomcatStatus
	if code != http.StatusOK || xml.Unmarshal(body, &st) != nil || (len(st.Connectors) == 0 && st.JVM.Memory == nil) {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Tomcat durum ucu gibi görünmüyor (HTTP %d)", code)}
	}
	want := map[string]bool{}
	for _, n := range caddyList(c.Connectors) {
		want[n] = true
	}
	seen := map[string]bool{}
	var bad, parts []string
	checked := 0
	for _, cn := range st.Connectors {
		name := strings.Trim(cn.Name, `"`)
		if len(want) > 0 && !want[name] {
			continue
		}
		seen[name] = true
		ti := cn.ThreadInfo
		if ti == nil || ti.Max <= 0 {
			continue
		}
		checked++
		pct := ti.Busy * 100 / ti.Max
		p := fmt.Sprintf("%s %d/%d", name, ti.Busy, ti.Max)
		parts = append(parts, p)
		if pct > c.MaxBusyPct || (c.MaxBusyPct == 100 && ti.Busy >= ti.Max) {
			bad = append(bad, fmt.Sprintf("%s %%%d meşgul (%d/%d)", name, pct, ti.Busy, ti.Max))
		}
	}
	var missing []string
	for n := range want {
		if !seen[n] {
			missing = append(missing, n)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Tomcat bağlayıcısı bulunamadı: %s", strings.Join(missing, ", "))}
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Tomcat iş parçacığı sınırı aşıldı: %s", strings.Join(bad, "; "))}
	}
	heap := -1
	if m := st.JVM.Memory; m != nil && m.Max > 0 {
		heap = int((m.Total - m.Free) * 100 / m.Max)
		if c.MaxHeapPct > 0 && heap > c.MaxHeapPct {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Tomcat JVM yığını %%%d dolu (sınır %%%d)", heap, c.MaxHeapPct)}
		}
	}
	msg := "Tomcat ayakta"
	switch {
	case checked > 0 && heap >= 0:
		msg = fmt.Sprintf("Tomcat sağlıklı: %s (yığın %%%d)", strings.Join(parts, ", "), heap)
	case checked > 0:
		msg = fmt.Sprintf("Tomcat sağlıklı: %s", strings.Join(parts, ", "))
	case heap >= 0:
		msg = fmt.Sprintf("Tomcat ayakta (yığın %%%d)", heap)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}

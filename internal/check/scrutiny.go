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

// Scrutiny (S.M.A.R.T. disk sağlığı web arayüzü, varsayılan 8080). Kimliksiz
// GET /api/summary her disk için {"device":{"device_name","model_name","serial_number",
// "device_status","archived"},"smart":{"temp"}} verir. device_status sıfır değilse
// (1 S.M.A.R.T., 2 Scrutiny eşiği, 3 ikisi) disk başarısızdır; sayısı max_failed'i aşınca
// çalışmıyor. max_temp (0 = kapalı) aşan disk de çalışmıyor sayılır. Arşivlenmiş disk
// sayılmaz. Disk süzgeci: virgülle aygıt adı, seri no ya da WWN, sonda * önek; süzgece uyan
// disk yoksa çalışmıyor. Yönlendirme izlenmez; alt yol (basepath) adreste yazılır.

type ScrutinyConfig struct {
	URL       string `json:"url"` // ör. http://nas:8080
	Devices   string `json:"devices,omitempty"`
	MaxFailed int    `json:"max_failed"`
	MaxTemp   int    `json:"max_temp"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type scrutinyChecker struct{}

func init() { Register("scrutiny", scrutinyChecker{}) }

func (scrutinyChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ScrutinyConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimSuffix(c.URL, "/api/summary")
	c.URL = strings.TrimSuffix(c.URL, "/web")
	c.URL = strings.TrimRight(c.URL, "/")
	if c.URL == "" {
		return nil, invalid("Scrutiny adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Scrutiny adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if c.MaxFailed < 0 || c.MaxFailed > 10000 {
		return nil, invalid("Scrutiny izin verilen başarısız disk sayısı 0-10000 olmalı")
	}
	if c.MaxTemp < 0 || c.MaxTemp > 150 {
		return nil, invalid("Scrutiny sıcaklık sınırı 0-150 °C olmalı")
	}
	var parts []string
	for _, p := range strings.Split(c.Devices, ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 1000 {
		return nil, invalid("Scrutiny disk süzgeci çok uzun")
	}
	c.Devices = strings.Join(parts, ",")
	return encode(c), nil
}

func (scrutinyChecker) Target(raw json.RawMessage) string {
	var c ScrutinyConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (scrutinyChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ScrutinyConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/summary", nil)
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
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	code := resp.StatusCode
	switch {
	case code == http.StatusNotFound:
		return fail("Scrutiny özet ucu bulunamadı (HTTP 404): adresi ve alt yolu (basepath) denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Scrutiny yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Scrutiny yanıtı HTTP %d", code))
	}
	var out struct {
		Success *bool `json:"success"`
		Data    *struct {
			Summary map[string]struct {
				Device struct {
					WWN      string `json:"wwn"`
					Name     string `json:"device_name"`
					Model    string `json:"model_name"`
					Serial   string `json:"serial_number"`
					Status   int    `json:"device_status"`
					Archived bool   `json:"archived"`
				} `json:"device"`
				Smart *struct {
					Temp float64 `json:"temp"`
				} `json:"smart"`
			} `json:"summary"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &out) != nil || out.Data == nil || out.Data.Summary == nil {
		return fail("Scrutiny özet yanıtı okunamadı: adres Scrutiny değil olabilir")
	}
	if out.Success != nil && !*out.Success {
		return fail("Scrutiny özet isteği başarısız döndü")
	}
	var filter []string
	if c.Devices != "" {
		filter = strings.Split(c.Devices, ",")
	}
	clip := func(s string, n int) string {
		s = strings.Join(strings.Fields(s), " ")
		if len(s) > n {
			s = s[:n] + "..."
		}
		return s
	}
	keys := make([]string, 0, len(out.Data.Summary))
	for k := range out.Data.Summary {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	total := 0
	var failed, hot []string
	for _, k := range keys {
		d := out.Data.Summary[k].Device
		if d.Archived {
			continue
		}
		if d.WWN == "" {
			d.WWN = k
		}
		if filter != nil && !netbirdMatch(filter, d.Name) && !netbirdMatch(filter, d.Serial) && !netbirdMatch(filter, d.WWN) {
			continue
		}
		total++
		label := clip(d.Name, 40)
		if label == "" {
			label = clip(d.WWN, 40)
		}
		if d.Model != "" {
			label += " " + clip(d.Model, 40)
		}
		if d.Status != 0 {
			why := "S.M.A.R.T."
			switch d.Status {
			case 2:
				why = "Scrutiny eşiği"
			case 3:
				why = "S.M.A.R.T. + Scrutiny eşiği"
			}
			failed = append(failed, label+" ("+why+")")
		}
		if s := out.Data.Summary[k].Smart; c.MaxTemp > 0 && s != nil && s.Temp > float64(c.MaxTemp) {
			hot = append(hot, fmt.Sprintf("%s (%.0f °C)", label, s.Temp))
		}
	}
	list := func(xs []string) string {
		if len(xs) > 5 {
			return strings.Join(xs[:5], "; ") + fmt.Sprintf(" (+%d)", len(xs)-5)
		}
		return strings.Join(xs, "; ")
	}
	switch {
	case total == 0 && filter != nil:
		return fail("Scrutiny: süzgece uyan disk yok")
	case total == 0:
		return fail("Scrutiny: izlenen disk yok (toplayıcı veri göndermemiş olabilir)")
	case len(failed) > c.MaxFailed:
		return fail(fmt.Sprintf("Scrutiny %d/%d disk başarısız: %s", len(failed), total, list(failed)))
	case len(hot) > 0:
		return fail(fmt.Sprintf("Scrutiny %d disk %d °C üstünde: %s", len(hot), c.MaxTemp, list(hot)))
	case len(failed) > 0:
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Scrutiny %d disk, %d başarısız (sınır %d): %s", total, len(failed), c.MaxFailed, list(failed))}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Scrutiny: %d disk sağlıklı", total)}
}

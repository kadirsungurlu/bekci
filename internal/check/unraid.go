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
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Unraid izleyicisi (7.2+ yerleşik API, GraphQL). API anahtarı x-api-key
// başlığında gönderilir; POST <adres>/graphql ile dizinin durumu ve disk
// listesi (parite, veri, önbellek) okunur. Dizi STARTED değilse down;
// DISK_OK olmayan (boş yuva DISK_NP sayılmaz) disk sayısı max_bad sınırını
// aşarsa down, ilk 5 ad iletide; max_temp > 0 ise sıcaklığı aşan disk down.
// Parite denetimi ve sürüm ayrı sorgularla okunur, alınamazsa yok sayılır
// (iletide). Salt okunur: mutation yok. Yönlendirme izlenmez; anahtar
// iletiye yazılmaz.
type UnraidConfig struct {
	URL       string `json:"url"` // ör. https://tower.local
	APIKey    string `json:"api_key,omitempty"`
	MaxBad    int    `json:"max_bad"`
	MaxTemp   int    `json:"max_temp"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type unraidChecker struct{}

func init() { Register("unraid", unraidChecker{}) }

func (unraidChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c UnraidConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, "/graphql"), "/")
	if c.URL == "" {
		return nil, invalid("Unraid adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Unraid adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if c.APIKey == "" {
		return nil, invalid("Unraid API anahtarı gerekli")
	}
	if len(c.APIKey) > 512 || strings.ContainsAny(c.APIKey, " \t\r\n") {
		return nil, invalid("Unraid API anahtarı geçersiz")
	}
	if c.MaxBad < 0 || c.MaxBad > 1000 {
		return nil, invalid("Unraid disk sınırı 0-1000 olmalı")
	}
	if c.MaxTemp < 0 || c.MaxTemp > 120 {
		return nil, invalid("Unraid sıcaklık sınırı 0-120 olmalı")
	}
	return encode(c), nil
}

func (unraidChecker) Target(raw json.RawMessage) string {
	var c UnraidConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type unraidDisk struct {
	Name   string   `json:"name"`
	Status string   `json:"status"`
	Temp   *float64 `json:"temp"`
}

type unraidArray struct {
	State    string       `json:"state"`
	Parities []unraidDisk `json:"parities"`
	Disks    []unraidDisk `json:"disks"`
	Caches   []unraidDisk `json:"caches"`
}

type unraidParity struct {
	Status   string   `json:"status"`
	Progress *float64 `json:"progress"`
	Errors   *int     `json:"errors"`
}

// unraidVerdict dizi ve disk durumlarını değerlendirir (saf).
func unraidVerdict(c UnraidConfig, a unraidArray) (bool, string) {
	state := strings.ToUpper(strings.TrimSpace(a.State))
	if state != "STARTED" {
		if state == "" {
			state = "?"
		}
		return false, fmt.Sprintf("Unraid dizisi başlatılmamış: %s", truncate(state, 40))
	}
	var bad, hot []string
	n := 0
	for _, group := range [][]unraidDisk{a.Parities, a.Disks, a.Caches} {
		for _, d := range group {
			st := strings.ToUpper(strings.TrimSpace(d.Status))
			if st == "DISK_NP" {
				continue
			}
			n++
			name := truncate(strings.TrimSpace(d.Name), 40)
			if name == "" {
				name = "?"
			}
			if st != "DISK_OK" {
				bad = append(bad, name+" ("+truncate(strings.TrimPrefix(st, "DISK_"), 20)+")")
				continue
			}
			if c.MaxTemp > 0 && d.Temp != nil && *d.Temp > float64(c.MaxTemp) {
				hot = append(hot, fmt.Sprintf("%s %.0f°C", name, *d.Temp))
			}
		}
	}
	if len(bad) > c.MaxBad {
		if len(bad) > 5 {
			return false, fmt.Sprintf("Unraid: %d disk sorunlu: %s ve %d disk daha", len(bad), strings.Join(bad[:5], ", "), len(bad)-5)
		}
		return false, fmt.Sprintf("Unraid: %d disk sorunlu: %s", len(bad), strings.Join(bad, ", "))
	}
	if len(hot) > 0 {
		if len(hot) > 5 {
			return false, fmt.Sprintf("Unraid: %d disk %d°C üstünde: %s ve %d disk daha", len(hot), c.MaxTemp, strings.Join(hot[:5], ", "), len(hot)-5)
		}
		return false, fmt.Sprintf("Unraid: %d disk %d°C üstünde: %s", len(hot), c.MaxTemp, strings.Join(hot, ", "))
	}
	msg := fmt.Sprintf("Unraid dizisi çalışıyor: %d disk", n)
	if len(bad) > 0 {
		msg += "; " + fmt.Sprintf("sorunlu disk %d (sınır %d)", len(bad), c.MaxBad)
	}
	return true, msg
}

// unraidParityText parite denetimi durumunu ileti parçasına çevirir (saf).
func unraidParityText(p unraidParity) string {
	switch strings.ToUpper(strings.TrimSpace(p.Status)) {
	case "RUNNING":
		if p.Progress != nil {
			return fmt.Sprintf("parite denetimi sürüyor %%%.0f", *p.Progress)
		}
		return "parite denetimi sürüyor"
	case "PAUSED":
		return "parite denetimi duraklatıldı"
	case "FAILED":
		return "son parite denetimi başarısız"
	}
	if p.Errors != nil && *p.Errors > 0 {
		return fmt.Sprintf("son parite denetiminde %d hata", *p.Errors)
	}
	return ""
}

func unraidVersionOK(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > 40 || strings.ContainsAny(v, "<>{}\r\n\t ") {
		return ""
	}
	return v
}

func (unraidChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c UnraidConfig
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
	var ping int64
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	// query GraphQL sorgusunu gönderir; data alanını out'a çözer.
	query := func(q string, out any) string {
		body, _ := json.Marshal(map[string]string{"query": q})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/graphql", bytes.NewReader(body))
		if err != nil {
			return "Unraid isteği hazırlanamadı"
		}
		req.Header.Set("x-api-key", c.APIKey)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if ping == 0 {
			ping = time.Since(start).Milliseconds()
		}
		if err != nil {
			return describeErr(ctx, err)
		}
		defer resp.Body.Close()
		rb, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		code := resp.StatusCode
		var gr struct {
			Data   json.RawMessage `json:"data"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		parsed := strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "json") && json.Unmarshal(rb, &gr) == nil
		switch {
		case code == http.StatusUnauthorized, code == http.StatusForbidden:
			return fmt.Sprintf("Unraid API anahtarını reddetti (HTTP %d): Settings > Management Access > API Keys bölümünden anahtarı denetleyin", code)
		case code == http.StatusNotFound:
			return "Unraid API ucu bulunamadı (HTTP 404): Unraid 7.2+ ve adresi denetleyin"
		case code >= 300 && code < 400:
			return fmt.Sprintf("Unraid yönlendirdi (HTTP %d): adresi doğru şema ve bağlantı noktasıyla yazın", code)
		case !parsed:
			if code != http.StatusOK {
				return fmt.Sprintf("Unraid yanıtı HTTP %d", code)
			}
			return "Unraid yanıtı okunamadı: adres Unraid API'si değil olabilir"
		}
		if len(gr.Errors) > 0 {
			m := strings.ToLower(gr.Errors[0].Message)
			if strings.Contains(m, "unauthor") || strings.Contains(m, "forbidden") || strings.Contains(m, "api key") || strings.Contains(m, "permission") {
				return "Unraid API anahtarı yetkisiz: anahtara dizi okuma (ARRAY) izni verin"
			}
			return "Unraid sorgusu hata döndü: " + truncate(strings.TrimSpace(gr.Errors[0].Message), 120)
		}
		if code != http.StatusOK {
			return fmt.Sprintf("Unraid yanıtı HTTP %d", code)
		}
		if len(gr.Data) == 0 || string(gr.Data) == "null" || json.Unmarshal(gr.Data, out) != nil {
			return "Unraid yanıtı okunamadı: adres Unraid API'si değil olabilir"
		}
		return ""
	}
	var data struct {
		Array *unraidArray `json:"array"`
	}
	disk := "{ name status temp }"
	if msg := query("query { array { state parities "+disk+" disks "+disk+" caches "+disk+" } }", &data); msg != "" {
		return fail(msg)
	}
	if data.Array == nil {
		return fail("Unraid yanıtı okunamadı: adres Unraid API'si değil olabilir")
	}
	up, msg := unraidVerdict(c, *data.Array)
	if !up {
		return fail(msg)
	}
	var pd struct {
		Array struct {
			ParityCheckStatus *unraidParity `json:"parityCheckStatus"`
		} `json:"array"`
	}
	if query("query { array { parityCheckStatus { status progress errors } } }", &pd) == "" && pd.Array.ParityCheckStatus != nil {
		if s := unraidParityText(*pd.Array.ParityCheckStatus); s != "" {
			msg += "; " + s
		}
	}
	var vd struct {
		Vars struct {
			Version string `json:"version"`
		} `json:"vars"`
	}
	if query("query { vars { version } }", &vd) == "" {
		if v := unraidVersionOK(vd.Vars.Version); v != "" {
			msg += "; " + fmt.Sprintf("Unraid sürümü %s", v)
		}
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}

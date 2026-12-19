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

// MariaDB MaxScale izleyicisi. REST API'den (varsayılan 8989) GET /v1/servers
// ve /v1/monitors okunur (JSON:API). Running olmayan ya da Down durumundaki
// sunucu sayısı max_down sınırını aşarsa down; bakımdaki (Maintenance) ve
// boşaltılan (Draining/Drained) sunucular bilerek dışarıda sayılmaz. Master
// durumunda sunucu yoksa down (master_optional ile kapatılır). Çalışmayan
// (Stopped) izleme modülü varsa down: sunucu durumları bayatlar.
// Kimlik: Basic (MaxScale varsayılanı admin/mariadb).

type MaxScaleConfig struct {
	URL            string `json:"url"` // ör. http://maxscale:8989
	Username       string `json:"username,omitempty"`
	Password       string `json:"password,omitempty"`
	Servers        string `json:"servers,omitempty"` // virgülle sunucu adları
	MaxDown        int    `json:"max_down,omitempty"`
	MasterOptional bool   `json:"master_optional,omitempty"`
	IgnoreTLS      bool   `json:"ignore_tls"`
}

type maxscaleChecker struct{}

func init() { Register("maxscale", maxscaleChecker{}) }

func (maxscaleChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c MaxScaleConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.Username = strings.TrimSpace(c.Username)
	if c.URL == "" {
		return nil, invalid("MaxScale REST API adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("MaxScale adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("MaxScale adresinde sorgu ya da kimlik olmamalı")
	}
	if c.Username == "" {
		c.Password = ""
	}
	var names []string
	for _, s := range strings.Split(c.Servers, ",") {
		if s = strings.TrimSpace(s); s != "" {
			names = append(names, s)
		}
	}
	if len(names) > 100 {
		return nil, invalid("En çok 100 sunucu adı verilebilir")
	}
	c.Servers = strings.Join(names, ",")
	if c.MaxDown < 0 || c.MaxDown > 1000 {
		return nil, invalid("Kapalı sunucu sınırı 0-1000 arasında olmalı")
	}
	return encode(c), nil
}

func (maxscaleChecker) Target(raw json.RawMessage) string {
	var c MaxScaleConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type maxscaleList struct {
	Data []struct {
		ID         string `json:"id"`
		Attributes struct {
			State  string `json:"state"`
			Module string `json:"module"`
		} `json:"attributes"`
	} `json:"data"`
}

// maxscaleStates durum metnini ("Master, Running") küçük harfli kümeye çevirir.
func maxscaleStates(s string) map[string]bool {
	m := map[string]bool{}
	for _, p := range strings.Split(s, ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			m[p] = true
		}
	}
	return m
}

// maxscaleVerdict sonucu üretir (saf).
func maxscaleVerdict(c MaxScaleConfig, servers, monitors maxscaleList, ping int64) Result {
	var bad []string
	for _, m := range monitors.Data {
		if st := strings.ToLower(strings.TrimSpace(m.Attributes.State)); st != "" && st != "running" {
			bad = append(bad, fmt.Sprintf("izleme modülü %s %s", m.ID, m.Attributes.State))
		}
	}
	want := map[string]bool{}
	if c.Servers != "" {
		for _, n := range strings.Split(c.Servers, ",") {
			want[n] = false
		}
	}
	total, downN, masters, maint := 0, 0, 0, 0
	var downs []string
	for _, s := range servers.Data {
		if len(want) > 0 {
			if _, ok := want[s.ID]; !ok {
				continue
			}
			want[s.ID] = true
		}
		total++
		st := maxscaleStates(s.Attributes.State)
		if st["maintenance"] || st["draining"] || st["drained"] {
			maint++
			continue
		}
		if st["down"] || !st["running"] {
			downN++
			if len(downs) < 5 {
				downs = append(downs, fmt.Sprintf("%s (%s)", s.ID, s.Attributes.State))
			}
			continue
		}
		if st["master"] {
			masters++
		}
	}
	for n, found := range want {
		if !found {
			bad = append(bad, fmt.Sprintf("sunucu bulunamadı: %s", n))
		}
	}
	if total == 0 && len(want) == 0 {
		return Result{Up: false, PingMs: ping, Message: "MaxScale: tanımlı sunucu yok"}
	}
	if downN > c.MaxDown {
		bad = append(bad, fmt.Sprintf("kapalı sunucu %d (en çok %d): %s", downN, c.MaxDown, strings.Join(downs, ", ")))
	}
	if !c.MasterOptional && masters == 0 && total > 0 {
		bad = append(bad, "Master durumunda sunucu yok")
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "MaxScale: " + strings.Join(bad, "; ")}
	}
	msg := fmt.Sprintf("MaxScale sağlıklı: %d sunucu, %d çalışıyor, %d master", total, total-downN-maint, masters)
	if maint > 0 {
		msg += fmt.Sprintf(", %d bakımda", maint)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}

func (maxscaleChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c MaxScaleConfig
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
	get := func(path string, v any) *Result {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return &r
		}
		req.Header.Set("Accept", "application/json")
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return &r
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		ping := time.Since(start).Milliseconds()
		if err != nil {
			return &Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
		}
		switch code := resp.StatusCode; {
		case code == http.StatusNotFound:
			return &Result{Up: false, PingMs: ping, Message: "Yanıt MaxScale REST API gibi görünmüyor (HTTP 404): adres REST API kök adresi olmalı (varsayılan 8989)"}
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("MaxScale kimlik bilgisi reddedildi (HTTP %d)", code)}
		case code >= 300 && code < 400:
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("MaxScale yönlendirdi (HTTP %d): adres yanlış olabilir", code)}
		case code != http.StatusOK:
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("MaxScale yanıtı HTTP %d", code)}
		}
		if err := json.Unmarshal(body, v); err != nil {
			return &Result{Up: false, PingMs: ping, Message: "MaxScale yanıtı okunamadı"}
		}
		return nil
	}
	var servers, monitors maxscaleList
	if r := get("/v1/servers", &servers); r != nil {
		return *r
	}
	if servers.Data == nil {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "MaxScale yanıtı okunamadı"}
	}
	if r := get("/v1/monitors", &monitors); r != nil {
		return *r
	}
	return maxscaleVerdict(c, servers, monitors, time.Since(start).Milliseconds())
}

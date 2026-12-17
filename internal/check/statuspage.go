package check

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Dış hizmet durum sayfası izleyicisi (ÜRÜN-81): Atlassian Statuspage
// uyumlu /api/v2/summary.json okunur (GitHub, Cloudflare, Atlassian, ...;
// Bekci'nin kendi /durum/<slug>/api/v2/summary.json ucu da uyumlu).
// Sayfa göstergesi (none/minor/major/critical) ya da seçilen bileşenin durumu
// eşikle karşılaştırılır: eşik ve üstü çalışmıyor, altı çalışıyor + iletide.

// StatuspageMinInterval en kısa kontrol aralığı (saniye); dış hizmeti yormamak için.
const StatuspageMinInterval = 300

const statuspageMaxBody = 1 << 20

type StatuspageConfig struct {
	URL       string `json:"url"`       // sayfa kökü ya da tam summary.json adresi
	Component string `json:"component"` // isteğe bağlı bileşen adı (büyük/küçük harf duyarsız)
	DownOn    string `json:"down_on"`   // minor | major | critical (varsayılan major)
}

type statuspageChecker struct{}

func init() { Register("statuspage", statuspageChecker{}) }

var spLevels = map[string]int{"none": 0, "maintenance": 0, "minor": 1, "major": 2, "critical": 3}

// Bileşen durumu -> düzey.
var spCompLevels = map[string]int{
	"operational": 0, "under_maintenance": 0,
	"degraded_performance": 1, "partial_outage": 2, "major_outage": 3,
}

// statuspageURL sayfa kökünü summary.json adresine çevirir.
func statuspageURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || len(raw) > 500 {
		return "", invalid("Durum sayfası adresi http:// ya da https:// ile başlayan geçerli bir adres olmalı")
	}
	u.Fragment = ""
	if !strings.HasSuffix(strings.ToLower(u.Path), ".json") {
		u.Path = strings.TrimRight(u.Path, "/") + "/api/v2/summary.json"
	}
	return u.String(), nil
}

func (statuspageChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c StatuspageConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	u, err := statuspageURL(c.URL)
	if err != nil {
		return nil, err
	}
	c.URL = u
	c.Component = strings.TrimSpace(c.Component)
	if len(c.Component) > 200 {
		return nil, invalid("Bileşen adı en çok 200 karakter olabilir")
	}
	if c.DownOn == "" {
		c.DownOn = "major"
	}
	if l, ok := spLevels[c.DownOn]; !ok || l == 0 {
		return nil, invalid("Çalışmıyor eşiği minor, major ya da critical olmalı")
	}
	return json.Marshal(c)
}

func (statuspageChecker) Target(raw json.RawMessage) string {
	var c StatuspageConfig
	_ = json.Unmarshal(raw, &c)
	t := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		t = u.Host
	}
	if c.Component != "" {
		t += " / " + c.Component
	}
	return truncate(t, 120)
}

type spSummary struct {
	Page struct {
		Name string `json:"name"`
	} `json:"page"`
	Status *struct {
		Indicator   string `json:"indicator"`
		Description string `json:"description"`
	} `json:"status"`
	Components []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"components"`
	Incidents []struct {
		Name   string `json:"name"`
		Impact string `json:"impact"`
	} `json:"incidents"`
}

func statuspageFetch(ctx context.Context, target string) (*spSummary, int64, error) {
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			DialContext:         netguard.DialContext,
			TLSHandshakeTimeout: 15 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, -1, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Bekci-Statuspage/1")
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, -1, fmt.Errorf("Durum sayfasına bağlanılamadı: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, statuspageMaxBody+1))
	ms := time.Since(start).Milliseconds()
	if err != nil {
		return nil, ms, fmt.Errorf("Durum sayfası yanıtı okunamadı: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, ms, fmt.Errorf("Durum sayfası HTTP %d döndü", resp.StatusCode)
	}
	if len(body) > statuspageMaxBody {
		return nil, ms, errors.New("Durum sayfası yanıtı 1 MiB sınırını aşıyor")
	}
	var s spSummary
	if err := json.Unmarshal(body, &s); err != nil {
		return nil, ms, fmt.Errorf("Durum sayfası yanıtı JSON değil: %v", err)
	}
	if s.Status == nil && len(s.Components) == 0 {
		return nil, ms, errors.New("Yanıt Statuspage biçiminde değil (status ya da components alanı yok)")
	}
	return &s, ms, nil
}

func (statuspageChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c StatuspageConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Geçersiz ayar: " + err.Error())
	}
	s, ms, err := statuspageFetch(ctx, c.URL)
	if err != nil {
		return Result{Up: false, PingMs: ms, Message: err.Error()}
	}
	return statuspageEval(c, s, ms)
}

func statuspageEval(c StatuspageConfig, s *spSummary, ms int64) Result {
	limit, ok := spLevels[c.DownOn]
	if !ok || limit == 0 {
		limit = 2
	}
	var incs []string
	for _, i := range s.Incidents {
		if n := strings.TrimSpace(i.Name); n != "" {
			incs = append(incs, n)
		}
	}
	extra := ""
	if len(incs) > 0 {
		extra = truncate(strings.Join(incs, "; "), 200)
	}

	if c.Component != "" {
		for _, comp := range s.Components {
			if !strings.EqualFold(strings.TrimSpace(comp.Name), c.Component) {
				continue
			}
			lvl, known := spCompLevels[comp.Status]
			if !known {
				lvl = 1
			}
			switch {
			case lvl >= limit:
				return Result{Up: false, PingMs: ms, Message: fmt.Sprintf("Bileşen %s: %s; olaylar: %s", comp.Name, comp.Status, dashStr(extra))}
			case lvl > 0:
				return Result{Up: true, PingMs: ms, Message: fmt.Sprintf("Bileşen %s: %s (eşiğin altında); olaylar: %s", comp.Name, comp.Status, dashStr(extra))}
			}
			return Result{Up: true, PingMs: ms, Message: fmt.Sprintf("Bileşen %s: %s", comp.Name, comp.Status)}
		}
		return Result{Up: false, PingMs: ms, Message: fmt.Sprintf("Bileşen bulunamadı: %s", c.Component)}
	}

	if s.Status == nil {
		return Result{Up: false, PingMs: ms, Message: "Yanıtta genel durum (status) yok; bir bileşen adı girin"}
	}
	ind := strings.ToLower(strings.TrimSpace(s.Status.Indicator))
	lvl, known := spLevels[ind]
	if !known {
		lvl = 1
	}
	desc := truncate(strings.TrimSpace(s.Status.Description), 200)
	switch {
	case lvl >= limit:
		return Result{Up: false, PingMs: ms, Message: fmt.Sprintf("Durum %s: %s; olaylar: %s", ind, dashStr(desc), dashStr(extra))}
	case lvl > 0:
		return Result{Up: true, PingMs: ms, Message: fmt.Sprintf("Durum %s (eşiğin altında): %s; olaylar: %s", ind, dashStr(desc), dashStr(extra))}
	}
	return Result{Up: true, PingMs: ms, Message: fmt.Sprintf("Durum %s: %s", ind, dashStr(desc))}
}

func dashStr(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

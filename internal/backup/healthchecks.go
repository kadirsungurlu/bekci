package backup

// Healthchecks.io'dan içe aktarma (ÜRÜN-77a): v3 API'sinin GET /api/v3/checks/
// ucu proje API anahtarıyla (salt okunur anahtar yeterli) çağrılır, her denetim
// bu uygulamanın push izleyicisine çevrilir. Kendi kurulumunu çalıştıranlar
// için kök adres değiştirilebilir.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// HealthchecksAPI varsayılan kök adres (testlerde değiştirilebilir).
var HealthchecksAPI = "https://healthchecks.io"

// ErrHealthchecks Healthchecks'in döndürdüğü hata (anahtar geçersiz vb.).
type ErrHealthchecks struct{ Msg string }

func (e *ErrHealthchecks) Error() string { return "Healthchecks hatası: " + e.Msg }

// HCCheck /api/v3/checks/ yanıtındaki denetim (kullanılan alanlar).
type HCCheck struct {
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	Tags     string `json:"tags"` // boşlukla ayrılmış
	Desc     string `json:"desc"`
	Grace    int    `json:"grace"`
	Status   string `json:"status"`
	Timeout  int    `json:"timeout"`  // basit zamanlama
	Schedule string `json:"schedule"` // cron (ya da OnCalendar) zamanlama
	TZ       string `json:"tz"`
}

// HealthchecksBase kullanıcı adresini doğrular; boşsa varsayılan.
func HealthchecksBase(raw string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		return HealthchecksAPI, nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || len(raw) > 300 {
		return "", errors.New("Geçerli bir Healthchecks adresi girin (https://...)")
	}
	return raw, nil
}

// FetchHealthchecks projedeki tüm denetimleri çeker.
func FetchHealthchecks(ctx context.Context, client *http.Client, base, apiKey string) ([]HCCheck, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/v3/checks/", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Api-Key", apiKey)
	req.Header.Set("User-Agent", "Bekci")
	resp, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // adres mesaja girmesin
		}
		return nil, err // arayüz "bağlanılamadı" önekini kendi dilinde ekler
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, fmt.Errorf("Healthchecks yanıtı okunamadı: %v", err)
	}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, &ErrHealthchecks{"API anahtarı geçersiz"}
	default:
		return nil, &ErrHealthchecks{fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}
	var body struct {
		Checks *[]HCCheck `json:"checks"`
	}
	if err := json.Unmarshal(data, &body); err != nil || body.Checks == nil {
		return nil, &ErrHealthchecks{"yanıt çözülemedi"}
	}
	return *body.Checks, nil
}

// FromHealthchecks denetimleri push izleyicilerine çevirir.
func FromHealthchecks(list []HCCheck) *Result {
	res := newResult()
	res.Warnings = append(res.Warnings,
		"Bildirim kanalları (integrations), ping geçmişi ve ping gövdesi filtreleri aktarılmaz; kanalları bu uygulamada ayrıca bağlayın.")
	tags := map[string]bool{}
	for i, c := range list {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			name = strings.TrimSpace(c.Slug)
		}
		if name == "" {
			name = fmt.Sprintf("Healthchecks %d", i+1)
		}
		if r := []rune(name); len(r) > 100 {
			name = string(r[:100])
		}
		desc := strings.TrimSpace(c.Desc)
		if desc == "" {
			desc = "Healthchecks.io'dan aktarıldı"
		}
		if r := []rune(desc); len(r) > 1000 {
			desc = string(r[:1000])
		}
		m := Monitor{
			ID: int64(i + 1), Name: name, Type: "push", Description: desc,
			Active: c.Status != "paused", Notifications: []string{}, Tags: []MonitorTag{},
			Timeout: 30,
		}
		cfg := map[string]any{}
		grace := c.Grace
		if grace > check.PushGraceMax {
			m.Notes = append(m.Notes, fmt.Sprintf("Tolerans %d sn → %d sn", grace, check.PushGraceMax))
			grace = check.PushGraceMax
		}
		if grace > 0 {
			cfg["grace_sec"] = grace
		}
		interval := c.Timeout
		if sch := strings.TrimSpace(c.Schedule); sch != "" {
			tz := strings.TrimSpace(c.TZ)
			if _, err := check.CompileCron(sch, tz); err != nil {
				res.skip("monitor", name, "cron", "Zamanlama bu uygulamada çözülemedi: "+sch)
				continue
			}
			cfg["cron"] = sch
			if tz != "" {
				cfg["tz"] = tz
			}
			if interval <= 0 {
				interval = 86400
			}
		}
		if interval <= 0 {
			interval = 86400
		}
		m.Interval = clamp(interval, store.MinIntervalSec, store.MaxIntervalSec)
		if m.Interval != interval && cfg["cron"] == nil {
			m.Notes = append(m.Notes, fmt.Sprintf("Beklenen aralık %d sn → %d sn", interval, m.Interval))
		}
		m.RetryInterval = m.Interval
		for _, tg := range strings.Fields(c.Tags) {
			if r := []rune(tg); len(r) > 40 {
				tg = string(r[:40])
			}
			if len(m.Tags) >= 20 {
				break
			}
			m.Tags = append(m.Tags, MonitorTag{Name: tg})
			if !tags[tg] {
				tags[tg] = true
				res.Doc.Tags = append(res.Doc.Tags, Tag{Name: tg, Color: DefaultTagColor})
			}
		}
		m.Notes = append(m.Notes, "Yeni push adresi oluşturuldu; işteki Healthchecks ping adresini güncelleyin")
		m.Config, _ = json.Marshal(cfg)
		res.Doc.Monitors = append(res.Doc.Monitors, m)
	}
	if len(res.Doc.Monitors) > 0 {
		res.Warnings = append(res.Warnings,
			"Her denetim için yeni push adresi oluşturuldu; işlerinizdeki hc-ping.com adreslerini yenileriyle değiştirin (/start ve /fail uçları aynı biçimde çalışır).")
	}
	return res
}

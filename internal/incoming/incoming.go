// Package incoming, dış uyarı kaynaklarından (Prometheus Alertmanager v4,
// Grafana birleşik uyarı) gelen webhook gövdelerini ayrıştırır.
// Saf paket: veritabanı, ağ ya da başka iç paket kullanmaz
// (tasarım docs/GELEN-UYARI-TASARIM.md D5, D6, D9).
package incoming

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Kaynak adları.
const (
	SourceAlertmanager = "alertmanager"
	SourceGrafana      = "grafana"
)

// Uyarı durumları.
const (
	StatusFiring   = "firing"
	StatusResolved = "resolved"
)

// Sınırlar (D6, D9).
const (
	MaxAlerts     = 500
	MaxKeys       = 64
	MaxKeyRunes   = 128
	MaxValueRunes = 2048
	MaxMsgRunes   = 1000
	MaxTitleRunes = 300
	MaxURLLen     = 2048
	DefaultTitle  = "Uyarı"
	DefaultSev    = "critical"
)

// Hatalar; uç bunların hepsini 400 olarak döner.
var (
	ErrEmpty         = errors.New("incoming: empty body")
	ErrInvalidJSON   = errors.New("incoming: invalid JSON")
	ErrLegacyGrafana = errors.New("incoming: legacy Grafana alerting is not supported, use Grafana unified alerting (webhook contact point)")
	ErrNoAlerts      = errors.New("incoming: no alerts in payload")
	ErrTooManyAlerts = fmt.Errorf("incoming: more than %d alerts in one request", MaxAlerts)
	ErrBadStatus     = errors.New("incoming: alert status must be firing or resolved")
)

// Alert, tek bir uyarının normalleştirilmiş hâli.
type Alert struct {
	Fingerprint  string
	Status       string // firing | resolved
	Severity     string // küçük harf; yoksa critical
	Title        string
	Message      string
	Labels       map[string]string
	Annotations  map[string]string
	GeneratorURL string
	DashboardURL string
	PanelURL     string
	SilenceURL   string
	StartsAt     time.Time // sıfır = bilinmiyor
	EndsAt       time.Time // sıfır = bilinmiyor
	Truncated    bool      // etiket/açıklama/ileti kırpıldı
}

// Payload, ayrıştırılmış istek.
type Payload struct {
	Source   string
	Status   string
	GroupKey string
	Alerts   []Alert
}

type rawAlert struct {
	Status       string            `json:"status"`
	Labels       map[string]string `json:"labels"`
	Annotations  map[string]string `json:"annotations"`
	StartsAt     string            `json:"startsAt"`
	EndsAt       string            `json:"endsAt"`
	GeneratorURL string            `json:"generatorURL"`
	Fingerprint  string            `json:"fingerprint"`
	DashboardURL string            `json:"dashboardURL"`
	PanelURL     string            `json:"panelURL"`
	SilenceURL   string            `json:"silenceURL"`
}

type rawPayload struct {
	Version     string          `json:"version"`
	GroupKey    string          `json:"groupKey"`
	Status      string          `json:"status"`
	OrgID       json.RawMessage `json:"orgId"`
	State       string          `json:"state"`
	Alerts      []rawAlert      `json:"alerts"`
	EvalMatches json.RawMessage `json:"evalMatches"`
	RuleID      json.RawMessage `json:"ruleId"`
}

// Parse, Alertmanager v4 ya da Grafana birleşik uyarı gövdesini çözer.
func Parse(body []byte) (*Payload, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, ErrEmpty
	}
	var rp rawPayload
	if err := json.Unmarshal(body, &rp); err != nil {
		return nil, ErrInvalidJSON
	}
	// Eski Grafana: evalMatches / ruleId taşır, alerts[] yoktur.
	if (len(rp.EvalMatches) > 0 || len(rp.RuleID) > 0) && len(rp.Alerts) == 0 {
		return nil, ErrLegacyGrafana
	}
	if len(rp.Alerts) == 0 {
		return nil, ErrNoAlerts
	}
	if len(rp.Alerts) > MaxAlerts {
		return nil, ErrTooManyAlerts
	}
	p := &Payload{
		Source:   SourceAlertmanager,
		Status:   strings.ToLower(strings.TrimSpace(rp.Status)),
		GroupKey: clip(rp.GroupKey, MaxValueRunes),
		Alerts:   make([]Alert, 0, len(rp.Alerts)),
	}
	if len(rp.OrgID) > 0 && string(rp.OrgID) != "null" {
		p.Source = SourceGrafana
	}
	for i := range rp.Alerts {
		a, err := normalize(&rp.Alerts[i], p.Status)
		if err != nil {
			return nil, fmt.Errorf("alert %d: %w", i, err)
		}
		p.Alerts = append(p.Alerts, a)
	}
	return p, nil
}

func normalize(r *rawAlert, top string) (Alert, error) {
	st := strings.ToLower(strings.TrimSpace(r.Status))
	if st == "" {
		st = top
	}
	if st != StatusFiring && st != StatusResolved {
		return Alert{}, ErrBadStatus
	}
	a := Alert{Status: st}
	fp := strings.TrimSpace(r.Fingerprint)
	if fp == "" || utf8.RuneCountInString(fp) > MaxKeyRunes {
		fp = Fingerprint(r.Labels)
	}
	a.Fingerprint = fp

	var t1, t2 bool
	a.Labels, t1 = clipMap(r.Labels)
	a.Annotations, t2 = clipMap(r.Annotations)
	a.Truncated = t1 || t2

	a.Severity = strings.ToLower(strings.TrimSpace(a.Labels["severity"]))
	if a.Severity == "" {
		a.Severity = DefaultSev
	}
	a.Severity = clip(a.Severity, 64)

	switch {
	case strings.TrimSpace(a.Annotations["summary"]) != "":
		a.Title = a.Annotations["summary"]
	case strings.TrimSpace(a.Labels["alertname"]) != "":
		a.Title = a.Labels["alertname"]
	default:
		a.Title = DefaultTitle
	}
	a.Title = clip(oneLine(a.Title), MaxTitleRunes)
	msg := strings.TrimSpace(a.Annotations["description"])
	if utf8.RuneCountInString(msg) > MaxMsgRunes {
		msg = clip(msg, MaxMsgRunes)
		a.Truncated = true
	}
	a.Message = msg

	a.GeneratorURL = safeURL(r.GeneratorURL)
	a.DashboardURL = safeURL(r.DashboardURL)
	a.PanelURL = safeURL(r.PanelURL)
	a.SilenceURL = safeURL(r.SilenceURL)
	a.StartsAt = parseTime(r.StartsAt)
	a.EndsAt = parseTime(r.EndsAt)
	return a, nil
}

// Fingerprint, kaynağın parmak izi yoksa etiketlerden kararlı bir kimlik üretir:
// ada göre sıralı strconv.Quote(ad)=strconv.Quote(değer)\n dizisinin (tırnak,
// değerdeki yeni satırın ayraçla karışmasını önler) SHA-256'sının ilk 16 onaltılık hanesi.
func Fingerprint(labels map[string]string) string {
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		h.Write([]byte(strconv.Quote(k) + "=" + strconv.Quote(labels[k]) + "\n"))
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// Data, olay kaydına yazılacak özet (D6).
func (a *Alert) Data(source string) map[string]any {
	d := map[string]any{
		"source":      source,
		"fingerprint": a.Fingerprint,
		"severity":    a.Severity,
		"labels":      a.Labels,
		"annotations": a.Annotations,
	}
	for k, v := range map[string]string{
		"generator_url": a.GeneratorURL,
		"dashboard_url": a.DashboardURL,
		"panel_url":     a.PanelURL,
		"silence_url":   a.SilenceURL,
	} {
		if v != "" {
			d[k] = v
		}
	}
	if !a.StartsAt.IsZero() {
		d["starts_at"] = a.StartsAt.UTC().Format(time.RFC3339)
	}
	if a.Truncated {
		d["truncated"] = true
	}
	return d
}

// ResolvedAt, çözülen uyarının kapanış anı (D7): min(endsAt, şimdi);
// endsAt yoksa ya da başlangıçtan önceyse şimdi.
func (a *Alert) ResolvedAt(now time.Time) time.Time {
	if a.EndsAt.IsZero() || a.EndsAt.After(now) {
		return now
	}
	if !a.StartsAt.IsZero() && a.EndsAt.Before(a.StartsAt) {
		return now
	}
	return a.EndsAt
}

func clipMap(m map[string]string) (map[string]string, bool) {
	out := make(map[string]string, min(len(m), MaxKeys))
	if len(m) == 0 {
		return out, false
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	cut := false
	if len(keys) > MaxKeys {
		keys = keys[:MaxKeys]
		cut = true
	}
	for _, k := range keys {
		v := m[k]
		ck, cv := clip(k, MaxKeyRunes), clip(v, MaxValueRunes)
		if ck != k || cv != v {
			cut = true
		}
		if ck == "" {
			continue
		}
		out[ck] = cv
	}
	return out, cut
}

// clip, geçersiz UTF-8'i düzeltir ve en çok n rune bırakır.
func clip(s string, n int) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "�")
	}
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n])
}

func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

func safeURL(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > MaxURLLen || !utf8.ValidString(s) {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return s
}

func parseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || t.Year() <= 1 {
		return time.Time{}
	}
	return t.UTC()
}

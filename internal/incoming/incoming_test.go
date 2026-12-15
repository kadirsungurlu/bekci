package incoming

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func load(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseAlertmanager(t *testing.T) {
	p, err := Parse(load(t, "alertmanager.json"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != SourceAlertmanager || p.Status != StatusFiring || len(p.Alerts) != 2 {
		t.Fatalf("payload: %+v", p)
	}
	a := p.Alerts[0]
	if a.Fingerprint != "a1b2c3d4e5f60718" || a.Status != StatusFiring || a.Severity != "critical" {
		t.Fatalf("a0: %+v", a)
	}
	if a.Title != "API gecikmesi yüksek" || a.Message != "p95 1.2 sn (eşik 500 ms)" {
		t.Fatalf("metin: %q %q", a.Title, a.Message)
	}
	if !a.StartsAt.Equal(time.Date(2026, 12, 15, 10, 0, 0, 123e6, time.UTC)) || !a.EndsAt.IsZero() {
		t.Fatalf("zaman: %v %v", a.StartsAt, a.EndsAt)
	}
	if a.GeneratorURL == "" {
		t.Fatal("generatorURL düştü")
	}
	b := p.Alerts[1]
	want := Fingerprint(map[string]string{"alertname": "HighLatency", "instance": "web2:9100", "job": "api"})
	if b.Fingerprint != want || len(want) != 16 {
		t.Fatalf("parmak izi geri dönüşü: %q, beklenen %q", b.Fingerprint, want)
	}
	if b.Status != StatusResolved || b.Severity != DefaultSev || b.Title != "HighLatency" {
		t.Fatalf("a1: %+v", b)
	}
	if b.GeneratorURL != "" {
		t.Fatalf("javascript: adresi saklandı: %q", b.GeneratorURL)
	}
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	if got := b.ResolvedAt(now); !got.Equal(time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)) {
		t.Fatalf("ResolvedAt: %v", got)
	}
}

func TestParseGrafana(t *testing.T) {
	p, err := Parse(load(t, "grafana.json"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != SourceGrafana || len(p.Alerts) != 1 {
		t.Fatalf("payload: %+v", p)
	}
	a := p.Alerts[0]
	if a.Severity != "warning" || a.Title != "DiskFull" || a.Message != "/var yüzde 91 dolu" {
		t.Fatalf("a: %+v", a)
	}
	if a.DashboardURL == "" || a.PanelURL == "" || a.SilenceURL == "" {
		t.Fatalf("grafana adresleri: %+v", a)
	}
	if !a.StartsAt.Equal(time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("saat dilimi: %v", a.StartsAt)
	}
	d := a.Data(p.Source)
	if d["source"] != SourceGrafana || d["dashboard_url"] == nil || d["starts_at"] != "2026-12-15T08:00:00Z" {
		t.Fatalf("data: %v", d)
	}
	if _, err := json.Marshal(d); err != nil {
		t.Fatal(err)
	}
}

func TestParseErrors(t *testing.T) {
	many := `{"status":"firing","alerts":[` + strings.TrimSuffix(strings.Repeat(`{"labels":{"a":"b"}},`, MaxAlerts+1), ",") + `]}`
	cases := []struct {
		name string
		body string
		want error
	}{
		{"boş", "  ", ErrEmpty},
		{"bozuk", "{", ErrInvalidJSON},
		{"dizi", "[]", ErrInvalidJSON},
		{"legacy", string(load(t, "grafana_legacy.json")), ErrLegacyGrafana},
		{"uyarısız", `{"version":"4","status":"firing","alerts":[]}`, ErrNoAlerts},
		{"çok", many, ErrTooManyAlerts},
		{"durum", `{"alerts":[{"status":"pending","labels":{"a":"b"}}]}`, ErrBadStatus},
		{"durum yok", `{"alerts":[{"labels":{"a":"b"}}]}`, ErrBadStatus},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse([]byte(c.body))
			if !errors.Is(err, c.want) {
				t.Fatalf("hata %v, beklenen %v", err, c.want)
			}
		})
	}
}

func TestTopLevelStatusFallback(t *testing.T) {
	p, err := Parse([]byte(`{"status":"Resolved","alerts":[{"labels":{"alertname":"X"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if p.Alerts[0].Status != StatusResolved {
		t.Fatalf("durum: %q", p.Alerts[0].Status)
	}
}

func TestTruncation(t *testing.T) {
	labels := map[string]string{"alertname": "Big"}
	for i := 0; i < MaxKeys+10; i++ {
		labels[fmt.Sprintf("k%03d", i)] = "v"
	}
	labels["k000"] = strings.Repeat("ş", MaxValueRunes+5)
	ann := map[string]string{
		"description":                      strings.Repeat("ç", MaxMsgRunes+50),
		"summary":                          "satır1\nsatır2",
		strings.Repeat("a", MaxKeyRunes+3): "x",
	}
	body, _ := json.Marshal(map[string]any{"status": "firing", "alerts": []any{map[string]any{"labels": labels, "annotations": ann, "fingerprint": strings.Repeat("f", MaxKeyRunes+1)}}})
	p, err := Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	a := p.Alerts[0]
	if !a.Truncated || len(a.Labels) != MaxKeys {
		t.Fatalf("kırpma: truncated=%v etiket=%d", a.Truncated, len(a.Labels))
	}
	if utf8.RuneCountInString(a.Labels["k000"]) != MaxValueRunes {
		t.Fatalf("değer uzunluğu %d", utf8.RuneCountInString(a.Labels["k000"]))
	}
	if utf8.RuneCountInString(a.Message) != MaxMsgRunes {
		t.Fatalf("ileti uzunluğu %d", utf8.RuneCountInString(a.Message))
	}
	if a.Title != "satır1 satır2" {
		t.Fatalf("başlık: %q", a.Title)
	}
	if len(a.Fingerprint) != 16 {
		t.Fatalf("uzun parmak izi geri dönüşe düşmeli: %q", a.Fingerprint)
	}
	for k := range a.Annotations {
		if utf8.RuneCountInString(k) > MaxKeyRunes {
			t.Fatalf("anahtar kırpılmadı")
		}
	}
}

func TestFingerprintStable(t *testing.T) {
	a := Fingerprint(map[string]string{"b": "2", "a": "1"})
	b := Fingerprint(map[string]string{"a": "1", "b": "2"})
	if a != b || a == Fingerprint(map[string]string{"a": "1", "b": "3"}) {
		t.Fatal("parmak izi kararsız")
	}
	// "a=1\nb=2\n" ile ayraç karışması olmamalı
	if Fingerprint(map[string]string{"a": "1\nb=2"}) == a {
		t.Fatal("ayraç çakışması")
	}
}

func TestResolvedAt(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	start := now.Add(-time.Hour)
	cases := []struct {
		name string
		a    Alert
		want time.Time
	}{
		{"yok", Alert{StartsAt: start}, now},
		{"gelecek", Alert{StartsAt: start, EndsAt: now.Add(time.Minute)}, now},
		{"önce", Alert{StartsAt: start, EndsAt: start.Add(-time.Minute)}, now},
		{"geçerli", Alert{StartsAt: start, EndsAt: start.Add(time.Minute)}, start.Add(time.Minute)},
	}
	for _, c := range cases {
		if got := c.a.ResolvedAt(now); !got.Equal(c.want) {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestSafeURL(t *testing.T) {
	for in, ok := range map[string]bool{
		"https://g.example/x":  true,
		"http://10.0.0.1:3000": true,
		"javascript:alert(1)":  false,
		"ftp://x/y":            false,
		"https://":             false,
		"/relative":            false,
		"data:text/html,x":     false,
	} {
		if (safeURL(in) != "") != ok {
			t.Errorf("%q: %v", in, !ok)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(`{"status":"firing","alerts":[{"labels":{"a":"b"}}]}`))
	f.Add([]byte(`{"orgId":1,"alerts":[{"status":"resolved","labels":{}}]}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		p, err := Parse(b)
		if err != nil {
			return
		}
		for _, a := range p.Alerts {
			if a.Fingerprint == "" || a.Title == "" || a.Severity == "" || !utf8.ValidString(a.Title) {
				t.Fatalf("geçersiz uyarı: %+v", a)
			}
		}
	})
}

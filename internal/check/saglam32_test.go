package check

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/smtp"
	"strings"
	"testing"
	"time"
)

// /health kimliksizdir: yanlış parola yalnız /version yanıtından anlaşılır.
func TestSaglam32GotenbergKimlik(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			_, _ = w.Write([]byte(`{"status":"up","details":{"chromium":{"status":"up"}}}`))
			return
		}
		if u, p, _ := r.BasicAuth(); u != "api" || p != "p1" {
			w.WriteHeader(401)
			return
		}
		_, _ = w.Write([]byte("8.40.0"))
	}))
	defer srv.Close()
	for _, tc := range []struct {
		user, pass string
		up         bool
		parca      string
	}{{"api", "p1", true, "8.40.0"}, {"api", "x", false, "401"}, {"", "", true, ""}} {
		r := check29(t, "gotenberg", map[string]any{"url": srv.URL + "/health", "username": tc.user, "password": tc.pass})
		if r.Up != tc.up || !strings.Contains(r.Message, tc.parca) {
			t.Errorf("%q/%q: up=%v %q", tc.user, tc.pass, r.Up, r.Message)
		}
	}
}

// Kuyruk işçisi durunca son kayıt hep "waiting" kalır: son bitmiş ölçüm değerlendirilir.
func TestSaglam32SpeedtestBekleyen(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	speedtestNow = func() time.Time { return now }
	defer func() { speedtestNow = time.Now }()
	liste, kod := "", 200
	latest := `{"data":{"status":"waiting","data":[],"download":null,"created_at":"2026-12-24 11:59:00"}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/results/latest":
			_, _ = w.Write([]byte(latest))
		case "/api/v1/results":
			if q := r.URL.Query(); q.Get("filter[status]") != "completed,failed" || q.Get("sort") != "-created_at" {
				t.Errorf("sorgu %q", r.URL.RawQuery)
			}
			w.WriteHeader(kod)
			_, _ = w.Write([]byte(liste))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	bak := func(ad string, up bool, parca string) {
		t.Helper()
		r := check29(t, "speedtest", map[string]any{"url": srv.URL, "token": "t"})
		if r.Up != up || !strings.Contains(r.Message, parca) {
			t.Errorf("%s: up=%v %q, beklenen %v %q", ad, r.Up, r.Message, up, parca)
		}
	}
	iyi := `{"status":"completed","download":11875000,"upload":2500000,"ping":18,"created_at":"%"}`
	liste = `{"data":[` + strings.Replace(iyi, "%", "2026-12-24 11:00:00", 1) + `]}`
	bak("son bitmiş iyi", true, "95.0 Mbps")
	liste = `{"data":[` + strings.Replace(iyi, "%", "2026-12-22 12:00:00", 1) + `]}`
	bak("son bitmiş eski", false, "48 saat önce")
	liste = `{"data":[{"status":"failed","created_at":"2026-12-24 11:00:00"}]}`
	bak("son bitmiş başarısız", false, "başarısız")
	liste = `{"data":[]}`
	bak("bitmiş yok", true, "sürüyor")
	liste, kod = "x", 500
	bak("liste okunamadı", true, "sürüyor")
	// created_at dilimsiz yerel saat (+14), data.timestamp gerçek an: 25 saat önce.
	latest = `{"data":{"status":"completed","download":11875000,"upload":2500000,"ping":18,"created_at":"2026-12-24 01:00:00","data":{"timestamp":"2026-12-23T11:00:00Z"}}}`
	bak("dilimli an", false, "25 saat önce")
}

func TestSaglam32PaperlessLLM(t *testing.T) {
	llm := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"pngx_version":"3.6.3","database":{"status":"OK","migration_status":{"unapplied_migrations":[]}},"tasks":{"redis_status":"OK","celery_status":"OK","index_status":"OK","classifier_status":"OK","sanity_check_status":"OK","llmindex_status":"` + llm + `"}}`))
	}))
	defer srv.Close()
	for _, tc := range []struct {
		durum string
		up    bool
		parca string
	}{{"OK", true, "3.6.3"}, {"DISABLED", true, "3.6.3"}, {"WARNING", true, "llmindex"}, {"ERROR", false, "llmindex"}} {
		llm = tc.durum
		r := check29(t, "paperless", map[string]any{"url": srv.URL + "/dashboard", "token": "t"})
		if r.Up != tc.up || !strings.Contains(r.Message, tc.parca) {
			t.Errorf("%s: up=%v %q", tc.durum, r.Up, r.Message)
		}
	}
}

func TestSaglam32OyunAdresi(t *testing.T) {
	c, _ := Get("gameserver")
	for _, tc := range []struct {
		cfg, host string
		port      int
	}{
		{`{"host":"oyun.ornek.com:25570"}`, "oyun.ornek.com", 25570},
		{`{"host":"oyun.ornek.com:25570","port":1}`, "oyun.ornek.com", 25570},
		{`{"host":"[2001:db8::1]:25570"}`, "2001:db8::1", 25570},
		{`{"host":"2001:db8::1"}`, "2001:db8::1", 25565},
		{`{"host":"10.0.0.1:27016","protocol":"a2s"}`, "10.0.0.1", 27016},
	} {
		n, err := c.Normalize(json.RawMessage(tc.cfg))
		var g struct {
			Host string `json:"host"`
			Port int    `json:"port"`
		}
		if err != nil || json.Unmarshal(n, &g) != nil || g.Host != tc.host || g.Port != tc.port {
			t.Errorf("%s: %s %v", tc.cfg, n, err)
		}
	}
	if _, err := c.Normalize(json.RawMessage(`{"host":"a.b:70000"}`)); err == nil {
		t.Error("geçersiz port kabul edildi")
	}
}

func TestSaglam32MinecraftSRV(t *testing.T) {
	h, p := mcFake(t, `{"version":{"name":"26.4"},"players":{"max":20,"online":3},"description":"SRV sunucusu"}`)
	eski := gsLookupSRV
	defer func() { gsLookupSRV = eski }()
	sorulan := ""
	gsLookupSRV = func(_ context.Context, s, pr, ad string) (string, []*net.SRV, error) {
		sorulan = "_" + s + "._" + pr + "." + ad
		if ad == "yok.ornek.com" {
			return "", nil, errors.New("kayıt yok")
		}
		return "", []*net.SRV{{Target: h + ".", Port: uint16(p)}}, nil
	}
	if r := gsRun(t, map[string]any{"host": "oyun.ornek.com"}); !r.Up || !strings.Contains(r.Message, "SRV sunucusu") {
		t.Errorf("SRV: %+v", r)
	}
	if sorulan != "_minecraft._tcp.oyun.ornek.com" {
		t.Errorf("sorulan %q", sorulan)
	}
	sorulan = ""
	for _, tc := range []struct {
		host string
		port int
	}{{"oyun.ornek.com", 25566}, {"10.0.0.1", 25565}, {"mc", 25565}, {"yok.ornek.com", 25565}} {
		if gh, gp := mcResolve(context.Background(), tc.host, tc.port); gh != tc.host || gp != tc.port {
			t.Errorf("%v -> %s:%d", tc, gh, gp)
		}
	}
	if sorulan != "_minecraft._tcp.yok.ornek.com" {
		t.Errorf("SRV gereksiz soruldu: %q", sorulan)
	}
}

// Exchange ve Microsoft 365 yalnız AUTH LOGIN sunar.
func TestSaglam32MailGirisi(t *testing.T) {
	yeni := func() *mailRTAuth { return &mailRTAuth{user: "ali", pass: "g:i\"z", host: "h"} }
	a := yeni()
	m, ilk, err := a.Start(&smtp.ServerInfo{Name: "h", TLS: true, Auth: []string{"login", "XOAUTH2"}})
	if err != nil || m != "LOGIN" || ilk != nil {
		t.Fatalf("LOGIN: %q %q %v", m, ilk, err)
	}
	for _, want := range []string{"ali", "g:i\"z"} {
		if b, err := a.Next([]byte("?"), true); err != nil || string(b) != want {
			t.Fatalf("adım: %q %v, beklenen %q", b, err, want)
		}
	}
	if _, err := a.Next(nil, false); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Next([]byte("?"), true); err == nil {
		t.Error("üçüncü soru kabul edildi")
	}
	if _, _, err := yeni().Start(&smtp.ServerInfo{Name: "h", Auth: []string{"LOGIN"}}); err == nil {
		t.Error("parola şifresiz bağlantıda gönderilecekti")
	}
	m, ilk, err = yeni().Start(&smtp.ServerInfo{Name: "h", TLS: true, Auth: []string{"LOGIN", "PLAIN"}})
	if err != nil || m != "PLAIN" || base64.StdEncoding.EncodeToString(ilk) != "AGFsaQBnOmkieg==" {
		t.Errorf("PLAIN: %q %q %v", m, ilk, err)
	}
	for from, want := range map[string]string{"a@ornek.com": "ornek.com", "a@sunucu": "bekci"} {
		if got := mailRTHelo(from); got != want {
			t.Errorf("%s: %q", from, got)
		}
	}
}

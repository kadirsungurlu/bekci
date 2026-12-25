package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

// Coolify 4.7.13'te ölçülen durumlar: ulaşılamayan sunucu ve çökme döngüsü
// status alanında running görünür.
func TestCoolifyVerdictSunucuVeCokme(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	app := func(name, st, ek string) string { return `{"name":"` + name + `","status":"` + st + `"` + ek + `}` }
	crash := func(n int, ago time.Duration, limit bool) string {
		return fmt.Sprintf(`,"server_status":true,"restart_count":%d,"restart_limit_reached":%v,"last_restart_type":"crash","last_restart_at":%q`,
			n, limit, now.Add(-ago).Format("2006-01-02T15:04:05.000000Z"))
	}
	for _, tc := range []struct {
		ad, body string
		cfg      CoolifyConfig
		up       bool
		msg, en  string
	}{
		{"ulaşılan", app("web", "running:unknown", `,"server_status":true`), CoolifyConfig{}, true, "Coolify çalışıyor: 1 uygulama", ""},
		{"ulaşılamayan", app("web", "running:unknown", `,"server_status":false`), CoolifyConfig{}, false,
			"Coolify: 1/1 uygulama sağlıksız: web (running:unknown); 1 uygulamanın sunucusuna Coolify ulaşamıyor",
			"Coolify cannot reach the server of 1 applications"},
		{"ulaşılamayan exited muaf değil", app("web", "exited:unhealthy", `,"server_status":false`), CoolifyConfig{IgnoreExited: true}, false, "1 uygulamanın sunucusuna", ""},
		{"durdurulmuş muaf", app("web", "exited", `,"server_status":true`), CoolifyConfig{IgnoreExited: true}, true, "Coolify çalışıyor: 1 uygulama, 0 sağlıksız, 1 durdurulmuş", ""},
		{"çöken", app("web", "running:unknown", crash(3, time.Minute, false)), CoolifyConfig{}, false,
			"Coolify: 1/1 uygulama sağlıksız: web (running:unknown); 1 uygulama çöküp yeniden başlıyor",
			"1 applications are crashing and restarting"},
		{"çöken restarting", app("web", "restarting:unknown", crash(9, time.Minute, false)), CoolifyConfig{}, false, "1 uygulama çöküp", ""},
		{"az çökme", app("web", "running:unknown", crash(2, time.Minute, false)), CoolifyConfig{}, true, "Coolify çalışıyor: 1 uygulama", ""},
		{"eski çökme", app("web", "running:unknown", crash(9, 6*time.Minute, false)), CoolifyConfig{}, true, "Coolify çalışıyor: 1 uygulama", ""},
		{"sınıra dayandı", app("web", "exited", crash(5, 48*time.Hour, true)), CoolifyConfig{IgnoreExited: true}, false, "web (exited)", ""},
		{"sınır içinde", app("web", "running:unknown", crash(5, time.Minute, false)), CoolifyConfig{MaxUnhealthy: 1}, true, "1 sağlıksız, 0 durdurulmuş, 0 başlıyor; 1 uygulama çöküp", ""},
		{"alan null", app("web", "running:healthy", `,"server_status":null,"restart_count":null,"last_restart_at":null,"last_restart_type":null`), CoolifyConfig{}, true, "Coolify çalışıyor: 1 uygulama", ""},
	} {
		up, msg := coolifyVerdict(tc.cfg, 200, "application/json", []byte("["+tc.body+"]"), now)
		if up != tc.up || !strings.Contains(msg, tc.msg) {
			t.Errorf("%s: %v %q", tc.ad, up, msg)
		}
		if e := i18n.Message("en", msg); tc.en != "" && !strings.Contains(e, tc.en) {
			t.Errorf("%s çeviri: %q", tc.ad, e)
		}
	}
}

// Çökme penceresi panelin değil Coolify'ın saatine (Date başlığı) göre ölçülür.
func TestCoolifySaatFarki(t *testing.T) {
	far := time.Now().UTC().Add(-3 * time.Hour)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Date", far.Format(http.TimeFormat))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `[{"name":"web","status":"running:unknown","restart_count":5,"last_restart_type":"crash","last_restart_at":%q}]`, far.Add(-time.Minute).Format(time.RFC3339Nano))
	}))
	defer srv.Close()
	r := coolifyChecker{}.Check(context.Background(), json.RawMessage(`{"url":"`+srv.URL+`","token":"t"}`))
	if r.Up || !strings.Contains(r.Message, "çöküp yeniden başlıyor") {
		t.Fatalf("%+v", r)
	}
}

// Ret nedenleri iki türde aynı ve çevrili.
func TestCoolifyNedenler(t *testing.T) {
	var code int
	var body, loc string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if loc != "" {
			w.Header().Set("Location", loc)
		}
		w.WriteHeader(code)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	for _, tc := range []struct {
		code            int
		body, loc, want string
	}{
		{403, `{"success":false,"message":"API is disabled."}`, "", "API erişimi kapalı"},
		{403, `{"message":"Missing required permissions: read"}`, "", "read yetkisi yok"},
		{403, `{"success":false,"message":"You are not allowed to access the API."}`, "", "IP adresine API izni vermiyor"},
		{429, `{"message":"Too many failed API requests."}`, "", "istek sınırı"},
		{301, ``, "https://c.ornek.com/api", "https:// ile yazın"},
		{400, `Client sent an HTTP request to an HTTPS server.`, "", "https:// ile yazın"},
	} {
		code, body, loc = tc.code, tc.body, tc.loc
		a := coolifyChecker{}.Check(context.Background(), json.RawMessage(`{"url":"`+srv.URL+`","token":"t"}`))
		b := coolifyDeployChecker{}.Check(context.Background(), json.RawMessage(`{"url":"`+srv.URL+`","app":"k0abc123","token":"t"}`))
		for _, r := range []Result{a, b} {
			if r.Up || !strings.Contains(r.Message, tc.want) || i18n.Message("en", r.Message) == r.Message {
				t.Errorf("%d %s: %+v / %q", tc.code, tc.body, r, i18n.Message("en", r.Message))
			}
		}
	}
}

func TestCoolifyPanoAdresi(t *testing.T) {
	for in, want := range map[string]string{
		"https://c.ornek.com/project/a/environment/b/application/c?x=1#d": "https://c.ornek.com",
		"https://c.ornek.com/settings/advanced":                           "https://c.ornek.com",
		"https://c.ornek.com/security/api-tokens":                         "https://c.ornek.com",
		"https://c.ornek.com/api/v1/applications":                         "https://c.ornek.com",
		"https://c.ornek.com/alt/login":                                   "https://c.ornek.com/alt",
	} {
		q, _ := json.Marshal(in)
		n, err := coolifyChecker{}.Normalize(json.RawMessage(`{"url":` + string(q) + `,"token":"t"}`))
		if err != nil {
			t.Fatal(err)
		}
		var a CoolifyConfig
		json.Unmarshal(n, &a)
		n, err = coolifyDeployChecker{}.Normalize(json.RawMessage(`{"url":` + string(q) + `,"app":"k0abc123","token":"t"}`))
		if err != nil {
			t.Fatal(err)
		}
		var b CoolifyDeployConfig
		json.Unmarshal(n, &b)
		if a.URL != want || b.URL != want {
			t.Errorf("%s: %q %q", in, a.URL, b.URL)
		}
	}
}

// İlk sayfayı önizleme dağıtımları doldurursa sonraki sayfaya geçilir; sınır 200 kayıt.
func TestCoolifyDeploySayfalama(t *testing.T) {
	now := time.Now().UTC()
	last, calls := 45, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		skip, _ := strconv.Atoi(r.URL.Query().Get("skip"))
		var out []string
		for i := skip; i < skip+20 && i <= last; i++ {
			pr := 7
			if i == last {
				pr = 0
			}
			out = append(out, fmt.Sprintf(`{"application_name":%q,"status":"failed","pull_request_id":%d,"created_at":%q}`,
				strings.Repeat("ş", 70), pr, now.Add(-time.Duration(i+1)*time.Minute).Format(time.RFC3339)))
		}
		w.Write([]byte(`{"count":46,"deployments":[` + strings.Join(out, ",") + `]}`))
	}))
	defer srv.Close()
	run := func() Result {
		calls = 0
		return coolifyDeployChecker{}.Check(context.Background(), json.RawMessage(`{"url":"`+srv.URL+`","app":"k0abc123","token":"t"}`))
	}
	if r := run(); r.Up || !strings.Contains(r.Message, "başarısız") || calls != 3 || !utf8.ValidString(r.Message) {
		t.Fatalf("üçüncü sayfa: %+v (%d istek)", r, calls)
	}
	last = 5000
	if r := run(); r.Up || !strings.Contains(r.Message, "biten dağıtım yok") || calls != 10 {
		t.Fatalf("sınır: %+v (%d istek)", r, calls)
	}
}

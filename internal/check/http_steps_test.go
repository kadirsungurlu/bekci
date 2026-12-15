package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func stepsNorm(t *testing.T, cfg any) (HTTPStepsConfig, error) {
	t.Helper()
	b, _ := json.Marshal(cfg)
	out, err := httpStepsChecker{}.Normalize(b)
	var c HTTPStepsConfig
	if err == nil {
		json.Unmarshal(out, &c)
	}
	return c, err
}

func stepsRun(t *testing.T, cfg any, timeout time.Duration) Result {
	t.Helper()
	b, _ := json.Marshal(cfg)
	out, err := httpStepsChecker{}.Normalize(b)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return httpStepsChecker{}.Check(ctx, out)
}

// sahte API: /login JSON parola -> belirteç + oturum çerezi, /me belirteç ister,
// /cerez yalnız çerezle, /yavas bekler.
func stepsServer(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			var in struct{ User, Pass string }
			json.NewDecoder(r.Body).Decode(&in)
			if in.Pass != `gi"zli\p` {
				w.WriteHeader(401)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "s123", Path: "/"})
			w.Header().Set("X-Request-Id", "rid-77")
			w.Write([]byte(`{"data":{"token":"tok en/1"},"html":"id=42;"}`))
		case "/me":
			if r.Header.Get("Authorization") != "Bearer tok en/1" || r.URL.Query().Get("q") != "tok en/1" {
				w.WriteHeader(401)
				w.Write([]byte("yetkisiz tok en/1"))
				return
			}
			w.Write([]byte(`{"ok":true}`))
		case "/cerez":
			if c, err := r.Cookie("sid"); err != nil || c.Value != "s123" {
				w.WriteHeader(403)
				return
			}
			io.WriteString(w, "merhaba")
		case "/yavas":
			time.Sleep(2 * time.Second)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestHTTPStepsFlow(t *testing.T) {
	srv := stepsServer(t)
	login := map[string]any{
		"name": "login", "method": "POST", "url": srv.URL + "/login",
		"body": `{"user":"izleme","pass":"{{secret.parola}}"}`,
		"extract": []map[string]string{
			{"var": "token", "from": "json", "path": "data.token"},
			{"var": "rid", "from": "header", "path": "x-request-id"},
			{"var": "kimlik", "from": "regex", "path": `id=([0-9]+)`},
		},
	}
	cfg := map[string]any{
		"secrets": map[string]string{"parola": `gi"zli\p`},
		"steps": []map[string]any{login,
			{"name": "profil", "url": srv.URL + "/me?q={{token}}&id={{kimlik}}", "headers": "Authorization: Bearer {{token}}", "json_path": "ok", "json_expected": "true"},
			{"name": "çerez", "url": srv.URL + "/cerez", "keyword": "merhaba"},
		},
	}
	res := stepsRun(t, cfg, 5*time.Second)
	if !res.Up || !strings.HasPrefix(res.Message, "3 adım, ") {
		t.Fatalf("akış başarılı olmalıydı: %+v", res)
	}
	assertEnglish(t, res.Message)

	// Yanlış parola: ilk adım düşer, ayrıntıda gizli değer yok.
	cfg["secrets"] = map[string]string{"parola": "yanlis-parola"}
	res = stepsRun(t, cfg, 5*time.Second)
	if res.Up || res.Message != "Adım 1/3 'login': HTTP 401 Unauthorized" {
		t.Fatalf("1. adım düşmeliydi: %q", res.Message)
	}
	assertEnglish(t, res.Message)
	if res.Detail == nil || res.Detail.Kind != "http_steps" || len(res.Detail.Steps) != 1 || res.Detail.Steps[0].Code != 401 {
		t.Fatalf("ayrıntı: %+v", res.Detail)
	}

	// 2. adımda 401: yankılanan belirteç gövdede maskelenir, adım özeti 2 satır.
	cfg["secrets"] = map[string]string{"parola": `gi"zli\p`}
	steps := cfg["steps"].([]map[string]any)
	steps[1]["headers"] = "Authorization: Bearer yanlis"
	res = stepsRun(t, cfg, 5*time.Second)
	if res.Up || !strings.HasPrefix(res.Message, "Adım 2/3 'profil': HTTP 401") {
		t.Fatalf("2. adım düşmeliydi: %q", res.Message)
	}
	d := res.Detail
	if len(d.Steps) != 2 || !d.Steps[0].OK || len(d.Steps[0].Vars) != 3 || d.Steps[0].Vars[0].Len != len("tok en/1") {
		t.Fatalf("adım özeti: %+v", d.Steps)
	}
	if blob, _ := json.Marshal(d); strings.Contains(string(blob), "tok en/1") || strings.Contains(string(blob), "tok+en%2F1") {
		t.Fatalf("belirteç ayrıntıda sızdı: %s", blob)
	}
}

func TestHTTPStepsCookieOnly(t *testing.T) {
	srv := stepsServer(t)
	cfg := map[string]any{
		"secrets": map[string]string{"parola": `gi"zli\p`},
		"steps": []map[string]any{
			{"method": "POST", "url": srv.URL + "/login", "body": `{"pass":"{{secret.parola}}"}`},
			{"url": srv.URL + "/cerez"},
		},
	}
	if res := stepsRun(t, cfg, 5*time.Second); !res.Up {
		t.Fatalf("çerezli akış: %+v", res)
	}
	// Her çalıştırma kendi çerez kabı: tek başına /cerez 403.
	cfg["steps"] = []map[string]any{{"url": srv.URL + "/cerez"}}
	if res := stepsRun(t, cfg, 5*time.Second); res.Up {
		t.Fatal("çerez önceki çalıştırmadan taşınmamalı")
	}
}

func TestHTTPStepsMissingVar(t *testing.T) {
	srv := stepsServer(t)
	cfg := map[string]any{
		"secrets": map[string]string{"parola": `gi"zli\p`},
		"steps": []map[string]any{
			{"name": "login", "method": "POST", "url": srv.URL + "/login", "body": `{"pass":"{{secret.parola}}"}`,
				"extract": []map[string]string{{"var": "token", "from": "json", "path": "data.yok"}}},
			{"url": srv.URL + "/me?q={{token}}"},
		},
	}
	res := stepsRun(t, cfg, 5*time.Second)
	if res.Up || res.Message != "Adım 1/2 'login': 'token' değişkeni bulunamadı (data.yok)" {
		t.Fatalf("bulunamayan değişken: %q", res.Message)
	}
	assertEnglish(t, res.Message)
}

func TestHTTPStepsCRLF(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/a" {
			w.Write([]byte(`{"v":"x\r\nX-Evil: 1"}`))
		}
	}))
	defer srv.Close()
	cfg := map[string]any{"steps": []map[string]any{
		{"name": "a", "url": srv.URL + "/a", "extract": []map[string]string{{"var": "v", "from": "json", "path": "v"}}},
		{"name": "b", "url": srv.URL + "/b", "headers": "X-Deger: {{raw:v}}"},
	}}
	res := stepsRun(t, cfg, 5*time.Second)
	if res.Up || res.Message != "Adım 2/2 'b': Başlıkta kullanılan değer satır sonu içeriyor: v" {
		t.Fatalf("CRLF reddedilmeli: %q", res.Message)
	}
	assertEnglish(t, res.Message)
}

func TestHTTPStepsTimeoutMidFlow(t *testing.T) {
	srv := stepsServer(t)
	cfg := map[string]any{"steps": []map[string]any{
		{"name": "çerez yok", "url": srv.URL + "/me", "accepted_codes": []string{"401"}},
		{"name": "yavaş", "url": srv.URL + "/yavas"},
	}}
	res := stepsRun(t, cfg, 500*time.Millisecond)
	if res.Up || res.Message != "Adım 2/2 'yavaş': Zaman aşımı" {
		t.Fatalf("zaman aşımı: %q", res.Message)
	}
}

func TestHTTPStepsNormalize(t *testing.T) {
	step := func(extra map[string]any) map[string]any {
		s := map[string]any{"url": "https://ornek.com/a"}
		for k, v := range extra {
			s[k] = v
		}
		return s
	}
	many := make([]map[string]any, 11)
	for i := range many {
		many[i] = step(nil)
	}
	cases := []struct {
		name string
		cfg  map[string]any
		err  string
	}{
		{"adımsız", map[string]any{"steps": []map[string]any{}}, "En az bir adım"},
		{"11 adım", map[string]any{"steps": many}, "En fazla 10 adım"},
		{"aynı ad", map[string]any{"steps": []map[string]any{step(map[string]any{"name": "a"}), step(map[string]any{"name": "a"})}}, "benzersiz"},
		{"tanımsız değişken", map[string]any{"steps": []map[string]any{step(map[string]any{"headers": "Authorization: Bearer {{token}}"})}}, "önceki adımlarda"},
		{"sonraki adımın değişkeni", map[string]any{"steps": []map[string]any{
			step(map[string]any{"url": "https://ornek.com/{{t}}"}),
			step(map[string]any{"extract": []map[string]string{{"var": "t", "from": "header", "path": "X"}}}),
		}}, "önceki adımlarda"},
		{"tanımsız gizli", map[string]any{"steps": []map[string]any{step(map[string]any{"body": "{{secret.yok}}"})}}, "Gizli değer tanımlı değil"},
		{"bozuk yer tutucu", map[string]any{"steps": []map[string]any{step(map[string]any{"url": "https://ornek.com/{{Buyuk Harf}}"})}}, "Geçersiz yer tutucu"},
		{"şema", map[string]any{"steps": []map[string]any{step(map[string]any{"url": "ftp://ornek.com"})}}, "Adım 1: Geçerli bir http"},
		{"değişken adı", map[string]any{"steps": []map[string]any{step(map[string]any{"extract": []map[string]string{{"var": "Token", "from": "json", "path": "a"}}})}}, "Geçersiz değişken adı"},
		{"kaynak", map[string]any{"steps": []map[string]any{step(map[string]any{"extract": []map[string]string{{"var": "t", "from": "xml", "path": "a"}}})}}, "Geçersiz çekme kaynağı"},
		{"regex", map[string]any{"steps": []map[string]any{step(map[string]any{"extract": []map[string]string{{"var": "t", "from": "regex", "path": "("}}})}}, "Geçersiz düzenli ifade"},
		{"HEAD gövde", map[string]any{"steps": []map[string]any{step(map[string]any{"method": "HEAD", "extract": []map[string]string{{"var": "t", "from": "json", "path": "a"}}})}}, "HEAD"},
		{"gizli adı", map[string]any{"secrets": map[string]string{"A-b": "x"}, "steps": []map[string]any{step(nil)}}, "Geçersiz gizli değer adı"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := stepsNorm(t, tc.cfg)
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Fatalf("beklenen %q, geldi %v", tc.err, err)
			}
			if en := i18n.Error(i18n.EN, err.Error()); trLetters.MatchString(en) {
				t.Errorf("çevrilemedi: %q -> %q", err.Error(), en)
			}
		})
	}

	c, err := stepsNorm(t, map[string]any{"secrets": map[string]string{"p": "x"}, "steps": []map[string]any{
		step(map[string]any{"extract": []map[string]string{{"var": "t", "from": "HEADER", "path": "X-T"}}}),
		step(map[string]any{"url": "https://{{raw:t}}.ornek.com/", "headers": "X-A: {{t}} {{secret.p}}"}),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if c.Steps[0].Name != "Adım 1" || c.Steps[1].Method != "GET" || c.Steps[0].AcceptedCodes[0] != "200-399" ||
		c.Steps[0].Extract[0].From != "header" || *c.MaxRedirects != 10 || !*c.CertExpiry {
		t.Fatalf("varsayılanlar: %+v", c)
	}
	if got := (httpStepsChecker{}).Target(mustJSON(c)); got != "ornek.com (2)" {
		t.Fatalf("hedef: %q", got)
	}
}

func TestStepResolverEscape(t *testing.T) {
	r := stepResolver{vars: map[string]string{"v": `a"b c&d`}}
	if got, _ := r.url("https://x/?q={{v}}&r={{raw:v}}"); got != `https://x/?q=a%22b+c%26d&r=a"b c&d` {
		t.Fatalf("url: %q", got)
	}
	if got, _ := r.body(`{"k":"{{v}}"}`); got != `{"k":"a\"b c`+"\\u0026"+`d"}` {
		t.Fatalf("json gövde: %q", got)
	}
	if got, _ := r.body(`k={{v}}`); got != `k=a"b c&d` {
		t.Fatalf("düz gövde: %q", got)
	}
	if _, err := r.url("{{yok}}"); err == nil {
		t.Fatal("tanımsız değişken hata vermeli")
	}
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

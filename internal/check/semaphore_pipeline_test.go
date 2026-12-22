package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestSemaphorePipelineCheck(t *testing.T) {
	const pid = "0b9e1a2c-3d4e-4f50-8a6b-7c8d9e0f1a2b"
	body := `[]`
	var lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Token tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v1alpha/projects/web":
			w.Write([]byte(`{"metadata":{"id":"` + pid + `","name":"web"}}`))
		case "/api/v1alpha/projects/bozuk":
			w.Write([]byte(`{"metadata":{}}`))
		case "/api/v1alpha/projects/yonlen":
			http.Redirect(w, r, "/login", http.StatusFound)
		case "/api/v1alpha/pipelines":
			lastQuery = r.URL.RawQuery
			if r.URL.Query().Get("project_id") != pid {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Write([]byte(body))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := semaphorePipelineChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return semaphorePipelineChecker{}.Check(context.Background(), raw)
	}
	pl := func(name, state, result, reason, br string, age time.Duration) string {
		done := fmt.Sprintf(`{"seconds":%d,"nanos":0}`, time.Now().Add(-age).Unix())
		if state != "DONE" {
			done = `{"seconds":0,"nanos":0}`
		}
		return fmt.Sprintf(`{"name":%q,"state":%q,"result":%q,"result_reason":%q,"branch_name":%q,"yaml_file_name":"semaphore.yml","done_at":%s}`,
			name, state, result, reason, br, done)
	}
	list := func(ps ...string) string { return "[" + strings.Join(ps, ",") + "]" }
	base := `{"url":"` + srv.URL + `","project":"web","token":"tok"`

	body = list(pl("CI", "RUNNING", "", "", "main", 0), pl("CI", "DONE", "PASSED", "", "main", 2*time.Hour))
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, `"CI" sonuç passed`) {
		t.Fatalf("başarılı: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != `Semaphore: web "CI" result passed, 2 h ago` {
		t.Fatalf("EN: %q", en)
	}
	if strings.Contains(lastQuery, "branch_name=") {
		t.Fatalf("sorgu: %s", lastQuery)
	}

	// Proje kimliği doğrudan; sondaki /api/v1alpha atılır.
	if r = run(`{"url":"` + srv.URL + `/api/v1alpha/","project":"` + pid + `","token":"Token tok"}`); !r.Up {
		t.Fatalf("kimlik: %+v", r)
	}

	// Başarısız + neden.
	body = list(pl("CI", "DONE", "FAILED", "TEST", "main", 30*time.Minute), pl("CI", "DONE", "PASSED", "", "main", time.Hour))
	r = run(base + `}`)
	if r.Up || !strings.Contains(r.Message, `"CI" başarısız: failed (test)`) {
		t.Fatalf("başarısız: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != `Semaphore: web "CI" failed: failed (test), 30 min ago` {
		t.Fatalf("EN başarısız: %q", en)
	}

	// Çekme isteği ve başka dal geçilir; dal sorguya girer.
	body = list(pl("CI", "DONE", "FAILED", "", "pull-request-4", time.Minute), pl("CI", "DONE", "FAILED", "", "dev", time.Minute), pl("Deploy", "DONE", "PASSED", "", "main", time.Hour))
	if r = run(base + `,"branch":"main"}`); !r.Up || !strings.Contains(r.Message, `web (main) "Deploy" sonuç`) {
		t.Fatalf("dal: %+v", r)
	}
	if !strings.Contains(lastQuery, "branch_name=main") {
		t.Fatalf("dal sorgusu: %s", lastQuery)
	}

	// Durdurma: kapalıyken geçilir, açıkken hata; otomatik iptal hep geçilir.
	body = list(pl("CI", "DONE", "CANCELED", "", "main", time.Minute), pl("CI", "DONE", "STOPPED", "USER", "main", time.Minute), pl("Eski", "DONE", "PASSED", "", "main", time.Hour))
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, `"Eski" sonuç`) {
		t.Fatalf("durdurma geçilir: %+v", r)
	}
	if r = run(base + `,"stopped_down":true}`); r.Up || !strings.Contains(r.Message, "başarısız: stopped (user)") {
		t.Fatalf("durdurma hata: %+v", r)
	}

	// Bayat (done_at metin olarak da okunur).
	body = `[{"name":"CI","state":"DONE","result":"PASSED","branch_name":"main","done_at":"` + time.Now().Add(-30*time.Hour).UTC().Format(time.RFC3339) + `"}]`
	if r = run(base + `,"max_age_h":26}`); r.Up || !strings.Contains(r.Message, "en fazla 26 sa") {
		t.Fatalf("bayat: %+v", r)
	}

	// Biten boru hattı yok.
	body = list(pl("CI", "QUEUING", "", "", "main", 0))
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "biten boru hattı yok") {
		t.Fatalf("boş: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Semaphore: no finished pipelines for web" {
		t.Fatalf("EN boş: %q", en)
	}

	for cfg, want := range map[string]string{
		`"project":"web","token":"yanlis"`: "proje erişimini",
		`"project":"yok","token":"tok"`:    "proje bulunamadı",
		`"project":"bozuk","token":"tok"`:  "gibi görünmüyor",
		`"project":"yonlen","token":"tok"`: "yönlendirme",
	} {
		r = run(`{"url":"` + srv.URL + `",` + cfg + `}`)
		if r.Up || !strings.Contains(r.Message, want) {
			t.Fatalf("%s: %+v", cfg, r)
		}
		if en := i18n.Message("en", r.Message); en == r.Message {
			t.Fatalf("EN çeviri yok: %q", en)
		}
	}
	body = `{"message":"x"}`
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "gibi görünmüyor") {
		t.Fatalf("dizi değil: %+v", r)
	}
}

func TestSemaphorePipelineNormalize(t *testing.T) {
	norm := func(cfg string) (SemaphorePipelineConfig, error) {
		var c SemaphorePipelineConfig
		raw, err := semaphorePipelineChecker{}.Normalize(json.RawMessage(cfg))
		if err == nil {
			json.Unmarshal(raw, &c)
		}
		return c, err
	}
	c, err := norm(`{"url":"Ekip","project":"https://ekip.semaphoreci.com/projects/web","token":"x"}`)
	if err != nil || c.URL != "https://ekip.semaphoreci.com" || c.Project != "web" {
		t.Fatalf("kuruluş adı: %+v %v", c, err)
	}
	if c, err = norm(`{"url":"https://ekip.semaphoreci.com/workflows/abc","project":"web","token":"x"}`); err != nil || c.URL != "https://ekip.semaphoreci.com" {
		t.Fatalf("yol atılır: %+v %v", c, err)
	}
	if got := (semaphorePipelineChecker{}).Target(json.RawMessage(`{"url":"https://ekip.semaphoreci.com","project":"web"}`)); got != "ekip.semaphoreci.com/web" {
		t.Fatalf("hedef: %s", got)
	}
	for _, bad := range []string{
		`{"project":"web","token":"x"}`,
		`{"url":"ekip","project":"","token":"x"}`,
		`{"url":"ekip","project":"a/b","token":"x"}`,
		`{"url":"ekip","project":"web"}`,
		`{"url":"ekip","project":"web","token":"a b"}`,
		`{"url":"ftp://x","project":"web","token":"x"}`,
		`{"url":"https://u:p@x","project":"web","token":"x"}`,
		`{"url":"https://x?a=1","project":"web","token":"x"}`,
		`{"url":"ekip","project":"web","token":"x","branch":"a b"}`,
		`{"url":"ekip","project":"web","token":"x","max_age_h":-1}`,
	} {
		if _, err := norm(bad); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
}

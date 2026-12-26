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

func TestSpinnakerPipelineCheck(t *testing.T) {
	body := `[]`
	var query string
	h := func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gate/applications/ozel/pipelines":
			u, p, ok := r.BasicAuth()
			if r.Header.Get("Authorization") != "Bearer tok" && !(ok && u == "ben" && p == "gizli") {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(body))
		case "/gate/applications/web/pipelines":
			query = r.URL.RawQuery
			w.Write([]byte(body))
		case "/gate/applications/html/pipelines":
			w.Write([]byte(`<html></html>`))
		case "/gate/applications/nesne/pipelines":
			w.Write([]byte(`{"a":1}`))
		case "/gate/pipelines/bos1":
			// Gate 2025.4.0: tek yürütme ucunda aşama bağlamı dolu.
			w.Write([]byte(`{"id":"bos1","name":"kanca","status":"TERMINAL","stages":[{"name":"Kanca","status":"TERMINAL","context":{"exception":{"details":{"error":"Unexpected Task Failure","errors":["Host not allowed: ic"]}}}}]}`))
		case "/gate/pipelines/bos2":
			w.Write([]byte(`{"id":"bos2","name":"onkosul","status":"TERMINAL","stages":[{"name":"Check precondition (expression)","status":"TERMINAL","context":{"context":{"failureMessage":"surum tutmadi"},"expressionResult":"false"}}]}`))
		case "/gate/applications/yonlen/pipelines":
			http.Redirect(w, r, "/login", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := spinnakerPipelineChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return spinnakerPipelineChecker{}.Check(context.Background(), raw)
	}
	ex := func(name, status string, age time.Duration, stage string) string {
		ms := time.Now().Add(-age).UnixMilli()
		st := ""
		if stage != "" {
			st = fmt.Sprintf(`{"name":"derle","status":"SUCCEEDED"},{"name":"yayin","status":"TERMINAL","context":{"exception":{"details":{"errors":[%q]}}}}`, stage)
		}
		return fmt.Sprintf(`{"id":"x","name":%q,"status":%q,"buildTime":%d,"startTime":%d,"endTime":%d,"stages":[%s]}`, name, status, ms-120000, ms-60000, ms, st)
	}
	list := func(es ...string) string { return `[` + strings.Join(es, ",") + `]` }
	base := `{"url":"` + srv.URL + `/gate/","application":"web"`

	// Tek boru hattı: başarılı, sıra yanıtta karışık olsa da en yeni sayılır.
	body = list(ex("dagit", "TERMINAL", 5*time.Hour, "eski"), ex("dagit", "SUCCEEDED", time.Hour, ""), ex("diger", "TERMINAL", time.Hour, "x"))
	r := run(base + `,"pipeline":"dagit"}`)
	if !r.Up || !strings.Contains(r.Message, "dagit başarılı") || !strings.Contains(query, "statuses=SUCCEEDED%2CTERMINAL") || !strings.Contains(query, "limit=20") {
		t.Fatalf("başarılı: %+v %q", r, query)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "dagit succeeded") {
		t.Fatalf("EN: %q", en)
	}
	// TERMINAL + aşama hatası ilk satırı.
	body = list(ex("dagit", "TERMINAL", time.Hour, "Kubernetes rollout zaman aşımı\nayrıntı"), ex("dagit", "SUCCEEDED", 3*time.Hour, ""))
	if r = run(base + `,"pipeline":"dagit"}`); r.Up || !strings.Contains(r.Message, "dagit başarısız (yayin: Kubernetes rollout zaman aşımı)") || strings.Contains(r.Message, "ayrıntı") {
		t.Fatalf("başarısız: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "dagit failed (yayin: Kubernetes") {
		t.Fatalf("EN: %q", en)
	}
	// Ayrıntısız TERMINAL.
	body = list(ex("dagit", "TERMINAL", time.Hour, ""))
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "dagit başarısız, ") {
		t.Fatalf("ayrıntısız: %+v", r)
	}
	// İptal: kapalıyken geçilir, açıkken hata; STOPPED aynı.
	body = list(ex("dagit", "CANCELED", time.Hour, ""), ex("dagit", "SUCCEEDED", 3*time.Hour, ""))
	if r = run(base + `}`); !r.Up {
		t.Fatalf("iptal geçilir: %+v", r)
	}
	if r = run(base + `,"canceled_down":true}`); r.Up || !strings.Contains(r.Message, "dagit iptal edildi") {
		t.Fatalf("iptal hata: %+v", r)
	}
	body = list(ex("dagit", "STOPPED", time.Hour, ""))
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "biten yürütme yok") {
		t.Fatalf("yalnız durdurulmuş: %+v", r)
	}
	// Uygulama geneli: birden çok başarısız boru hattı.
	body = list(ex("a", "TERMINAL", time.Hour, ""), ex("b", "FAILED_CONTINUE", time.Hour, ""), ex("c", "SUCCEEDED", time.Hour, ""), ex("a", "SUCCEEDED", 2*time.Hour, ""))
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "2 boru hattı başarısız: a, b") {
		t.Fatalf("çoklu: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "2 pipelines failed: a, b") {
		t.Fatalf("EN: %q", en)
	}
	body = list(ex("a", "SUCCEEDED", time.Hour, ""), ex("c", "SUCCEEDED", 2*time.Hour, ""))
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, "2 boru hattı başarılı") {
		t.Fatalf("hepsi başarılı: %+v", r)
	}
	// Bayat.
	body = list(ex("dagit", "SUCCEEDED", 30*time.Hour, ""))
	if r = run(base + `,"max_age_h":26}`); r.Up || !strings.Contains(r.Message, "en fazla 26 sa") {
		t.Fatalf("bayat: %+v", r)
	}
	if r = run(base + `}`); !r.Up {
		t.Fatalf("yaş kapalı: %+v", r)
	}
	// Boş, adı eşleşmeyen.
	body = `[]`
	if r = run(base + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "no finished executions in application web") {
		t.Fatalf("boş: %+v", r)
	}
	body = list(ex("a", "SUCCEEDED", time.Hour, ""))
	if r = run(base + `,"pipeline":"yok"}`); r.Up || !strings.Contains(r.Message, "yok için biten yürütme yok") {
		t.Fatalf("eşleşmeyen: %+v", r)
	}
	// Kimlik.
	ozel := `{"url":"` + srv.URL + `/gate","application":"ozel"`
	if r = run(ozel + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "enter a username and password") {
		t.Fatalf("kimliksiz: %+v", r)
	}
	if r = run(ozel + `,"token":"yanlis"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "check the credentials") {
		t.Fatalf("yanlış belirteç: %+v", r)
	}
	if r = run(ozel + `,"token":"tok"}`); !r.Up {
		t.Fatalf("Bearer: %+v", r)
	}
	if r = run(ozel + `,"username":"ben","token":"gizli"}`); !r.Up {
		t.Fatalf("Basic: %+v", r)
	}
	g := `{"url":"` + srv.URL + `/gate","application":`
	if r = run(g + `"yok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "application yok or the Gate address not found") {
		t.Fatalf("404: %+v", r)
	}
	for _, app := range []string{"html", "nesne"} {
		if r = run(g + `"` + app + `"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "does not look like") {
			t.Fatalf("%s: %+v", app, r)
		}
	}
	if r = run(g + `"yonlen"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "redirect (HTTP 302)") {
		t.Fatalf("yönlendirme: %+v", r)
	}
	// Gate 2025.4.0 liste ucu (expand=false) aşama bağlamını boş döndürür:
	// hata iletisi tek yürütme ucundan alınır (Webhook istisnası, ön koşul iletisi).
	now := time.Now().UnixMilli()
	body = fmt.Sprintf(`[{"id":"bos1","name":"kanca","status":"TERMINAL","endTime":%d,"stages":[{"name":"Kanca","status":"TERMINAL","context":{}}]}]`, now)
	if r = run(base + `,"pipeline":"kanca"}`); r.Up || !strings.Contains(r.Message, "(Kanca: Host not allowed: ic)") {
		t.Fatalf("ayrıntı ucu: %+v", r)
	}
	body = fmt.Sprintf(`[{"id":"bos2","name":"onkosul","status":"TERMINAL","endTime":%d,"stages":[]}]`, now)
	if r = run(base + `,"pipeline":"onkosul"}`); r.Up || !strings.Contains(r.Message, "(Check precondition (expression): surum tutmadi)") {
		t.Fatalf("ön koşul: %+v", r)
	}
}

func TestSpinnakerPipelineNormalize(t *testing.T) {
	norm := func(s string) (SpinnakerPipelineConfig, error) {
		var c SpinnakerPipelineConfig
		raw, err := spinnakerPipelineChecker{}.Normalize(json.RawMessage(s))
		if err == nil {
			json.Unmarshal(raw, &c)
		}
		return c, err
	}
	c, err := norm(`{"url":"https://spin.ornek.com/gate/","application":"web","pipeline":" Prod Dağıtım "}`)
	if err != nil || c.URL != "https://spin.ornek.com/gate" || c.Pipeline != "Prod Dağıtım" {
		t.Fatalf("temel: %+v %v", c, err)
	}
	c, err = norm(`{"url":"https://spin.ornek.com/#/applications/odeme/executions","application":""}`)
	if err != nil || c.URL != "https://spin.ornek.com" || c.Application != "odeme" {
		t.Fatalf("deck adresi: %+v %v", c, err)
	}
	c, err = norm(`{"url":"https://spin.ornek.com/#/applications/odeme","application":"web"}`)
	if err != nil || c.Application != "web" {
		t.Fatalf("uygulama önceliği: %+v %v", c, err)
	}
	if c, err := norm(`{"url":"https://x","application":"a","username":"ben","token":"parola boşluklu"}`); err != nil || c.Token != "parola boşluklu" {
		t.Fatalf("boşluklu parola: %+v %v", c, err)
	}
	for _, bad := range []string{
		`{"url":"","application":"a"}`, `{"url":"ftp://x","application":"a"}`, `{"url":"https://u:p@x","application":"a"}`,
		`{"url":"https://x?a=1","application":"a"}`, `{"url":"https://x#/baska","application":"a"}`, `{"url":"https://x","application":""}`,
		`{"url":"https://x","application":"a/b"}`, `{"url":"https://x","application":"a","pipeline":"a\nb"}`,
		`{"url":"https://x","application":"a","username":"ben"}`, `{"url":"https://x","application":"a","token":"a b"}`,
		`{"url":"https://x","application":"a","max_age_h":9000}`,
	} {
		if _, err := norm(bad); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}

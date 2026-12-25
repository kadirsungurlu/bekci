package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSupabaseNormalize(t *testing.T) {
	c := supabaseChecker{}
	for _, bad := range []string{`{}`, `{"url":"http://x"}`, `{"url":"ftp://x","anon_key":"k"}`,
		`{"url":"http://u:p@x","anon_key":"k"}`, `{"url":"http://x?a=1","anon_key":"k"}`,
		`{"url":"http://x","anon_key":"a b"}`, `{"url":"http://x","anon_key":"k","components":"auth,db"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:8000/ ","anon_key":" k ","components":"Storage, auth"}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:8000"`) || !strings.Contains(string(out), `"components":"auth,storage"`) || !strings.Contains(string(out), `"anon_key":"k"`) {
		t.Fatalf("%s %v", out, err)
	}
	out, _ = c.Normalize(json.RawMessage(`{"url":"http://x","anon_key":"k","components":"rest,auth,storage"}`))
	if strings.Contains(string(out), "components") {
		t.Fatalf("hepsi seçiliyse boş olmalı: %s", out)
	}
	if got := c.Target(out); got != "x" {
		t.Fatalf("target %q", got)
	}
}

func TestSupabaseCheck(t *testing.T) {
	codes := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("apikey") != "anon" || r.Header.Get("Authorization") != "Bearer anon" {
			w.WriteHeader(401)
			return
		}
		if c := codes[r.URL.Path]; c != 0 {
			w.WriteHeader(c)
			return
		}
		switch r.URL.Path {
		case "/auth/v1/health":
			w.Write([]byte(`{"version":"v2.170.0","name":"GoTrue"}`))
		case "/rest/v1/bekci_denetim_yok":
			w.WriteHeader(404)
			w.Write([]byte(`{"code":"PGRST205"}`))
		case "/storage/v1/bucket":
			w.Write([]byte(`[]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(key, comps string) Result {
		raw, err := supabaseChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","anon_key":"` + key + `","components":"` + comps + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		return supabaseChecker{}.Check(context.Background(), raw)
	}
	if r := run("anon", ""); !r.Up || !strings.Contains(r.Message, "auth sürüm v2.170.0") || !strings.Contains(r.Message, "auth, rest, storage") {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if r := run("yanlis", ""); r.Up || !strings.Contains(r.Message, "anahtarı reddedildi") {
		t.Fatalf("anahtar: %+v", r)
	}
	codes["/rest/v1/bekci_denetim_yok"] = 503
	codes["/storage/v1/bucket"] = 502
	if r := run("anon", ""); r.Up || !strings.Contains(r.Message, "rest (HTTP 503), storage (HTTP 502)") || strings.Contains(r.Message, "auth (") {
		t.Fatalf("düşen bileşen: %+v", r)
	}
	if r := run("anon", "auth"); !r.Up {
		t.Fatalf("yalnız auth: %+v", r)
	}
	codes["/auth/v1/health"] = 404
	if r := run("anon", "auth"); r.Up || !strings.Contains(r.Message, "auth (HTTP 404)") {
		t.Fatalf("404: %+v", r)
	}
}

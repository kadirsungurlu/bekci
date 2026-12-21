package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestEMQXCheck(t *testing.T) {
	nodes := `[{"node":"emqx@10.0.0.1","node_status":"running","version":"5.8.4","connections":120,"live_connections":100},{"node":"emqx@10.0.0.2","node_status":"running","version":"5.8.4","connections":60}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != "anahtar" || p != "gizli" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"code":"BAD_API_KEY_OR_SECRET"}`))
			return
		}
		if r.URL.Path != "/api/v5/nodes" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(nodes))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := emqxChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return emqxChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/api/v5/","api_key":"anahtar","secret_key":"gizli"`
	want := "EMQX çalışıyor: 2/2 düğüm, 160 bağlantı; EMQX sürümü 5.8.4"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("yalın: %+v", r)
	}
	if en := i18n.Message("en", want); en != "EMQX running: 2/2 nodes, 160 connections; EMQX version 5.8.4" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"max_connections":1000}`); !r.Up || !strings.HasPrefix(r.Message, "EMQX çalışıyor: 2/2 düğüm, 160/1000 bağlantı (%16)") {
		t.Fatalf("kapasite: %+v", r)
	}
	full := "EMQX bağlantıları 160/170, kapasitenin %94 kadarı (sınır %90)"
	if r := run(base + `,"max_connections":170}`); r.Up || r.Message != full {
		t.Fatalf("dolu: %+v", r)
	}
	if en := i18n.Message("en", full); en != "EMQX connections 160/170, 94% of capacity (limit 90%)" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"max_connections":170,"max_conn_pct":0}`); !r.Up {
		t.Fatalf("yüzde kapalı: %+v", r)
	}
	nodes = `[{"node":"emqx@a","node_status":"running","version":"5.8.4","live_connections":5},{"node":"emqx@b","node_status":"stopped"}]`
	bad := "EMQX'te 1/2 düğüm çalışmıyor (sınır 0): emqx@b"
	if r := run(base + `}`); r.Up || r.Message != bad {
		t.Fatalf("durmuş: %+v", r)
	}
	if en := i18n.Message("en", bad); en != "1/2 EMQX nodes are not running (limit 0): emqx@b" {
		t.Fatalf("çeviri: %q", en)
	}
	ok := "EMQX çalışıyor: 1/2 düğüm, 5 bağlantı; EMQX sürümü 5.8.4; Çalışmayan düğümler sınır içinde: emqx@b"
	if r := run(base + `,"max_stopped":1}`); !r.Up || r.Message != ok {
		t.Fatalf("sınır içinde: %+v", r)
	}
	if en := i18n.Message("en", ok); en != "EMQX running: 1/2 nodes, 5 connections; EMQX version 5.8.4; Stopped nodes within the limit: emqx@b" {
		t.Fatalf("çeviri: %q", en)
	}
	nodes = `[]`
	if r := run(base + `}`); r.Up || r.Message != "EMQX düğüm listesi boş" {
		t.Fatalf("boş: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","api_key":"anahtar","secret_key":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("401: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/x","api_key":"anahtar","secret_key":"gizli"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("404: %+v", r)
	}
}

func TestEMQXNormalize(t *testing.T) {
	for _, cfg := range []string{
		`{"url":"","api_key":"a","secret_key":"b"}`,
		`{"url":"ftp://a","api_key":"a","secret_key":"b"}`,
		`{"url":"https://u:p@a","api_key":"a","secret_key":"b"}`,
		`{"url":"https://a?x=1","api_key":"a","secret_key":"b"}`,
		`{"url":"https://a","api_key":"","secret_key":"b"}`,
		`{"url":"https://a","api_key":"a","secret_key":""}`,
		`{"url":"https://a","api_key":"a:b","secret_key":"b"}`,
		`{"url":"https://a","api_key":"a","secret_key":"b","max_stopped":-1}`,
		`{"url":"https://a","api_key":"a","secret_key":"b","max_conn_pct":101}`,
		`{"url":"https://a","api_key":"a","secret_key":"b","max_connections":-5}`,
	} {
		if _, err := (emqxChecker{}).Normalize(json.RawMessage(cfg)); err == nil {
			t.Errorf("kabul edilmemeli: %s", cfg)
		}
	}
}

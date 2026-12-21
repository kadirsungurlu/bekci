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

func TestSynapseCheck(t *testing.T) {
	health := "OK"
	pages := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.Write([]byte(health))
		case "/_matrix/federation/v1/version":
			w.Write([]byte(`{"server":{"name":"Synapse","version":"1.120.0"}}`))
		case "/_synapse/admin/v1/federation/destinations":
			if r.Header.Get("Authorization") != "Bearer syt_yonetici" {
				w.WriteHeader(403)
				w.Write([]byte(`{"errcode":"M_FORBIDDEN"}`))
				return
			}
			pages++
			if r.URL.Query().Get("from") == "0" {
				w.Write([]byte(`{"destinations":[{"destination":"a.org","failure_ts":null},{"destination":"b.org","failure_ts":1700000000000}],"total":3,"next_token":"2"}`))
				return
			}
			w.Write([]byte(`{"destinations":[{"destination":"c.org","failure_ts":1700000000001}],"total":3}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		t.Helper()
		raw, err := synapseChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return synapseChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	if r := run(base + `}`); !r.Up || r.Message != "Synapse sağlıklı (Synapse 1.120.0)" {
		t.Fatalf("kimliksiz: %+v", r)
	}
	tok := base + `,"admin_token":"syt_yonetici"`
	r := run(tok + `}`)
	if !r.Up || r.Message != "Synapse çalışıyor, federasyonda 2 hatalı sunucu: b.org, c.org (Synapse 1.120.0)" || pages != 2 {
		t.Fatalf("sınırsız: %+v sayfa %d", r, pages)
	}
	if en := i18n.Message("en", r.Message); en != "Synapse is running, 2 failing servers in federation: b.org, c.org (Synapse 1.120.0)" {
		t.Fatalf("en: %q", en)
	}
	down := run(tok + `,"max_failing":1}`)
	if down.Up || down.Message != "Synapse: federasyonda 2 hatalı sunucu (sınır 1): b.org, c.org (Synapse 1.120.0)" {
		t.Fatalf("sınır: %+v", down)
	}
	if en := i18n.Message("en", down.Message); en != "Synapse: 2 failing servers in federation (limit 1): b.org, c.org (Synapse 1.120.0)" {
		t.Fatalf("en down: %q", en)
	}
	if r := run(tok + `,"max_failing":2}`); !r.Up || !strings.HasPrefix(r.Message, "Synapse çalışıyor, federasyonda 2 hatalı sunucu (sınır 2)") {
		t.Fatalf("sınırda: %+v", r)
	}
	if r := run(base + `,"admin_token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 403") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("yetki: %+v", r)
	}
	health = "<html>"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "OK değil") {
		t.Fatalf("sağlık: %+v", r)
	}
}

func TestSynapseEvalClean(t *testing.T) {
	up, msg := synapseEval(SynapseConfig{MaxFailing: 1}, "", true, []synapseDest{{Destination: "a.org"}})
	if !up || msg != "Synapse çalışıyor, federasyonda hatalı sunucu yok" {
		t.Fatalf("%v %q", up, msg)
	}
	if en := i18n.Message("en", msg); en != "Synapse is running, no failing servers in federation" {
		t.Fatalf("en: %q", en)
	}
}

func TestSynapseNormalize(t *testing.T) {
	for _, cfg := range []string{
		`{"url":""}`,
		`{"url":"ftp://x"}`,
		`{"url":"http://u:p@x"}`,
		`{"url":"http://x","max_failing":1}`,
		`{"url":"http://x","admin_token":"a b"}`,
		`{"url":"http://x","admin_token":"t","max_failing":-1}`,
	} {
		if _, err := (synapseChecker{}).Normalize(json.RawMessage(cfg)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", cfg)
		} else if en := i18n.Message("en", err.Error()); en == err.Error() {
			t.Fatalf("çevirisiz: %q", en)
		}
	}
}

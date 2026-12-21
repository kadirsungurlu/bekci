package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestTransmissionCheck(t *testing.T) {
	torrents := `[{"id":1,"name":"debian.iso","error":0,"errorString":""},{"id":2,"name":"ubuntu.iso","error":3,"errorString":"No data found"},
{"id":3,"name":"arch.iso","error":2,"errorString":"Tracker gave an error"}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/transmission/rpc" || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if u, p, ok := r.BasicAuth(); !ok || u != "admin" || p != "gizli" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Header.Get("X-Transmission-Session-Id") != "oturum1" {
			w.Header().Set("X-Transmission-Session-Id", "oturum1")
			w.WriteHeader(http.StatusConflict)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var req struct {
			Method string `json:"method"`
		}
		json.Unmarshal(b, &req)
		switch req.Method {
		case "session-get":
			w.Write([]byte(`{"result":"success","arguments":{"version":"4.0.6 (38c164933e)"}}`))
		case "torrent-get":
			w.Write([]byte(`{"result":"success","arguments":{"torrents":` + torrents + `}}`))
		default:
			w.Write([]byte(`{"result":"method name not recognized","arguments":{}}`))
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := transmissionChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return transmissionChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `","username":"admin","password":"gizli"`
	want := "Transmission: 2/3 torrent hatalı: arch.iso, ubuntu.iso (Transmission 4.0.6 (38c164933e))"
	if r := run(base + `}`); r.Up || r.Message != want {
		t.Fatalf("hatalı: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Transmission: 2/3 torrents in error: arch.iso, ubuntu.iso (Transmission 4.0.6 (38c164933e))" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"max_errored":2}`); !r.Up || r.Message != "Transmission: 3 torrent, 2 hatalı (sınır 2) (Transmission 4.0.6 (38c164933e))" {
		t.Fatalf("sınır: %+v", r)
	}
	r := run(`{"url":"` + srv.URL + `","username":"admin","password":"yanlisparola"}`)
	if r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "yanlisparola") {
		t.Fatalf("yanlış parola: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/baska"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("yanlış yol: %+v", r)
	}
	if ok, m := transmissionVerdict(TransmissionConfig{}, "", nil); !ok || m != "Transmission: 0 torrent, hatalı yok" {
		t.Fatalf("boş: %v %q", ok, m)
	}
	// Oturum kimliği vermeyen 409 ve JSON olmayan yanıt okunamaz sayılır.
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test") == "" {
			w.WriteHeader(http.StatusConflict)
		}
	}))
	defer bad.Close()
	if r := run(`{"url":"` + bad.URL + `"}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("409 kimliksiz: %+v", r)
	}
}

func TestTransmissionNormalize(t *testing.T) {
	cases := map[string]string{
		"http://nas:9091":                   "http://nas:9091/transmission/rpc",
		"http://nas:9091/transmission/web/": "http://nas:9091/transmission/rpc",
		"https://tr.ornek.com/ozel/rpc":     "https://tr.ornek.com/ozel/rpc",
		"http://nas:9091/transmission/rpc/": "http://nas:9091/transmission/rpc",
	}
	for in, want := range cases {
		raw, err := transmissionChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `","username":" admin "}`))
		if err != nil {
			t.Fatal(err)
		}
		var c TransmissionConfig
		json.Unmarshal(raw, &c)
		if c.URL != want || c.Username != "admin" {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://a:b@x"}`, `{"url":"http://x","password":"p"}`, `{"url":"http://x","max_errored":-1}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","username":"a:b"}`} {
		if _, err := (transmissionChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
}

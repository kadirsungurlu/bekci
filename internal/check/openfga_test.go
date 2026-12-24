package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenFGANormalize(t *testing.T) {
	c := openfgaChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","store_id":"../a"}`, `{"url":"http://x","token":"a\nb"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:8080/ ","store_id":" 01HVMMBCMGZNT3SED4Z17ECXCA "}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:8080"`) || !strings.Contains(string(out), `"store_id":"01HVMMBCMGZNT3SED4Z17ECXCA"`) {
		t.Fatalf("%s %v", out, err)
	}
}

func TestOpenFGACheck(t *testing.T) {
	status := "SERVING"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/healthz":
			if status != "SERVING" {
				w.WriteHeader(503)
			}
			w.Write([]byte(`{"status":"` + status + `"}`))
		case strings.HasPrefix(r.URL.Path, "/stores"):
			if r.Header.Get("Authorization") != "Bearer gizli" {
				w.WriteHeader(401)
				w.Write([]byte(`{"code":"unauthenticated","message":"unauthenticated"}`))
				return
			}
			switch strings.TrimPrefix(r.URL.Path, "/stores/") {
			case "/stores":
				w.Write([]byte(`{"stores":[]}`))
			case "S1":
				w.Write([]byte(`{"id":"S1","name":"uretim"}`))
			case "S2":
				w.Write([]byte(`{"id":"S2","name":"eski","deleted_at":"2026-01-01T00:00:00Z"}`))
			default:
				w.WriteHeader(404)
				w.Write([]byte(`{"code":"store_id_not_found","message":"store not found"}`))
			}
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := openfgaChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return openfgaChecker{}.Check(context.Background(), raw)
	}
	base := `"url":"` + srv.URL + `"`
	cases := []struct {
		cfg, st string
		up      bool
		want    string
	}{
		{`{` + base + `}`, "SERVING", true, "sağlıklı"},
		{`{` + base + `}`, "NOT_SERVING", false, "NOT_SERVING"},
		{`{` + base + `,"token":"yanlis"}`, "SERVING", false, "reddedildi"},
		{`{` + base + `,"token":"gizli"}`, "SERVING", true, "sağlıklı"},
		{`{` + base + `,"store_id":"S1","token":"gizli"}`, "SERVING", true, "uretim"},
		{`{` + base + `,"store_id":"S1","token":"yanlis"}`, "SERVING", false, "reddedildi"},
		{`{` + base + `,"store_id":"S9","token":"gizli"}`, "SERVING", false, "bulunamadı"},
		{`{` + base + `,"store_id":"S2","token":"gizli"}`, "SERVING", false, "silinmiş"},
		{`{"url":"` + srv.URL + `/yok"}`, "SERVING", false, "404"},
	}
	for _, k := range cases {
		status = k.st
		r := run(k.cfg)
		if r.Up != k.up || !strings.Contains(r.Message, k.want) {
			t.Errorf("%s: %+v", k.cfg, r)
		}
	}
}

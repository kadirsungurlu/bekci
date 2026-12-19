package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPortainerCheck(t *testing.T) {
	envs := `[{"Id":1,"Name":"local","Type":1,"Status":1},{"Id":2,"Name":"uzak","Type":2,"Status":1},{"Id":3,"Name":"kenar","Type":4,"Status":1,"Heartbeat":true}]`
	old := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/system/status":
			if old {
				http.NotFound(w, r)
				return
			}
			w.Write([]byte(`{"Version":"2.27.0","InstanceID":"x"}`))
		case "/api/status":
			w.Write([]byte(`{"Version":"2.16.2"}`))
		case "/api/endpoints":
			if r.Header.Get("X-API-Key") != "ptr_iyi" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(envs))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := portainerChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return portainerChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `"`
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "2.27.0") {
		t.Fatalf("anahtarsız: %+v", r)
	}
	if r := run(base + `,"api_key":"ptr_iyi"}`); !r.Up || !strings.Contains(r.Message, "3 ortam") {
		t.Fatalf("ortamlar: %+v", r)
	}
	envs = `[{"Id":1,"Name":"local","Type":1,"Status":1},{"Id":2,"Name":"uzak","Type":2,"Status":2},{"Id":3,"Name":"kenar","Type":4,"Status":1,"Heartbeat":false}]`
	if r := run(base + `,"api_key":"ptr_iyi"}`); r.Up || !strings.Contains(r.Message, "kapalı ortam 2 (en çok 0): uzak, kenar") {
		t.Fatalf("kapalı: %+v", r)
	}
	if r := run(base + `,"api_key":"ptr_iyi","max_down":2}`); !r.Up {
		t.Fatalf("sınır içinde: %+v", r)
	}
	if r := run(base + `,"api_key":"ptr_iyi","environments":"local, 2"}`); r.Up || !strings.Contains(r.Message, "kapalı ortam 1 (en çok 0): uzak") {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"api_key":"ptr_iyi","environments":"local,yok"}`); r.Up || !strings.Contains(r.Message, "ortam bulunamadı: yok") {
		t.Fatalf("bulunamayan: %+v", r)
	}
	if r := run(base + `,"api_key":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("401: %+v", r)
	}
	old = true
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "2.16.2") {
		t.Fatalf("eski sürüm: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/x"}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Fatalf("404: %+v", r)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","max_down":-1}`, `{"url":"http://x","environments":"a"}`} {
		if _, err := (portainerChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", bad)
		}
	}
}

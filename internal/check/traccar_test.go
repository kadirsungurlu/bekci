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

func TestTraccarCheck(t *testing.T) {
	devices := `[{"id":1,"name":"Kamyon 1","uniqueId":"861001","status":"online","disabled":false,"groupId":10},
{"id":2,"name":"Kamyon 2","uniqueId":"861002","status":"offline","disabled":false,"groupId":10},
{"id":3,"name":"Eski","uniqueId":"861003","status":"offline","disabled":true,"groupId":10},
{"id":4,"name":"Servis","uniqueId":"861004","status":"unknown","disabled":false,"groupId":20},
{"id":5,"name":"Kamyon 3","uniqueId":"861005","status":"online","disabled":false,"groupId":10}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/server" {
			w.Write([]byte(`{"id":1,"version":"6.6","registration":true}`))
			return
		}
		u, p, basic := r.BasicAuth()
		if !(basic && u == "a@b.c" && p == "gizli") && r.Header.Get("Authorization") != "Bearer tok1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/devices":
			w.Write([]byte(devices))
		case "/api/groups":
			w.Write([]byte(`[{"id":10,"name":"Filo"},{"id":20,"name":"Servis"}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := traccarChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return traccarChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/api","token":"tok1"`
	want := "Traccar: 2/4 cihaz çevrimiçi değil: Kamyon 2, Servis (Traccar 6.6)"
	if r := run(base + `}`); r.Up || r.Message != want {
		t.Fatalf("tümü: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Traccar: 2/4 devices not online: Kamyon 2, Servis (Traccar 6.6)" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"max_offline":2}`); !r.Up || !strings.Contains(r.Message, "2/4 cihaz çevrimiçi, 2 çevrimdışı") {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","user":"a@b.c","password":"gizli","devices":"Kamyon 1, 861005"}`); !r.Up || r.Message != "Traccar: 2 cihaz çevrimiçi (Traccar 6.6)" {
		t.Fatalf("süzgeç basic: %+v", r)
	}
	if r := run(base + `,"group":"filo","devices":"kamyon*"}`); r.Up || !strings.Contains(r.Message, "1/3") {
		t.Fatalf("grup: %+v", r)
	}
	if r := run(base + `,"group":"Yok"}`); r.Up || r.Message != "Traccar: grup bulunamadı" {
		t.Fatalf("grup yok: %+v", r)
	}
	if r := run(base + `,"devices":"zzz"}`); r.Up || r.Message != "Traccar: süzgeçle eşleşen cihaz yok" {
		t.Fatalf("eşleşme yok: %+v", r)
	}
	r := run(`{"url":"` + srv.URL + `","user":"a@b.c","password":"yanlisparola"}`)
	if r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "yanlisparola") {
		t.Fatalf("yanlış parola: %+v", r)
	}
}

func TestTraccarNormalize(t *testing.T) {
	raw, err := traccarChecker{}.Normalize(json.RawMessage(`{"url":"https://gps.ornek.com/api/devices","token":" t1 ","devices":" a, ,b "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c TraccarConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://gps.ornek.com" || c.Token != "t1" || c.Devices != "a,b" {
		t.Fatalf("%+v", c)
	}
	for _, bad := range []string{`{"url":"","token":"a"}`, `{"url":"http://x"}`, `{"url":"http://x","user":"u"}`, `{"url":"ftp://x","token":"a"}`, `{"url":"http://a:b@x","token":"a"}`, `{"url":"http://x","token":"a","max_offline":-1}`} {
		if _, err := (traccarChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
}

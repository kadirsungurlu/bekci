package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestArangoCheck(t *testing.T) {
	availCode, mode := 200, "default"
	health := `{"Health":{"PRMR-1":{"Role":"DBServer","ShortName":"DBServer0001","Status":"GOOD"},"PRMR-2":{"Role":"DBServer","ShortName":"DBServer0002","Status":"GOOD"},"CRDN-1":{"Role":"Coordinator","ShortName":"Coordinator0001","Status":"GOOD"},"AGNT-1":{"Role":"Agent","Status":"GOOD"}},"error":false,"code":200}`
	healthCode := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := r.Header.Get("Authorization")
		if u, p, ok := r.BasicAuth(); !(ok && u == "root" && p == "pw") && a != "bearer jwt" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/_admin/server/availability":
			w.WriteHeader(availCode)
			w.Write([]byte(`{"mode":"` + mode + `"}`))
		case "/_admin/cluster/health":
			w.WriteHeader(healthCode)
			w.Write([]byte(health))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := arangoChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return arangoChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `","username":"root","password":"pw"`
	if r := run(base + `}`); !r.Up || r.Message != "ArangoDB hizmet veriyor" {
		t.Fatalf("tek sunucu: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"jwt"}`); !r.Up {
		t.Fatalf("jwt: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","username":"root","password":"x"}`); r.Up || !strings.Contains(r.Message, "401") {
		t.Fatalf("kötü parola: %+v", r)
	}
	mode = "readonly"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "salt okunur") {
		t.Fatalf("readonly: %+v", r)
	}
	if r := run(base + `,"readonly_ok":true}`); !r.Up {
		t.Fatalf("readonly_ok: %+v", r)
	}
	mode, availCode = "default", 503
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "503") {
		t.Fatalf("503: %+v", r)
	}
	availCode = 200
	if r := run(base + `,"cluster":true}`); !r.Up || !strings.Contains(r.Message, "4 düğüm (2 DBServer, 1 koordinatör, 1 agent)") {
		t.Fatalf("küme: %+v", r)
	}
	health = strings.Replace(health, `"ShortName":"DBServer0002","Status":"GOOD"`, `"ShortName":"DBServer0002","Status":"FAILED"`, 1)
	if r := run(base + `,"cluster":true}`); r.Up || !strings.Contains(r.Message, "sağlıksız düğüm 1 (en çok 0): DBServer0002 (FAILED)") {
		t.Fatalf("düğüm düştü: %+v", r)
	}
	if r := run(base + `,"cluster":true,"max_bad":1}`); !r.Up || !strings.Contains(r.Message, "1 sağlıksız") {
		t.Fatalf("sınır: %+v", r)
	}
	healthCode = 403
	if r := run(base + `,"cluster":true}`); r.Up || !strings.Contains(r.Message, "koordinatör") {
		t.Fatalf("koordinatör değil: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/x","username":"root","password":"pw"}`); r.Up || !strings.Contains(r.Message, "ArangoDB gibi") {
		t.Fatalf("404: %+v", r)
	}
	for _, bad := range []string{`{}`, `{"url":"ftp://a"}`, `{"url":"http://a?x=1"}`, `{"url":"http://a","cluster":true,"max_bad":-1}`, `{"url":"http://a","token":"t","username":"u"}`} {
		if _, err := (arangoChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edildi: %s", bad)
		}
	}
}

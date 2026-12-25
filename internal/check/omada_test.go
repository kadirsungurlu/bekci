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

func TestOmadaCheck(t *testing.T) {
	devices := ""
	tokenCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/info":
			w.Write([]byte(`{"errorCode":0,"msg":"Success.","result":{"controllerVer":"5.15.20","apiVer":"3","omadacId":"oc123"}}`))
			return
		case r.URL.Path == "/openapi/authorize/token":
			tokenCalls++
			b, _ := io.ReadAll(r.Body)
			if r.Method != http.MethodPost || r.URL.Query().Get("grant_type") != "client_credentials" {
				t.Errorf("token isteği: %s %s", r.Method, r.URL.RawQuery)
			}
			if !strings.Contains(string(b), `"client_secret":"gizli1"`) || !strings.Contains(string(b), `"omadacId":"oc123"`) {
				w.Write([]byte(`{"errorCode":-44106,"msg":"The client id or client secret is invalid."}`))
				return
			}
			w.Write([]byte(`{"errorCode":0,"msg":"Open API Get Access Token successfully.","result":{"accessToken":"AT-x1","tokenType":"bearer","expiresIn":7200}}`))
			return
		}
		if r.Header.Get("Authorization") != "AccessToken=AT-x1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/openapi/v1/oc123/sites":
			w.Write([]byte(`{"errorCode":0,"result":{"totalRows":2,"currentPage":1,"currentSize":2,"data":[{"siteId":"s1","name":"Merkez"},{"siteId":"s2","name":"Depo"}]}}`))
		case "/openapi/v1/oc123/sites/s1/devices":
			w.Write([]byte(`{"errorCode":0,"result":{"totalRows":2,"data":` + devices + `}}`))
		case "/openapi/v1/oc123/sites/s2/devices":
			w.Write([]byte(`{"errorCode":0,"result":{"totalRows":1,"data":[{"name":"depo-ap","statusCategory":1}]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := omadaChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return omadaChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/","client_id":"cid","client_secret":"gizli1"`
	devices = `[{"name":"gw","status":1,"detailStatus":14},{"name":"sw1","status":14}]`
	if r := run(base + `}`); !r.Up || r.Message != "Omada çalışıyor: 2 site, 3 cihaz, 0 bağlı değil; Omada sürümü 5.15.20" {
		t.Fatalf("sağlıklı: %+v", r)
	}
	devices = `[{"name":"gw","status":0},{"mac":"AA-BB","status":3},{"name":"yeni","status":2,"detailStatus":20}]`
	if r := run(base + `}`); r.Up || r.Message != "Omada: 2/4 cihaz bağlı değil: gw, AA-BB; Omada sürümü 5.15.20" {
		t.Fatalf("bağlı değil: %+v", r)
	}
	if en := i18n.Message("en", "Omada: 2/4 cihaz bağlı değil: gw, AA-BB; Omada sürümü 5.15.20"); en != "Omada: 2/4 devices not connected: gw, AA-BB; Omada version 5.15.20" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"max_offline":2}`); !r.Up || !strings.Contains(r.Message, "4 cihaz, 2 bağlı değil, 1 bekliyor") {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"sites":"dep*"}`); !r.Up || !strings.HasPrefix(r.Message, "Omada çalışıyor: 1 site, 1 cihaz") {
		t.Fatalf("site süzgeci: %+v", r)
	}
	if r := run(base + `,"sites":"yok"}`); r.Up || !strings.HasPrefix(r.Message, "Omada: süzgece uyan site yok") {
		t.Fatalf("site yok: %+v", r)
	}
	if r := run(base + `,"devices":"ap-*"}`); r.Up || !strings.HasPrefix(r.Message, "Omada: süzgece uyan cihaz yok") {
		t.Fatalf("cihaz yok: %+v", r)
	}
	r := run(`{"url":"` + srv.URL + `","client_id":"cid","client_secret":"yanlisgizli","omadac_id":"oc123"}`)
	if r.Up || !strings.HasPrefix(r.Message, "Omada kimliği reddetti") || strings.Contains(r.Message, "yanlisgizli") {
		t.Fatalf("yanlış gizli: %+v", r)
	}
	if tokenCalls == 0 {
		t.Fatal("belirteç istenmedi")
	}
	for _, bad := range []string{
		`{"url":"ftp://x","client_id":"a","client_secret":"b"}`,
		`{"url":"https://x","client_id":"a"}`,
		`{"url":"https://x","client_id":"a","client_secret":"b","omadac_id":"a/b"}`,
		`{"url":"https://x","client_id":"a","client_secret":"b","max_offline":-1}`,
	} {
		if _, err := (omadaChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edilmemeliydi: %s", bad)
		}
	}
	if got := (omadaChecker{}).Target(json.RawMessage(`{"url":"https://omada.ornek.com:8043"}`)); got != "omada.ornek.com:8043" {
		t.Fatalf("hedef: %q", got)
	}
}

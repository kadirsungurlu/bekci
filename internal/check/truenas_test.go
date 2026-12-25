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

func TestTrueNASCheck(t *testing.T) {
	pools := `[]`
	alerts := `[]`
	ctype := "application/json"
	forbid := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer 1-gizli" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if forbid != "" {
			if forbid != "bos" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				w.Write([]byte(forbid))
				return
			}
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", ctype)
		switch r.URL.Path {
		case "/api/v2.0/system/version":
			w.Write([]byte(`"TrueNAS-SCALE-24.10.2"`))
		case "/api/v2.0/pool":
			w.Write([]byte(pools))
		case "/api/v2.0/alert/list":
			w.Write([]byte(alerts))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := truenasChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return truenasChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/api/v2.0/","token":"1-gizli"`
	if r := run(base + `}`); !r.Up || r.Message != "TrueNAS çalışıyor: 0 havuz; TrueNAS sürümü TrueNAS-SCALE-24.10.2" {
		t.Fatalf("boş: %+v", r)
	}
	pools = `[{"name":"tank","status":"ONLINE","healthy":true},{"name":"boot-pool","status":"ONLINE"}]`
	alerts = `[{"level":"WARNING","klass":"SMART","dismissed":false},{"level":"CRITICAL","klass":"ZpoolCapacity","dismissed":true},{"level":"INFO","klass":"X","dismissed":false}]`
	want := "TrueNAS çalışıyor: 2 havuz; uyarı 1; TrueNAS sürümü TrueNAS-SCALE-24.10.2"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", want); en != "TrueNAS is running: 2 pools; 1 warnings; TrueNAS version TrueNAS-SCALE-24.10.2" {
		t.Fatalf("çeviri: %q", en)
	}
	pools = `[{"name":"tank","status":"DEGRADED","healthy":false},{"name":"yedek","status":"ONLINE","healthy":false},{"name":"boot-pool","status":"ONLINE","healthy":true}]`
	alerts = `[{"level":"CRITICAL","klass":"ZpoolCapacityCritical","dismissed":false},{"level":"ERROR","klass":"ZpoolCapacityCritical","dismissed":false},{"level":"ALERT","klass":"SMART","dismissed":false}]`
	r := run(base + `}`)
	if r.Up || r.Message != "TrueNAS: 2/3 havuz sorunlu: tank (DEGRADED), yedek (unhealthy); TrueNAS: 3 kritik uyarı: ZpoolCapacityCritical, SMART" {
		t.Fatalf("sorunlu: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "TrueNAS: 2/3 pools unhealthy: tank (DEGRADED), yedek (unhealthy); TrueNAS: 3 critical alerts: ZpoolCapacityCritical, SMART" {
		t.Fatalf("çeviri down: %q", en)
	}
	if en := i18n.Message("en", "TrueNAS: 7/9 havuz sorunlu: a (FAULTED), b (FAULTED), c (FAULTED), d (FAULTED), e (FAULTED) ve 2 havuz daha"); en != "TrueNAS: 7/9 pools unhealthy: a (FAULTED), b (FAULTED), c (FAULTED), d (FAULTED), e (FAULTED) and 2 more pools" {
		t.Fatalf("çeviri 5+: %q", en)
	}
	r = run(base + `,"max_down":2,"max_alerts":3}`)
	if !r.Up || r.Message != "TrueNAS çalışıyor: 3 havuz; sorunlu 2 (sınır 2); kritik uyarı 3 (sınır 3); TrueNAS sürümü TrueNAS-SCALE-24.10.2" {
		t.Fatalf("sınır: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "TrueNAS is running: 3 pools; 2 unhealthy (limit 2); 3 critical alerts (limit 3); TrueNAS version TrueNAS-SCALE-24.10.2" {
		t.Fatalf("çeviri sınır: %q", en)
	}
	if r := run(base + `,"max_down":5}`); r.Up || r.Message != "TrueNAS: 3 kritik uyarı: ZpoolCapacityCritical, SMART" {
		t.Fatalf("yalnız uyarı: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"1-yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("kimlik: %+v", r)
	}
	forbid = "bos"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "/api/versions") || strings.Contains(i18n.Message("en", r.Message), "erişimi") {
		t.Fatalf("403 boş: %+v", r)
	}
	forbid = `{"message":"Not authorized"}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "Read-Only Admin") {
		t.Fatalf("403 gövdeli: %+v", r)
	}
	forbid = ""
	ctype = "text/html"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
}

func TestTrueNASNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"url":"ftp://x","token":"a"}`, `{"url":"https://x"}`, `{"url":"https://x","token":"a b"}`, `{"url":"https://u:p@x","token":"a"}`, `{"url":"https://x","token":"a","max_down":-1}`, `{"url":"https://x","token":"a","max_alerts":-1}`} {
		if _, err := (truenasChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
	raw, err := truenasChecker{}.Normalize(json.RawMessage(`{"url":" https://nas.ornek.com/ui/ ","token":" 1-abc "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c TrueNASConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://nas.ornek.com" || c.Token != "1-abc" {
		t.Fatalf("%+v", c)
	}
	if got := (truenasChecker{}).Target(raw); got != "nas.ornek.com" {
		t.Fatal(got)
	}
}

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

func TestPRTGCheck(t *testing.T) {
	sensors := `[]`
	ctype := "application/json"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("apitoken") != "gizli" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", ctype)
		switch r.URL.Path {
		case "/api/status.json":
			w.Write([]byte(`{"Version":"25.1.102.1373+","NewAlarms":"0"}`))
		case "/api/table.json":
			if r.URL.Query().Get("content") != "sensors" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Write([]byte(`{"prtg-version":"25.1","treesize":3,"sensors":` + sensors + `}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := prtgChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return prtgChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/api/","token":"gizli"`
	if r := run(base + `}`); !r.Up || r.Message != "PRTG çalışıyor: 0 sensör; PRTG sürümü 25.1.102.1373" {
		t.Fatalf("boş: %+v", r)
	}
	sensors = `[{"device":"web1","group":"Sunucular","sensor":"Ping","status":"Up","status_raw":3},
		{"device":"web1","group":"Sunucular","sensor":"Disk","status":"Warning","status_raw":4},
		{"device":"db1","group":"Veritabanı","sensor":"CPU","status":"Unusual","status_raw":10},
		{"device":"db1","group":"Veritabanı","sensor":"Eski","status":"Paused (paused)","status_raw":7}]`
	want := "PRTG çalışıyor: 4 sensör; uyarı 1; olağandışı 1; PRTG sürümü 25.1.102.1373"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", want); en != "PRTG is running: 4 sensors; 1 warnings; 1 unusual; PRTG version 25.1.102.1373" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"warn_down":true}`); r.Up || r.Message != "PRTG: 1/4 sensör sorunlu: web1 / Disk (Warning)" {
		t.Fatalf("warn_down: %+v", r)
	}
	sensors = `[{"device":"web1","group":"Sunucular","sensor":"Ping","status":"Down","status_raw":5},
		{"device":"web2","group":"Sunucular","sensor":"HTTP","status":"Down (Acknowledged)","status_raw":"13"},
		{"device":"db1","group":"Veritabanı","sensor":"CPU","status":"Down (Partial)","status_raw":14},
		{"device":"db1","group":"Veritabanı","sensor":"RAM","status":"Up","status_raw":3}]`
	r := run(base + `}`)
	if r.Up || r.Message != "PRTG: 3/4 sensör sorunlu: web1 / Ping (Down), web2 / HTTP (Down (Acknowledged)), db1 / CPU (Down (Partial))" {
		t.Fatalf("sorunlu: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "PRTG: 3/4 sensors in trouble: web1 / Ping (Down)") {
		t.Fatalf("çeviri down: %q", en)
	}
	if en := i18n.Message("en", "PRTG: 7/9 sensör sorunlu: a / x (Down), b / x (Down), c / x (Down), d / x (Down), e / x (Down) ve 2 sensör daha"); !strings.HasSuffix(en, "and 2 more sensors") {
		t.Fatalf("çeviri 5+: %q", en)
	}
	if r := run(base + `,"max_down":3}`); !r.Up || r.Message != "PRTG çalışıyor: 4 sensör; sorunlu 3 (sınır 3); PRTG sürümü 25.1.102.1373" {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"groups":"Veri*"}`); r.Up || r.Message != "PRTG: 1/2 sensör sorunlu: db1 / CPU (Down (Partial))" {
		t.Fatalf("grup: %+v", r)
	}
	if r := run(base + `,"devices":"web2, db1","groups":"Sunucular"}`); r.Up || r.Message != "PRTG: 1/1 sensör sorunlu: web2 / HTTP (Down (Acknowledged))" {
		t.Fatalf("cihaz: %+v", r)
	}
	if r := run(base + `,"devices":"yok"}`); r.Up || r.Message != "PRTG: süzgece uyan sensör yok" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("kimlik: %+v", r)
	}
	ctype = "text/html"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
	// Bağlantı hatasında belirteç iletiye sızmaz.
	if r := run(`{"url":"http://127.0.0.1:1","token":"cokgizli"}`); r.Up || strings.Contains(r.Message, "cokgizli") || strings.Contains(r.Message, "apitoken") {
		t.Fatalf("sızıntı: %+v", r)
	}
}

func TestPRTGNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"url":"ftp://x","token":"a"}`, `{"url":"https://x"}`, `{"url":"https://x","token":"a b"}`, `{"url":"https://x","token":"a&b"}`, `{"url":"https://u:p@x","token":"a"}`, `{"url":"https://x","token":"a","max_down":-1}`, `{"url":"https://x","token":"a","devices":"a*b"}`} {
		if _, err := (prtgChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
	raw, err := prtgChecker{}.Normalize(json.RawMessage(`{"url":" https://prtg.ornek.com/index.htm ","token":" abc ","devices":" web1 , db* ,"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c PRTGConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://prtg.ornek.com" || c.Token != "abc" || c.Devices != "web1,db*" {
		t.Fatalf("%+v", c)
	}
	if got := (prtgChecker{}).Target(raw); got != "prtg.ornek.com" {
		t.Fatal(got)
	}
}

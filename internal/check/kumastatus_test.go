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

func TestKumaStatusNormalize(t *testing.T) {
	c := kumaStatusChecker{}
	for _, bad := range []string{`{}`, `{"url":"http://x"}`, `{"url":"ftp://x","slug":"a"}`, `{"url":"http://u:p@x","slug":"a"}`,
		`{"url":"http://x","slug":"A B"}`, `{"url":"http://x","slug":"a","max_down":-1}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" https://kuma.ornek.com/status/Ana-Sayfa/ ","names":" web* , db ,"}`))
	if err != nil || !strings.Contains(string(out), `"url":"https://kuma.ornek.com"`) || !strings.Contains(string(out), `"slug":"ana-sayfa"`) || !strings.Contains(string(out), `"names":"web*,db"`) {
		t.Fatalf("%s %v", out, err)
	}
	if got := c.Target(out); got != "kuma.ornek.com/status/ana-sayfa" {
		t.Fatalf("target %q", got)
	}
}

func TestKumaStatusCheck(t *testing.T) {
	hb := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/status-page/heartbeat/ana":
			w.Write([]byte(hb))
		case "/api/status-page/ana":
			w.Write([]byte(`{"config":{"title":"Durum"},"publicGroupList":[{"name":"G","monitorList":[{"id":1,"name":"web-1"},{"id":2,"name":"web-2"},{"id":3,"name":"db"},{"id":4,"name":"kuyruk"}]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(extra string) Result {
		raw, err := kumaStatusChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","slug":"ana"` + extra + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return kumaStatusChecker{}.Check(context.Background(), raw)
	}
	beat := func(st int, msg string) string {
		return `[{"status":0,"time":"2026-12-20 10:00:00","msg":"eski"},{"status":` + string(rune('0'+st)) + `,"time":"2026-12-20 10:01:00","msg":"` + msg + `"}]`
	}
	hb = `{"heartbeatList":{"1":` + beat(1, "") + `,"2":` + beat(1, "") + `,"3":` + beat(3, "") + `,"4":[]},"uptimeList":{}}`
	if r := run(""); !r.Up || !strings.Contains(r.Message, "Uptime Kuma Durum: 3 izleyici; 1 bakımda") {
		t.Fatalf("hepsi çalışıyor: %+v", r)
	}
	hb = `{"heartbeatList":{"1":` + beat(0, "timeout; 5s") + `,"2":` + beat(2, "") + `,"3":` + beat(1, "") + `}}`
	r := run("")
	if r.Up || !strings.Contains(r.Message, "1/3 izleyici çalışmıyor: web-1 (timeout, 5s)") {
		t.Fatalf("down: %+v", r)
	}
	if en := i18n.Message(i18n.EN, r.Message); !strings.Contains(en, "1/3 monitors down") {
		t.Fatalf("en: %q", en)
	}
	r = run(`,"max_down":1`)
	if !r.Up || !strings.Contains(r.Message, "1 çalışmıyor (izin verilen 1): web-1") || !strings.Contains(r.Message, "1 bekliyor: web-2") {
		t.Fatalf("izinli: %+v", r)
	}
	if r := run(`,"max_down":1,"pending_down":true`); r.Up || !strings.Contains(r.Message, "1 izleyici bekliyor: web-2") {
		t.Fatalf("pending_down: %+v", r)
	}
	if r := run(`,"names":"db"`); !r.Up || !strings.Contains(r.Message, "1 izleyici") {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(`,"names":"web*"`); r.Up || !strings.Contains(r.Message, "1/2 izleyici") {
		t.Fatalf("önek süzgeç: %+v", r)
	}
	if r := run(`,"names":"yok"`); r.Up || !strings.Contains(r.Message, "süzgece uyan") {
		t.Fatalf("uyan yok: %+v", r)
	}
	hb = `<html>`
	if r := run(""); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
	raw, _ := kumaStatusChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","slug":"yok"}`))
	if r := (kumaStatusChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "404") {
		t.Fatalf("404: %+v", r)
	}
}

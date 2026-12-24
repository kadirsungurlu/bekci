package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTomcatManagerAdresi(t *testing.T) {
	for _, son := range []string{"", "/", "/manager", "/manager/", "/manager/html", "/manager/status", "/manager/status/all", "/manager/text"} {
		n, err := (tomcatChecker{}).Normalize(json.RawMessage(`{"url":"http://t.example.com:8080/on` + son + `","username":"mon","password":"p"}`))
		if err != nil {
			t.Fatalf("%s: %v", son, err)
		}
		var c TomcatConfig
		json.Unmarshal(n, &c)
		if c.URL != "http://t.example.com:8080/on" {
			t.Errorf("%s: %s", son, c.URL)
		}
	}
}

func TestTomcatNormalize(t *testing.T) {
	n, err := (tomcatChecker{}).Normalize(json.RawMessage(`{"url":"http://t.example.com:8080/manager/status","connectors":" \"http-nio-8080\" ,http-nio-8080,ajp","username":" mon ","password":"p"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c TomcatConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://t.example.com:8080" || c.Connectors != "http-nio-8080,ajp" || c.MaxBusyPct != 90 || c.Username != "mon" || c.Password != "p" {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":"","username":"a"}`, `{"url":"ftp://x","username":"a"}`, `{"url":"http://x?a=1","username":"a"}`,
		`{"url":"http://x"}`, `{"url":"http://x","username":"a:b"}`, `{"url":"http://x","username":"a","max_busy_pct":101}`,
		`{"url":"http://x","username":"a","max_heap_pct":-1}`}
	for _, s := range bad {
		if _, err := (tomcatChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

const tomcatXML = `<?xml version="1.0" encoding="utf-8"?><?xml-stylesheet type="text/xsl" href="/manager/xform.xsl" ?>
<status><jvm><memory free='100' total='600' max='1000'/><memorypool name='G1 Eden Space' type='Heap memory' usageInit='0' usageCommitted='1' usageMax='-1' usageUsed='1'/></jvm>
<connector name='"http-nio-8080"'><threadInfo  maxThreads="200" currentThreadCount="10" currentThreadsBusy="BUSY" /><requestInfo  maxTime="5" processingTime="5" requestCount="3" errorCount="0" bytesReceived="0" bytesSent="0" /><workers></workers></connector>
<connector name='"ajp-nio-8009"'><threadInfo  maxThreads="-1" currentThreadCount="0" currentThreadsBusy="0" /></connector></status>`

func TestTomcatCheck(t *testing.T) {
	busy := "3"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/manager/status" || r.URL.Query().Get("XML") != "true" {
			http.NotFound(w, r)
			return
		}
		if u, p, ok := r.BasicAuth(); !ok || u != "mon" || p != "s" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/xml")
		w.Write([]byte(strings.Replace(tomcatXML, "BUSY", busy, 1)))
	}))
	defer srv.Close()
	run := func(extra string) Result {
		n, err := (tomcatChecker{}).Normalize(json.RawMessage(`{"url":"` + srv.URL + `","username":"mon","password":"s"` + extra + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return (tomcatChecker{}).Check(context.Background(), n)
	}
	if r := run(""); !r.Up || !strings.Contains(r.Message, "http-nio-8080 3/200") || !strings.Contains(r.Message, "yığın %50") {
		t.Errorf("sağlıklı: %+v", r)
	}
	busy = "190"
	if r := run(""); r.Up || !strings.Contains(r.Message, "http-nio-8080 %95 meşgul (190/200)") {
		t.Errorf("meşgul: %+v", r)
	}
	if r := run(`,"max_busy_pct":96`); !r.Up {
		t.Errorf("sınır 96: %+v", r)
	}
	busy = "3"
	if r := run(`,"max_heap_pct":40`); r.Up || !strings.Contains(r.Message, "yığını %50") {
		t.Errorf("yığın: %+v", r)
	}
	if r := run(`,"connectors":"https-jsse"`); r.Up || !strings.Contains(r.Message, "bulunamadı: https-jsse") {
		t.Errorf("eksik bağlayıcı: %+v", r)
	}
	if r := run(`,"connectors":"ajp-nio-8009"`); !r.Up || r.Message != "Tomcat ayakta (yığın %50)" {
		t.Errorf("ajp: %+v", r)
	}
	n, _ := (tomcatChecker{}).Normalize(json.RawMessage(`{"url":"` + srv.URL + `","username":"mon","password":"x"}`))
	if r := (tomcatChecker{}).Check(context.Background(), n); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Errorf("401: %+v", r)
	}
}

func TestTomcatVerdictCodes(t *testing.T) {
	c := TomcatConfig{MaxBusyPct: 90}
	for code, want := range map[int]string{403: "RemoteAddrValve", 404: "Manager", 302: "yönlendirdi", 500: "gibi görünmüyor"} {
		if r := tomcatVerdict(c, code, nil, 1); r.Up || !strings.Contains(r.Message, want) {
			t.Errorf("%d: %+v", code, r)
		}
	}
	if r := tomcatVerdict(c, 200, []byte(`<html>x</html>`), 1); r.Up {
		t.Errorf("html: %+v", r)
	}
}

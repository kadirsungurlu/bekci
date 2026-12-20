package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestScrutinyNormalize(t *testing.T) {
	c := scrutinyChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","max_failed":-1}`, `{"url":"http://x","max_temp":200}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://nas:8080/web/ ","devices":" sda, ,nvme* "}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://nas:8080"`) || !strings.Contains(string(out), `"devices":"sda,nvme*"`) {
		t.Fatalf("%s %v", out, err)
	}
	out, _ = c.Normalize(json.RawMessage(`{"url":"http://nas/scrutiny/api/summary"}`))
	if !strings.Contains(string(out), `"url":"http://nas/scrutiny"`) {
		t.Fatalf("%s", out)
	}
	if got := c.Target(out); got != "nas" {
		t.Fatalf("target %q", got)
	}
}

func TestScrutinyCheck(t *testing.T) {
	var body string
	code := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/summary" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(code)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	disk := func(wwn, name, serial string, st int, temp float64, archived bool) string {
		b, _ := json.Marshal(map[string]any{"device": map[string]any{"wwn": wwn, "device_name": name, "model_name": "WDC WD40", "serial_number": serial, "device_status": st, "archived": archived}, "smart": map[string]any{"temp": temp}})
		return `"` + wwn + `":` + string(b)
	}
	wrap := func(ds ...string) string {
		return `{"success":true,"data":{"summary":{` + strings.Join(ds, ",") + `}}}`
	}
	healthy := wrap(disk("0x1", "sda", "S1", 0, 34, false), disk("0x2", "nvme0", "N1", 0, 41, false))
	bad := wrap(disk("0x1", "sda", "S1", 1, 34, false), disk("0x2", "nvme0", "N1", 0, 41, false), disk("0x3", "sdc", "S3", 2, 30, true))
	cases := []struct {
		name, body, devices string
		code, maxFailed     int
		maxTemp             int
		up                  bool
		msg                 string
	}{
		{"saglikli", healthy, "", 200, 0, 0, true, "Scrutiny: 2 disk sağlıklı"},
		{"basarisiz", bad, "", 200, 0, 0, false, "1/2 disk başarısız: sda WDC WD40 (S.M.A.R.T.)"},
		{"sinir icinde", bad, "", 200, 1, 0, true, "1 başarısız (sınır 1)"},
		{"suzgec disi", bad, "nvme*", 200, 0, 0, true, "1 disk sağlıklı"},
		{"seri suzgec", bad, "S1", 200, 0, 0, false, "1/1 disk"},
		{"arsiv sayilmaz", bad, "sdc", 200, 0, 0, false, "süzgece uyan disk yok"},
		{"sicak", healthy, "", 200, 0, 40, false, "1 disk 40 °C üstünde: nvme0 WDC WD40 (41 °C)"},
		{"bos", wrap(), "", 200, 0, 0, false, "izlenen disk yok"},
		{"scrutiny degil", `{"x":1}`, "", 200, 0, 0, false, "okunamadı"},
		{"basarisiz yanit", `{"success":false,"data":{"summary":{}}}`, "", 200, 0, 0, false, "başarısız döndü"},
		{"500", healthy, "", 500, 0, 0, false, "HTTP 500"},
	}
	for _, tc := range cases {
		body, code = tc.body, tc.code
		cfg, _ := json.Marshal(ScrutinyConfig{URL: srv.URL, Devices: tc.devices, MaxFailed: tc.maxFailed, MaxTemp: tc.maxTemp})
		r := scrutinyChecker{}.Check(context.Background(), cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	cfg, _ := json.Marshal(ScrutinyConfig{URL: srv.URL + "/yanlis"})
	if r := (scrutinyChecker{}).Check(context.Background(), cfg); r.Up || !strings.Contains(r.Message, "404") {
		t.Errorf("404: %q", r.Message)
	}
}

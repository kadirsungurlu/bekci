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

func TestAria2Check(t *testing.T) {
	var lastN float64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jsonrpc" || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var req struct {
			Method string `json:"method"`
			Params []any  `json:"params"`
		}
		json.Unmarshal(b, &req)
		if len(req.Params) == 0 || req.Params[0] != "token:gizli" {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"id":"1","jsonrpc":"2.0","error":{"code":1,"message":"Unauthorized"}}`))
			return
		}
		switch req.Method {
		case "aria2.getVersion":
			w.Write([]byte(`{"id":"1","jsonrpc":"2.0","result":{"version":"1.37.0","enabledFeatures":["BitTorrent"]}}`))
		case "aria2.getGlobalStat":
			w.Write([]byte(`{"id":"1","jsonrpc":"2.0","result":{"numActive":"2","numWaiting":"1","numStopped":"3","downloadSpeed":"0"}}`))
		case "aria2.tellStopped":
			lastN, _ = req.Params[2].(float64)
			w.Write([]byte(`{"id":"1","jsonrpc":"2.0","result":[
{"gid":"a1","status":"complete","errorCode":"0","files":[{"path":"/dl/debian.iso"}]},
{"gid":"b2","status":"error","errorCode":"3","files":[{"path":"","uris":[{"uri":"https://ornek.com/dosya/arch.iso"}]}]},
{"gid":"c3","status":"error","errorCode":"9","bittorrent":{"info":{"name":"ubuntu"}},"files":[{"path":"/dl/ubuntu/a"}]}]}`))
		default:
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"id":"1","jsonrpc":"2.0","error":{"code":1,"message":"Method not found"}}`))
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := aria2Checker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return aria2Checker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `","secret":"gizli"`
	want := "aria2: son 3 durmuş indirmeden 2 hatalı: arch.iso #3, ubuntu #9 (aria2 1.37.0)"
	if r := run(base + `}`); r.Up || r.Message != want {
		t.Fatalf("hata: %+v", r)
	}
	if lastN != 100 {
		t.Fatalf("last_n varsayılanı: %v", lastN)
	}
	if en := i18n.Message("en", want); en != "aria2: 2 of the last 3 stopped downloads failed: arch.iso #3, ubuntu #9 (aria2 1.37.0)" {
		t.Fatalf("çeviri: %q", en)
	}
	ok := "aria2: 2 etkin, 1 bekleyen, son 3 durmuştan 2 hatalı (sınır 2) (aria2 1.37.0)"
	if r := run(base + `,"max_errors":2,"last_n":20}`); !r.Up || r.Message != ok {
		t.Fatalf("sınır: %+v", r)
	}
	if lastN != 20 {
		t.Fatalf("last_n: %v", lastN)
	}
	if en := i18n.Message("en", ok); en != "aria2: 2 active, 1 waiting, 2 failed of the last 3 stopped (limit 2) (aria2 1.37.0)" {
		t.Fatalf("çeviri: %q", en)
	}
	r := run(`{"url":"` + srv.URL + `","secret":"yanlis"}`)
	if r.Up || r.Message != "aria2 gizli anahtarı reddedildi" || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("anahtar: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "aria2 rejected the secret token" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(`{"url":"` + srv.URL + `/baska"}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Fatalf("404: %+v", r)
	}
}

func TestAria2Normalize(t *testing.T) {
	for in, want := range map[string]string{
		"http://10.0.0.5:6800":          "http://10.0.0.5:6800/jsonrpc",
		"http://10.0.0.5:6800/":         "http://10.0.0.5:6800/jsonrpc",
		"https://ev.lan/aria2":          "https://ev.lan/aria2/jsonrpc",
		"http://10.0.0.5:6800/jsonrpc/": "http://10.0.0.5:6800/jsonrpc",
	} {
		raw, err := aria2Checker{}.Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		var c Aria2Config
		json.Unmarshal(raw, &c)
		if err != nil || c.URL != want || c.LastN != 100 {
			t.Fatalf("%s: %+v %v", in, c, err)
		}
	}
	for _, bad := range []string{
		`{}`,
		`{"url":"ftp://x"}`,
		`{"url":"http://u:p@x"}`,
		`{"url":"http://x?a=1"}`,
		`{"url":"http://x","max_errors":-1}`,
		`{"url":"http://x","last_n":5000}`,
	} {
		if _, err := (aria2Checker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
}

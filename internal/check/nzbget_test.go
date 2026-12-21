package check

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestNZBGetCheck(t *testing.T) {
	now := time.Now().Unix()
	paused := "false"
	history := fmt.Sprintf(`[{"Name":"debian.iso","Status":"SUCCESS/ALL","HistoryTime":%d},
{"Name":"ubuntu.iso","Status":"FAILURE/PAR","HistoryTime":%d},
{"Name":"arch.iso","Status":"FAILURE/HEALTH","HistoryTime":%d},
{"Name":"eski.iso","Status":"FAILURE/UNPACK","HistoryTime":%d}]`, now-60, now-120, now-3600, now-72*3600)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jsonrpc" || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if u, p, ok := r.BasicAuth(); !ok || u != "nzbget" || p != "gizli" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var req struct {
			Method string `json:"method"`
		}
		json.Unmarshal(b, &req)
		switch req.Method {
		case "version":
			w.Write([]byte(`{"version":"1.1","id":1,"result":"24.5"}`))
		case "status":
			w.Write([]byte(`{"version":"1.1","id":1,"result":{"DownloadPaused":` + paused + `,"FreeDiskSpaceMB":2048,"RemainingSizeMB":700}}`))
		case "history":
			w.Write([]byte(`{"version":"1.1","id":1,"result":` + history + `}`))
		default:
			w.Write([]byte(`{"version":"1.1","id":1,"error":{"name":"JSONRPCError","code":1,"message":"Invalid procedure"}}`))
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := nzbgetChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return nzbgetChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `","username":"nzbget","password":"gizli"`
	want := "NZBGet: son 24 saatte 2/3 indirme başarısız: arch.iso, ubuntu.iso (NZBGet 24.5)"
	if r := run(base + `}`); r.Up || r.Message != want {
		t.Fatalf("başarısız: %+v", r)
	}
	if en := i18n.Message("en", want); en != "NZBGet: in the last 24 hours 2/3 downloads failed: arch.iso, ubuntu.iso (NZBGet 24.5)" {
		t.Fatalf("çeviri: %q", en)
	}
	ok := "NZBGet: son 24 saatte 3 indirme, 2 başarısız (sınır 2), kuyruk 700 MB, boş disk 2048 MB (NZBGet 24.5)"
	if r := run(base + `,"max_failed":2}`); !r.Up || r.Message != ok {
		t.Fatalf("sınır: %+v", r)
	}
	if en := i18n.Message("en", ok); !strings.HasPrefix(en, "NZBGet: in the last 24 hours 3 downloads, 2 failed (limit 2), queue 700 MB") {
		t.Fatalf("çeviri: %q", en)
	}
	// Pencere 1 saat: yalnız son 1 saattekiler sayılır (arch.iso 3600 sn önce, sınırda).
	if r := run(base + `,"window_h":1,"max_failed":5}`); !r.Up || !strings.Contains(r.Message, "son 1 saatte") {
		t.Fatalf("pencere: %+v", r)
	}
	if r := run(base + `,"max_failed":5,"min_free_mb":4096}`); r.Up || r.Message != "NZBGet: boş disk 2048 MB, sınır 4096 MB (NZBGet 24.5)" {
		t.Fatalf("disk: %+v", r)
	}
	paused = "true"
	if r := run(base + `,"max_failed":5}`); !r.Up || !strings.Contains(r.Message, "indirme duraklatılmış") {
		t.Fatalf("duraklatılmış up: %+v", r)
	}
	if r := run(base + `,"max_failed":5,"paused_down":true}`); r.Up || r.Message != "NZBGet: indirme duraklatılmış, kuyrukta 700 MB (NZBGet 24.5)" {
		t.Fatalf("duraklatılmış down: %+v", r)
	}
	r := run(`{"url":"` + srv.URL + `","username":"nzbget","password":"yanlis"}`)
	if r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("kimlik: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "NZBGet denied access (HTTP 401)") {
		t.Fatalf("çeviri: %q", en)
	}
}

func TestNZBGetNormalize(t *testing.T) {
	n := func(cfg string) (NZBGetConfig, error) {
		var c NZBGetConfig
		raw, err := nzbgetChecker{}.Normalize(json.RawMessage(cfg))
		if err == nil {
			json.Unmarshal(raw, &c)
		}
		return c, err
	}
	for in, want := range map[string]string{
		"http://10.0.0.5:6789":          "http://10.0.0.5:6789/jsonrpc",
		"http://10.0.0.5:6789/":         "http://10.0.0.5:6789/jsonrpc",
		"https://ev.lan/nzbget":         "https://ev.lan/nzbget/jsonrpc",
		"http://10.0.0.5:6789/jsonrpc/": "http://10.0.0.5:6789/jsonrpc",
	} {
		c, err := n(`{"url":"` + in + `"}`)
		if err != nil || c.URL != want || c.WindowH != 24 {
			t.Fatalf("%s: %+v %v", in, c, err)
		}
	}
	for _, bad := range []string{
		`{}`,
		`{"url":"ftp://x"}`,
		`{"url":"http://u:p@x"}`,
		`{"url":"http://x?a=1"}`,
		`{"url":"http://x","password":"p"}`,
		`{"url":"http://x","max_failed":-1}`,
		`{"url":"http://x","window_h":721}`,
		`{"url":"http://x","min_free_mb":-5}`,
	} {
		if _, err := n(bad); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
}

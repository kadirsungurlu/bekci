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

func TestSynologyCheck(t *testing.T) {
	storage := `{"storagePools":[{"id":"reuse_1","num_id":1,"status":"normal"}],
		"volumes":[{"id":"volume_1","vol_path":"/volume1","status":"normal","size":{"total":"1000","used":"450"}},
			{"id":"volume_2","vol_path":"/volume2","status":"normal","size":{"total":"1000","used":"720"}}],
		"disks":[{"id":"sata1","name":"Drive 1","status":"normal","smart_status":"normal"},{"id":"sata2","name":"Drive 2","status":"normal","smart_status":"normal"}]}`
	logouts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/webapi/entry.cgi" || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		r.ParseForm()
		api, method := r.PostForm.Get("api"), r.PostForm.Get("method")
		if api == "SYNO.API.Auth" && method == "login" {
			switch {
			case r.PostForm.Get("account") == "iki":
				w.Write([]byte(`{"error":{"code":403},"success":false}`))
			case r.PostForm.Get("account") != "izle" || r.PostForm.Get("passwd") != "gizli":
				w.Write([]byte(`{"error":{"code":400},"success":false}`))
			default:
				w.Write([]byte(`{"data":{"sid":"SID-GIZLI"},"success":true}`))
			}
			return
		}
		if r.PostForm.Get("_sid") != "SID-GIZLI" {
			w.Write([]byte(`{"error":{"code":119},"success":false}`))
			return
		}
		switch api + "." + method {
		case "SYNO.API.Auth.logout":
			logouts++
			w.Write([]byte(`{"success":true}`))
		case "SYNO.Storage.CGI.Storage.load_info":
			w.Write([]byte(`{"data":` + storage + `,"success":true}`))
		case "SYNO.Core.System.info":
			w.Write([]byte(`{"data":{"firmware_ver":"DSM 7.2.1-69057 Update 5","model":"DS920+","sys_temp":41},"success":true}`))
		default:
			w.Write([]byte(`{"error":{"code":103},"success":false}`))
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	run := func(extra string) Result {
		raw, err := synologyChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `/webapi/entry.cgi","username":"izle","password":"gizli"` + extra + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return synologyChecker{}.Check(ctx, raw)
	}
	r := run("")
	if !r.Up || !strings.Contains(r.Message, "Synology çalışıyor: 2 birim, 2 disk") || !strings.Contains(r.Message, "DSM 7.2.1") || logouts != 1 {
		t.Fatalf("sağlıklı: %+v logouts=%d", r, logouts)
	}
	if en := i18n.Message("en", r.Message); en != "Synology is running: 2 volumes, 2 disks; fullest 72% (/volume2); system temperature 41 °C; Synology version DSM 7.2.1-69057 Update 5" {
		t.Fatalf("EN: %q", en)
	}
	r = run(`,"max_used_pct":70`)
	if r.Up || !strings.Contains(r.Message, "/volume2 doluluk %72") {
		t.Fatalf("doluluk: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Synology: 1 volumes above 70%: /volume2 usage 72%" {
		t.Fatalf("EN doluluk: %q", en)
	}
	storage = `{"storagePools":[{"id":"reuse_1","status":"degraded"}],"volumes":[{"id":"volume_1","vol_path":"/volume1","status":"attention","size":{"total":"1000","used":"100"}}],
		"disks":[{"id":"sata1","name":"Drive 1","status":"normal","smart_status":"failing"},{"id":"sata2","name":"Drive 2","status":"crashed","smart_status":"normal"}]}`
	r = run("")
	if r.Up || !strings.Contains(r.Message, "bozuk depolama havuzu 1: reuse_1 (degraded)") || !strings.Contains(r.Message, "sorunlu disk 2: Drive 1 (SMART failing), Drive 2 (crashed)") || !strings.Contains(r.Message, "dikkat gerektiren durum 1: /volume1 (attention)") {
		t.Fatalf("bozuk: %+v", r)
	}
	if en := i18n.Message("en", r.Message); strings.Contains(en, "bozuk") || strings.Contains(en, "sorunlu") || strings.Contains(en, "dikkat") {
		t.Fatalf("EN bozuk: %q", en)
	}
	raw, _ := synologyChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","username":"izle","password":"yanlis"}`))
	r = synologyChecker{}.Check(ctx, raw)
	if r.Up || !strings.Contains(r.Message, "reddetti") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("parola: %+v", r)
	}
	raw, _ = synologyChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","username":"iki","password":"gizli"}`))
	r = synologyChecker{}.Check(ctx, raw)
	if r.Up || !strings.Contains(r.Message, "iki adımlı") {
		t.Fatalf("2fa: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "Two-step verification") {
		t.Fatalf("EN 2fa: %q", en)
	}
	if strings.Contains(r.Message, "SID-GIZLI") {
		t.Fatal("sid sızdı")
	}
}

func TestSynologyNormalize(t *testing.T) {
	for _, in := range []string{`{"url":"","username":"a"}`, `{"url":"ftp://x","username":"a"}`, `{"url":"https://u:p@x","username":"a"}`, `{"url":"https://x","username":""}`, `{"url":"https://x","username":"a","max_used_pct":101}`} {
		if _, err := (synologyChecker{}).Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edildi: %s", in)
		} else if en := i18n.Message("en", err.Error()); en == err.Error() {
			t.Fatalf("çevrilmedi: %s", en)
		}
	}
	raw, err := synologyChecker{}.Normalize(json.RawMessage(`{"url":"https://nas.local:5001/webapi/","username":"izle"}`))
	if err != nil || !strings.Contains(string(raw), `"url":"https://nas.local:5001"`) || !strings.Contains(string(raw), `"max_used_pct":90`) {
		t.Fatalf("%s %v", raw, err)
	}
	if got := (synologyChecker{}).Target(raw); got != "nas.local:5001" {
		t.Fatal(got)
	}
}

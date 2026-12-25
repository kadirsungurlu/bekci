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

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestOpenMediaVaultCheck(t *testing.T) {
	fs := `[{"devicefile":"/dev/sda1","label":"data","mountpoint":"/srv/dev-disk-by-uuid-1","mounted":true,"_used":true,"status":1,"percentage":45},
		{"devicefile":"/dev/sdb1","label":"","mountpoint":"/srv/yedek","mounted":true,"_used":true,"status":1,"percentage":"72"},
		{"devicefile":"/dev/sdc1","label":"bos","mounted":true,"_used":false,"status":1,"percentage":0}]`
	smart := `[{"devicefile":"/dev/sda","model":"WD","overallstatus":"GOOD"},{"devicefile":"/dev/sdb","overallstatus":"GOOD"}]`
	raid := `[{"devicefile":"/dev/md0","name":"nas:0","level":"raid1","state":"clean"}]`
	raidMissing := false
	logouts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rpc.php" || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var req struct {
			Service, Method string
			Params          json.RawMessage
		}
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &req)
		rpcErr := func(code int, msg string) {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprintf(w, `{"response":null,"error":{"code":%d,"message":%q,"trace":"#0 /usr/share/php/gizli.php"}}`, code, msg)
		}
		if req.Service == "Session" && req.Method == "login" {
			var a struct{ Username, Password string }
			json.Unmarshal(req.Params, &a)
			if a.Username != "admin" || a.Password != "gizli" {
				rpcErr(5001, "Incorrect username or password.")
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "X-OPENMEDIAVAULT-SESSIONID", Value: "s1", Path: "/"})
			w.Write([]byte(`{"response":{"authenticated":true,"username":"admin","permissions":{"role":"admin"}},"error":null}`))
			return
		}
		if ck, err := r.Cookie("X-OPENMEDIAVAULT-SESSIONID"); err != nil || ck.Value != "s1" {
			rpcErr(5000, "Session not authenticated.")
			return
		}
		data := func(d string) { w.Write([]byte(`{"response":{"total":1,"data":` + d + `},"error":null}`)) }
		switch req.Service + "." + req.Method {
		case "Session.logout":
			logouts++
			w.Write([]byte(`{"response":null,"error":null}`))
		case "FileSystemMgmt.getList":
			data(fs)
		case "Smart.getList":
			data(smart)
		case "RaidMgmt.getList":
			if raidMissing {
				rpcErr(5000, "RPC service 'RaidMgmt' not found.")
				return
			}
			data(raid)
		case "System.getInformation":
			w.Write([]byte(`{"response":{"hostname":"nas","version":"7.4.17-1 (Sandworm)"},"error":null}`))
		default:
			rpcErr(1, "RPC service '"+req.Service+"' not found.")
		}
	}))
	defer srv.Close()
	ck := openmediavaultChecker{}
	run := func(extra string) Result {
		t.Helper()
		raw, err := ck.Normalize(json.RawMessage(`{"url":"` + srv.URL + `/rpc.php","password":"gizli"` + extra + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return ck.Check(context.Background(), raw)
	}
	r := run("")
	want := "OpenMediaVault çalışıyor: 3 dosya sistemi; en dolu %72 (/srv/yedek); SMART 2 disk; RAID 1 dizi; OpenMediaVault sürümü 7.4.17-1 (Sandworm)"
	if !r.Up || r.Message != want {
		t.Fatalf("got %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "OpenMediaVault is running: 3 filesystems; fullest 72% (/srv/yedek); SMART 2 disks; RAID 1 arrays; OpenMediaVault version 7.4.17-1 (Sandworm)" {
		t.Fatalf("en %q", en)
	}
	if logouts != 1 {
		t.Fatalf("logout %d", logouts)
	}

	r = run(`,"max_used_pct":70`)
	if r.Up || r.Message != "OpenMediaVault: %70 üstü dolu 1: /srv/yedek doluluk %72" {
		t.Fatalf("got %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "OpenMediaVault: 1 filesystems above 70%: /srv/yedek usage 72%" {
		t.Fatalf("en %q", en)
	}

	fs = `[{"devicefile":"/dev/sda1","label":"data","mounted":false,"_used":true,"status":1},{"devicefile":"/dev/sdd1","label":"arsiv","status":3}]`
	smart = `[{"devicefile":"/dev/sda","overallstatus":"BAD_SECTOR"},{"devicefile":"/dev/sdb","overallstatus":"BAD_ATTRIBUTE_IN_THE_PAST"}]`
	raid = `[{"devicefile":"/dev/md0","state":"clean, degraded"},{"devicefile":"/dev/md1","state":"active, resyncing"}]`
	r = run("")
	want = "OpenMediaVault: eksik dosya sistemi 1: arsiv; bağlı olmayan dosya sistemi 1: data; SMART kötü disk 1: /dev/sda (BAD_SECTOR); bozuk RAID 1: /dev/md0 (clean, degraded); geçmişte kötü SMART özniteliği 1 disk; eşitlenen RAID 1"
	if r.Up || r.Message != want {
		t.Fatalf("got %+v", r)
	}
	en := i18n.Message("en", r.Message)
	if en != "OpenMediaVault: missing filesystems 1: arsiv; unmounted filesystems 1: data; SMART failing disks 1: /dev/sda (BAD_SECTOR); degraded RAID 1: /dev/md0 (clean, degraded); disks with past bad SMART attributes 1; RAID arrays resyncing 1" {
		t.Fatalf("en %q", en)
	}

	// RAID eklentisi yoksa yok sayılır.
	fs, smart, raidMissing = `[]`, `[]`, true
	r = run("")
	if !r.Up || r.Message != "OpenMediaVault çalışıyor: 0 dosya sistemi; SMART 0 disk; OpenMediaVault sürümü 7.4.17-1 (Sandworm)" {
		t.Fatalf("got %+v", r)
	}

	r = ck.Check(context.Background(), mustNorm(t, ck, `{"url":"`+srv.URL+`","password":"yanlis"}`))
	if r.Up || !strings.Contains(r.Message, "reddetti") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("got %+v", r)
	}
	if en := i18n.Message("en", r.Message); strings.Contains(en, "reddetti") {
		t.Fatalf("en %q", en)
	}
}

func mustNorm(t *testing.T, ck Checker, s string) json.RawMessage {
	t.Helper()
	raw, err := ck.Normalize(json.RawMessage(s))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestOpenMediaVaultNormalize(t *testing.T) {
	ck := openmediavaultChecker{}
	for _, s := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"https://u:p@x"}`, `{"url":"https://x","username":"a b"}`, `{"url":"https://x","max_used_pct":101}`} {
		if _, err := ck.Normalize(json.RawMessage(s)); err == nil {
			t.Fatalf("%s kabul edildi", s)
		} else if en := i18n.Message("en", err.Error()); en == err.Error() {
			t.Fatalf("çevrilmedi: %s", en)
		}
	}
}

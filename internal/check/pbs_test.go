package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestPBSNormalize(t *testing.T) {
	c := pbsChecker{}
	for _, bad := range []string{`{}`, `{"url":"https://p:8007"}`, `{"url":"https://p:8007","token_id":"bekci","token_secret":"s"}`,
		`{"url":"https://p:8007/x","token_id":"b@pbs!t","token_secret":"s"}`, `{"url":"ftp://p","token_id":"b@pbs!t","token_secret":"s"}`,
		`{"url":"https://p:8007","token_id":"b@pbs!t","token_secret":"s","max_used_pct":101}`,
		`{"url":"https://p:8007","token_id":"b@pbs!t","token_secret":"s","failed_hours":-1}`,
		`{"url":"https://p:8007","token_id":"b@pbs!t","token_secret":"s","datastores":"a b"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" https://pbs:8007/api2/json/ ","token_id":" b@pbs!izle ","token_secret":" s1 ","datastores":"ds1, ds2,ds1"}`))
	if err != nil || !strings.Contains(string(out), `"url":"https://pbs:8007"`) || !strings.Contains(string(out), `"datastores":"ds1,ds2"`) || !strings.Contains(string(out), `"token_secret":"s1"`) {
		t.Fatalf("%s %v", out, err)
	}
	if o, err := c.Normalize(json.RawMessage(`{"url":"https://pbs:8007/#DataStore-ana","token_id":"b@pbs!t","token_secret":"s"}`)); err != nil || !strings.Contains(string(o), `"url":"https://pbs:8007"`) {
		t.Errorf("sayfa adresi: %s %v", o, err)
	}
	if got := c.Target(out); got != "pbs:8007" {
		t.Fatalf("target %q", got)
	}
}

func TestPBSCheck(t *testing.T) {
	var usage, tasks string
	perm, usageCode := `{"data":{"/system/tasks":{"Sys.Audit":true}}}`, 200
	var gotSince int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "PBSAPIToken=b@pbs!t:s" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/api2/json/status/datastore-usage":
			w.WriteHeader(usageCode)
			w.Write([]byte(usage))
		case "/api2/json/access/permissions":
			if r.URL.Query().Get("path") != "/system/tasks" {
				t.Errorf("path %q", r.URL.Query().Get("path"))
			}
			w.Write([]byte(perm))
		case "/api2/json/nodes/localhost/tasks":
			if r.URL.Query().Get("errors") != "1" {
				w.WriteHeader(400)
				return
			}
			fmt.Sscan(r.URL.Query().Get("since"), &gotSince)
			w.Write([]byte(tasks))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	now := time.Now().Unix()
	okUsage := `{"data":[{"store":"ds1","total":1000,"used":500,"avail":500},{"store":"ds2","total":1000,"used":950,"avail":50}]}`
	errUsage := `{"data":[{"store":"ds1","error":"unable to open chunk store"}]}`
	noTasks := `{"data":[]}`
	badTasks := fmt.Sprintf(`{"data":[{"worker_type":"backup","worker_id":"ds1:vm/100","starttime":%d,"endtime":%d,"status":"backup failed: connection lost"},{"worker_type":"verificationjob","worker_id":"ds2:v-1","starttime":%d,"endtime":%d,"status":"WARNINGS: 2"},{"worker_type":"garbage_collection","worker_id":"ds2","starttime":%d,"status":""}]}`, now-60, now-30, now-60, now-30, now-60)
	// başlangıcı pencereden önce, bitişi içinde; öteki bütünüyle eski
	longTasks := fmt.Sprintf(`{"data":[{"worker_type":"verify","worker_id":"ds1","starttime":%d,"endtime":%d,"status":"verification failed"},{"worker_type":"verify","worker_id":"ds2","starttime":%d,"endtime":%d,"status":"verification failed"}]}`, now-30*3600, now-60, now-40*3600, now-30*3600)
	syncTasks := fmt.Sprintf(`{"data":[{"worker_type":"syncjob","worker_id":"uzak:ds2:ds1::es1","starttime":%d,"endtime":%d,"status":"sync failed with some errors."},{"worker_type":"sync","worker_id":"ds1","starttime":%d,"endtime":%d,"status":"no such datastore"}]}`, now-60, now-30, now-60, now-30)
	cases := []struct {
		name, usage, tasks, key, stores string
		maxPct, hours                   int
		up                              bool
		msg                             string
	}{
		{"sorunsuz", okUsage, noTasks, "s", "", 0, 24, true, "Proxmox Backup Server çalışıyor: Datastore 2; en dolu ds2 %95"},
		{"dolu", okUsage, noTasks, "s", "", 90, 0, false, "Datastore ds2 %95 dolu, sınır %90"},
		{"suzgec", okUsage, noTasks, "s", "ds1", 90, 0, true, "Datastore 1; en dolu ds1 %50"},
		{"yok", okUsage, noTasks, "s", "ds9", 0, 0, false, "Datastore bulunamadı: ds9"},
		{"hata", errUsage, noTasks, "s", "", 0, 0, false, "Datastore ds1 hatası: unable to open chunk store"},
		{"gorev", okUsage, badTasks, "s", "", 0, 24, false, "son 24 saatte 1 başarısız görev (backup ds1:vm/100: backup failed: connection lost)"},
		{"gorev suzgec", okUsage, badTasks, "s", "ds2", 0, 24, true, "1 görev uyarılı"},
		{"uzun gorev", okUsage, longTasks, "s", "", 0, 24, false, "1 başarısız görev (verify ds1"},
		{"esitleme", okUsage, syncTasks, "s", "ds1", 0, 24, false, "2 başarısız görev (syncjob uzak:ds2:ds1::es1: sync failed"},
		{"esitleme baska", okUsage, syncTasks, "s", "ds2", 0, 24, true, "çalışıyor"},
		{"gorev kapali", okUsage, badTasks, "s", "", 0, 0, true, "çalışıyor"},
		{"bos", `{"data":[]}`, noTasks, "s", "", 0, 0, false, "listesi boş"},
		{"anahtar", okUsage, noTasks, "x", "", 0, 0, false, "HTTP 401"},
		{"degil", `[1]`, noTasks, "s", "", 0, 0, false, "okunamadı"},
	}
	for _, tc := range cases {
		usage, tasks = tc.usage, tc.tasks
		cfg, _ := json.Marshal(PBSConfig{URL: srv.URL, TokenID: "b@pbs!t", TokenSecret: tc.key, Datastores: tc.stores, MaxUsedPct: tc.maxPct, FailedHours: tc.hours})
		r := pbsChecker{}.Check(context.Background(), cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	if d := now - 72*3600 - gotSince; d < -5 || d > 5 {
		t.Errorf("since %d", gotSince)
	}
	usage, tasks = okUsage, badTasks
	cfg, _ := json.Marshal(PBSConfig{URL: srv.URL, TokenID: "b@pbs!t", TokenSecret: "s", MaxUsedPct: 90, FailedHours: 24})
	r := pbsChecker{}.Check(context.Background(), cfg)
	en := i18n.Message("en", r.Message)
	if !strings.HasPrefix(en, "Proxmox Backup Server has problems: datastore ds2 95% full, limit 90%; failed tasks in the last 24 hours: 1 (backup ds1:vm/100: backup failed: connection lost); datastores 2; fullest ds2 95%; 1 tasks with warnings") {
		t.Errorf("en: %q", en)
	}
	perm = `{"data":{}}`
	if r = (pbsChecker{}).Check(context.Background(), cfg); r.Up || !strings.Contains(r.Message, "görevleri görünmüyor") {
		t.Errorf("yetkisiz: %+v", r)
	}
	usage, usageCode = "ENOENT: No such file or directory\n", 400
	if r = (pbsChecker{}).Check(context.Background(), cfg); r.Up || !strings.Contains(r.Message, "(HTTP 400): ENOENT: No such file") {
		t.Errorf("dizin yok: %+v", r)
	}
}

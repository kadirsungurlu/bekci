package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestDMSRef(t *testing.T) {
	arn := "arn:aws:dms:eu-central-1:123456789012:task:ABCDEFGHIJ1234567890"
	cases := []struct{ in, task, region string }{
		{"Siparis-CDC", "siparis-cdc", ""},
		{arn, arn, "eu-central-1"},
		{"https://eu-west-1.console.aws.amazon.com/dms/v2/home?region=eu-west-1#taskDetails/siparis-cdc", "siparis-cdc", "eu-west-1"},
	}
	for _, c := range cases {
		tk, r, ok := dmsRef(c.in)
		if !ok || tk != c.task || r != c.region {
			t.Fatalf("%s: %q %q %v", c.in, tk, r, ok)
		}
	}
	for _, bad := range []string{"1gorev", "gorev--x", "gorev-", "gorev x", "arn:aws:dms:eu-central-1:1:task:ABC", "https://example.com/#taskDetails/gorev"} {
		if _, _, ok := dmsRef(bad); ok {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
	if _, err := (dmsChecker{}).Normalize(json.RawMessage(`{"task":"gorev","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"g"}`)); err == nil {
		t.Fatal("bölgesiz tanımlayıcı reddedilmeli")
	}
}

func TestDMSVerdict(t *testing.T) {
	now := time.Now()
	c := DMSConfig{Task: "gorev"}
	tk := func(st, stop, msg string, errored int) dmsTask {
		x := dmsTask{ReplicationTaskIdentifier: "gorev", Status: st, StopReason: stop, LastFailureMessage: msg, MigrationType: "full-load-and-cdc"}
		x.ReplicationTaskStats = &struct {
			FullLoadProgressPercent int `json:"FullLoadProgressPercent"`
			TablesErrored           int `json:"TablesErrored"`
		}{100, errored}
		return x
	}
	cases := []struct {
		t   dmsTask
		ok  bool
		has string
	}{
		{tk("running", "", "", 0), true, "çalışıyor"},
		{tk("running", "", "", 2), false, "2 tablo hata"},
		{tk("stopped", "Stop Reason FULL_LOAD_ONLY_FINISHED", "", 0), true, "tam yüklemesi tamamlandı"},
		{tk("stopped", "Stop Reason FATAL_ERROR", "Hedef tabloya yazılamadı", 0), false, "hata nedeniyle durdu (FATAL_ERROR): Hedef"},
		{tk("stopped", "Stop Reason NORMAL", "", 0), false, "durduruldu (NORMAL)"},
		{tk("ready", "", "", 0), false, "başlatılmamış"},
		{tk("failed", "", "Kaynağa bağlanılamadı", 0), false, "failed durumunda: Kaynağa"},
		{tk("starting", "", "", 0), true, "bekleniyor"},
	}
	for _, k := range cases {
		ok, msg := dmsVerdict(k.t, c, time.Time{}, now)
		if ok != k.ok || !strings.Contains(msg, k.has) {
			t.Fatalf("%s/%s: %v %s", k.t.Status, k.t.StopReason, ok, msg)
		}
	}
	c.StoppedOK = true
	if ok, _ := dmsVerdict(tk("stopped", "Stop Reason NORMAL", "", 0), c, time.Time{}, now); !ok {
		t.Fatal("stopped_ok durdurulanı geçirmeli")
	}
	if ok, _ := dmsVerdict(tk("stopped", "Stop Reason RECOVERABLE_ERROR", "", 0), c, time.Time{}, now); ok {
		t.Fatal("hatayla duran stopped_ok ile de düşmeli")
	}
	c.TransientMaxMin = 10
	if ok, msg := dmsVerdict(tk("modifying", "", "", 0), c, now.Add(-15*time.Minute), now); ok || !strings.Contains(msg, "15 dakikadır modifying") {
		t.Fatalf("geçici sınır: %v %s", ok, msg)
	}
}

func TestDMSCheck(t *testing.T) {
	var body, gotBody string
	code := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 512)
		n, _ := r.Body.Read(b)
		gotBody = string(b[:n])
		if r.Method != http.MethodPost || r.Header.Get("X-Amz-Target") != "AmazonDMSv20160101.DescribeReplicationTasks" || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/dms/aws4_request") {
			w.WriteHeader(400)
			return
		}
		if code != 0 {
			w.WriteHeader(code)
		}
		w.Write([]byte(body))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	ch := dmsChecker{}
	run := func(task string) Result {
		cfg := `{"task":"` + task + `","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize: %v", err)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	body = `{"ReplicationTasks":[{"ReplicationTaskIdentifier":"siparis-cdc","ReplicationTaskArn":"arn:aws:dms:eu-central-1:123456789012:task:ABC","Status":"running","MigrationType":"cdc","ReplicationTaskStats":{"TablesErrored":0}}]}`
	r := run("siparis-cdc")
	if !r.Up || r.Message != "DMS: siparis-cdc [cdc] görevi çalışıyor" || gotBody != `{"Filters":[{"Name":"replication-task-id","Values":["siparis-cdc"]}],"WithoutSettings":true}` {
		t.Fatalf("çalışıyor: %+v %s", r, gotBody)
	}
	if en(r) != "DMS: task siparis-cdc [cdc] is running" {
		t.Fatalf("en: %s", en(r))
	}
	if ch.Target(json.RawMessage(`{"task":"siparis-cdc","region":"eu-central-1"}`)) != "DMS siparis-cdc (eu-central-1)" {
		t.Fatal("hedef")
	}
	r = run("arn:aws:dms:eu-central-1:123456789012:task:ABC")
	if !r.Up || !strings.Contains(gotBody, `"replication-task-arn"`) {
		t.Fatalf("arn: %+v %s", r, gotBody)
	}
	body = `{"ReplicationTasks":[{"ReplicationTaskIdentifier":"siparis-cdc","Status":"failed","LastFailureMessage":"Last Error Task error notification received.\nikinci satir"}]}`
	r = run("siparis-cdc")
	if r.Up || r.Message != "DMS: siparis-cdc görevi failed durumunda: Last Error Task error notification received." {
		t.Fatalf("failed: %+v", r)
	}
	if en(r) != "DMS: task siparis-cdc is in state failed: Last Error Task error notification received." {
		t.Fatalf("en: %s", en(r))
	}
	code, body = 400, `{"__type":"ResourceNotFoundFault","message":"No Tasks found matching provided filters"}`
	if r = run("siparis-cdc"); r.Up || r.Message != "DMS: siparis-cdc görevi eu-central-1 bölgesinde bulunamadı" || en(r) != "DMS: task siparis-cdc was not found in region eu-central-1" {
		t.Fatalf("bulunamadı: %+v %s", r, en(r))
	}
	code, body = 400, `{"__type":"AccessDeniedFault"}`
	if r = run("siparis-cdc"); r.Up || !strings.Contains(r.Message, "dms:DescribeReplicationTasks") {
		t.Fatalf("erişim: %+v", r)
	}
	code, body = 0, `{"ReplicationTasks":[{"ReplicationTaskIdentifier":"baska","Status":"running"}]}`
	if r = run("siparis-cdc"); r.Up || !strings.Contains(r.Message, "bulunamadı") {
		t.Fatalf("başka görev: %+v", r)
	}
	code, body = 0, `<html></html>`
	if r = run("siparis-cdc"); r.Up || !strings.Contains(r.Message, "gibi görünmüyor") {
		t.Fatalf("html: %+v", r)
	}
}

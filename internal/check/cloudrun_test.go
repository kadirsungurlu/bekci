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

func TestCloudRunCheck(t *testing.T) {
	body, status := `{}`, 200
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"access_token":"ya29.run","expires_in":3599}`))
	})
	mux.HandleFunc("GET /v2/projects/demo-proj-1/locations/europe-west1/services/web-api", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ya29.run" {
			w.WriteHeader(401)
			return
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	creds, _ := gcbTestKey(t, srv.URL+"/token")
	mk := func(extra string) json.RawMessage {
		raw, err := cloudRunChecker{}.Normalize(json.RawMessage(`{"service":"https://console.cloud.google.com/run/detail/europe-west1/web-api/metrics?project=demo-proj-1","credentials":` + jsonStr(creds) + `,"api_url":"` + srv.URL + `"` + extra + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	raw := mk("")
	var c CloudRunConfig
	json.Unmarshal(raw, &c)
	if c.Project != "demo-proj-1" || c.Location != "europe-west1" || c.Service != "web-api" {
		t.Fatalf("konsol adresi: %+v", c)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }
	run := func(rw json.RawMessage, b string, st int) Result {
		body, status = b, st
		return cloudRunChecker{}.Check(context.Background(), rw)
	}
	rev := `"latestReadyRevision":"projects/demo-proj-1/locations/europe-west1/services/web-api/revisions/web-api-00007-abc"`
	r := run(raw, `{"name":"x","terminalCondition":{"type":"Ready","state":"CONDITION_SUCCEEDED"},`+rev+`,"latestCreatedRevision":"projects/p/locations/l/services/web-api/revisions/web-api-00007-abc"}`, 200)
	if !r.Up || !strings.Contains(r.Message, "web-api hazır, sürüm web-api-00007-abc") || !strings.Contains(en(r), "ready, revision") {
		t.Fatalf("hazır: %+v %s", r, en(r))
	}
	notReady := `{"name":"x","terminalCondition":{"type":"Ready","state":"CONDITION_SUCCEEDED"},` + rev + `,"latestCreatedRevision":"x/revisions/web-api-00008-def"}`
	r = run(raw, notReady, 200)
	if !r.Up || !strings.Contains(r.Message, "son oluşturulan sürüm web-api-00008-def hazır değil") || strings.Contains(en(r), "hazır") {
		t.Fatalf("bilgi: %+v %s", r, en(r))
	}
	r = run(mk(`,"revision_down":true`), notReady, 200)
	if r.Up || !strings.Contains(r.Message, "trafik web-api-00007-abc sürümünde") || strings.Contains(en(r), "sürüm") {
		t.Fatalf("revision_down: %+v %s", r, en(r))
	}
	r = run(raw, `{"name":"x","reconciling":true,"terminalCondition":{"state":"CONDITION_FAILED"},`+rev+`}`, 200)
	if !r.Up || !strings.Contains(r.Message, "güncelleniyor") || strings.Contains(en(r), "güncel") {
		t.Fatalf("süren: %+v %s", r, en(r))
	}
	r = run(raw, `{"name":"x","terminalCondition":{"type":"Ready","state":"CONDITION_FAILED","message":"Revision 'web-api-00008-def' is not ready and cannot serve traffic. The user-provided container failed to start.\nLogs: ..."}}`, 200)
	if r.Up || !strings.Contains(r.Message, "hazır değil: Revision 'web-api-00008-def' is not ready") || strings.Contains(r.Message, "Logs") || !strings.Contains(en(r), "not ready") {
		t.Fatalf("başarısız: %+v %s", r, en(r))
	}
	r = run(raw, `{"name":"x","terminalCondition":{"state":"CONDITION_FAILED","reason":"CONTAINER_MISSING"}}`, 200)
	if r.Up || !strings.Contains(r.Message, "CONTAINER_MISSING") {
		t.Fatalf("neden: %+v", r)
	}
	r = run(raw, `{"name":"x"}`, 200)
	if r.Up || !strings.Contains(r.Message, "bilinmiyor") || strings.Contains(en(r), "bilin") {
		t.Fatalf("bilinmeyen: %+v %s", r, en(r))
	}
	for _, tc := range []struct {
		b    string
		st   int
		want string
	}{
		{`{"error":{"status":"NOT_FOUND","message":"x"}}`, 404, "bulunamadı"},
		{`{"error":{"status":"PERMISSION_DENIED","message":"Cloud Run Admin API has not been used in project"}}`, 403, "etkin değil"},
		{`{"error":{"status":"PERMISSION_DENIED","message":"denied"}}`, 403, "run.services.get"},
		{`{"error":{"status":"INVALID_ARGUMENT","message":"bad name"}}`, 400, "reddedildi: bad name"},
		{``, 429, "istek sınırı"},
		{``, 302, "yönlendirme"},
		{`<html>`, 200, "gibi görünmüyor"},
		{`{}`, 200, "gibi görünmüyor"},
		{`oops`, 500, "gibi görünmüyor"},
	} {
		r = run(raw, tc.b, tc.st)
		if r.Up || !strings.Contains(r.Message, tc.want) || en(r) == r.Message {
			t.Fatalf("%d %s: %+v %s", tc.st, tc.b, r, en(r))
		}
	}
	r = run(raw, ``, 401)
	if r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("401: %+v", r)
	}
	if got := (cloudRunChecker{}).Target(raw); got != "web-api (europe-west1, demo-proj-1)" {
		t.Fatalf("hedef: %s", got)
	}
}

func TestCloudRunNormalize(t *testing.T) {
	creds, _ := gcbTestKey(t, "https://oauth2.googleapis.com/token")
	norm := func(s string) error {
		_, err := cloudRunChecker{}.Normalize(json.RawMessage(s))
		return err
	}
	ok := `"credentials":` + jsonStr(creds)
	for _, s := range []string{
		`{"location":"europe-west1","service":"web"}`,
		`{` + ok + `,"service":"web"}`,
		`{` + ok + `,"location":"global","service":"web"}`,
		`{` + ok + `,"location":"europe-west1"}`,
		`{` + ok + `,"location":"europe-west1","service":"Web_API"}`,
		`{` + ok + `,"location":"europe-west1","service":"web-"}`,
		`{` + ok + `,"location":"europe-west1","service":"web","project":"X"}`,
		`{` + ok + `,"location":"europe-west1","service":"web","api_url":"https://run.googleapis.com/v2"}`,
		`{"credentials":"{}","location":"europe-west1","service":"web"}`,
	} {
		if norm(s) == nil {
			t.Fatalf("geçmemeliydi: %s", s)
		}
	}
	if err := norm(`{` + ok + `,"location":"US-Central1","service":"web","project":"diger-proje-9"}`); err != nil {
		t.Fatal(err)
	}
	if p, l, s := gcrFromURL("https://console.cloud.google.com/run/detail/us-central1/api/revisions?project=p1-abc"); p != "p1-abc" || l != "us-central1" || s != "api" {
		t.Fatalf("adres: %s %s %s", p, l, s)
	}
}

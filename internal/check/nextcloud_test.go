package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNextcloudNormalize(t *testing.T) {
	n, err := (nextcloudChecker{}).Normalize(json.RawMessage(`{"url":" https://bulut.example.com/nextcloud/status.php ","token":" abc ","min_free_gb":5}`))
	if err != nil {
		t.Fatal(err)
	}
	var c NextcloudConfig
	json.Unmarshal(n, &c)
	if c.URL != "https://bulut.example.com/nextcloud" || c.Token != "abc" || c.MinFreeGB != 5 {
		t.Errorf("%+v", c)
	}
	for _, s := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","min_free_gb":-1}`, `{"url":"http://x","min_free_gb":5}`, `{"url":"http://x","updates_down":true}`,
		`{"url":"http://x","token":"a\nb"}`} {
		if _, err := (nextcloudChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestNextcloudVerdict(t *testing.T) {
	yes, no := true, false
	ok := nextcloudStatus{Installed: &yes, VersionString: "30.0.2", ProductName: "Nextcloud"}
	for _, tc := range []struct {
		st   nextcloudStatus
		want string
	}{
		{nextcloudStatus{Installed: &no, VersionString: "30.0.2"}, "kurulum tamamlanmamış"},
		{nextcloudStatus{Installed: &yes, Maintenance: true, VersionString: "30.0.2"}, "bakım kipinde"},
		{nextcloudStatus{Installed: &yes, NeedsDbUpgrade: true, VersionString: "30.0.2"}, "occ upgrade"},
	} {
		if r := nextcloudVerdict(NextcloudConfig{}, tc.st, nil, 1); r.Up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%+v", r)
		}
	}
	if r := nextcloudVerdict(NextcloudConfig{}, ok, nil, 1); !r.Up || r.Message != "Nextcloud 30.0.2 çalışıyor" {
		t.Errorf("%+v", r)
	}
	sys := &nextcloudSys{Free: 3 << 30, AppUpdates: 2, Core: "30.0.3"}
	if r := nextcloudVerdict(NextcloudConfig{MinFreeGB: 5}, ok, sys, 1); r.Up || r.Message != "Nextcloud 30.0.2: boş alan 3.0 GB (sınır 5.0 GB)" {
		t.Errorf("%+v", r)
	}
	if r := nextcloudVerdict(NextcloudConfig{MinFreeGB: 2}, ok, sys, 1); !r.Up || r.Message != "Nextcloud 30.0.2 çalışıyor; boş alan 3.0 GB; çekirdek güncellemesi 30.0.3; uygulama güncellemesi: 2" {
		t.Errorf("%+v", r)
	}
	if r := nextcloudVerdict(NextcloudConfig{UpdatesDown: true}, ok, sys, 1); r.Up || r.Message != "Nextcloud 30.0.2: çekirdek güncellemesi 30.0.3; uygulama güncellemesi: 2" {
		t.Errorf("%+v", r)
	}
}

func TestNextcloudCheck(t *testing.T) {
	maint := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/nc/status.php":
			w.Write([]byte(`{"installed":true,"maintenance":` + map[bool]string{true: "true", false: "false"}[maint] + `,"needsDbUpgrade":false,"version":"30.0.2.2","versionstring":"30.0.2","edition":"","productname":"Nextcloud","extendedSupport":false}`))
		case "/nc/ocs/v2.php/apps/serverinfo/api/v1/info":
			if r.Header.Get("NC-Token") != "gizli" || r.URL.Query().Get("skipUpdate") != "false" {
				w.WriteHeader(401)
				return
			}
			w.Write([]byte(`{"ocs":{"meta":{"status":"ok"},"data":{"nextcloud":{"system":{"version":"30.0.2.2","freespace":10737418240,"apps":{"num_installed":50,"num_updates_available":1},"update":{"lastupdatedat":0,"available":false}}}}}}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := (nextcloudChecker{}).Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return (nextcloudChecker{}).Check(context.Background(), raw)
	}
	if r := run(`{"url":"` + srv.URL + `/nc","token":"gizli","min_free_gb":5}`); !r.Up || r.Message != "Nextcloud 30.0.2 çalışıyor; boş alan 10.0 GB; uygulama güncellemesi: 1" {
		t.Errorf("%+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/nc","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Errorf("%+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `"}`); r.Up || !strings.Contains(r.Message, "status.php gibi") {
		t.Errorf("%+v", r)
	}
	maint = true
	if r := run(`{"url":"` + srv.URL + `/nc"}`); r.Up || !strings.Contains(r.Message, "bakım kipinde") {
		t.Errorf("%+v", r)
	}
}

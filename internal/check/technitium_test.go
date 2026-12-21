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

func TestTechnitiumCheck(t *testing.T) {
	stats := `{"response":{"stats":{"totalQueries":1000,"totalNoError":900,"totalServerFailure":20,"totalBlocked":50}},"status":"ok"}`
	next := time.Now().Add(20 * time.Hour).UTC().Format(time.RFC3339)
	settings := `{"response":{"version":"13.2","blockListUrls":["https://x/list.txt"],"blockListUpdateIntervalHours":24,"blockListNextUpdatedOn":"` + next + `"},"status":"ok"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("token") != "belirtec" {
			w.Write([]byte(`{"status":"invalid-token","errorMessage":"Invalid token or session expired."}`))
			return
		}
		switch r.URL.Path {
		case "/api/dashboard/stats/get":
			if r.URL.Query().Get("type") != "LastHour" {
				w.Write([]byte(`{"status":"error","errorMessage":"bad type"}`))
				return
			}
			w.Write([]byte(stats))
		case "/api/user/session/get":
			w.Write([]byte(`{"displayName":"a","info":{"version":"13.2"},"status":"ok"}`))
		case "/api/settings/get":
			w.Write([]byte(settings))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := technitiumChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return technitiumChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/api/","token":"belirtec"`
	want := "Technitium çalışıyor: son 1 saatte 1000 sorgu, %2.0 sunucu hatası, 50 engellendi; Technitium sürümü 13.2"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("yalın: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Technitium running: 1000 queries in the last hour, 2.0% server failure, 50 blocked; Technitium version 13.2" {
		t.Fatalf("çeviri: %q", en)
	}
	bad := "Technitium son 1 saatte 20/1000 sorguda sunucu hatası verdi (%2.0, sınır %1)"
	if r := run(base + `,"max_fail_pct":1}`); r.Up || r.Message != bad {
		t.Fatalf("oran: %+v", r)
	}
	if en := i18n.Message("en", bad); en != "Technitium returned server failure for 20/1000 queries in the last hour (2.0%, limit 1%)" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"max_fail_pct":0}`); !r.Up {
		t.Fatalf("oran kapalı: %+v", r)
	}
	if r := run(base + `,"max_blocklist_age_h":48}`); !r.Up || !strings.Contains(r.Message, "; Blok listesi 4 saat önce güncellendi; Technitium sürümü 13.2") {
		t.Fatalf("blok listesi: %+v", r)
	}
	old := "Technitium blok listesi 4 saattir güncellenmedi (sınır 2 saat)"
	if r := run(base + `,"max_blocklist_age_h":2}`); r.Up || r.Message != old {
		t.Fatalf("eski liste: %+v", r)
	}
	if en := i18n.Message("en", old); en != "The Technitium block list has not been updated for 4 hours (limit 2 hours)" {
		t.Fatalf("çeviri: %q", en)
	}
	settings = `{"response":{"version":"13.2","blockListUrls":[]},"status":"ok"}`
	if r := run(base + `,"max_blocklist_age_h":2}`); !r.Up || !strings.Contains(r.Message, "Blok listesi tanımlı değil") {
		t.Fatalf("liste yok: %+v", r)
	}
	settings = `{"status":"error","errorMessage":"Access was denied."}`
	if r := run(base + `,"max_blocklist_age_h":2}`); r.Up || r.Message != "Technitium ayarları okunamadı: Technitium hatası: Access was denied." {
		t.Fatalf("ayar izni: %+v", r)
	}
	stats = `{"response":{"stats":{"totalQueries":5,"totalServerFailure":5}},"status":"ok"}`
	if r := run(base + `}`); !r.Up || !strings.HasPrefix(r.Message, "Technitium çalışıyor: son 1 saatte 5 sorgu (oran için az)") {
		t.Fatalf("az sorgu: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "belirtecini reddetti") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("belirteç: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/x","token":"belirtec"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("404: %+v", r)
	}
	srv.Close()
	if r := run(base + `}`); r.Up || strings.Contains(r.Message, "belirtec") {
		t.Fatalf("bağlantı hatası belirteci sızdırmamalı: %+v", r)
	}
}

func TestTechnitiumNormalize(t *testing.T) {
	for _, cfg := range []string{
		`{"url":"","token":"a"}`,
		`{"url":"ftp://a","token":"a"}`,
		`{"url":"https://u:p@a","token":"a"}`,
		`{"url":"https://a?x=1","token":"a"}`,
		`{"url":"https://a","token":""}`,
		`{"url":"https://a","token":"a b"}`,
		`{"url":"https://a","token":"a","max_fail_pct":101}`,
		`{"url":"https://a","token":"a","max_blocklist_age_h":-1}`,
	} {
		if _, err := (technitiumChecker{}).Normalize(json.RawMessage(cfg)); err == nil {
			t.Errorf("kabul edilmemeli: %s", cfg)
		}
	}
}

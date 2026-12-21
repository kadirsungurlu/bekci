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

func TestDuplicatiCheck(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	duplicatiNow = func() time.Time { return now }
	defer func() { duplicatiNow = time.Now }()
	backups := `[
{"Backup":{"ID":"1","Name":"Belgeler","Metadata":{"LastBackupDate":"20261221T020000Z","LastBackupFinished":"20261221T021500Z"}}},
{"Backup":{"ID":"2","Name":"Fotoğraflar","Metadata":{"LastBackupDate":"20261218T020000Z"}}},
{"Backup":{"ID":"3","Name":"Veritabanı","Metadata":{"LastBackupFinished":"2026-12-21T03:00:00Z","LastErrorDate":"20261221T040000Z","LastErrorMessage":"disk dolu"}}},
{"Backup":{"ID":"4","Name":"","Metadata":{}}}]`
	open := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/auth/login":
			var b struct{ Password string }
			json.NewDecoder(r.Body).Decode(&b)
			if b.Password != "gizli1" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"AccessToken":"tok123"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/backups":
			if !open && r.Header.Get("Authorization") != "Bearer tok123" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Write([]byte(backups))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := duplicatiChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return duplicatiChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/ngclient/","password":"gizli1"`
	want := "Duplicati: 2 iş bayat, 1 iş hatalı: Fotoğraflar, Veritabanı, #4"
	if r := run(base + `}`); r.Up || r.Message != want {
		t.Fatalf("bayat: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Duplicati: 2 jobs stale, 1 jobs failed: Fotoğraflar, Veritabanı, #4" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"max_age_h":96,"max_stale":1}`); r.Up || r.Message != "Duplicati: 1 iş bayat, 1 iş hatalı: Veritabanı, #4" {
		t.Fatalf("yaş: %+v", r)
	}
	if r := run(base + `,"backups":"Belge*, 2"}`); r.Up || !strings.Contains(r.Message, "1 iş bayat, 0 iş hatalı: Fotoğraflar") {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"backups":"Belgeler"}`); !r.Up || r.Message != "Duplicati: 1 iş, 0 bayat, 0 hatalı" {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if r := run(base + `,"backups":"yok"}`); r.Up || r.Message != "Duplicati: süzgece uyan yedek işi yok" {
		t.Fatalf("süzgeç boş: %+v", r)
	}
	r := run(`{"url":"` + srv.URL + `","password":"yanlis"}`)
	if r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("yanlış parola: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `"}`); r.Up || !strings.Contains(r.Message, "parolasını") {
		t.Fatalf("parolasız: %+v", r)
	}
	open = true
	if r := run(`{"url":"` + srv.URL + `","backups":"1"}`); !r.Up {
		t.Fatalf("parolasız açık: %+v", r)
	}
}

func TestDuplicatiNormalize(t *testing.T) {
	raw, err := duplicatiChecker{}.Normalize(json.RawMessage(`{"url":"https://yedek.ornek.com:8200/api/v1/backups"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c DuplicatiConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://yedek.ornek.com:8200" || c.MaxAgeH != 26 || c.MaxStale != 0 {
		t.Fatalf("%+v", c)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://a:b@x"}`, `{"url":"http://x","max_age_h":-1}`} {
		if _, err := (duplicatiChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
}

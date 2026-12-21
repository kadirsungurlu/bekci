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

func TestUrBackupCheck(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	urbackupNow = func() time.Time { return now }
	defer func() { urbackupNow = time.Now }()
	h := func(d time.Duration) int64 { return now.Add(-d).Unix() }
	status, _ := json.Marshal(map[string]any{"status": []map[string]any{
		{"name": "web1", "lastbackup": h(2 * time.Hour), "file_ok": true, "image_ok": false, "lastbackup_image": 0},
		{"name": "web2", "lastbackup": h(50 * time.Hour), "file_ok": true},
		{"name": "db1", "lastbackup": h(3 * time.Hour), "file_ok": false},
		{"name": "eski", "lastbackup": 0, "file_ok": false, "delete_pending": "1"},
		{"name": "yeni", "lastbackup": 0, "file_ok": false},
	}})
	anon := false
	const rounds = 1000
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/x" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		r.ParseForm()
		w.Header().Set("Content-Type", "application/json; charset=UTF-8")
		switch r.URL.Query().Get("a") {
		case "login":
			if anon {
				w.Write([]byte(`{"success":true,"session":"s1"}`))
				return
			}
			if r.PostForm.Get("ses") == "s1" && r.PostForm.Get("username") == "admin" && r.PostForm.Get("password") == urbackupHash("tuz", "rnd1", "gizli1", rounds) {
				w.Write([]byte(`{"success":true}`))
				return
			}
			w.Write([]byte(`{"success":false}`))
		case "salt":
			if r.PostForm.Get("username") != "admin" {
				w.Write([]byte(`{"error":0}`))
				return
			}
			w.Write([]byte(`{"ses":"s1","salt":"tuz","rnd":"rnd1","pbkdf2_rounds":1000}`))
		case "status":
			if r.PostForm.Get("ses") != "s1" {
				w.Write([]byte(`{"error":1}`))
				return
			}
			w.Write(status)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := urbackupChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return urbackupChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/x","username":"admin","password":"gizli1"`
	want := "UrBackup: 2 istemci bayat, 1 istemci hatalı: web2, db1, yeni"
	if r := run(base + `}`); r.Up || r.Message != want {
		t.Fatalf("bayat: %+v", r)
	}
	if en := i18n.Message("en", want); en != "UrBackup: 2 clients stale, 1 clients with errors: web2, db1, yeni" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"max_age_h":72,"max_stale":2}`); !r.Up || r.Message != "UrBackup: 4 istemci, 1 bayat, 1 hatalı" {
		t.Fatalf("yaş: %+v", r)
	}
	if en := i18n.Message("en", "UrBackup: 4 istemci, 1 bayat, 1 hatalı"); en != "UrBackup: 4 clients, 1 stale, 1 with errors" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"clients":"web1"}`); !r.Up {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"clients":"web1","check_images":true}`); r.Up || r.Message != "UrBackup: 1 istemci bayat, 0 istemci hatalı: web1" {
		t.Fatalf("görüntü: %+v", r)
	}
	if r := run(base + `,"clients":"db*"}`); r.Up || !strings.Contains(r.Message, "db1") {
		t.Fatalf("önek: %+v", r)
	}
	if r := run(base + `,"clients":"yok"}`); r.Up || r.Message != "UrBackup: süzgece uyan istemci yok" {
		t.Fatalf("yok: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","username":"admin","password":"yanlis"}`); r.Up || r.Message != "UrBackup girişi reddetti: kullanıcı adı ya da parola yanlış" {
		t.Fatalf("parola: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","username":"kim"}`); r.Up || !strings.Contains(r.Message, "kullanıcıyı tanımadı") {
		t.Fatalf("kullanıcı: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `"}`); r.Up || !strings.Contains(r.Message, "anonim") {
		t.Fatalf("anonim kapalı: %+v", r)
	}
	anon = true
	if r := run(`{"url":"` + srv.URL + `","max_stale":5}`); !r.Up {
		t.Fatalf("anonim: %+v", r)
	}
	for _, m := range []string{"UrBackup girişi reddetti: kullanıcı adı ya da parola yanlış", "UrBackup anonim erişime kapalı: kullanıcı adı ve parola girin", "UrBackup: süzgece uyan istemci yok"} {
		if i18n.Message("en", m) == m {
			t.Errorf("çeviri yok: %s", m)
		}
	}
	if r := run(`{"url":"` + srv.URL + `/baska"}`); r.Up || r.Message != "UrBackup yanıtı HTTP 404" {
		t.Fatalf("404: %+v", r)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x","max_age_h":9000}`, `{"url":"http://x","max_stale":-1}`, `{"url":"http://x?a=1"}`} {
		if _, err := (urbackupChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edildi: %s", bad)
		}
	}
	raw, _ := urbackupChecker{}.Normalize(json.RawMessage(`{"url":"https://u.ornek:55414/x"}`))
	var c UrBackupConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://u.ornek:55414" || c.MaxAgeH != 26 {
		t.Fatalf("normalize: %+v", c)
	}
}

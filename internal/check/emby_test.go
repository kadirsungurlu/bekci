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

func TestEmbyCheck(t *testing.T) {
	pub, pubCode := `{"Version":"4.8.10.0","ServerName":"ev"}`, 200
	tasks, restart := "", false
	hidden := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("X-Emby-Token")
		if r.URL.Path == "/emby/System/Info/Public" {
			if tok != "" {
				t.Errorf("genel uca anahtar gitmemeli")
			}
			w.WriteHeader(pubCode)
			w.Write([]byte(pub))
			return
		}
		if tok != "k1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/emby/System/Info":
			b, _ := json.Marshal(map[string]any{"Version": "4.8.10.0", "HasPendingRestart": restart})
			w.Write(b)
		case "/emby/ScheduledTasks":
			hidden = r.URL.Query().Get("IsHidden")
			w.Write([]byte(tasks))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := embyChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return embyChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/emby/"`
	if r := run(base + `}`); !r.Up || r.Message != "Emby çalışıyor; Emby sürümü 4.8.10.0" {
		t.Fatalf("kimliksiz: %+v", r)
	}
	if en := i18n.Message("en", "Emby çalışıyor; Emby sürümü 4.8.10.0"); en != "Emby running; Emby version 4.8.10.0" {
		t.Fatalf("çeviri: %q", en)
	}
	pub = "<html>"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "Emby değil") {
		t.Fatalf("html: %+v", r)
	}
	pubCode = 503
	if r := run(base + `}`); r.Up || r.Message != "Emby yanıtı HTTP 503" {
		t.Fatalf("503: %+v", r)
	}
	pub, pubCode = `{"Version":"4.8.10.0"}`, 200
	task := func(name, key, state, status string) string {
		m := map[string]any{"Name": name, "Key": key, "State": state}
		if status != "" {
			m["LastExecutionResult"] = map[string]string{"Status": status}
		}
		b, _ := json.Marshal(m)
		return string(b)
	}
	tasks = "[" + task("Scan media library", "RefreshLibrary", "Running", "Completed") + "," + task("Cache file cleanup", "DeleteCacheFiles", "Idle", "") + "," + task("Thumbnail image extraction", "RefreshChapterImages", "Idle", "Cancelled") + "]"
	key := base + `,"api_key":"k1"`
	if r := run(key + `}`); !r.Up || hidden != "false" || r.Message != "Emby çalışıyor: 3 görev, 1 çalışan, 0 başarısız; Emby sürümü 4.8.10.0" {
		t.Fatalf("temiz: %+v", r)
	}
	restart = true
	if r := run(key + `}`); !r.Up || !strings.Contains(r.Message, "; Emby yeniden başlatma bekliyor;") {
		t.Fatalf("restart ileti: %+v", r)
	}
	if en := i18n.Message("en", "Emby çalışıyor: 3 görev, 1 çalışan, 0 başarısız; Emby yeniden başlatma bekliyor; Emby sürümü 4.8.10.0"); en != "Emby running: 3 tasks, 1 running, 0 failed; Emby is waiting for a restart; Emby version 4.8.10.0" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(key + `,"restart_down":true}`); r.Up || r.Message != "Emby yeniden başlatma bekliyor" {
		t.Fatalf("restart_down: %+v", r)
	}
	restart = false
	tasks = "[" + task("Scan media library", "RefreshLibrary", "Idle", "Failed") + "," + task("Cache file cleanup", "DeleteCacheFiles", "Idle", "Aborted") + "," + task("Check for plugin updates", "PluginUpdates", "Idle", "Completed") + "]"
	if r := run(key + `}`); r.Up || r.Message != "Emby: 2 görev başarısız: Cache file cleanup, Scan media library" {
		t.Fatalf("başarısız: %+v", r)
	}
	if en := i18n.Message("en", "Emby: 2 görev başarısız: Cache file cleanup, Scan media library"); en != "Emby: 2 tasks failed: Cache file cleanup, Scan media library" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(key + `,"max_failed":2}`); !r.Up {
		t.Fatalf("sınır: %+v", r)
	}
	// Süzgeç verilince gizli görevler de istenir.
	if r := run(key + `,"tasks":"RefreshLib*"}`); r.Up || hidden != "" || r.Message != "Emby: 1 görev başarısız: Scan media library" {
		t.Fatalf("süzgeç anahtar: %+v", r)
	}
	if r := run(key + `,"tasks":"Check for plugin updates"}`); !r.Up {
		t.Fatalf("süzgeç ad: %+v", r)
	}
	if r := run(key + `,"tasks":"yok"}`); r.Up || r.Message != "Emby: süzgece uyan görev yok" {
		t.Fatalf("uymayan: %+v", r)
	}
	if r := run(base + `,"api_key":"yanlis"}`); r.Up || strings.Contains(r.Message, "yanlis") || !strings.Contains(r.Message, "401") {
		t.Fatalf("anahtar: %+v", r)
	}
	if en := i18n.Message("en", "Emby API anahtarı reddedildi (HTTP 401)"); en != "Emby rejected the API key (HTTP 401)" {
		t.Fatalf("çeviri: %q", en)
	}
}

func TestEmbyNormalize(t *testing.T) {
	for _, cfg := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x","tasks":"a"}`, `{"url":"http://x","restart_down":true}`, `{"url":"http://x","api_key":"a\"b"}`, `{"url":"http://x","max_failed":-1}`} {
		if _, err := (embyChecker{}).Normalize(json.RawMessage(cfg)); err == nil {
			t.Errorf("kabul edilmemeli: %s", cfg)
		}
	}
	raw, err := embyChecker{}.Normalize(json.RawMessage(`{"url":" https://medya.ornek.com:8096/web/index.html "}`))
	if err != nil || !strings.Contains(string(raw), `"url":"https://medya.ornek.com:8096"`) {
		t.Fatalf("%s %v", raw, err)
	}
}

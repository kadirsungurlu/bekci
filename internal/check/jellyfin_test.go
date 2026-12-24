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

func TestJellyfinCheck(t *testing.T) {
	health, healthCode := "Healthy", 200
	tasks, restart := "", false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/health":
			if auth != "" {
				t.Errorf("sağlık ucuna anahtar gitmemeli")
			}
			w.WriteHeader(healthCode)
			w.Write([]byte(health))
			return
		case "/System/Info/Public":
			w.Write([]byte(`{"Version":"10.10.7","ServerName":"ev"}`))
			return
		}
		if auth != `MediaBrowser Token="k1"` {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/System/Info":
			b, _ := json.Marshal(map[string]any{"Version": "10.10.7", "HasPendingRestart": restart})
			w.Write(b)
		case "/ScheduledTasks":
			w.Write([]byte(tasks))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := jellyfinChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return jellyfinChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/web/"`
	if r := run(base + `}`); !r.Up || r.Message != "Jellyfin çalışıyor; Jellyfin sürümü 10.10.7" {
		t.Fatalf("kimliksiz: %+v", r)
	}
	health = "<html>"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "Jellyfin değil") {
		t.Fatalf("html: %+v", r)
	}
	health, healthCode = "Unhealthy", 503
	if r := run(base + `}`); r.Up || r.Message != "Jellyfin sağlıksız: Unhealthy" {
		t.Fatalf("503: %+v", r)
	}
	health, healthCode = "Healthy", 200
	task := func(name, key, state, status string) string {
		m := map[string]any{"Name": name, "Key": key, "State": state}
		if status != "" {
			m["LastExecutionResult"] = map[string]string{"Status": status}
		}
		b, _ := json.Marshal(m)
		return string(b)
	}
	tasks = "[" + task("Scan Media Library", "RefreshLibrary", "Running", "Completed") + "," + task("Clean Cache", "DeleteCacheFiles", "Idle", "") + "," + task("Extract Chapter Images", "RefreshChapterImages", "Idle", "Cancelled") + "]"
	key := base + `,"api_key":"k1"`
	if r := run(key + `}`); !r.Up || r.Message != "Jellyfin çalışıyor: 3 görev, 1 çalışan, 0 başarısız; Jellyfin sürümü 10.10.7" {
		t.Fatalf("temiz: %+v", r)
	}
	restart = true
	if r := run(key + `}`); !r.Up || !strings.Contains(r.Message, "; Jellyfin yeniden başlatma bekliyor;") {
		t.Fatalf("restart ileti: %+v", r)
	}
	if en := i18n.Message("en", "Jellyfin çalışıyor: 3 görev, 1 çalışan, 0 başarısız; Jellyfin yeniden başlatma bekliyor; Jellyfin sürümü 10.10.7"); en != "Jellyfin running: 3 tasks, 1 running, 0 failed; Jellyfin is waiting for a restart; Jellyfin version 10.10.7" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(key + `,"restart_down":true}`); r.Up || r.Message != "Jellyfin yeniden başlatma bekliyor" {
		t.Fatalf("restart_down: %+v", r)
	}
	restart = false
	tasks = "[" + task("Scan Media Library", "RefreshLibrary", "Idle", "Failed") + "," + task("Clean Cache", "DeleteCacheFiles", "Idle", "Aborted") + "," + task("Optimize Database", "OptimizeDatabaseTask", "Idle", "Completed") + "]"
	if r := run(key + `}`); r.Up || r.Message != "Jellyfin: 2 görev başarısız: Clean Cache, Scan Media Library" {
		t.Fatalf("başarısız: %+v", r)
	}
	if en := i18n.Message("en", "Jellyfin: 2 görev başarısız: Clean Cache, Scan Media Library"); en != "Jellyfin: 2 tasks failed: Clean Cache, Scan Media Library" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(key + `,"max_failed":2}`); !r.Up {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(key + `,"tasks":"RefreshLib*"}`); r.Up || r.Message != "Jellyfin: 1 görev başarısız: Scan Media Library" {
		t.Fatalf("süzgeç anahtar: %+v", r)
	}
	if r := run(key + `,"tasks":"Optimize Database"}`); !r.Up {
		t.Fatalf("süzgeç ad: %+v", r)
	}
	if r := run(key + `,"tasks":"yok"}`); r.Up || r.Message != "Jellyfin: süzgece uyan görev yok" {
		t.Fatalf("uymayan: %+v", r)
	}
	if r := run(base + `,"api_key":"yanlis"}`); r.Up || strings.Contains(r.Message, "yanlis") || !strings.Contains(r.Message, "401") {
		t.Fatalf("anahtar: %+v", r)
	}
}

func TestJellyfinNormalize(t *testing.T) {
	for _, cfg := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x","tasks":"a"}`, `{"url":"http://x","restart_down":true}`, `{"url":"http://x","api_key":"a\"b"}`, `{"url":"http://x","max_failed":-1}`} {
		if _, err := (jellyfinChecker{}).Normalize(json.RawMessage(cfg)); err == nil {
			t.Errorf("kabul edilmemeli: %s", cfg)
		}
	}
	raw, err := jellyfinChecker{}.Normalize(json.RawMessage(`{"url":" https://medya.ornek.com/health "}`))
	if err != nil || !strings.Contains(string(raw), `"url":"https://medya.ornek.com"`) {
		t.Fatalf("%s %v", raw, err)
	}
	for in, want := range map[string]string{
		"https://m.ornek.com/web/#/home":                "https://m.ornek.com",
		"https://m.ornek.com/web/index.html#/dashboard": "https://m.ornek.com",
		"https://m.ornek.com/jf/web/#/details?id=1":     "https://m.ornek.com/jf",
	} {
		raw, err := jellyfinChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		if err != nil || !strings.Contains(string(raw), `"url":"`+want+`"`) {
			t.Errorf("%s: %s %v", in, raw, err)
		}
	}
}

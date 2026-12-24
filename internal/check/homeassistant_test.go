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

func TestHomeAssistantCheck(t *testing.T) {
	states := `[]`
	apiMsg := `{"message":"API running."}`
	config := `{"version":"2024.12.5","location_name":"Ev"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gizli.belirtec" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`401: Unauthorized`))
			return
		}
		if r.Method != http.MethodGet {
			t.Errorf("yöntem: %s", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/":
			w.Write([]byte(apiMsg))
		case "/api/config":
			w.Write([]byte(config))
		case "/api/states":
			w.Write([]byte(states))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := homeAssistantChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return homeAssistantChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/api/","token":"gizli.belirtec"`
	if r := run(base + `}`); !r.Up || r.Message != "Home Assistant çalışıyor: 0 varlık; Home Assistant sürümü 2024.12.5" {
		t.Fatalf("boş: %+v", r)
	}
	states = `[
		{"entity_id":"light.salon","state":"on"},
		{"entity_id":"sensor.sicaklik","state":"21.5"},
		{"entity_id":"button.yeniden","state":"unknown"}]`
	want := "Home Assistant çalışıyor: 3 varlık; bilinmeyen durumda 1; Home Assistant sürümü 2024.12.5"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Home Assistant is running: 3 entities; 1 in unknown state; Home Assistant version 2024.12.5" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"include_unknown":true}`); r.Up || r.Message != "Home Assistant: 1 varlık kullanılamıyor: button.yeniden" {
		t.Fatalf("include_unknown: %+v", r)
	}
	states = `[
		{"entity_id":"light.salon","state":"unavailable"},
		{"entity_id":"sensor.a","state":"unavailable"},
		{"entity_id":"sensor.b","state":"unavailable"},
		{"entity_id":"sensor.c","state":"unavailable"},
		{"entity_id":"sensor.d","state":"unavailable"},
		{"entity_id":"sensor.e","state":"unavailable"},
		{"entity_id":"switch.pompa","state":"off"}]`
	r := run(base + `}`)
	if r.Up || r.Message != "Home Assistant: 6 varlık kullanılamıyor: light.salon, sensor.a, sensor.b, sensor.c, sensor.d ve 1 varlık daha" {
		t.Fatalf("sorunlu: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Home Assistant: 6 entities unavailable: light.salon, sensor.a, sensor.b, sensor.c, sensor.d and 1 more entities" {
		t.Fatalf("çeviri down: %q", en)
	}
	if r := run(base + `,"max_unavailable":6}`); !r.Up || !strings.HasPrefix(r.Message, "Home Assistant çalışıyor: 7 varlık; kullanılamayan 6 (sınır 6)") {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"entities":"switch.*, light.salon"}`); r.Up || r.Message != "Home Assistant: 1 varlık kullanılamıyor: light.salon" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"entities":"switch.*"}`); !r.Up || !strings.HasPrefix(r.Message, "Home Assistant çalışıyor: 1 varlık") {
		t.Fatalf("süzgeç switch: %+v", r)
	}
	if r := run(base + `,"entities":"climate.*"}`); r.Up || r.Message != "Home Assistant: süzgece uyan varlık yok" {
		t.Fatalf("süzgeç yok: %+v", r)
	}
	r = run(`{"url":"` + srv.URL + `","token":"yanlis"}`)
	if r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("401: %+v", r)
	}
	if en := i18n.Message("en", r.Message); strings.Contains(en, "reddetti") {
		t.Fatalf("çeviri 401: %q", en)
	}
	config = `{"version":"2026.12.3","state":"NOT_RUNNING","safe_mode":false,"recovery_mode":true}`
	r = run(base + `}`)
	if r.Up || !strings.Contains(r.Message, "kurtarma kipinde") {
		t.Fatalf("kurtarma kipi: %+v", r)
	}
	assertEnglish(t, r.Message)
	config = `{"version":"2024.12.5","recovery_mode":false}`
	apiMsg = `{"message":"başka"}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("api değil: %+v", r)
	}
}

func TestHomeAssistantNormalize(t *testing.T) {
	raw, err := homeAssistantChecker{}.Normalize(json.RawMessage(`{"url":" http://ha.local:8123/api ","token":" abc "}`))
	var c HomeAssistantConfig
	json.Unmarshal(raw, &c)
	if err != nil || c.URL != "http://ha.local:8123" || c.Token != "abc" {
		t.Fatalf("normalize: %+v %v", c, err)
	}
	for _, bad := range []string{
		`{"url":"","token":"a"}`,
		`{"url":"ftp://x","token":"a"}`,
		`{"url":"https://u:p@x","token":"a"}`,
		`{"url":"https://x?a=1","token":"a"}`,
		`{"url":"https://x"}`,
		`{"url":"https://x","token":"a b"}`,
		`{"url":"https://x","token":"a","max_unavailable":-1}`,
		`{"url":"https://x","token":"a","entities":"se*nsor"}`,
	} {
		var h homeAssistantChecker
		if _, err := h.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçmemeliydi: %s", bad)
		}
	}
}

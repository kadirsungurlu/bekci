package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMonitorTry(t *testing.T) {
	var gotAuth string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"token":"abc123"}`)
		case "/me":
			gotAuth = r.Header.Get("Authorization")
			if gotAuth != "Bearer abc123" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			fmt.Fprint(w, "ok")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer up.Close()

	admin := setupAdmin(t)
	steps := func(second string) map[string]any {
		return map[string]any{"type": "http_steps", "interval": 60, "timeout": 10, "config": map[string]any{
			"secrets": map[string]any{"parola": "gizli1"},
			"steps": []any{
				map[string]any{"name": "login", "method": "POST", "url": up.URL + "/login", "body": "{{secret.parola}}",
					"extract": []any{map[string]any{"var": "token", "from": "json", "path": "token"}}},
				map[string]any{"name": "profil", "url": up.URL + second, "headers": "Authorization: Bearer {{token}}"},
			},
		}}
	}

	var res tryResult
	admin.mustDo("POST", "/api/monitors/try", steps("/me"), &res, 200)
	if !res.Up || gotAuth != "Bearer abc123" {
		t.Fatalf("başarılı deneme bekleniyordu: %+v auth=%q", res, gotAuth)
	}

	res = tryResult{}
	admin.mustDo("POST", "/api/monitors/try", steps("/yok"), &res, 200)
	if res.Up || res.Detail == nil || len(res.Detail.Steps) != 2 || res.Detail.Steps[1].OK {
		t.Fatalf("2. adımda düşen deneme bekleniyordu: %+v", res)
	}
	if !strings.Contains(res.Message, "2/2") {
		t.Fatalf("ileti adım numarası içermeli: %q", res.Message)
	}

	// Kayıtlı monitör: maskeli sır kayıttan tamamlanır; ana makine değişirse 400.
	var m monitorView
	saved := steps("/me")
	saved["name"] = "Adımlı"
	admin.mustDo("POST", "/api/monitors", saved, &m, 201)
	var gotD struct {
		Monitor monitorView `json:"monitor"`
	}
	admin.mustDo("GET", fmt.Sprintf("/api/monitors/%d", m.ID), nil, &gotD, 200)
	got := gotD.Monitor
	if strings.Contains(string(got.Config), "gizli1") {
		t.Fatal("kayıtlı yapılandırma maskeli değil")
	}
	body := map[string]any{"id": m.ID, "type": "http_steps", "interval": 60, "timeout": 10, "config": got.Config}
	res = tryResult{}
	admin.mustDo("POST", "/api/monitors/try", body, &res, 200)
	if !res.Up {
		t.Fatalf("maskeli kayıtla deneme düştü: %+v", res)
	}
	moved := strings.ReplaceAll(string(got.Config), strings.TrimPrefix(up.URL, "http://"), "baska.ornek:81")
	body["config"] = json.RawMessage(moved)
	admin.mustDo("POST", "/api/monitors/try", body, nil, 400)

	// Push/grup denenemez; editör iç hedefe içerik denetimiyle deneyemez.
	admin.mustDo("POST", "/api/monitors/try", map[string]any{"type": "push"}, nil, 400)
	editor, _ := admin.newUser("editor", "editor", nil)
	editor.mustDo("POST", "/api/monitors/try", map[string]any{"type": "http", "interval": 60,
		"config": map[string]any{"url": "http://127.0.0.1:9/admin", "keyword": "secret"}}, nil, 403)
	viewer, _ := admin.newUser("izleyici", "viewer", nil)
	viewer.mustDo("POST", "/api/monitors/try", steps("/me"), nil, 403)

	// Kullanıcı başına dakikada 10 deneme.
	code := 0
	for i := 0; i < 12 && code != 429; i++ {
		code = admin.do("POST", "/api/monitors/try", map[string]any{"type": "push"}, nil)
	}
	if code != 429 {
		t.Fatalf("hız sınırı devreye girmedi: %d", code)
	}
}

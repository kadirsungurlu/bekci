package api

import (
	"fmt"
	"testing"
)

// GUV-O4c: iç hedefe içerik denetimi (anahtar kelime/JSON) yalnız yönetici.
func TestInternalContentAdminOnly(t *testing.T) {
	admin := setupAdmin(t)
	editor, _ := admin.newUser("editor", "editor", nil)
	mon := func(url, kw string) map[string]any {
		cfg := map[string]any{"url": url}
		if kw != "" {
			cfg["keyword"] = kw
		}
		return map[string]any{"name": "İç", "type": "http", "interval": 300, "config": cfg}
	}
	// Editör: iç hedef + anahtar kelime yasak; JSON yolu da.
	editor.mustDo("POST", "/api/monitors", mon("http://127.0.0.1:9/admin", "secret"), nil, 403)
	editor.mustDo("POST", "/api/monitors", mon("http://10.1.2.3/", "a"), nil, 403)
	editor.mustDo("POST", "/api/monitors", mon("http://localhost/", "a"), nil, 403)
	editor.mustDo("POST", "/api/monitors", map[string]any{"name": "J", "type": "http", "interval": 300,
		"config": map[string]any{"url": "http://[::1]/", "json_path": "$.a", "json_op": "==", "json_expected": "1"}}, nil, 403)
	// Editör: iç hedef içerik denetimsiz ve dış hedef anahtar kelimeyle serbest.
	editor.mustDo("POST", "/api/monitors", mon("http://127.0.0.1:9/", ""), nil, 201)
	editor.mustDo("POST", "/api/monitors", mon("http://93.184.216.34/", "Example"), nil, 201)
	// Yönetici serbest; editör bu izleyicinin adını değiştirebilir ama
	// anahtar kelimeyi değiştiremez.
	var m monitorView
	admin.mustDo("POST", "/api/monitors", mon("http://127.0.0.1:9/admin", "secret"), &m, 201)
	upd := mon("http://127.0.0.1:9/admin", "secret")
	upd["name"] = "Yeni ad"
	editor.mustDo("PUT", fmt.Sprintf("/api/monitors/%d", m.ID), upd, nil, 200)
	editor.mustDo("PUT", fmt.Sprintf("/api/monitors/%d", m.ID), mon("http://127.0.0.1:9/admin", "secrex"), nil, 403)
	editor.mustDo("PUT", fmt.Sprintf("/api/monitors/%d", m.ID), mon("http://127.0.0.1:9/other", "secret"), nil, 403)
}

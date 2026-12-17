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
	editor.mustDo("POST", "/api/monitors", map[string]any{"name": "G", "type": "http", "interval": 300,
		"config": map[string]any{"url": "http://10.1.2.3/graphql", "graphql_query": "{a}"}}, nil, 403)
	editor.mustDo("POST", "/api/monitors", map[string]any{"name": "P", "type": "http", "interval": 300,
		"config": map[string]any{"url": "http://10.1.2.3:9100/metrics", "prom_metric": "up", "prom_op": "==", "prom_value": "1"}}, nil, 403)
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

// ÜRÜN-15g: http_steps'te herhangi bir adım iç adrese gidiyorsa ve herhangi
// bir adımda içerik alanı (anahtar kelime, JSON, başlık, değişken çekme)
// varsa yalnız yönetici; deneme ucu da aynı kurala uyar.
func TestInternalContentHTTPSteps(t *testing.T) {
	admin := setupAdmin(t)
	editor, _ := admin.newUser("editor", "editor", nil)
	steps := func(st ...map[string]any) map[string]any {
		return map[string]any{"name": "Adım", "type": "http_steps", "interval": 60, "timeout": 10,
			"config": map[string]any{"steps": st}}
	}
	step := func(name, url string, extra map[string]any) map[string]any {
		s := map[string]any{"name": name, "method": "GET", "url": url}
		for k, v := range extra {
			s[k] = v
		}
		return s
	}
	ext := "http://93.184.216.34/"
	extract := map[string]any{"extract": []map[string]any{{"var": "t", "from": "regex", "path": "(.*)"}}}
	cases := []map[string]any{
		steps(step("a", "http://127.0.0.1:9/", map[string]any{"keyword": "x"})),
		steps(step("a", "http://10.0.0.5/", map[string]any{"json_path": "$.a", "json_op": "==", "json_expected": "1"})),
		steps(step("a", "http://localhost/", map[string]any{"header_asserts": []map[string]any{{"name": "X", "op": "equals", "value": "1"}}})),
		// İç adımdan çekilen değer dış adıma taşınıyor.
		steps(step("a", "http://127.0.0.1:9/", extract), step("b", ext+"?v={{t}}", nil)),
		// İçerik dış adımda ama iç adım da var.
		steps(step("a", "http://127.0.0.1:9/", nil), step("b", ext, map[string]any{"keyword": "x"})),
		// Yer tutuculu ana makine iç sayılır.
		steps(step("a", ext, extract), step("b", "http://{{t}}/", map[string]any{"keyword": "x"})),
	}
	for _, c := range cases {
		editor.mustDo("POST", "/api/monitors", c, nil, 403)
		editor.mustDo("POST", "/api/monitors/try", c, nil, 403)
	}
	// İçeriksiz iç adım ve içerikli dış adımlar serbest.
	editor.mustDo("POST", "/api/monitors", steps(step("a", "http://127.0.0.1:9/", nil)), nil, 201)
	editor.mustDo("POST", "/api/monitors", steps(step("a", ext, map[string]any{"keyword": "x"})), nil, 201)
	// Yöneticinin kurduğu izleyicide editör adı değiştirebilir, adımı değiştiremez.
	var m monitorView
	admin.mustDo("POST", "/api/monitors", cases[3], &m, 201)
	var got struct {
		Monitor monitorView `json:"monitor"`
	}
	admin.mustDo("GET", fmt.Sprintf("/api/monitors/%d", m.ID), nil, &got, 200)
	upd := map[string]any{"name": "Yeni ad", "type": "http_steps", "interval": 60, "timeout": 10, "config": got.Monitor.Config}
	editor.mustDo("PUT", fmt.Sprintf("/api/monitors/%d", m.ID), upd, nil, 200)
	editor.mustDo("PUT", fmt.Sprintf("/api/monitors/%d", m.ID),
		steps(step("a", "http://127.0.0.1:9/other", extract), step("b", ext+"?v={{t}}", nil)), nil, 403)
}

package api

import (
	"encoding/json"
	"testing"
)

func TestPushSlug(t *testing.T) {
	for in, want := range map[string]string{
		"Gece Yedeği (DB)": "gece-yedegi-db", "  İşçi--Çalış ": "isci-calis", "a_b.c": "a-b-c", "***": "",
	} {
		if got := pushSlug(in); got != want {
			t.Errorf("pushSlug(%q) = %q, istenen %q", in, got, want)
		}
	}
}

// ÜRÜN-34: anahtar + slug ile sinyal, create=1 ile otomatik oluşturma,
// yanlış anahtar 404, çakışan ad 409, anahtar silinince 404.
func TestPushBySlug(t *testing.T) {
	e := newEnv(t)
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	var raw json.RawMessage
	if code := e.do("GET", "/api/push/k/yok/gece-yedegi", nil, &raw); code != 404 {
		t.Fatalf("anahtarsız 404 olmalı: %d", code)
	}
	var st struct {
		Set bool   `json:"set"`
		Key string `json:"key"`
	}
	e.mustDo("POST", "/api/settings/push-key", nil, &st, 200)
	if !st.Set || len(st.Key) < 20 {
		t.Fatalf("anahtar: %+v", st)
	}
	key := st.Key
	var mv monitorView
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "Gece Yedeği", "type": "push", "interval": 3600, "timeout": 5}, &mv, 201)

	e.mustDo("GET", "/api/push/k/"+key+"/gece-yedegi", nil, &raw, 200)
	if code := e.do("GET", "/api/push/k/yanlis/gece-yedegi", nil, &raw); code != 404 {
		t.Errorf("yanlış anahtar 404 olmalı: %d", code)
	}
	if code := e.do("GET", "/api/push/k/"+key+"/Gece_Yedegi", nil, &raw); code != 400 {
		t.Errorf("geçersiz slug 400 olmalı: %d", code)
	}
	e.mustDo("POST", "/api/push/k/"+key+"/gece-yedegi/fail", nil, &raw, 200)
	e.mustDo("GET", "/api/push/k/"+key+"/gece-yedegi/start", nil, &raw, 200)

	if code := e.do("GET", "/api/push/k/"+key+"/yeni-is", nil, &raw); code != 404 {
		t.Errorf("create olmadan 404 olmalı: %d", code)
	}
	e.mustDo("GET", "/api/push/k/"+key+"/yeni-is?create=1", nil, &raw, 200)
	e.mustDo("GET", "/api/push/k/"+key+"/yeni-is?create=1", nil, &raw, 200)
	var list []monitorView
	e.mustDo("GET", "/api/monitors", nil, &list, 200)
	n := 0
	for _, m := range list {
		if m.Name == "yeni-is" {
			n++
			if m.Type != "push" || m.Interval != 86400 {
				t.Errorf("oluşan monitör: %+v", m.Monitor)
			}
		}
	}
	if n != 1 {
		t.Fatalf("yeni-is sayısı %d, 1 olmalı", n)
	}

	e.mustDo("POST", "/api/monitors", map[string]any{"name": "gece yedeği", "type": "push", "interval": 3600, "timeout": 5}, &mv, 201)
	if code := e.do("GET", "/api/push/k/"+key+"/gece-yedegi", nil, &raw); code != 409 {
		t.Errorf("çakışan ad 409 olmalı: %d", code)
	}

	e.mustDo("DELETE", "/api/settings/push-key", nil, &st, 200)
	if code := e.do("GET", "/api/push/k/"+key+"/yeni-is", nil, &raw); code != 404 {
		t.Errorf("silinen anahtar 404 olmalı: %d", code)
	}
}

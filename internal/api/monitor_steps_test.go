package api

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/notify"
)

const stepsOld = `{"secrets":{"parola":"gizli1","bos":""},"ignore_tls":false,"steps":[
{"name":"login","method":"POST","url":"https://api.ornek.com/login","body":"{\"p\":\"{{secret.parola}}\"}","headers":"X-K: 1"},
{"name":"profil","url":"https://api.ornek.com/me?t={{token}}","headers":"Authorization: Bearer {{token}}"}]}`

func TestMaskSteps(t *testing.T) {
	out := string(maskSteps(json.RawMessage(stepsOld)))
	for _, s := range []string{"gizli1", "X-K: 1", "Bearer", "secret.parola"} {
		if strings.Contains(out, s) {
			t.Fatalf("maskeli çıktıda %q var: %s", s, out)
		}
	}
	if !strings.Contains(out, `"bos":""`) || !strings.Contains(out, "api.ornek.com/me") {
		t.Fatalf("boş sır ya da URL bozuldu: %s", out)
	}
	if string(maskMonitorConfig("http_steps", json.RawMessage(stepsOld))) != out {
		t.Fatal("maskMonitorConfig http_steps maskSteps'e gitmiyor")
	}
}

func TestRestoreSteps(t *testing.T) {
	masked := maskSteps(json.RawMessage(stepsOld))
	edit := func(f func(m map[string]any)) json.RawMessage {
		var m map[string]any
		json.Unmarshal(masked, &m)
		f(m)
		b, _ := json.Marshal(m)
		return b
	}
	step := func(m map[string]any, i int) map[string]any { return m["steps"].([]any)[i].(map[string]any) }
	cases := []struct {
		ad   string
		cfg  json.RawMessage
		err  error
		want []string // geri konmuş olmalı
	}{
		{"değişmeden", masked, nil, []string{"gizli1", "X-K: 1", "Bearer {{token}}"}},
		{"yol ve doğrulama değişti", edit(func(m map[string]any) {
			step(m, 1)["url"] = "https://api.ornek.com/v2/me"
			step(m, 1)["keyword"] = "ok"
		}), nil, []string{"gizli1", "Bearer {{token}}"}},
		{"yeni sır eklendi, eskisi maskeli", edit(func(m map[string]any) {
			m["secrets"].(map[string]any)["yeni"] = "x"
		}), nil, []string{"gizli1", `"yeni":"x"`}},
		{"form varsayılanları açık yazıldı", edit(func(m map[string]any) {
			m["ignore_tls"], m["ip_family"], m["max_redirects"] = false, "", 10
		}), nil, []string{"gizli1"}},
		{"ana makine değişti", edit(func(m map[string]any) { step(m, 1)["url"] = "https://kotu.example/me" }), notify.ErrSecretRebind, nil},
		{"adım silindi", edit(func(m map[string]any) { m["steps"] = m["steps"].([]any)[:1] }), notify.ErrSecretRebind, nil},
		{"adım eklendi", edit(func(m map[string]any) {
			m["steps"] = append(m["steps"].([]any), map[string]any{"name": "ek", "url": "https://kotu.example/"})
		}), notify.ErrSecretRebind, nil},
		{"sıra değişti", edit(func(m map[string]any) {
			s := m["steps"].([]any)
			s[0], s[1] = s[1], s[0]
		}), notify.ErrSecretRebind, nil},
		{"yöntem değişti", edit(func(m map[string]any) { step(m, 0)["method"] = "PUT" }), notify.ErrSecretBound, nil},
		{"TLS kapatıldı", edit(func(m map[string]any) { m["ignore_tls"] = true }), notify.ErrSecretBound, nil},
		{"eski kayıtta olmayan sır maskeli", edit(func(m map[string]any) {
			m["secrets"].(map[string]any)["uydurma"] = notify.Mask
		}), notify.ErrSecretRebind, nil},
	}
	for _, c := range cases {
		got, err := mergeMonitorSecrets("http_steps", c.cfg, json.RawMessage(stepsOld))
		if !errors.Is(err, c.err) {
			t.Fatalf("%s: hata %v, beklenen %v", c.ad, err, c.err)
		}
		if strings.Contains(string(got), notify.Mask) {
			t.Fatalf("%s: maske kaldı: %s", c.ad, got)
		}
		for _, w := range c.want {
			if !strings.Contains(strings.ReplaceAll(string(got), `&`, "&"), w) {
				t.Fatalf("%s: %q geri konmadı: %s", c.ad, w, got)
			}
		}
	}
	// Maskesiz gönderim olduğu gibi kalır (hedef değişse de).
	plain := `{"steps":[{"name":"a","url":"https://baska.example/"}]}`
	if got, err := restoreSteps(json.RawMessage(plain), json.RawMessage(stepsOld)); err != nil || string(got) != plain {
		t.Fatalf("maskesiz: %v %s", err, got)
	}
}

func TestAgentKnowsType(t *testing.T) {
	for _, c := range []struct {
		v, typ string
		ok     bool
	}{
		{"1.10.0", "http", true},
		{"1.10.0", "http_steps", false},
		{"v1.10.3", "http_steps", false},
		{"1.11.0", "http_steps", true},
		{"1.11.0-rc.1", "http_steps", true},
		{"2.0.0", "http_steps", true},
		{"dev", "http_steps", true},
		{"", "http_steps", true},
	} {
		if agentKnowsType(c.v, c.typ) != c.ok {
			t.Errorf("%s %s: %v bekleniyordu", c.v, c.typ, c.ok)
		}
	}
}

func TestStepsMinInterval(t *testing.T) {
	cfg := json.RawMessage(`{"steps":[{"name":"a","url":"https://ornek.com/"}]}`)
	in := monitorInput{Name: "akış", Type: "http_steps", Interval: 30, Config: cfg}
	if _, err := in.toMonitor(true); err == nil || !strings.Contains(err.Error(), "60") {
		t.Fatalf("30 sn kabul edildi: %v", err)
	}
	in = monitorInput{Name: "akış", Type: "http_steps", Config: cfg}
	m, err := in.toMonitor(true)
	if err != nil || m.Interval != 60 {
		t.Fatalf("varsayılan aralık: %v %d", err, m.Interval)
	}
}

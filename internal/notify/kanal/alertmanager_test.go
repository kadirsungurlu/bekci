package kanal

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestAlertmanager(t *testing.T) {
	c, srv := newCapture(t)
	cfg := map[string]any{"url": srv.URL + "/am/api/v2/alerts/", "username": "u", "password": "p", "labels": "ekip=ops, ortam=canli"}
	if err := send(t, "alertmanager", cfg, downEvent); err != nil {
		t.Fatal(err)
	}
	if c.path != "/am/api/v2/alerts" || c.headers.Get("Authorization") != "Basic dTpw" {
		t.Errorf("istek yanlış: %s %v", c.path, c.headers)
	}
	var body []struct {
		Labels       map[string]string `json:"labels"`
		Annotations  map[string]string `json:"annotations"`
		StartsAt     string            `json:"startsAt"`
		EndsAt       string            `json:"endsAt"`
		GeneratorURL string            `json:"generatorURL"`
	}
	if err := json.Unmarshal([]byte(c.body), &body); err != nil || len(body) != 1 {
		t.Fatalf("gövde: %s %v", c.body, err)
	}
	a := body[0]
	if a.Labels["alertname"] != "Bekci" || a.Labels["alertkey"] != "uptime-monitor-3" || a.Labels["severity"] != "critical" || a.Labels["ekip"] != "ops" || a.Labels["ortam"] != "canli" {
		t.Errorf("etiketler yanlış: %v", a.Labels)
	}
	if a.Annotations["summary"] == "" || a.StartsAt == "" {
		t.Errorf("gövde eksik: %+v", a)
	}
	end, _ := time.Parse(time.RFC3339, a.EndsAt)
	if time.Until(end) < 23*time.Hour {
		t.Errorf("sorun olayında endsAt ileride olmalı: %s", a.EndsAt)
	}
	down := a.Labels

	if err := send(t, "alertmanager", cfg, upEvent); err != nil {
		t.Fatal(err)
	}
	body = nil
	json.Unmarshal([]byte(c.body), &body)
	a = body[0]
	end, _ = time.Parse(time.RFC3339, a.EndsAt)
	if time.Until(end) > time.Minute || a.StartsAt != "" {
		t.Errorf("düzelmede endsAt şimdi, startsAt yok olmalı: %+v", a)
	}
	for k, v := range down {
		if a.Labels[k] != v {
			t.Errorf("düzelme etiketleri farklı: %v / %v", down, a.Labels)
			break
		}
	}

	p, _ := Get("alertmanager")
	out, err := p.Normalize(json.RawMessage(`{"url":" http://am:9093/ "}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://am:9093"`) || !strings.Contains(string(out), `"severity":"critical"`) {
		t.Errorf("normalize: %s %v", out, err)
	}
	for _, bad := range []string{
		`{"url":""}`,
		`{"url":"ftp://am"}`,
		`{"url":"http://u:p@am"}`,
		`{"url":"http://am","password":"p"}`,
		`{"url":"http://am","labels":"ekip"}`,
		`{"url":"http://am","labels":"1x=a"}`,
		`{"url":"http://am","labels":"alertkey=a"}`,
	} {
		if _, err := p.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("%s: reddedilmeliydi", bad)
		}
	}
}

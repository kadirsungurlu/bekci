package kanal

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

func TestFeishu(t *testing.T) {
	var rc robotCap
	srv := robotServer(t, `{"code":0,"msg":"success","data":{}}`, &rc)
	if err := send(t, "feishu", map[string]any{"webhook_url": srv.URL + "/open-apis/bot/v2/hook/x", "secret": "abc"}, downEvent); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	json.Unmarshal([]byte(rc.body), &body)
	content, _ := body["content"].(map[string]any)
	if body["msg_type"] != "text" || !strings.Contains(content["text"].(string), "HTTP 502") || body["sign"] == nil || body["timestamp"] == nil {
		t.Errorf("gövde yanlış: %s", rc.body)
	}
	if err := send(t, "feishu", map[string]any{"webhook_url": srv.URL + "/h"}, downEvent); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rc.body, `"sign"`) {
		t.Errorf("imzasızda sign olmamalı: %s", rc.body)
	}
	bad := robotServer(t, `{"code":19021,"msg":"sign match fail"}`, &rc)
	if err := send(t, "feishu", map[string]any{"webhook_url": bad.URL + "/h"}, downEvent); err == nil || !strings.Contains(err.Error(), "19021") {
		t.Errorf("hata bekleniyordu: %v", err)
	}
	old := robotServer(t, `{"StatusCode":9499,"StatusMessage":"x"}`, &rc)
	if err := send(t, "feishu", map[string]any{"webhook_url": old.URL + "/h"}, downEvent); err == nil {
		t.Errorf("StatusCode hatası bekleniyordu")
	}
}

func TestFeishuSign(t *testing.T) {
	// HMAC-SHA256(key="1599360473\ndemo", msg="") base64.
	if got := feishuSign("demo", 1599360473); got == "" || got == feishuSign("demo", 1599360474) {
		t.Errorf("imza zamana bağlı olmalı: %s", got)
	}
}

func TestThreema(t *testing.T) {
	var rc robotCap
	srv := robotServer(t, `0123456789abcdef`, &rc)
	old := threemaAPI
	threemaAPI = srv.URL + "/send_simple"
	t.Cleanup(func() { threemaAPI = old })
	if err := send(t, "threema", map[string]any{"gateway_id": "*bekci01", "secret": "s3", "recipient": "abcd1234"}, downEvent); err != nil {
		t.Fatal(err)
	}
	f, _ := url.ParseQuery(rc.body)
	if f.Get("from") != "*BEKCI01" || f.Get("to") != "ABCD1234" || f.Get("secret") != "s3" || !strings.Contains(f.Get("text"), "HTTP 502") {
		t.Errorf("form yanlış: %v", f)
	}
	if err := send(t, "threema", map[string]any{"gateway_id": "*BEKCI01", "secret": "s3", "recipient_type": "phone", "recipient": "+90 532 000 00 00"}, downEvent); err != nil {
		t.Fatal(err)
	}
	if f, _ = url.ParseQuery(rc.body); f.Get("phone") != "905320000000" || f.Get("to") != "" {
		t.Errorf("telefon yanlış: %v", f)
	}
	p, _ := Get("threema")
	for _, c := range []map[string]any{
		{"gateway_id": "BEKCI01", "secret": "s", "recipient": "ABCD1234"},
		{"gateway_id": "*BEKCI01", "secret": "", "recipient": "ABCD1234"},
		{"gateway_id": "*BEKCI01", "secret": "s", "recipient": "ABC"},
		{"gateway_id": "*BEKCI01", "secret": "s", "recipient_type": "fax", "recipient": "1"},
	} {
		raw, _ := json.Marshal(c)
		if _, err := p.Normalize(raw); err == nil {
			t.Errorf("geçersiz kabul edildi: %v", c)
		}
	}
}

func TestPagerTree(t *testing.T) {
	var rc robotCap
	srv := robotServer(t, `{}`, &rc)
	cfg := map[string]any{"integration_url": srv.URL + "/integration/int_x"}
	if err := send(t, "pagertree", cfg, downEvent); err != nil {
		t.Fatal(err)
	}
	var b map[string]any
	json.Unmarshal([]byte(rc.body), &b)
	if b["event_type"] != "create" || b["urgency"] != "high" || b["id"] != downEvent.AlertKey() || !strings.Contains(b["description"].(string), "HTTP 502") {
		t.Errorf("create yanlış: %s", rc.body)
	}
	if err := send(t, "pagertree", cfg, upEvent); err != nil {
		t.Fatal(err)
	}
	json.Unmarshal([]byte(rc.body), &b)
	if b["event_type"] != "resolve" || b["id"] != upEvent.AlertKey() {
		t.Errorf("resolve yanlış: %s", rc.body)
	}
	rc.body = ""
	cfg["keep_open"] = true
	if err := send(t, "pagertree", cfg, upEvent); err != nil || rc.body != "" {
		t.Errorf("keep_open iken istek gitmemeli: %v %q", err, rc.body)
	}
	p, _ := Get("pagertree")
	if _, err := p.Normalize(json.RawMessage(`{"integration_url":"https://x/i","urgency":"urgent"}`)); err == nil {
		t.Errorf("geçersiz aciliyet kabul edildi")
	}
}

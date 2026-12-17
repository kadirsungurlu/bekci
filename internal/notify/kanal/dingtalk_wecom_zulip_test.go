package kanal

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type robotCap struct {
	query url.Values
	body  string
	head  http.Header
	path  string
}

func robotServer(t *testing.T, reply string, rc *robotCap) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		rc.query, rc.body, rc.head, rc.path = r.URL.Query(), string(b), r.Header, r.URL.Path
		io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestDingTalk(t *testing.T) {
	var rc robotCap
	srv := robotServer(t, `{"errcode":0,"errmsg":"ok"}`, &rc)
	if err := send(t, "dingtalk", map[string]any{"webhook_url": srv.URL + "/robot/send?access_token=abc", "secret": "SECx"}, downEvent); err != nil {
		t.Fatal(err)
	}
	if rc.query.Get("access_token") != "abc" || rc.query.Get("timestamp") == "" || rc.query.Get("sign") == "" {
		t.Errorf("sorgu yanlış: %v", rc.query)
	}
	var body map[string]any
	json.Unmarshal([]byte(rc.body), &body)
	md, _ := body["markdown"].(map[string]any)
	if body["msgtype"] != "markdown" || !strings.Contains(md["text"].(string), "HTTP 502") {
		t.Errorf("gövde yanlış: %s", rc.body)
	}
	// İmzasız: sorguya ek yapılmaz.
	if err := send(t, "dingtalk", map[string]any{"webhook_url": srv.URL + "/robot/send?access_token=abc"}, downEvent); err != nil {
		t.Fatal(err)
	}
	if rc.query.Get("sign") != "" {
		t.Errorf("imzasızda sign olmamalı")
	}
	// errcode != 0 hata sayılır.
	bad := robotServer(t, `{"errcode":310000,"errmsg":"sign not match"}`, &rc)
	if err := send(t, "dingtalk", map[string]any{"webhook_url": bad.URL + "/r"}, downEvent); err == nil || !strings.Contains(err.Error(), "310000") {
		t.Errorf("hata bekleniyordu: %v", err)
	}
}

func TestDingTalkSign(t *testing.T) {
	// Python ile hesaplanan değer: hmac.new(b"SEC123", b"1700000000000\nSEC123", sha256)
	if got := dingtalkSign("SEC123", 1700000000000); got != "lkcPI1uoxBY1gUnCnnPH1Kkru0Hqjo7rFpA3haIVhEQ=" {
		t.Fatalf("imza yanlış: %q", got)
	}
}

func TestWeCom(t *testing.T) {
	var rc robotCap
	srv := robotServer(t, `{"errcode":0,"errmsg":"ok"}`, &rc)
	if err := send(t, "wecom", map[string]any{"webhook_url": srv.URL + "/cgi-bin/webhook/send?key=k1"}, downEvent); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	json.Unmarshal([]byte(rc.body), &body)
	md, _ := body["markdown"].(map[string]any)
	if rc.query.Get("key") != "k1" || body["msgtype"] != "markdown" || !strings.Contains(md["content"].(string), "HTTP 502") {
		t.Errorf("istek yanlış: %v %s", rc.query, rc.body)
	}
	bad := robotServer(t, `{"errcode":93000,"errmsg":"invalid webhook url"}`, &rc)
	if err := send(t, "wecom", map[string]any{"webhook_url": bad.URL + "/x"}, downEvent); err == nil {
		t.Error("hata bekleniyordu")
	}
	if s := cutBytes(strings.Repeat("ş", 3000), 4000); len(s) > 4000 || !strings.HasSuffix(s, "…") {
		t.Errorf("kesme yanlış: %d", len(s))
	}
}

func TestZulip(t *testing.T) {
	var rc robotCap
	srv := robotServer(t, `{"result":"success"}`, &rc)
	cfg := map[string]any{"url": srv.URL + "/", "bot_email": "bekci-bot@org.zulipchat.com", "api_key": "KEY1", "stream": "#izleme"}
	if err := send(t, "zulip", cfg, downEvent); err != nil {
		t.Fatal(err)
	}
	f, _ := url.ParseQuery(rc.body)
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("bekci-bot@org.zulipchat.com:KEY1"))
	if rc.path != "/api/v1/messages" || rc.head.Get("Authorization") != want || f.Get("to") != "izleme" ||
		f.Get("topic") != "ha.example.com" || f.Get("type") != "stream" || !strings.Contains(f.Get("content"), "HTTP 502") {
		t.Errorf("istek yanlış: %s %v %v", rc.path, rc.head, f)
	}
	p, _ := Get("zulip")
	for _, bad := range []string{
		`{"url":"https://z.example","bot_email":"x","api_key":"k","stream":"s"}`,
		`{"url":"https://z.example","bot_email":"a@b.c","api_key":"","stream":"s"}`,
		`{"url":"https://z.example","bot_email":"a@b.c","api_key":"k","stream":""}`,
		`{"url":"https://z.example?x=1","bot_email":"a@b.c","api_key":"k","stream":"s"}`,
		`{"url":"ftp://z.example","bot_email":"a@b.c","api_key":"k","stream":"s"}`,
	} {
		if _, err := p.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("%s reddedilmeliydi", bad)
		}
	}
	// Adres değişince maskeli anahtar taşınmaz.
	stored := json.RawMessage(`{"url":"https://z.example","bot_email":"a@b.c","api_key":"k","stream":"s"}`)
	if _, err := MergeSecrets("zulip", json.RawMessage(`{"url":"https://saldirgan.example","bot_email":"a@b.c","api_key":"`+Mask+`","stream":"s"}`), stored); err == nil {
		t.Error("adres değişip anahtar maskeliyken ret bekleniyordu")
	}
}

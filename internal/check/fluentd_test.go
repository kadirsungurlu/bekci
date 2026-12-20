package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFluentdCheck(t *testing.T) {
	var body string
	var gotAuth bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); ok && u == "izle" && p == "gizli" {
			gotAuth = true
		}
		if r.URL.Path != "/api/plugins.json" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := fluentdChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return fluentdChecker{}.Check(context.Background(), raw)
	}
	in := `{"plugin_id":"object:3fc","plugin_category":"input","type":"forward","output_plugin":false,"config":{"@type":"forward"}}`
	es := `{"plugin_id":"es_out","plugin_category":"output","type":"elasticsearch","output_plugin":true,"retry_count":7,"buffer_queue_length":2,"buffer_available_buffer_space_ratios":95.5,"retry":{},"config":{"@type":"elasticsearch","@id":"es_out"}}`
	s3retry := `{"plugin_id":"object:9a","plugin_category":"output","type":"s3","output_plugin":true,"retry_count":4,"buffer_queue_length":40,"buffer_available_buffer_space_ratios":5.0,"retry":{"start":"2026-12-20 03:00:00 +0000","steps":3,"next_time":"2026-12-20 03:01:00 +0000"},"config":{"@type":"s3"}}`
	list := func(ps ...string) string { return `{"plugins":[` + strings.Join(ps, ",") + `]}` }
	base := `{"url":"` + srv.URL + `/"`
	cases := []struct {
		name, cfg, body string
		up              bool
		msg             string
	}{
		{"sağlıklı", base + `}`, list(in, es), true, "Fluentd: 1 çıkış eklentisi, kuyrukta 2 parça, toplam yeniden deneme 7"},
		{"yeniden deniyor", base + `}`, list(in, es, s3retry), false, "s3 yeniden deniyor (4 başarısız gönderim, en çok 0)"},
		{"retry sınır içinde", base + `,"max_retry":5}`, list(es, s3retry), true, "2 çıkış eklentisi, kuyrukta 42 parça"},
		{"kuyruk", base + `,"max_retry":5,"max_queue":10}`, list(es, s3retry), false, "s3 arabellek kuyruğu 40 (en çok 10)"},
		{"boş alan", base + `,"max_retry":5,"min_free_pct":10}`, list(es, s3retry), false, "s3 boş arabellek %5 (en az %10)"},
		{"süzgeç id", base + `,"plugins":"es_out"}`, list(es, s3retry), true, "1 çıkış eklentisi"},
		{"süzgeç tür", base + `,"plugins":"s3"}`, list(es, s3retry), false, "s3 yeniden deniyor"},
		{"bulunamayan", base + `,"plugins":"es_out, kafka"}`, list(es), false, "bulunamayan eklenti: kafka"},
		{"çıkış yok", base + `}`, list(in), true, "0 çıkış eklentisi"},
		{"bozuk", base + `}`, `{"x":1}`, false, "Fluentd yanıtı okunamadı"},
	}
	for _, tc := range cases {
		body = tc.body
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	body = list(es)
	if r := run(base + `,"username":"izle","password":"gizli"}`); !r.Up || !gotAuth {
		t.Errorf("kimlik: up=%v auth=%v %q", r.Up, gotAuth, r.Message)
	}
	if r := run(`{"url":"` + srv.URL + `/yok"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Errorf("404: %q", r.Message)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","min_free_pct":101}`, `{"url":"http://x","max_retry":-1}`} {
		if _, err := (fluentdChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçersiz kabul edildi: %s", bad)
		}
	}
}

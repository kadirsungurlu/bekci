package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOllamaCheck(t *testing.T) {
	verCode := 200
	tags := `{"models":[{"name":"llama3.2:latest","model":"llama3.2:latest"},{"name":"qwen2.5-coder:7b","model":"qwen2.5-coder:7b"},{"name":"hf.co/org/m:Q4","model":"hf.co/org/m:Q4"}]}`
	ps := `{"models":[{"name":"llama3.2:latest","model":"llama3.2:latest","size_vram":1}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a := r.Header.Get("Authorization"); a != "" && a != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/version":
			w.WriteHeader(verCode)
			w.Write([]byte(`{"version":"0.6.2"}`))
		case "/api/tags":
			w.Write([]byte(tags))
		case "/api/ps":
			w.Write([]byte(ps))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := ollamaChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return ollamaChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	cases := []struct {
		name, cfg, ps string
		ver           int
		up            bool
		msg           string
	}{
		{"yalnız sürüm", base + `}`, "", 200, true, "Ollama 0.6.2 çalışıyor"},
		{"belirteç", base + `,"token":"tok"}`, "", 200, true, "çalışıyor"},
		{"yanlış belirteç", base + `,"token":"x"}`, "", 200, false, "HTTP 401"},
		{"modeller etiketsiz eşleşir", base + `,"models":"llama3.2, Qwen2.5-coder:7b,hf.co/org/m:Q4"}`, "", 200, true, "3 model indirilmiş"},
		{"eksik model", base + `,"models":"llama3.2,mistral,qwen2.5-coder"}`, "", 200, false, "model indirilmemiş: mistral, qwen2.5-coder"},
		{"etiket ipucu", base + `,"models":"qwen2.5-coder"}`, "", 200, false, "(indirilen etiket: "},
		{"bellekte", base + `,"models":"llama3.2","require_loaded":true}`, "", 200, true, "1 model bellekte"},
		{"bellekte değil", base + `,"models":"llama3.2,qwen2.5-coder:7b","require_loaded":true}`, "", 200, false, "model bellekte değil: qwen2.5-coder:7b"},
		{"bellek sayısı", base + `,"require_loaded":true}`, "", 200, true, "bellekte 1 model"},
		{"bellek boş", base + `,"require_loaded":true}`, `{"models":[]}`, 200, false, "bellekte model yok"},
		{"bozuk ps", base + `,"require_loaded":true}`, `{`, 200, false, "okunamadı"},
		{"sürüm 500", base + `}`, "", 500, false, "HTTP 500"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			verCode = tc.ver
			ps = `{"models":[{"name":"llama3.2:latest","model":"llama3.2:latest","size_vram":1}]}`
			if tc.ps != "" {
				ps = tc.ps
			}
			r := run(tc.cfg)
			if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
				t.Fatalf("up=%v msg=%q", r.Up, r.Message)
			}
		})
	}
	nf := ollamaChecker{}.Check(context.Background(), json.RawMessage(`{"url":"`+srv.URL+`/x"}`))
	if nf.Up || !strings.Contains(nf.Message, "404") {
		t.Fatalf("404: %+v", nf)
	}
	for in, want := range map[string]string{
		"http://a:11434/v1":          "http://a:11434",
		"http://a:11434/api/tags":    "http://a:11434",
		"https://a/ollama/v1/models": "https://a/ollama",
		"http://a:11434/API/":        "http://a:11434",
		"http://a:11434":             "http://a:11434",
		"http://api:11434":           "http://api:11434",
	} {
		raw, err := (ollamaChecker{}).Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		var c OllamaConfig
		json.Unmarshal(raw, &c)
		if err != nil || c.URL != want {
			t.Errorf("kök %s: %q %v", in, c.URL, err)
		}
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://a"}`, `{"url":"http://a?x=1"}`, `{"url":"http://a","models":"a b"}`} {
		if _, err := (ollamaChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçmeliydi değil: %s", bad)
		}
	}
}

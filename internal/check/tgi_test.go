package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTGINormalize(t *testing.T) {
	c := tgiChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x","model":"a\nb"}`, `{"url":"http://x","token":"a\nb"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:8080/ ","model":" meta-llama/Llama-3.1-8B "}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:8080"`) || !strings.Contains(string(out), `"model":"meta-llama/Llama-3.1-8B"`) {
		t.Fatalf("%s %v", out, err)
	}
}

func TestTGICheck(t *testing.T) {
	health := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" && r.Header.Get("Authorization") != "Bearer gizli" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/health":
			w.WriteHeader(health)
		case "/info":
			w.Write([]byte(`{"model_id":"meta-llama/Llama-3.1-8B","version":"3.3.4","max_total_tokens":4096}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := tgiChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return tgiChecker{}.Check(context.Background(), raw)
	}
	u := `"url":"` + srv.URL + `"`
	if r := run(`{` + u + `}`); !r.Up || !strings.Contains(r.Message, "Llama-3.1-8B") || !strings.Contains(r.Message, "3.3.4") {
		t.Fatalf("hazır olmalı: %+v", r)
	}
	if r := run(`{` + u + `,"model":"META-LLAMA/llama-3.1-8b","token":"gizli"}`); !r.Up {
		t.Fatalf("model eşleşmeli: %+v", r)
	}
	if r := run(`{` + u + `,"model":"mistralai/Mistral-7B"}`); r.Up || !strings.Contains(r.Message, "beklenen modeli") {
		t.Fatalf("yanlış model down olmalı: %+v", r)
	}
	if r := run(`{` + u + `,"token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "401") {
		t.Fatalf("kimlik reddi: %+v", r)
	}
	health = http.StatusServiceUnavailable
	if r := run(`{` + u + `}`); r.Up || !strings.Contains(r.Message, "503") {
		t.Fatalf("503 down olmalı: %+v", r)
	}
	health = http.StatusOK
	if r := run(`{"url":"` + srv.URL + `/alt"}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Fatalf("404 down olmalı: %+v", r)
	}
}

// TGI 3.3.6 gerçek davranışı: --api-key yalnız üretim uçlarını korur,
// /health ve /info belirteçsiz açık; POST /tokenize boş gövdeye 422 verir.
func TestTGITokenTokenize(t *testing.T) {
	var gen int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
		case "/info":
			w.Write([]byte(`{"model_id":"m","version":"3.3.6"}`))
		case "/tokenize":
			if r.Method != http.MethodPost {
				w.WriteHeader(405)
				return
			}
			if r.Header.Get("Authorization") != "Bearer gizli" {
				w.WriteHeader(401)
				return
			}
			w.WriteHeader(422)
		default:
			gen++
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := tgiChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return tgiChecker{}.Check(context.Background(), raw)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "401") {
		t.Errorf("yanlış belirteç down olmalı: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"gizli"}`); !r.Up {
		t.Errorf("doğru belirteç up olmalı: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `"}`); !r.Up {
		t.Errorf("belirteçsiz up olmalı: %+v", r)
	}
	if gen != 0 {
		t.Errorf("beklenmeyen uç çağrısı: %d", gen)
	}
	for in, want := range map[string]string{
		"http://x:8080/v1":                  "http://x:8080",
		"http://x:8080/docs/#/x":            "http://x:8080",
		"http://x:8080/health?a=1":          "http://x:8080",
		"https://x/tgi/v1/chat/completions": "https://x/tgi",
	} {
		out, err := tgiChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		if err != nil || !strings.Contains(string(out), `"url":"`+want+`"`) {
			t.Errorf("%s -> %s %v", in, out, err)
		}
	}
}

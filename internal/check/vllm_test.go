package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const vllmMetrics = `# HELP vllm:num_requests_waiting Number of requests waiting.
# TYPE vllm:num_requests_waiting gauge
vllm:num_requests_waiting{engine="0",model_name="qwen"} 7.0
vllm:num_requests_waiting{engine="1",model_name="qwen"} 2.0
vllm:num_requests_running{engine="0",model_name="qwen"} 3.0
vllm:num_requests_waiting_total 99
`

func TestVLLMMetric(t *testing.T) {
	v, ok := vllmMetric([]byte(vllmMetrics), "vllm:num_requests_waiting")
	if !ok || v != 9 {
		t.Fatalf("waiting = %v %v", v, ok)
	}
	if _, ok := vllmMetric([]byte("foo 1\n"), "vllm:num_requests_waiting"); ok {
		t.Fatal("yok sanılmalıydı")
	}
}

func TestVLLMNormalize(t *testing.T) {
	c := vllmChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x","max_waiting":-1}`, `{"url":"http://x","token":"a\nb"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:8000/ ","model":" qwen "}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:8000"`) || !strings.Contains(string(out), `"model":"qwen"`) {
		t.Fatalf("%s %v", out, err)
	}
}

func TestVLLMAdresKoke(t *testing.T) {
	for in, want := range map[string]string{
		"http://x:8000/v1":            "http://x:8000",
		"http://x:8000/v1/models?a=1": "http://x:8000",
		"http://x:8000/docs#/default": "http://x:8000",
		"https://x/llm/v1/":           "https://x/llm",
		"https://x/llm":               "https://x/llm",
	} {
		out, err := vllmChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		if err != nil || !strings.Contains(string(out), `"url":"`+want+`"`) {
			t.Errorf("%s -> %s %v", in, out, err)
		}
	}
	if _, err := (vllmChecker{}).Normalize(json.RawMessage(`{"url":"http://x:8000/?a=1"}`)); err == nil {
		t.Error("sorgu reddedilmeliydi")
	}
}

// vLLM 0.36 (Rust ön yüz) çıktısı: etiket sırası farklı, tam sayı değer,
// benzer adlı _by_reason metriği toplama girmemeli.
func TestVLLMMetric036(t *testing.T) {
	v, ok := vllmMetric([]byte(`vllm:num_requests_waiting{model_name="kucuk",engine="0"} 5
vllm:num_requests_waiting_by_reason{model_name="kucuk",engine="0",reason="capacity"} 5
`), "vllm:num_requests_waiting")
	if !ok || v != 5 {
		t.Fatalf("waiting = %v %v", v, ok)
	}
}

func TestVLLMCheck(t *testing.T) {
	health := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.WriteHeader(health)
		case "/v1/models":
			if r.Header.Get("Authorization") != "Bearer gizli" {
				w.WriteHeader(401)
				return
			}
			w.Write([]byte(`{"object":"list","data":[{"id":"qwen","root":"Qwen/Qwen3-8B"}]}`))
		case "/metrics":
			w.Write([]byte(vllmMetrics))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := vllmChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return vllmChecker{}.Check(context.Background(), raw)
	}
	u := srv.URL
	if r := run(`{"url":"` + u + `"}`); !r.Up {
		t.Fatalf("up olmalı: %+v", r)
	}
	if r := run(`{"url":"` + u + `","model":"Qwen/Qwen3-8B","token":"gizli"}`); !r.Up {
		t.Fatalf("root ile eşleşmeli: %+v", r)
	}
	if r := run(`{"url":"` + u + `","model":"llama","token":"gizli"}`); r.Up || !strings.Contains(r.Message, "sunulan: qwen") {
		t.Fatalf("model yok: %+v", r)
	}
	if r := run(`{"url":"` + u + `","model":"qwen"}`); r.Up || !strings.Contains(r.Message, "401") {
		t.Fatalf("kimlik: %+v", r)
	}
	if r := run(`{"url":"` + u + `","max_waiting":10}`); !r.Up || !strings.Contains(r.Message, "bekleyen 9") {
		t.Fatalf("kuyruk altında: %+v", r)
	}
	if r := run(`{"url":"` + u + `","max_waiting":8}`); r.Up || !strings.Contains(r.Message, "9 istek bekliyor") {
		t.Fatalf("kuyruk dolu: %+v", r)
	}
	// belirteç, model boşken de sınanır (gerçek vLLM: /health kimliksiz 200)
	if r := run(`{"url":"` + u + `","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "401") {
		t.Fatalf("yanlış belirteç: %+v", r)
	}
	if r := run(`{"url":"` + u + `/v1","token":"gizli"}`); !r.Up {
		t.Fatalf("doğru belirteç: %+v", r)
	}
	health = http.StatusServiceUnavailable
	if r := run(`{"url":"` + u + `"}`); r.Up || !strings.Contains(r.Message, "503") {
		t.Fatalf("503: %+v", r)
	}
}

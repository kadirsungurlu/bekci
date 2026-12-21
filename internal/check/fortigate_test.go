package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestFortiGateCheck(t *testing.T) {
	cpu, mem := 12.0, 45.0
	peers := `[{"hostname":"fw1","serial_no":"FGT1"},{"hostname":"fw2","serial_no":"FGT2"}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gizli123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v2/monitor/system/status":
			w.Write([]byte(`{"http_method":"GET","results":{"model_name":"FortiGate","model_number":"60F","model":"FGT60F","hostname":"fw1"},"vdom":"root","path":"system","name":"status","status":"success","http_status":200,"serial":"FGT60FTK0000","version":"v7.6.3","build":3510}`))
		case "/api/v2/monitor/system/resource/usage":
			json.NewEncoder(w).Encode(map[string]any{"results": map[string]any{
				"cpu":  []any{map[string]any{"current": cpu, "historical": map[string]any{}}},
				"mem":  []any{map[string]any{"current": mem}},
				"disk": []any{map[string]any{"current": 3}},
			}, "status": "success"})
		case "/api/v2/monitor/system/ha-peer":
			w.Write([]byte(`{"results":` + peers + `,"status":"success"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	chk := fortigateChecker{}
	run := func(cfg string) Result {
		t.Helper()
		raw, err := chk.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return chk.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/","token":"Bearer gizli123","max_cpu_pct":90,"max_mem_pct":90`
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "CPU %12, bellek %45") || !strings.Contains(r.Message, "FortiGate 60F v7.6.3 build 3510") {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if strings.Contains(r.Message, "gizli123") {
		t.Fatal("belirteç iletiye sızdı")
	}
	r = run(base + `,"min_ha_peers":2}`)
	if !r.Up || !strings.Contains(r.Message, "HA kümesinde 2 üye") {
		t.Fatalf("HA: %+v", r)
	}
	peers = `[{"hostname":"fw1","serial_no":"FGT1"}]`
	r = run(base + `,"min_ha_peers":2}`)
	if r.Up || !strings.Contains(r.Message, "1 üye var (en az 2") {
		t.Fatalf("HA eksik: %+v", r)
	}
	cpu = 97
	r = run(base + `}`)
	if r.Up || !strings.Contains(r.Message, "CPU kullanımı %97 (sınır %90)") {
		t.Fatalf("CPU: %+v", r)
	}
	r = run(`{"url":"` + srv.URL + `","token":"gizli123","max_cpu_pct":0,"max_mem_pct":40}`)
	if r.Up || !strings.Contains(r.Message, "bellek kullanımı %45 (sınır %40)") {
		t.Fatalf("bellek: %+v", r)
	}
	r = run(`{"url":"` + srv.URL + `","token":"yanlis"}`)
	if r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("401: %+v", r)
	}
}

func TestFortiGateNormalize(t *testing.T) {
	chk := fortigateChecker{}
	for _, bad := range []string{
		`{"url":"","token":"a"}`,
		`{"url":"ftp://fw","token":"a"}`,
		`{"url":"https://fw/api","token":"a"}`,
		`{"url":"https://fw?x=1","token":"a"}`,
		`{"url":"https://fw"}`,
		`{"url":"https://fw","token":"a b"}`,
		`{"url":"https://fw","token":"a","max_cpu_pct":101}`,
		`{"url":"https://fw","token":"a","min_ha_peers":17}`,
	} {
		if _, err := chk.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edilmemeli: %s", bad)
		}
	}
	if got := chk.Target(json.RawMessage(`{"url":"https://fw.example.com:4444"}`)); got != "fw.example.com:4444" {
		t.Errorf("hedef: %s", got)
	}
}

func TestFortiGateMessageEN(t *testing.T) {
	for _, tc := range [][2]string{
		{"FortiGate çalışıyor: CPU %12, bellek %45; HA kümesinde 2 üye; FortiGate sürümü FortiGate 60F v7.6.3", "FortiGate running: CPU 12%, memory 45%; 2 members in the HA cluster; FortiGate version FortiGate 60F v7.6.3"},
		{"FortiGate CPU kullanımı %97 (sınır %90)", "FortiGate CPU usage 97% (limit 90%)"},
		{"FortiGate HA kümesinde 1 üye var (en az 2 bekleniyor)", "The FortiGate HA cluster has 1 member(s) (at least 2 expected)"},
	} {
		if got := i18n.Message("en", tc[0]); got != tc[1] {
			t.Errorf("%q -> %q, beklenen %q", tc[0], got, tc[1])
		}
	}
}

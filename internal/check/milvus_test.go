package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMilvusCheck(t *testing.T) {
	code := 200
	body := `{"state":"OK","detail":[{"name":"rootcoord","code":1},{"name":"datanode","code":1},{"name":"querynode","code":3}]}`
	path := "/healthz"
	var gotCT string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			w.WriteHeader(404)
			return
		}
		gotCT = r.Header.Get("Content-Type")
		w.WriteHeader(code)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := milvusChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return milvusChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "3 bileşen") || gotCT != "application/json" {
		t.Fatalf("sağlıklı: %+v %q", r, gotCT)
	}
	code = 500
	body = `{"state":"Not all components are healthy, 2/3","detail":[{"name":"rootcoord","code":1},{"name":"datanode","code":2},{"name":"querynode","code":1}]}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "datanode Abnormal") {
		t.Fatalf("sağlıksız: %+v", r)
	}
	if r := run(base + `,"components":"RootCoord, querynode"}`); !r.Up || !strings.Contains(r.Message, "2 bileşen") {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"components":"indexnode"}`); r.Up || !strings.Contains(r.Message, "bulunamadı: indexnode") {
		t.Fatalf("olmayan bileşen: %+v", r)
	}
	body = `Not all components are healthy, 2/3`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "HTTP 500: Not all") {
		t.Fatalf("düz metin 500: %+v", r)
	}
	code, body = 200, "OK"
	if r := run(base + `}`); !r.Up {
		t.Fatalf("düz OK: %+v", r)
	}
	if r := run(base + `,"components":"datanode"}`); r.Up || !strings.Contains(r.Message, "ayrıntısı vermedi") {
		t.Fatalf("düz OK süzgeç: %+v", r)
	}
	path, body = "/api/v1/health", `{"state":"OK","detail":[{"name":"proxy","code":"Healthy"}]}`
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "1 bileşen") {
		t.Fatalf("proxy yolu: %+v", r)
	}
	path = "/yok"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "9091") {
		t.Fatalf("404: %+v", r)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://a:b@x"}`, `{"url":"http://x","components":"a b"}`} {
		if _, err := (milvusChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", bad)
		}
	}
}

// Milvus 2.6.8 gerçek /healthz yanıtı: koordinatörler mixcoord'da birleşik.
func TestMilvus26MixCoord(t *testing.T) {
	h := milvusHealth{State: "OK"}
	json.Unmarshal([]byte(`{"state":"OK","detail":[{"name":"mixcoord","code":1},{"name":"querynode","code":1},{"name":"datanode","code":1},{"name":"proxy","code":1},{"name":"streamingnode","code":1}]}`), &h)
	if ok, msg := milvusVerdict(MilvusConfig{Components: "rootcoord,datacoord,proxy"}, h); !ok || !strings.Contains(msg, "2 bileşen") {
		t.Fatalf("eski adlar: %v %s", ok, msg)
	}
	h.Detail[0].Code = json.RawMessage(`2`)
	if ok, msg := milvusVerdict(MilvusConfig{Components: "querycoord"}, h); ok || !strings.Contains(msg, "mixcoord Abnormal") {
		t.Fatalf("mixcoord sağlıksız: %v %s", ok, msg)
	}
	// mixcoord yoksa eski ad aranır, bulunamazsa down.
	h2 := milvusHealth{State: "OK"}
	json.Unmarshal([]byte(`{"state":"OK","detail":[{"name":"proxy","code":1}]}`), &h2)
	if ok, msg := milvusVerdict(MilvusConfig{Components: "rootcoord"}, h2); ok || !strings.Contains(msg, "bulunamadı: rootcoord") {
		t.Fatalf("2.5 eksik: %v %s", ok, msg)
	}
	raw, err := milvusChecker{}.Normalize(json.RawMessage(`{"url":"http://m:9091/webui/collections"}`))
	if err != nil || !strings.Contains(string(raw), `"url":"http://m:9091"`) {
		t.Fatalf("webui: %s %v", raw, err)
	}
}

package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const qdrantClusterOK = `{"result":{"status":"enabled","peer_id":1,"peers":{"1":{"uri":"http://a:6335/"},"2":{"uri":"http://b:6335/"},"3":{"uri":"http://c:6335/"}},"raft_info":{"term":2,"commit":9,"pending_operations":0,"leader":1,"role":"Leader","is_voter":true},"consensus_thread_status":{"consensus_thread_status":"working","last_update":"2026-12-20T05:00:00Z"},"message_send_failures":{}},"status":"ok","time":0.0001}`

func TestQdrantCheck(t *testing.T) {
	readyCode := 200
	cluster := qdrantClusterOK
	cols := map[string]string{
		"belgeler": `{"result":{"status":"green","optimizer_status":"ok"},"status":"ok"}`,
		"resimler": `{"result":{"status":"yellow","optimizer_status":"ok"},"status":"ok"}`,
	}
	var gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("api-key")
		switch {
		case r.URL.Path == "/readyz":
			w.WriteHeader(readyCode)
			w.Write([]byte("all shards are ready"))
		case r.URL.Path == "/cluster":
			w.Write([]byte(cluster))
		case strings.HasPrefix(r.URL.Path, "/collections/"):
			b, ok := cols[strings.TrimPrefix(r.URL.Path, "/collections/")]
			if !ok {
				w.WriteHeader(404)
				w.Write([]byte(`{"status":{"error":"Not found"}}`))
				return
			}
			w.Write([]byte(b))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := qdrantChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return qdrantChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	if r := run(base + `,"min_peers":3,"api_key":"gizli"}`); !r.Up || !strings.Contains(r.Message, "3 eş") || gotKey != "gizli" {
		t.Fatalf("sağlıklı: %+v %q", r, gotKey)
	}
	if r := run(base + `,"min_peers":4}`); r.Up || !strings.Contains(r.Message, "eş sayısı 3, en az 4") {
		t.Fatalf("az eş: %+v", r)
	}
	cluster = strings.Replace(qdrantClusterOK, `"leader":1`, `"leader":null`, 1)
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "lideri yok") {
		t.Fatalf("lidersiz: %+v", r)
	}
	cluster = strings.Replace(qdrantClusterOK, `"leader":1`, `"leader":0`, 1)
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "lideri yok") {
		t.Fatalf("lider 0: %+v", r)
	}
	// Ölen eş peers'ta kalır, yalnız message_send_failures'ta görünür (Qdrant 1.21 yanıtı).
	fails := func(at string) string {
		return strings.Replace(qdrantClusterOK, `"message_send_failures":{}`, `"message_send_failures":{"http://b:6335/":{"count":72,"latest_error":"transport error","latest_error_timestamp":"`+at+`"}}`, 1)
	}
	cluster = fails("2026-12-20T05:00:00.04Z")
	if r := run(base + `,"min_peers":3}`); r.Up || r.Message != "Qdrant ulaşılabilen eş sayısı 2, en az 3 (1 eşe ulaşılamıyor)" {
		t.Fatalf("ölü eş: %+v", r)
	}
	if r := run(base + `,"min_peers":2}`); !r.Up || !strings.Contains(r.Message, "3 eş, lider var, 1 eşe ulaşılamıyor") {
		t.Fatalf("ölü eş sınır içinde: %+v", r)
	}
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "1 eşe ulaşılamıyor") {
		t.Fatalf("ölü eş sınırsız: %+v", r)
	}
	cluster = fails("2026-12-20T04:50:00Z") // eski kayıt
	if r := run(base + `,"min_peers":3}`); !r.Up || strings.Contains(r.Message, "ulaşılamıyor") {
		t.Fatalf("eski kayıt: %+v", r)
	}
	cluster = strings.Replace(qdrantClusterOK, `"consensus_thread_status":"working"`, `"consensus_thread_status":"stopped_with_err","err":"disk full"`, 1)
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "stopped_with_err: disk full") {
		t.Fatalf("uzlaşma: %+v", r)
	}
	cluster = `{"result":{"status":"disabled"},"status":"ok"}`
	if r := run(base + `,"min_peers":1}`); !r.Up || r.Message != "Qdrant hazır" {
		t.Fatalf("tek düğüm: %+v", r)
	}
	if r := run(base + `,"min_peers":2}`); r.Up || !strings.Contains(r.Message, "dağıtık kip kapalı") {
		t.Fatalf("tek düğüm min 2: %+v", r)
	}
	cluster = qdrantClusterOK
	if r := run(base + `,"collections":"belgeler, resimler"}`); !r.Up || !strings.Contains(r.Message, "2 koleksiyon") {
		t.Fatalf("koleksiyon: %+v", r)
	}
	if r := run(base + `,"collections":"belgeler,yok"}`); r.Up || !strings.Contains(r.Message, "yok bulunamadı") {
		t.Fatalf("olmayan koleksiyon: %+v", r)
	}
	cols["belgeler"] = `{"result":{"status":"red","optimizer_status":{"error":"segment bozuk"}},"status":"ok"}`
	if r := run(base + `,"collections":"belgeler"}`); r.Up || !strings.Contains(r.Message, "iyileştirici hatası: segment bozuk") {
		t.Fatalf("red: %+v", r)
	}
	cols["belgeler"] = `{"result":{"status":"red","optimizer_status":"ok"},"status":"ok"}`
	if r := run(base + `,"collections":"belgeler"}`); r.Up || !strings.Contains(r.Message, "belgeler durumu red") {
		t.Fatalf("red2: %+v", r)
	}
	cluster = "<html>"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("bozuk: %+v", r)
	}
	readyCode = 503
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "hazır değil") {
		t.Fatalf("503: %+v", r)
	}
	readyCode = 401
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "reddetti") {
		t.Fatalf("401: %+v", r)
	}
	readyCode = 404
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "6333") {
		t.Fatalf("404: %+v", r)
	}
}

func TestQdrantNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","collections":"a/b"}`, `{"url":"http://x","min_peers":-1}`} {
		if _, err := (qdrantChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edildi: %s", bad)
		}
	}
	raw, err := qdrantChecker{}.Normalize(json.RawMessage(`{"url":" http://x:6333/ ","collections":"a, a ,b"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c QdrantConfig
	json.Unmarshal(raw, &c)
	if c.URL != "http://x:6333" || c.Collections != "a,b" {
		t.Fatalf("%+v", c)
	}
}

package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestManticoreCheck(t *testing.T) {
	status := ""
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sql" || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		b, _ := io.ReadAll(r.Body)
		gotQuery = string(b)
		w.Write([]byte(status))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := manticoreChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return manticoreChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	row := func(k, v string) string { return `{"Counter":"` + k + `","Value":"` + v + `"}` }
	mk := func(rows ...string) string {
		return `[{"columns":[{"Counter":{"type":"string"}},{"Value":{"type":"string"}}],"data":[` + strings.Join(rows, ",") + `],"total":1,"error":"","warning":""}]`
	}
	// tek düğüm
	status = mk(row("uptime", "3600"), row("connections", "5"))
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "1h0m0s") {
		t.Fatalf("tek düğüm: %+v", r)
	}
	if gotQuery != "query=SHOW+STATUS" {
		t.Fatalf("sorgu: %q", gotQuery)
	}
	if r := run(base + `,"min_size":2}`); r.Up {
		t.Fatalf("kümesiz min_size: %+v", r)
	}
	if r := run(base + `,"cluster":"c1"}`); r.Up || !strings.Contains(r.Message, "bulunamadı") {
		t.Fatalf("olmayan küme: %+v", r)
	}
	// küme eşitlenmiş
	status = mk(row("uptime", "10"), row("cluster_c1_node_state", "synced"), row("cluster_c1_status", "primary"), row("cluster_c1_size", "3"))
	if r := run(base + `,"cluster":"c1","min_size":3}`); !r.Up {
		t.Fatalf("eşitlenmiş: %+v", r)
	}
	if r := run(base + `,"min_size":4}`); r.Up || !strings.Contains(r.Message, "en az 4") {
		t.Fatalf("küme boyutu: %+v", r)
	}
	// katılıyor / primary değil
	status = mk(row("cluster_c1_node_state", "joining"), row("cluster_c1_status", "primary"), row("cluster_c1_size", "3"))
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "joining") {
		t.Fatalf("joining: %+v", r)
	}
	status = mk(row("cluster_c1_node_state", "synced"), row("cluster_c1_status", "non-primary"), row("cluster_c1_size", "1"))
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "non-primary") {
		t.Fatalf("non-primary: %+v", r)
	}
	// hata alanı ve tek nesne biçimi
	status = `{"error":"unknown command","data":[]}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "unknown command") {
		t.Fatalf("hata: %+v", r)
	}
	status = `{"data":[` + row("uptime", "1") + `]}`
	if r := run(base + `}`); !r.Up {
		t.Fatalf("nesne biçimi: %+v", r)
	}
	status = `<html>`
	if r := run(base + `}`); r.Up {
		t.Fatalf("bozuk yanıt: %+v", r)
	}
	// doğrulama
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","cluster":"a b"}`, `{"url":"http://x","min_size":-1}`} {
		if _, err := (manticoreChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçmeliydi değil: %s", bad)
		}
	}
}

package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestContentSum(t *testing.T) {
	a := contentSum([]byte("<p>Fiyat: 100 TL</p>  \n<p>saat 10:01</p>"), "")
	b := contentSum([]byte("<p>Fiyat: 100 TL</p>  \n<p>saat 10:02</p>"), "")
	if a == nil || b == nil || a.Hash == b.Hash || a.Mode != "body" || a.Excerpt != "<p>Fiyat: 100 TL</p> <p>saat 10:01</p>" {
		t.Fatalf("gövde özeti: %+v %+v", a, b)
	}
	// Grup: yalnız fiyat karşılaştırılır.
	a = contentSum([]byte("Fiyat: 100 TL saat 10:01"), `Fiyat: (\d+)`)
	b = contentSum([]byte("Fiyat: 100 TL saat 10:02"), `Fiyat: (\d+)`)
	if a == nil || a.Hash != b.Hash || a.Excerpt != "100" || a.Mode != `re:Fiyat: (\d+)` {
		t.Fatalf("ifade özeti: %+v %+v", a, b)
	}
	if contentSum([]byte("yok"), `Fiyat: (\d+)`) != nil {
		t.Fatal("eşleşme yoksa nil bekleniyordu")
	}
	if e := contentExcerpt([]byte(strings.Repeat("ş", 500))); len([]rune(e)) != ContentExcerptMax+1 {
		t.Fatalf("kırpma: %d", len([]rune(e)))
	}
}

func TestHTTPContentChange(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		fmt.Fprintf(w, "surum %d", n)
	}))
	defer srv.Close()
	hc := httpChecker{}
	cfg, err := hc.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","content_change":true}`))
	if err != nil {
		t.Fatal(err)
	}
	r1, r2 := hc.Check(context.Background(), cfg), hc.Check(context.Background(), cfg)
	if !r1.Up || r1.Content == nil || r2.Content == nil || r1.Content.Hash == r2.Content.Hash || r2.Content.Excerpt != "surum 2" {
		t.Fatalf("sonuçlar: %+v %+v", r1, r2)
	}
	if _, err := hc.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","content_change":true,"content_regex":"("}`)); err == nil {
		t.Fatal("geçersiz ifade reddedilmeli")
	}
	if _, err := hc.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","method":"HEAD","content_change":true}`)); err == nil {
		t.Fatal("HEAD reddedilmeli")
	}
	// Kapalıyken özet yok ve ifade saklanmaz.
	cfg, _ = hc.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","content_regex":"x"}`))
	if strings.Contains(string(cfg), "content_regex") || hc.Check(context.Background(), cfg).Content != nil {
		t.Fatalf("kapalı: %s", cfg)
	}
}

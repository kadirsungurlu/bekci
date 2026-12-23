package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Her yola 200 ile HTML sayfa dönen sunucu (yanlış adres, SPA) sağlıklı sayılmamalı.
func TestHealthHTMLPageIsDown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, "<!doctype html><html><body><div id=app></div></body></html>")
	}))
	defer srv.Close()
	for _, ty := range []string{"cockroach", "jitsi", "minio", "pinot", "quickwit", "tgi", "triton", "vllm"} {
		c, ok := Get(ty)
		if !ok {
			t.Fatalf("%s kayıtlı değil", ty)
		}
		raw, _ := json.Marshal(map[string]any{"url": srv.URL})
		n, err := c.Normalize(raw)
		if err != nil {
			t.Fatalf("%s normalize: %v", ty, err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		r := c.Check(ctx, n)
		cancel()
		if r.Up || !strings.Contains(r.Message, "HTML sayfa") {
			t.Errorf("%s: up=%v %q", ty, r.Up, r.Message)
		}
	}
}

func TestHTMLPage(t *testing.T) {
	for in, want := range map[string]bool{"": false, "OK": false, "{}": false, "  <html>": true, "<?xml": true} {
		if htmlPage([]byte(in)) != want {
			t.Errorf("%q", in)
		}
	}
}

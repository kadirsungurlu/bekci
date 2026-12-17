package check

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPCacheBust(t *testing.T) {
	var got []*http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Clone(context.Background()))
		w.WriteHeader(200)
	}))
	defer srv.Close()
	c := &HTTPConfig{URL: srv.URL + "/p?a=1&_bekci=eski", Method: "GET", CacheBust: true}
	for i := 0; i < 2; i++ {
		req, err := buildHTTPRequest(context.Background(), c)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	if len(got) != 2 {
		t.Fatalf("istek sayısı %d", len(got))
	}
	for _, r := range got {
		q := r.URL.Query()
		if q.Get("a") != "1" || len(q["_bekci"]) != 1 || q.Get("_bekci") == "eski" || len(q.Get("_bekci")) != 12 {
			t.Fatalf("sorgu %q", r.URL.RawQuery)
		}
		if !strings.HasPrefix(r.URL.RawQuery, "a=1&") {
			t.Fatalf("sıra bozuldu %q", r.URL.RawQuery)
		}
		if r.Header.Get("Cache-Control") != "no-cache" || r.Header.Get("Pragma") != "no-cache" {
			t.Fatalf("başlık %v", r.Header)
		}
	}
	if got[0].URL.Query().Get("_bekci") == got[1].URL.Query().Get("_bekci") {
		t.Fatal("parametre değişmedi")
	}
	// Kapalıyken adres ve başlıklar dokunulmaz; kullanıcı başlığı ezilmez.
	c2 := &HTTPConfig{URL: srv.URL + "/p?a=1", Method: "GET"}
	req, _ := buildHTTPRequest(context.Background(), c2)
	if req.URL.RawQuery != "a=1" || req.Header.Get("Cache-Control") != "" {
		t.Fatalf("kapalıyken değişti %q %v", req.URL.RawQuery, req.Header)
	}
	c3 := &HTTPConfig{URL: srv.URL, Method: "GET", CacheBust: true, Headers: "Cache-Control: max-age=0"}
	req, _ = buildHTTPRequest(context.Background(), c3)
	if req.Header.Get("Cache-Control") != "max-age=0" || !strings.HasPrefix(req.URL.RawQuery, "_bekci=") {
		t.Fatalf("c3 %q %v", req.URL.RawQuery, req.Header)
	}
}

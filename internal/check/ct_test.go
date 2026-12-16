package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

const ctSample = `[
{"id":10,"issuer_name":"C=US, O=Let's Encrypt, CN=R3","common_name":"ornek.com","name_value":"ornek.com\nwww.ornek.com","not_before":"2026-10-01T00:00:00","not_after":"2099-01-01T00:00:00"},
{"id":12,"issuer_name":"C=US, O=Let's Encrypt, CN=E5","common_name":"api.ornek.com","name_value":"api.ornek.com","not_before":"2026-11-01T00:00:00","not_after":"2099-01-01T00:00:00"},
{"id":15,"issuer_name":"C=US, O=Let's Encrypt, CN=R3","common_name":"baskaornek.com","name_value":"baskaornek.com","not_before":"2026-12-01T00:00:00","not_after":"2099-01-01T00:00:00"},
{"id":5,"issuer_name":"C=BE, O=GlobalSign nv-sa, CN=Old","common_name":"ornek.com","name_value":"ornek.com","not_before":"2020-01-01T00:00:00","not_after":"2021-01-01T00:00:00"}
]`

func ctServer(t *testing.T, code int, body *string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") != "ornek.com" || r.URL.Query().Get("output") != "json" {
			http.Error(w, "bad", 400)
			return
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(*body))
	}))
	t.Cleanup(srv.Close)
	old, oldWait := ctBaseURL, ctRetryWait
	ctBaseURL, ctRetryWait = srv.URL+"/", time.Millisecond
	t.Cleanup(func() { ctBaseURL, ctRetryWait = old, oldWait })
}

func ctRun(t *testing.T, cfg string) Result {
	t.Helper()
	c := ctChecker{}
	n, err := c.Normalize(json.RawMessage(cfg))
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	return c.Check(context.Background(), n)
}

func TestCT(t *testing.T) {
	body := ctSample
	ctServer(t, 200, &body)

	// Yalnız ana alan: id 10 (12 alt alan, 15 başka alan, 5 süresi dolmuş).
	r := ctRun(t, `{"domain":"Ornek.com.","change_alert":true}`)
	if !r.Up || !strings.Contains(r.Message, "1 geçerli sertifika") || r.Content == nil || r.Content.Hash != "10" || r.Content.Mode != "ct:ornek.com" {
		t.Fatalf("ana alan: %+v %+v", r, r.Content)
	}
	// Alt alanlarla: en yeni 12.
	r = ctRun(t, `{"domain":"ornek.com","include_subdomains":true,"change_alert":true}`)
	if !r.Up || !strings.Contains(r.Message, "2 geçerli") || r.Content.Hash != "12" || !strings.Contains(r.Content.Excerpt, "api.ornek.com [Let's Encrypt (E5), 2026-11-01]") {
		t.Fatalf("alt alan: %+v %+v", r, r.Content)
	}
	// change_alert kapalı: özet yok.
	if r = ctRun(t, `{"domain":"ornek.com"}`); r.Content != nil {
		t.Fatalf("özet olmamalı: %+v", r.Content)
	}
	// İzinli sağlayıcı: Let's Encrypt -> çalışıyor; yalnız DigiCert -> çalışmıyor.
	if r = ctRun(t, `{"domain":"ornek.com","include_subdomains":true,"allowed_issuers":"let's encrypt"}`); !r.Up {
		t.Fatalf("izinli: %+v", r)
	}
	r = ctRun(t, `{"domain":"ornek.com","include_subdomains":true,"allowed_issuers":"DigiCert, Sectigo","change_alert":true}`)
	if r.Up || !strings.Contains(r.Message, "İzin verilmeyen sağlayıcıdan 2 sertifika") {
		t.Fatalf("izinsiz: %+v", r)
	}
	// Kaynak kapalı: çalışıyor, not, özet yok.
	ctServer(t, 502, &body)
	r = ctRun(t, `{"domain":"ornek.com","change_alert":true}`)
	if !r.Up || r.Content != nil || !strings.Contains(r.Message, "CT kaynağı okunamadı") {
		t.Fatalf("kaynak kapalı: %+v", r)
	}
}

func TestCTNormalize(t *testing.T) {
	c := ctChecker{}
	for _, bad := range []string{`{"domain":""}`, `{"domain":"localhost"}`, `{"domain":"a b.com"}`, `{"domain":"x.com/y"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
	n, err := c.Normalize(json.RawMessage(`{"domain":"*.Ornek.com","allowed_issuers":"A, a\nB"}`))
	if err != nil || !strings.Contains(string(n), `"domain":"ornek.com"`) || !strings.Contains(string(n), `"allowed_issuers":"A\nB"`) {
		t.Fatalf("normalize: %s %v", n, err)
	}
}

// TestCTReal gerçek crt.sh ile (elle: BEKCI_TEST_CT=alan.adi).
func TestCTReal(t *testing.T) {
	d := os.Getenv("BEKCI_TEST_CT")
	if d == "" {
		t.Skip("BEKCI_TEST_CT yok")
	}
	r := ctRun(t, `{"domain":"`+d+`","include_subdomains":true,"change_alert":true}`)
	t.Logf("%+v %+v", r, r.Content)
	if !r.Up || r.Content == nil {
		t.Fatalf("gerçek crt.sh: %+v", r)
	}
}

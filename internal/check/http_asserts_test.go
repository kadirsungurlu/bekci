package check

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestHTTPHeaderAsserts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Cache", "HIT from edge-3")
		w.Header().Add("Set-Cookie", "a=1")
		w.Header().Add("Set-Cookie", "sess=gizli; HttpOnly")
		w.Header().Set("Strict-Transport-Security", "max-age=63072000")
		if r.URL.Path == "/yavas" {
			time.Sleep(150 * time.Millisecond)
		}
		w.Write([]byte("ok"))
	}))
	defer srv.Close()

	cases := []struct {
		name    string
		asserts []map[string]string
		up      bool
		msg     string
	}{
		{"var", []map[string]string{{"name": "x-cache", "op": "exists"}}, true, ""},
		{"yok", []map[string]string{{"name": "X-Frame-Options", "op": "exists"}}, false, "Yanıt başlığı yok: X-Frame-Options"},
		{"eşit", []map[string]string{{"name": "X-Cache", "op": "equals", "value": "HIT from edge-3"}}, true, ""},
		{"eşit değil", []map[string]string{{"name": "X-Cache", "op": "equals", "value": "HIT"}}, false, "eşit değil"},
		{"içerir", []map[string]string{{"name": "X-Cache", "op": "contains", "value": "HIT"}}, true, ""},
		{"çok değerli", []map[string]string{{"name": "Set-Cookie", "op": "contains", "value": "HttpOnly"}}, true, ""},
		{"regex", []map[string]string{{"name": "Strict-Transport-Security", "op": "regex", "value": `max-age=\d{8}`}}, true, ""},
		{"regex uymuyor", []map[string]string{{"name": "Strict-Transport-Security", "op": "regex", "value": `max-age=\d{9}`}}, false, "düzenli ifadeye"},
		{"ikincisi başarısız", []map[string]string{{"name": "X-Cache", "op": "exists"}, {"name": "X-Cache", "op": "contains", "value": "MISS"}}, false, "içermiyor"},
	}
	for _, tc := range cases {
		res := run(t, "http", map[string]any{"url": srv.URL, "header_asserts": tc.asserts})
		if res.Up != tc.up || (tc.msg != "" && !strings.Contains(res.Message, tc.msg)) {
			t.Errorf("%s: up=%v msg=%q", tc.name, res.Up, res.Message)
		}
		if strings.Contains(res.Message, "gizli") {
			t.Errorf("%s: başlık değeri iletiye sızdı: %q", tc.name, res.Message)
		}
		if !res.Up {
			assertEnglish(t, res.Message)
		}
	}

	// Süre sınırı: aşılınca down, aşılmayınca up.
	res := run(t, "http", map[string]any{"url": srv.URL + "/yavas", "max_ms": 50})
	if res.Up || !strings.Contains(res.Message, "Yanıt süresi sınırı aşıldı") {
		t.Fatalf("max_ms: up=%v msg=%q", res.Up, res.Message)
	}
	if en := i18n.Message(i18n.EN, res.Message); !strings.HasPrefix(en, "Response time limit exceeded") {
		t.Errorf("en: %q", en)
	}
	if res := run(t, "http", map[string]any{"url": srv.URL, "max_ms": 5000}); !res.Up {
		t.Errorf("max_ms 5000: %q", res.Message)
	}
}

func TestHTTPHeaderAssertsNormalize(t *testing.T) {
	bad := []map[string]any{
		{"header_asserts": []map[string]string{{"name": "X Kötü", "op": "exists"}}},
		{"header_asserts": []map[string]string{{"name": "X-A", "op": "gibi", "value": "a"}}},
		{"header_asserts": []map[string]string{{"name": "X-A", "op": "equals"}}},
		{"header_asserts": []map[string]string{{"name": "X-A", "op": "regex", "value": "("}}},
		{"max_ms": -1},
		{"max_ms": 300001},
	}
	for i, b := range bad {
		b["url"] = "https://example.com"
		if _, err := normalizeHTTP(t, b); err == nil {
			t.Errorf("%d: hata bekleniyordu", i)
		}
	}
	many := make([]map[string]string, 11)
	for i := range many {
		many[i] = map[string]string{"name": "X-A", "op": "exists"}
	}
	if _, err := normalizeHTTP(t, map[string]any{"url": "https://example.com", "header_asserts": many}); err == nil {
		t.Error("11 doğrulama kabul edildi")
	}
	// Boş satırlar atılır, exists değeri temizlenir, op boşsa exists.
	c, err := normalizeHTTP(t, map[string]any{"url": "https://example.com", "header_asserts": []map[string]string{
		{"name": "", "op": "equals", "value": ""}, {"name": " X-A ", "value": "artık"},
	}})
	if err != nil || len(c.HeaderAsserts) != 1 || c.HeaderAsserts[0] != (HeaderAssert{Name: "X-A", Op: "exists"}) {
		t.Fatalf("normalize: %v %+v", err, c.HeaderAsserts)
	}
	// Alan yoksa kayda yazılmaz.
	raw, _ := httpChecker{}.Normalize([]byte(`{"url":"https://example.com"}`))
	if strings.Contains(string(raw), "header_asserts") || strings.Contains(string(raw), "max_ms") {
		t.Errorf("boş alan yazıldı: %s", raw)
	}
}

package api

import (
	"fmt"
	"testing"
)

func TestCleanCustomCSS(t *testing.T) {
	ok := []string{
		"",
		".sv { --accent: #0a7; }\nbody > header { font-weight: 600 }",
		`.top { background: url("data:image/png;base64,AAAA") }`,
		`.top { background: url(/api/public/pages/x/logo) }`,
		`.q::before { content: "\201C" }`,
		`@media (max-width: 640px) { .sv { padding: 0 } }`,
	}
	for _, c := range ok {
		if _, err := cleanCustomCSS(c); err != nil {
			t.Errorf("geçmeliydi %q: %v", c, err)
		}
	}
	bad := []string{
		"</style><script>alert(1)</script>",
		"<!-- x -->",
		`@import "https://x.test/a.css";`,
		`@\69mport url(x.css);`,
		`@im/**/port "a.css";`,
		`a { background: url(https://x.test/p.png) }`,
		`a { background: URL( '//x.test/p.png' ) }`,
		`a { background: u\72l(http://x.test) }`,
		`@font-face { font-family: x; src: url(http://x.test/f.woff) }`,
		`a { background: image-set("https://x.test/a.png" 1x) }`,
		`a { width: expression(alert(1)) }`,
		`a { \3c /style> }`,
		string(make([]byte, maxCustomCSS+1)),
	}
	for _, c := range bad {
		if _, err := cleanCustomCSS(c); err == nil {
			t.Errorf("reddedilmeliydi %.60q", c)
		}
	}
}

func TestStatusPageCustomCSS(t *testing.T) {
	pe := setupPages(t)
	a := pe.seedMonitor("A", "https://a.example.com")
	body := func(css any) map[string]any {
		b := map[string]any{"slug": "genel", "title": "Durum", "sections": []map[string]any{{"monitors": []map[string]any{{"id": a.ID}}}}}
		if css != nil {
			b["custom_css"] = css
		}
		return b
	}
	var p pageResp
	pe.mustDo("POST", "/api/status-pages", body(".sv { --x: 1 }"), &p, 201)
	url := fmt.Sprintf("/api/status-pages/%d", p.ID)
	pe.mustDo("PUT", url, body("</style><script>x</script>"), nil, 400)
	pe.mustDo("PUT", url, body("@import 'https://x.test/a.css';"), nil, 400)
	// Alan gönderilmezse değişmez.
	pe.mustDo("PUT", url, body(nil), nil, 200)
	var pub map[string]any
	pe.mustDo("GET", "/api/public/pages/genel", nil, &pub, 200)
	if pub["custom_css"] != ".sv { --x: 1 }" {
		t.Fatalf("genel yanıtta özel CSS yok: %v", pub["custom_css"])
	}
	pe.mustDo("PUT", url, body(""), nil, 200)
	pub = nil
	pe.mustDo("GET", "/api/public/pages/genel", nil, &pub, 200)
	if _, ok := pub["custom_css"]; ok {
		t.Fatalf("boş CSS yanıtta olmamalı: %v", pub["custom_css"])
	}
}

package api

import (
	"fmt"
	"testing"
)

// ÜRÜN-69: "yalnız panel kullanıcıları" sayfasını oturumlu kullanıcı görür,
// ziyaretçi 401 alır; gömme uçları kapalıdır; şifre de varsa şifre de açar.
func TestPublicPageMembersOnly(t *testing.T) {
	pe := setupPages(t)
	var p pageResp
	pe.mustDo("POST", "/api/status-pages", map[string]any{"slug": "ic", "title": "İç sayfa", "members_only": true}, &p, 201)
	if !p.MembersOnly {
		t.Fatalf("members_only kaydedilmedi: %+v", p)
	}
	visitor := pe.anon()
	var locked map[string]any
	if code := visitor.do("GET", "/api/public/pages/ic", nil, &locked); code != 401 || locked["members_only"] != true ||
		locked["has_password"] != false || locked["sections"] != nil {
		t.Fatalf("ziyaretçi görmemeli: %d %v", code, locked)
	}
	// Oturumlu yönetici görür.
	var pub publicPayload
	pe.mustDo("GET", "/api/public/pages/ic", nil, &pub, 200)
	if pub.Title != "İç sayfa" {
		t.Fatalf("oturumlu kullanıcı sayfayı görmeli: %+v", pub)
	}
	// Gömme/okuyucu uçları ziyaretçiye ve oturumluya kapalı ya da kilitli.
	for _, u := range []string{"/durum/ic/widget.js", "/durum/ic/bakim.ics", "/durum/ic/api/v2/summary.json"} {
		if code := visitor.do("GET", u, nil, nil); code == 200 {
			t.Errorf("%s ziyaretçiye açık", u)
		}
	}
	if resp, _ := visitor.raw("GET", "/api/public/pages/ic/feed.xml", "", "", nil); resp.StatusCode != 401 {
		t.Errorf("akış ziyaretçiye açık: %d", resp.StatusCode)
	}
	visitor.mustDo("POST", "/api/public/pages/ic/unlock", map[string]string{"password": "x"}, nil, 200)
	visitor.mustDo("GET", "/api/public/pages/ic", nil, nil, 401)

	// Şifre de konursa şifreyi bilen ziyaretçi açar.
	pe.mustDo("PUT", fmt.Sprintf("/api/status-pages/%d", p.ID), map[string]any{"slug": "ic", "title": "İç sayfa", "password": "ortak-sifre"}, nil, 200)
	if code := visitor.do("GET", "/api/public/pages/ic", nil, &locked); code != 401 || locked["has_password"] != true || locked["members_only"] != true {
		t.Fatalf("şifre + üye kilidi: %d %v", code, locked)
	}
	visitor.mustDo("POST", "/api/public/pages/ic/unlock", map[string]string{"password": "ortak-sifre"}, nil, 200)
	visitor.mustDo("GET", "/api/public/pages/ic", nil, nil, 200)
	pe.mustDo("GET", "/api/public/pages/ic", nil, nil, 200)

	// Kapatılınca (şifresiz) herkes görür; alan gönderilmezse değişmez.
	pe.mustDo("PUT", fmt.Sprintf("/api/status-pages/%d", p.ID), map[string]any{"slug": "ic", "title": "İç sayfa", "password": ""}, &p, 200)
	if !p.MembersOnly {
		t.Fatal("members_only gönderilmeden değişti")
	}
	pe.mustDo("PUT", fmt.Sprintf("/api/status-pages/%d", p.ID), map[string]any{"slug": "ic", "title": "İç sayfa", "members_only": false}, nil, 200)
	pe.anon().mustDo("GET", "/api/public/pages/ic", nil, nil, 200)
}

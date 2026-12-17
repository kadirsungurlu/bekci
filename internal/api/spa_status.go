package api

import (
	"bytes"
	"errors"
	"html"
	"io"
	"io/fs"
	"net/http"
	"regexp"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Tek sayfalık uygulamanın durum kodu ------------------------------------------------
//
// Arayüz bilinmeyen yollarda da index.html ile açılır (istemci tarafı
// yönlendirme). Herkese açık durum sayfası yollarında bu, olmayan veya
// yayında olmayan (taslak) sayfanın da "200 OK" dönmesi demekti: arama
// motorları ve izleme araçları boş sayfayı var sanıyordu. Artık böyle bir
// istekte aynı HTML (arayüz "bulunamadı" görünümünü gösterir) 404 durum
// koduyla gönderilir.

// spaStatus index.html'in hangi durum koduyla sunulacağını söyler (p temizlenmiş yol):
//   - /durum/<kısa-ad>: sayfa yoksa veya yayında değilse 404;
//   - yayında olmayan bir sayfanın özel alan adına gelen istek: 404 (yönetim
//     arayüzü özel alan adında açılmaz, gösterilecek sayfa da yok);
//   - aksi halde 200. Veritabanı hatasında 200 (sayfa yine de denensin).
func (s *Server) spaStatus(r *http.Request, p string) int {
	if s.store == nil || s.pages == nil {
		return http.StatusOK // yalnızca arayüz dosyalarıyla kurulmuş sunucu (testler)
	}
	if slug, ok := durumPathSlug(p); ok {
		if !slugRe.MatchString(slug) {
			return http.StatusNotFound
		}
		pg, err := s.store.PageBySlug(r.Context(), slug)
		switch {
		case errors.Is(err, store.ErrNotFound):
			return http.StatusNotFound
		case err != nil:
			s.log.Error("durum sayfası okunamadı", "hata", err)
			return http.StatusOK
		case !pg.Published:
			return http.StatusNotFound
		}
		return http.StatusOK
	}
	if d, ok := s.domainPageFor(r); ok && !d.published {
		return http.StatusNotFound
	}
	return http.StatusOK
}

// serveIndexStatus index.html'i verilen (200 dışı) durum koduyla yazar.
// http.ServeContent her zaman 200/304 döndüğü için elle yazılır.
func serveIndexStatus(w http.ResponseWriter, r *http.Request, f fs.File, status int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		io.Copy(w, f)
	}
}

// durumPathSlug /durum/<kısa-ad> ve /durum/<kısa-ad>/gecmis (olay geçmişi,
// ÜRÜN-93) yollarının kısa adını küçük harfle döner.
func durumPathSlug(p string) (string, bool) {
	rest, ok := strings.CutPrefix(p, "/durum/")
	if !ok {
		return "", false
	}
	rest = strings.TrimSuffix(rest, "/gecmis")
	if strings.Contains(rest, "/") {
		return "", false
	}
	return strings.ToLower(rest), true
}

// faviconRe index.html'deki simge bağlantısı (rel="icon"; apple-touch-icon değil).
var faviconRe = regexp.MustCompile(`<link rel="icon"[^>]*>`)

// withFavicon index.html'deki favicon bağlantısını verilen adresle değiştirir
// (ÜRÜN-105: durum sayfası logosu). Bağlantı yoksa </head> (yoksa <title>) önüne eklenir.
// Logo SVG olamaz (pages.go), türü tarayıcı içerikten anlar.
func withFavicon(b []byte, href string) []byte {
	tag := []byte(`<link rel="icon" href="` + html.EscapeString(href) + `" />`)
	if faviconRe.Match(b) {
		return faviconRe.ReplaceAllLiteral(b, tag)
	}
	for _, at := range []string{"</head>", "<title"} {
		if i := bytes.Index(b, []byte(at)); i >= 0 {
			return append(append(append([]byte{}, b[:i]...), tag...), b[i:]...)
		}
	}
	return b
}

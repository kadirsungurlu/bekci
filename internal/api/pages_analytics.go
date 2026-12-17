package api

import (
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Durum sayfası ziyaretçi analitiği (ÜRÜN-44).
//
// KARAR: sabit sağlayıcı listesi (Plausible, Umami, Google Analytics 4); serbest
// betik/HTML alınmaz. Betik yalnız herkese açık durum sayfasında (/durum/<slug>
// ve özel alan adı) yüklenir; yönetim paneli ve düzenleyici önizlemesi etkilenmez.
// CSP genişletmesi yalnız o sayfanın index.html yanıtında ve yalnız seçilen
// sağlayıcının kökleri için yapılır (inline betik izni verilmez: GA4 gtag
// çağrıları derlenmiş arayüz betiğinden yapılır). Sayfa sahibi ziyaretçi
// bilgilendirmesinden (çerez/gizlilik metni) sorumludur; Plausible ve Umami
// çerezsizdir.

var (
	plausibleSiteRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$`)
	umamiSiteRe     = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	ga4SiteRe       = regexp.MustCompile(`^G-[A-Z0-9]{4,20}$`)
)

const (
	plausibleCloud = "https://plausible.io"
	umamiCloud     = "https://cloud.umami.is"
)

// cleanAnalytics girdiyi doğrular; sağlayıcı boşsa nil (kapalı) döner.
func cleanAnalytics(in *store.PageAnalytics) (*store.PageAnalytics, error) {
	if in == nil || strings.TrimSpace(in.Provider) == "" {
		return nil, nil
	}
	a := store.PageAnalytics{Provider: strings.ToLower(strings.TrimSpace(in.Provider)), Site: strings.TrimSpace(in.Site)}
	host := strings.TrimSpace(in.Host)
	switch a.Provider {
	case "plausible":
		a.Site = strings.ToLower(a.Site)
		if !plausibleSiteRe.MatchString(a.Site) {
			return nil, badInput("Plausible için site alan adı geçersiz")
		}
	case "umami":
		a.Site = strings.ToLower(a.Site)
		if !umamiSiteRe.MatchString(a.Site) {
			return nil, badInput("Umami web sitesi kimliği geçersiz")
		}
	case "ga4":
		a.Site = strings.ToUpper(a.Site)
		if !ga4SiteRe.MatchString(a.Site) {
			return nil, badInput("Google Analytics ölçüm kimliği G- ile başlamalı")
		}
		if host != "" {
			return nil, badInput("Google Analytics için sunucu adresi verilmez")
		}
		return &a, nil
	default:
		return nil, badInput("Analitik sağlayıcısı geçersiz")
	}
	if host != "" {
		o, ok := analyticsOrigin(host)
		if !ok {
			return nil, badInput("Analitik sunucu adresi https:// ile başlayan yolsuz bir adres olmalı")
		}
		a.Host = o
	}
	return &a, nil
}

// analyticsOrigin yalnız https kökünü kabul eder (yol, sorgu, kimlik yok).
func analyticsOrigin(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimRight(raw, "/"))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" ||
		u.RawQuery != "" || u.Fragment != "" || len(raw) > 200 || strings.ContainsAny(u.Host, " ;'\"*") {
		return "", false
	}
	return "https://" + strings.ToLower(u.Host), true
}

// analyticsScript herkese açık sayfa JSON'undaki betik bilgisi.
type analyticsScript struct {
	Provider string `json:"provider"`
	Src      string `json:"src"`
	Site     string `json:"site"`
}

func analyticsView(a *store.PageAnalytics) *analyticsScript {
	if a == nil {
		return nil
	}
	switch a.Provider {
	case "plausible":
		h := a.Host
		if h == "" {
			h = plausibleCloud
		}
		return &analyticsScript{Provider: a.Provider, Src: h + "/js/script.js", Site: a.Site}
	case "umami":
		h := a.Host
		if h == "" {
			h = umamiCloud
		}
		return &analyticsScript{Provider: a.Provider, Src: h + "/script.js", Site: a.Site}
	case "ga4":
		return &analyticsScript{Provider: a.Provider, Src: "https://www.googletagmanager.com/gtag/js?id=" + url.QueryEscape(a.Site), Site: a.Site}
	}
	return nil
}

// analyticsCSP sağlayıcıya göre genişletilmiş CSP (securityHeaders ile aynı taban).
func analyticsCSP(a *store.PageAnalytics) string {
	script, connect, img := "", "", ""
	switch a.Provider {
	case "plausible", "umami":
		o := a.Host
		if o == "" {
			o = plausibleCloud
			if a.Provider == "umami" {
				o = umamiCloud
			}
		}
		if a.Provider == "umami" && a.Host == "" {
			// Umami bulutu veriyi ayrı alt alan adına gönderir.
			connect = " " + o + " https://api-gateway.umami.dev"
		} else {
			connect = " " + o
		}
		script = " " + o
	case "ga4":
		script = " https://www.googletagmanager.com"
		connect = " https://*.google-analytics.com https://*.analytics.google.com https://*.googletagmanager.com"
		img = " https://*.google-analytics.com https://*.googletagmanager.com"
	default:
		return ""
	}
	return "default-src 'self'; script-src 'self'" + script + "; style-src 'self' 'unsafe-inline'; img-src 'self' data:" + img +
		"; connect-src 'self'" + connect + "; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"
}

// indexAnalyticsCSP index.html yanıtı bir durum sayfasına aitse sayfa
// başlıklarını kurar: analitik açıksa CSP genişler, "arama motorlarından
// gizle" açıksa X-Robots-Tag (ÜRÜN-80). Sayfanın logosu varsa adresini
// döner: index.html'deki favicon onunla değiştirilir (ÜRÜN-105).
func (s *Server) indexAnalyticsCSP(w http.ResponseWriter, r *http.Request) (favicon string) {
	if s.store == nil || s.pages == nil {
		return ""
	}
	slug := ""
	if sl, ok := durumPathSlug(path.Clean("/" + r.URL.Path)); ok {
		slug = sl
	} else if d, ok := s.domainPageFor(r); ok {
		slug = d.slug
	}
	if slug == "" || !slugRe.MatchString(slug) {
		return ""
	}
	e, err := s.publicEntry(r.Context(), slug)
	if err != nil || e == nil || !e.page.Published {
		return ""
	}
	if e.page.NoIndex {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	}
	if u := logoURL(e.page); u != nil {
		favicon = *u
	}
	if a := e.page.Analytics; a != nil {
		if csp := analyticsCSP(a); csp != "" {
			w.Header().Set("Content-Security-Policy", csp)
		}
	}
	return favicon
}

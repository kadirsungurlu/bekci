package api

// Durum sayfasının başka sitelere gömülen özeti (ÜRÜN-21):
//
//	GET /durum/{slug}/widget.js  — kendi kendine yeten betik: sayfanın genel
//	                               durumu + açık olay başlığı, Shadow DOM içinde
//	GET /durum/{slug}/rozet.svg  — tek satırlık rozet (badges.go görünümü)
//
// Yalnız yayınlanmış ve parolasız sayfalar; diğerleri 404 (varlık sızdırmaz).
// Veri betiğe gömülür: gömen sitenin connect-src'si panele açılmak zorunda
// kalmaz, yalnız script-src (ya da img-src) panel adresini içermelidir. Biçem
// adoptedStyleSheets ile verilir (style-src 'unsafe-inline' gerekmez), metin
// yalnız textContent ile yazılır (innerHTML yok). Kimliksiz istekler rozetlerle
// aynı IP hız sınırını paylaşır; yanıt sayfa önbelleğinden gelir.

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.HandleFunc("GET /durum/{slug}/widget.js", s.publicWidgetJS)
		mux.HandleFunc("GET /durum/{slug}/rozet.svg", s.publicWidgetBadge)
	})
}

// widgetState gömülen özetin verisi (betiğe JSON olarak girer).
type widgetState struct {
	State    string `json:"state"` // up | partial | down | maintenance | unknown
	Text     string `json:"text"`
	Incident string `json:"incident,omitempty"` // en yeni açık olayın başlığı
	Title    string `json:"title"`
	URL      string `json:"url"`
	Label    string `json:"label"` // erişilebilir ad: "<başlık> durumu"
}

// widgetPage sayfanın gömülebilir özetini döner; sayfa yok, yayında değil ya
// da parolalıysa nil. Yanıtı yazdıysa (hata, hız sınırı) ok=false.
func (s *Server) widgetPage(w http.ResponseWriter, r *http.Request) (*widgetState, bool) {
	if !s.badges.rate(clientIP(r), s.now()) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "Çok fazla istek", http.StatusTooManyRequests)
		return nil, false
	}
	e, err := s.publicEntry(r.Context(), strings.ToLower(r.PathValue("slug")))
	if err != nil {
		s.dbError(w, err)
		return nil, false
	}
	if e == nil || e.page.HasPassword {
		http.Error(w, "Durum sayfası bulunamadı", http.StatusNotFound)
		return nil, false
	}
	var v struct {
		Title     string `json:"title"`
		Status    string `json:"status"`
		Lang      string `json:"lang"`
		Incidents []struct {
			Title      string `json:"title"`
			Monitor    string `json:"monitor"`
			ResolvedAt int64  `json:"resolved_at"`
		} `json:"incidents"`
		Maintenance []struct {
			Ongoing bool `json:"ongoing"`
		} `json:"maintenance"`
	}
	if err := json.Unmarshal(e.payload, &v); err != nil {
		s.dbError(w, err)
		return nil, false
	}
	lang := i18n.Or(v.Lang)
	if q := r.URL.Query().Get("lang"); q == "tr" || q == "en" {
		lang = q
	}
	st := &widgetState{State: v.Status, Title: v.Title}
	switch v.Status {
	case "up", "partial", "down":
	default:
		st.State = "unknown"
	}
	if st.State == "up" || st.State == "unknown" {
		for _, m := range v.Maintenance {
			if m.Ongoing {
				st.State = "maintenance"
				break
			}
		}
	}
	st.Text = i18n.T(lang, "widget."+st.State)
	more := 0
	for _, inc := range v.Incidents { // yeniden eskiye
		if inc.ResolvedAt != 0 {
			continue
		}
		t := inc.Title
		if t == "" {
			t = inc.Monitor
		}
		if st.Incident == "" {
			st.Incident = t
		} else {
			more++
		}
	}
	if more > 0 {
		st.Incident += " " + i18n.T(lang, "widget.more", more)
	}
	st.URL = s.feedBase(r, e.page) + "/durum/" + e.page.Slug
	st.Label = i18n.T(lang, "widget.label", v.Title)
	return st, true
}

func (s *Server) publicWidgetBadge(w http.ResponseWriter, r *http.Request) {
	o, err := parseBadgeOpts(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	st, ok := s.widgetPage(w, r)
	if !ok {
		return
	}
	color := o.greyColor
	switch st.State {
	case "up":
		color = o.upColor
	case "partial":
		color = o.pendingColor
	case "down":
		color = o.downColor
	case "maintenance":
		color = o.color
	}
	label := st.Title
	if o.label != "" {
		label = o.label
	}
	label = cleanLabel(label)
	h := w.Header()
	h.Set("Content-Type", "image/svg+xml; charset=utf-8")
	h.Set("Cache-Control", "public, max-age=60")
	w.Write([]byte(renderBadge(label, st.Text, o.labelColor, color, o.style)))
}

func (s *Server) publicWidgetJS(w http.ResponseWriter, r *http.Request) {
	st, ok := s.widgetPage(w, r)
	if !ok {
		return
	}
	data, err := json.Marshal(st) // <, >, & ve U+2028/2029 kaçırılır: betikte güvenli
	if err != nil {
		s.dbError(w, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/javascript; charset=utf-8")
	h.Set("Cache-Control", "public, max-age=60")
	var b strings.Builder
	b.WriteString("(function(){var d=")
	b.Write(data)
	b.WriteString(";")
	b.WriteString(widgetScript)
	b.WriteString("})();\n")
	w.Write([]byte(b.String()))
}

// widgetScript gömülen betiğin değişmeyen gövdesi (d: widgetState).
// Yerleşim: betik etiketinde data-target="#kimlik" varsa o öğe, yoksa betiğin
// hemen ardı. Tema: data-theme="light|dark|auto" (varsayılan auto).
const widgetScript = `var s=document.currentScript;var doc=document;
var css=":host{all:initial;display:inline-block;font:14px/1.4 system-ui,-apple-system,'Segoe UI',Roboto,sans-serif;--bg:#fff;--fg:#1f2328;--mut:#59636e;--bd:#d1d9e0}"+
":host([data-theme=dark]){--bg:#161b22;--fg:#e6edf3;--mut:#9198a1;--bd:#30363d}"+
"@media (prefers-color-scheme:dark){:host([data-theme=auto]){--bg:#161b22;--fg:#e6edf3;--mut:#9198a1;--bd:#30363d}}"+
"a{display:flex;gap:10px;align-items:flex-start;padding:10px 14px;border:1px solid var(--bd);border-radius:8px;background:var(--bg);color:var(--fg);text-decoration:none;max-width:360px;box-sizing:border-box}"+
"a:hover{border-color:var(--mut)}a:focus-visible{outline:2px solid #2f81f7;outline-offset:2px}"+
".dot{flex:none;width:10px;height:10px;border-radius:50%;margin-top:5px;background:#8c959f}"+
".up .dot{background:#1a7f37}.partial .dot{background:#bf8700}.down .dot{background:#cf222e}.maintenance .dot{background:#0969da}"+
".t{font-weight:600}.i{color:var(--mut);font-size:13px;margin-top:2px;overflow-wrap:anywhere}";
function el(t,c,x){var e=doc.createElement(t);if(c)e.className=c;if(x)e.textContent=x;return e}
var host=null;var sel=s&&s.getAttribute("data-target");if(sel){try{host=doc.querySelector(sel)}catch(e){}}
if(!host){host=el("span");if(s&&s.parentNode)s.parentNode.insertBefore(host,s.nextSibling);else doc.body.appendChild(host)}
var th=(s&&s.getAttribute("data-theme"))||"auto";if(th!=="light"&&th!=="dark")th="auto";host.setAttribute("data-theme",th);
var root=host.attachShadow?host.attachShadow({mode:"open"}):host;
if(root!==host&&"adoptedStyleSheets" in root&&typeof CSSStyleSheet==="function"){try{var sh=new CSSStyleSheet();sh.replaceSync(css);root.adoptedStyleSheets=[sh]}catch(e){root.appendChild(el("style","",css))}}else{root.appendChild(el("style","",css))}
var a=el("a",d.state);a.href=d.url;a.target="_blank";a.rel="noopener";a.setAttribute("aria-label",d.label+": "+d.text+(d.incident?", "+d.incident:""));
a.appendChild(el("span","dot"));var b=el("span");b.appendChild(el("div","t",d.text));
if(d.incident){b.appendChild(el("div","i",d.incident))}
a.appendChild(b);root.appendChild(a);`

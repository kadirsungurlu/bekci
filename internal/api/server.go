// Package api arayüzün kullandığı REST API'yi, canlı olay akışını (SSE),
// push adresini ve gömülü arayüz dosyalarını sunar.
package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/kadirsungurlu/bekci/internal/lisansyonet"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kadirsungurlu/bekci/internal/engine"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/servers"
	"github.com/kadirsungurlu/bekci/internal/store"
)

type Server struct {
	store    *store.Store
	engine   *engine.Engine
	hub      *engine.Hub
	notifier *notify.Dispatcher
	log      *slog.Logger
	static   fs.FS
	version  string
	limiter  *loginLimiter
	// mobileInfoLimiter kimliksiz GET /api/mobile/info için IP başına sınır.
	mobileInfoLimiter *ipLimiter
	// mobilePushTest cihaz başına POST /api/mobile/push/test sınırı (dakikada 5).
	mobilePushTestLim *ipLimiter
	mdial             mobileDialCache // mobil ana ekran kadranı (mobile_home.go)
	now               func() time.Time
	pages             *pagesState   // durum sayfası önbellekleri (pages.go)
	live              *publicLive   // durum sayfası canlı akışı (public_live.go)
	probeRL           *probeLimiter // kontrol noktası istek sınırı (probes.go)
	upd               *updateState  // yeni sürüm denetimi (updatecheck.go)
	// probePolls ajan başına son verilen iş listesi sürümü (uzun yoklama; probes.go)
	probePolls *probePolls
	// probeHold iş listesi isteğinin en uzun bekletilmesi (0: probeHold; testler kısaltır)
	probeHold time.Duration
	// probeConns uzun yoklama bağlantıları: kopan ajanın konumları hemen "sonuç yok" (probes.go)
	probeConns *probeConns
	// probeReconnect normal yanıttan sonra ajanın yeniden bağlanması için beklenen süre
	// (0: probeReconnectWait; testler kısaltır)
	probeReconnect time.Duration
	// probeAuthRL başarısız ajan kimlik doğrulaması için IP başına ön sınır (probe_guard.go)
	probeAuthRL   *probeAuthLimiter
	badges        *badgeState    // rozet önbelleği ve IP hız sınırı (badges.go)
	notifyRL      *notifyLimiter // bildirim test/örnek hız sınırı (notifications.go)
	tryRL         *ipLimiter     // POST /api/monitors/try kullanıcı başına (monitor_try.go)
	pushRL        *ipLimiter     // push sinyali için IP başına hız sınırı (ratelimit.go)
	incomingRL    *ipLimiter     // gelen uyarı, IP başına (incoming.go)
	incomingMonRL *ipLimiter     // gelen uyarı, monitör başına
	servers       *servers.Service
	// ek Pro eklentilerinin sunucu başına durumu (eklenti.go; anahtar eklenti adı)
	ek sync.Map
	// sseRecheck canlı akışta keepalive ve erişimin yeniden doğrulanma aralığı
	// (varsayılan 25 sn; testler kısaltır).
	sseRecheck time.Duration
	// scopeSig görünürlük değişikliğini açık akışlara duyurur (scope_signal.go).
	scopeSig scopeSignal
	// relaxTimeoutRule "zaman aşımı < kontrol aralığı" kuralını kapatır:
	// yalnızca testler için (aralıklar milisaniye biriminde çalışır).
	relaxTimeoutRule bool
	// mailer sistem e-postası (şifre sıfırlama; password_reset.go); testler sahteyle değiştirir.
	mailer Mailer
	// subMailer durum sayfası abone e-postaları (ek başlıklı; subscribers.go); testler sahteyle değiştirir.
	subMailer HeaderMailer
	// subs abonelik bildirimi birleştirme ve hız sınırları (subscribers_notify.go).
	subs *subState
	// origins yönetici oturumlarından öğrenilen dış adresler (dis_adres.go).
	origins knownOrigins
	// updFailAudit agent.update_failed kaydının ajan başına hız sınırı (agentupdate.go).
	updFailAudit updateAuditLimit
	// versionAudit agent.update (sürüm değişimi) kaydının ajan başına sınırı.
	versionAudit updateAuditLimit
	// oidcProviders OIDC sağlayıcı keşif önbelleği (oidc.go).
	oidcProviders *oidcProviders
	// vapidKeys Web Push anahtar çifti önbelleği; pushClient push servisine
	// giden HTTP istemcisi (nil: varsayılan; webpush.go).
	vapidKeys  vapidState
	pushClient *http.Client
	// ios iOS (APNs) gönderim yolu (ios_push.go).
	ios iosState
	// sessTouch oturum son görülme yazımını seyrekleştirir (sessions.go).
	sessTouch *sessionTouches
	// mesh ajan dinleme portları ve "mesh" yayını seyreltmesi (probes_mesh.go).
	mesh meshState

	// BaseURL uygulamanın dış adresi (BASE_URL); durum sayfası özel alan adı
	// bu adresin sunucu adıyla aynı olamaz. Boş olabilir.
	BaseURL string
	// ProbeImage kontrol noktası kurulum komutunda gösterilecek Docker imajı
	// (PROBE_IMAGE); boşsa "uptime".
	ProbeImage string
	// AgentDir başka platformlar için derlenmiş ajan programlarının klasörü
	// (AGENT_DIR; uptime-<os>-<arch>[.exe]). GET /api/probe/binary?os=…&arch=…
	// buradan sunar.
	AgentDir string
	// proOzellik lisansta Pro özelliği açık mı (nil: hepsi kapalı; kanca.go).
	proOzellik func(string) bool
	// lisans lisans servisi (nil: lisans uçları 503, Pro kapalı; license.go).
	lisans *lisansyonet.Yonetici
}

// DefaultAgentDir Docker imajında ajan programlarının bulunduğu klasör.
const DefaultAgentDir = "/usr/local/share/uptime/agents"

func New(st *store.Store, e *engine.Engine, hub *engine.Hub, n *notify.Dispatcher, log *slog.Logger, static fs.FS, version string) *Server {
	s := &Server{
		store: st, engine: e, hub: hub, notifier: n, log: log, static: static, version: version,
		limiter: newLoginLimiter(), now: time.Now, pages: newPagesState(), live: newPublicLive(), probeRL: newProbeLimiter(), upd: &updateState{},
		badges:            newBadgeState(),
		notifyRL:          newNotifyLimiter(),
		tryRL:             newIPLimiter(tryPerUser),
		pushRL:            newIPLimiter(pushPerMinute),
		incomingRL:        newIPLimiter(incomingPerMinIP),
		incomingMonRL:     newIPLimiter(incomingPerMinMonitor),
		mobileInfoLimiter: newIPLimiter(mobileInfoPerMin),
		mobilePushTestLim: newIPLimiter(5),
		probeAuthRL:       newProbeAuthLimiter(),
		probePolls:        newProbePolls(),
		probeConns:        newProbeConns(),
		sseRecheck:        25 * time.Second,
		AgentDir:          DefaultAgentDir,
		mailer:            notify.SendMail,
		subMailer:         notify.SendMailHeaders,
		subs:              newSubState(),
		oidcProviders:     &oidcProviders{},
		sessTouch:         newSessionTouches(),
	}
	var (
		pub servers.Publisher
		not servers.Notifier
	)
	if hub != nil {
		pub = hub
	}
	if n != nil {
		not = n
		// Olay açan/kapatan monitör bildirimleri durum sayfası abonelerine de gider.
		// Olay kapanışı iOS Canlı Etkinliğini de bitirir (ios_activity.go).
		n.SetObserver(func(ev notify.Event) {
			s.subObserve(ev)
			s.activityObserve(ev)
		})
	}
	s.servers = servers.New(st, pub, not, log)
	if e != nil {
		s.servers.SetConnectionSource(e.ProbeGoneAt)
	}
	// Web Push kanalı bu sunucunun aboneliklerine gönderir (notify/webpush.go).
	notify.SetWebPushSender(&pushSender{s})
	// iOS kanalı mobil cihazlara APNs ya da röle ile gönderir (ios_push.go).
	notify.SetIOSSender(&iosSender{s})
	// Sunucu takibi API'nin saatini kullanır (testler s.now'ı değiştirir).
	s.servers.SetClock(func() time.Time { return s.now() })
	// Sunucu görünümündeki ajan güncelleme durumu (agentupdate.go).
	if e != nil {
		s.servers.SetUpdateStatus(s.agentUpdateStatus)
	}
	return s
}

// Servers sunucu takibi servisi (main çevrimdışı taramasını başlatır).
func (s *Server) Servers() *servers.Service { return s.servers }

// extraRoutes özellik dosyalarının init() içinde RegisterRoutes ile eklediği
// rotalar; paralel geliştirmede server.go'da çakışma olmasın diye.
var extraRoutes []func(s *Server, mux *http.ServeMux)

func RegisterRoutes(f func(s *Server, mux *http.ServeMux)) { extraRoutes = append(extraRoutes, f) }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /api/push/{token}", s.push)
	mux.HandleFunc("POST /api/push/{token}", s.push)
	mux.HandleFunc("GET /api/push/{token}/{op}", s.push)
	mux.HandleFunc("POST /api/push/{token}/{op}", s.push)

	mux.HandleFunc("GET /api/auth/state", s.authState)
	mux.HandleFunc("POST /api/auth/setup", s.setup)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.Handle("POST /api/auth/password", s.auth(s.changePassword))
	mux.Handle("PUT /api/auth/preferences", s.auth(s.updatePreferences))

	mux.Handle("GET /api/summary", s.auth(s.summary))
	mux.Handle("GET /api/monitors", s.auth(s.listMonitors))
	mux.Handle("POST /api/monitors", s.editor(s.createMonitor))
	mux.Handle("GET /api/monitors/{id}", s.auth(s.getMonitor))
	mux.Handle("PUT /api/monitors/{id}", s.editor(s.updateMonitor))
	mux.Handle("DELETE /api/monitors/{id}", s.editor(s.deleteMonitor))
	mux.Handle("POST /api/monitors/{id}/pause", s.editor(s.pauseMonitor))
	mux.Handle("POST /api/monitors/{id}/resume", s.editor(s.resumeMonitor))
	mux.Handle("GET /api/monitors/{id}/series", s.auth(s.monitorSeries))
	mux.Handle("GET /api/monitors/{id}/beats", s.auth(s.monitorBeats))
	mux.Handle("GET /api/monitors/{id}/incidents", s.auth(s.monitorIncidents))
	mux.Handle("GET /api/incidents", s.auth(s.listIncidents))

	mux.Handle("GET /api/notifications", s.editor(s.listNotifications))
	mux.Handle("POST /api/notifications", s.editor(s.createNotification))
	mux.Handle("PUT /api/notifications/{id}", s.editor(s.updateNotification))
	mux.Handle("DELETE /api/notifications/{id}", s.editor(s.deleteNotification))
	mux.Handle("POST /api/notifications/test", s.editor(s.testNotification))
	mux.Handle("POST /api/notifications/{id}/samples", s.editor(s.sampleNotifications))

	mux.Handle("GET /api/settings", s.admin(s.getSettings))
	mux.Handle("PUT /api/settings", s.admin(s.putSettings))
	mux.Handle("GET /api/events", s.auth(s.events))

	mux.Handle("GET /api/users", s.admin(s.listUsers))
	mux.Handle("POST /api/users", s.admin(s.createUser))
	mux.Handle("PUT /api/users/{id}", s.admin(s.updateUser))
	mux.Handle("DELETE /api/users/{id}", s.admin(s.deleteUser))
	mux.Handle("POST /api/users/{id}/password", s.admin(s.resetUserPassword))
	mux.Handle("GET /api/audit", s.admin(s.listAudit))
	mux.Handle("GET /api/audit/facets", s.admin(s.auditFacets))

	// Özellik dosyalarının kendi rotaları (RegisterRoutes).
	for _, f := range extraRoutes {
		f(s, mux)
	}

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "Bulunamadı")
	})
	mux.HandleFunc("/", s.serveStatic)

	// customDomainOnly: durum sayfasının özel alan adından gelen isteklerde
	// yönetim API'si kapalıdır (pages.go).
	// withLang: yanıt dili (hata mesajlarının çevirisi için; lang.go).
	return withLang(s.recoverer(s.logRequests(securityHeaders(s.customDomainOnly(csrf(mux))))))
}

// Ara katmanlar ------------------------------------------------------------------

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		// HSTS yalnızca HTTPS isteğinde: düz HTTP yanıtındaki başlık tarayıcılarca
		// yok sayılır, ayrıca yalnız HTTP ile çalışan kurulumu kilitlememeli.
		// Alt alan adları dahil edilmez (özel alan adları ayrı yönetilir).
		if isHTTPS(r) {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// csrf: API'yi değiştiren istekler özel bir başlık taşımalı. Başka bir siteden
// gelen form veya basit istek bu başlığı ekleyemez (CORS ön kontrolüne takılır).
// Push adresi dışarıdan çağrıldığı için muaftır. Oturum çerezi olmadan API
// anahtarıyla (Authorization: Bearer upk_…) gelen istekler de muaftır:
// tarayıcı bu başlığı başka siteden kendiliğinden eklemez (bkz. isAPIKeyRequest).
// Kontrol noktası uç noktaları (/api/probe/…) da aynı gerekçeyle muaftır
// (bkz. isProbeRequest). Durum sayfası aboneliğinden one-click çıkış
// (e-posta istemcisinin List-Unsubscribe-Post isteği) da muaftır: yalnızca
// imzalı belirtecin sahibi aboneyi siler (bkz. isUnsubscribeRequest).
func csrf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/api/push/") &&
			r.URL.Path != "/api/incoming" && !strings.HasPrefix(r.URL.Path, "/api/incoming/") &&
			r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("X-Uptime") != "1" &&
			!isAPIKeyRequest(r) && !isMobileLoginRequest(r) && !isProbeRequest(r) && !isUnsubscribeRequest(r) {
			writeError(w, http.StatusForbidden, "Geçersiz istek")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int)        { r.status = code; r.ResponseWriter.WriteHeader(code) }
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		if !strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api/events" {
			return
		}
		level := slog.LevelDebug
		if rec.status >= 500 {
			level = slog.LevelWarn
		}
		s.log.Log(r.Context(), level, "istek", "yöntem", r.Method, "yol", maskLogPath(r.URL.Path), "durum", rec.status, "süre", time.Since(start).Round(time.Millisecond))
	})
}

// maskLogPath push adresindeki gizli token'ı loga yazmadan önce gizler:
// /api/push/{token} → /api/push/***. Token bir sırdır; log dosyasına düşmemeli.
func maskLogPath(p string) string {
	if strings.HasPrefix(p, "/api/push/") {
		return "/api/push/***"
	}
	if strings.HasPrefix(p, "/api/incoming/") {
		return "/api/incoming/***"
	}
	return p
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				if p == http.ErrAbortHandler {
					panic(p)
				}
				s.log.Error("istek paniği", "yol", maskLogPath(r.URL.Path), "panik", p)
				writeError(w, http.StatusInternalServerError, "Sunucu hatası")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// Yardımcılar ------------------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(localizeError(w, v))
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// readJSON gövdeyi v'ye çözer; hata varsa 400 yazar ve false döner.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi: "+err.Error())
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "Bulunamadı")
		return 0, false
	}
	return id, true
}

// dbError veritabanı hatasını uygun HTTP yanıtına çevirir.
func (s *Server) dbError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Bulunamadı")
		return
	}
	s.log.Error("veritabanı hatası", "hata", err)
	writeError(w, http.StatusInternalServerError, "Sunucu hatası")
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		http.Error(w, "veritabanı erişilemiyor", http.StatusServiceUnavailable)
		return
	}
	if r.URL.Query().Has("detail") {
		// db_mode: timescale | timescale-apache | postgres | sqlite
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "db_mode": string(s.store.DBMode())})
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	io.WriteString(w, "ok")
}

// Arayüz dosyaları -------------------------------------------------------------------

func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	f, err := s.static.Open(name)
	if err != nil {
		// Dosya uzantılı (ör. /assets/x.js, /manifest.webmanifest) veya assets/
		// altındaki eksik dosya gerçekten yoktur: HTML değil 404 dönülür. Aksi halde
		// eski sürümün betiği yerine index.html gelir; tarayıcı veya servis çalışanı
		// onu betik ya da simge sanıp önbelleğe alırdı.
		if path.Ext(name) != "" || strings.HasPrefix(name, "assets/") {
			http.NotFound(w, r)
			return
		}
		// Tek sayfalık uygulama: bilinmeyen (uzantısız) yollar arayüze gider.
		name = "index.html"
		if f, err = s.static.Open(name); err != nil {
			http.Error(w, "Arayüz derlenmemiş", http.StatusNotFound)
			return
		}
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	if name == "index.html" {
		// Olmayan / yayında olmayan durum sayfası: arayüz yine yüklenir ama 404 ile (spa_status.go).
		if code := s.spaStatus(r, path.Clean("/"+r.URL.Path)); code != http.StatusOK {
			serveIndexStatus(w, r, f, code)
			return
		}
		if fav := s.indexAnalyticsCSP(w, r); fav != "" {
			// Durum sayfasının logosu sekme simgesi olur (ÜRÜN-105); sunucu
			// tarafında yazılır ki arama motorları ve paylaşım önizlemeleri de görsün.
			if b, err := io.ReadAll(f); err == nil {
				w.Header().Set("Cache-Control", "no-cache")
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				http.ServeContent(w, r, name, st.ModTime(), bytes.NewReader(withFavicon(b, fav)))
				return
			}
		}
	}
	if strings.HasPrefix(name, "assets/") {
		// Vite dosya adlarına içerik özeti ekler; sonsuza kadar önbelleğe alınabilir.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		// index.html, sw.js (servis çalışanı güncellemesi hemen görülsün),
		// manifest ve simgeler her istekte doğrulanır.
		w.Header().Set("Cache-Control", "no-cache")
	}
	// Go'nun yerleşik MIME tablosunda .webmanifest yok; kurulabilirlik için doğru
	// tür gerekir. .js her ortamda (sistemde mime.types olmasa da) JavaScript'tir.
	switch path.Ext(name) {
	case ".webmanifest":
		w.Header().Set("Content-Type", "application/manifest+json")
	case ".js", ".mjs":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	}
	http.ServeContent(w, r, name, st.ModTime(), f.(io.ReadSeeker))
}

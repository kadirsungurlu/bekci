package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kadirsungurlu/bekci/internal/servers"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Mobil uygulama (iOS) uçları. Kimlik: cihaz belirteci (ubm_, kapsam mobile;
// izin listesi mobile_scope.go). Giriş uygulamada yapılır; parola + isteğe bağlı
// 2FA, sonuç Keychain'de saklanan, cihaza bağlı ve iptal edilebilir belirteç.
// Belirteç DB'de yalnız SHA-256 özeti olarak durur, yalnız girişte gösterilir.

const (
	mobileAPIVersion  = 1 // uygulamanın konuştuğu sözleşme sürümü
	mobileMinAppAPI   = 1 // bu panelin desteklediği en eski uygulama sözleşmesi
	mobileMaxDevices  = 20
	mobileInfoPerMin  = 60
	mobileMaxMinutes  = 24 * 60
	mobileHomeLimit   = 30
	mobileHomeMonitor = 50
)

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.HandleFunc("GET /api/mobile/info", s.mobileInfo)
		mux.HandleFunc("POST /api/mobile/login", s.mobileLogin)
		mux.HandleFunc("POST /api/mobile/login/2fa", s.mobileLogin2FA)
		mux.Handle("GET /api/mobile/devices", s.auth(s.listMobileDevices))
		mux.Handle("DELETE /api/mobile/devices/{id}", s.auth(s.revokeMobileDevice))
		mux.Handle("POST /api/mobile/devices/current/manage", s.auth(s.mobileCurrentManage))
		mux.Handle("POST /api/mobile/devices/current/key", s.auth(s.mobileConfirmKey))
		mux.Handle("PUT /api/mobile/devices/{id}/manage", s.auth(s.mobileDeviceManage))
		mux.Handle("GET /api/mobile/home", s.auth(s.mobileHome))
		mux.Handle("POST /api/mobile/maintenance", s.editor(s.mobileQuickMaintenance))
		mux.Handle("POST /api/mobile/push", s.auth(s.mobilePushSet))
		mux.Handle("DELETE /api/mobile/push", s.auth(s.mobilePushClear))
		mux.Handle("POST /api/mobile/push/test", s.auth(s.mobilePushTest))
	})
}

// isMobileLoginRequest giriş uçları: henüz kimlik yok, yanıt çerez değil belirteç
// olduğundan oturum kurulumu gibi CSRF'ye açık bir etki yok (csrf muafiyeti).
func isMobileLoginRequest(r *http.Request) bool {
	return r.URL.Path == "/api/mobile/login" || r.URL.Path == "/api/mobile/login/2fa"
}

// GET /api/mobile/info (kimliksiz): uygulama paneli doğrulamak ve yeteneklerini
// öğrenmek için çağırır. Gizli bilgi yok; IP başına dakikada 60.
func (s *Server) mobileInfo(w http.ResponseWriter, r *http.Request) {
	if ok, wait := s.mobileInfoLimiter.allow(clientIP(r), s.now()); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(wait))
		writeError(w, http.StatusTooManyRequests, "Çok fazla istek; biraz sonra tekrar deneyin")
		return
	}
	// Bildirim yükündeki panel_id ile aynı kaynak (iosPanelID): uygulama eylemi
	// yalnız bu kimlik eşleşirse işler (GUV3-O2).
	panelID := s.iosPanelID(r.Context())
	oidc := s.oidcPublic(r.Context())
	pushMode := s.iosPushMode(r.Context())
	oidcStart, oidcName := "", ""
	if oidc.Enabled {
		// 503: uygulama bu yolu ?redirect=bekci://oidc&challenge=... ile tarayıcıda açar.
		oidcStart, oidcName = "/api/mobile/oidc/start", oidc.Name
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"app": "bekci", "version": shortVersion(s.version), "panel_id": panelID, "push_mode": pushMode,
		"oidc_start": oidcStart, "oidc_name": oidcName, "local_login": oidc.LocalLogin, "password_login": oidc.PasswordLogin,
		"mobile_api": mobileAPIVersion, "min_app_api": mobileMinAppAPI,
		"features": map[string]bool{
			"two_factor": true, "oidc": oidc.Enabled, "oidc_mobile": oidc.Enabled,
			"home": true, "quick_maintenance": true, "push": pushMode != "",
			"mobile_manage": s.mobileManageSetting(r.Context()), "confirm_sig": true,
			"home_v2": true, "mobile_more": true,
			// 536: elle olay aç/güncelle/sil (POST/PUT/DELETE /api/incidents, /updates); eski panel bilmez, uygulama + düğmesini gizler.
			"manual_incident": true,
			// 545: POST /api/mobile/push type activity|activity_start (eski panel türü bilmez, belirteci bildirim belirteci sanar).
			"live_activity": pushMode != "",
			// 540: sunucu kuralları, kanal ataması, sertifika onayı, denetim aç/kapat mobil kapsamda (eski panel 403 mobile_scope verir).
			"server_manage": true,
		},
	})
}

type mobileDeviceIn struct {
	DeviceName string `json:"device_name"`
	Platform   string `json:"platform"`
	AppVersion string `json:"app_version"`
	Locale     string `json:"locale"`
	ReadOnly   bool   `json:"read_only"` // yalnız izle: rol izleyiciye indirilir (eski uygulama)
	// Access watch | respond | manage; boşsa read_only'ye göre watch/respond.
	Access string `json:"access"`
	// ConfirmKey Secure Enclave açık anahtarı (P-256, SPKI base64); mobile_confirm.go.
	ConfirmKey string `json:"confirm_key"`
}

func (in *mobileDeviceIn) normalize() string {
	in.DeviceName = strings.TrimSpace(in.DeviceName)
	if in.DeviceName == "" {
		in.DeviceName = "iPhone"
	}
	if in.Platform == "" {
		in.Platform = "ios"
	}
	switch {
	case utf8.RuneCountInString(in.DeviceName) > 100:
		return "Cihaz adı en fazla 100 karakter olabilir"
	case in.Platform != "ios" && in.Platform != "android":
		return "Platform ios veya android olmalı"
	case len(in.AppVersion) > 32 || len(in.Locale) > 16:
		return "Uygulama sürümü veya dil çok uzun"
	case in.ConfirmKey != "" && !validConfirmKey(in.ConfirmKey):
		return "Onay anahtarı geçersiz"
	}
	switch in.Access {
	case "":
		in.Access = mobileRespond
		if in.ReadOnly {
			in.Access = mobileWatch
		}
	case mobileWatch, mobileRespond, mobileManage:
	default:
		return "Erişim düzeyi watch, respond veya manage olmalı"
	}
	return ""
}

type mobileLoginIn struct {
	Username string `json:"username"`
	Password string `json:"password"`
	mobileDeviceIn
}

// POST /api/mobile/login: 200 + belirteç; 2FA açıksa 202 + challenge, ikinci
// adım /api/mobile/login/2fa.
func (s *Server) mobileLogin(w http.ResponseWriter, r *http.Request) {
	var in mobileLoginIn
	if !readJSON(w, r, &in) {
		return
	}
	if msg := in.normalize(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	u, ok := s.passwordLogin(w, r, credentials{in.Username, in.Password})
	if !ok {
		return
	}
	if u.TwoFactorEnabled {
		token := randomToken(32)
		now := s.now()
		if err := s.store.CreateLoginChallenge(r.Context(), hashToken(token), u.ID, now.Add(challengeLifetime).Unix(), now.Unix()); err != nil {
			s.dbError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"two_factor_required": true, "challenge": token})
		return
	}
	s.issueMobileToken(w, r, u, in.mobileDeviceIn, "")
}

// POST /api/mobile/login/2fa: ilk adımdaki cihaz bilgisi yeniden gönderilir.
func (s *Server) mobileLogin2FA(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Challenge string `json:"challenge"`
		Code      string `json:"code"`
		mobileDeviceIn
	}
	if !readJSON(w, r, &in) {
		return
	}
	if msg := in.normalize(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	u, method, ok := s.finishTwoFactor(w, r, in.Challenge, in.Code)
	if !ok {
		return
	}
	detail := "2FA"
	if method == "recovery" {
		detail = "2FA kurtarma kodu"
	}
	s.issueMobileToken(w, r, u, in.mobileDeviceIn, detail)
}

func (s *Server) issueMobileToken(w http.ResponseWriter, r *http.Request, u store.User, in mobileDeviceIn, via string) {
	if u.MustChangePassword {
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "Devam etmeden önce şifrenizi değiştirmeniz gerekiyor", "code": "password_change_required",
		})
		return
	}
	n, err := s.store.CountMobileDevices(r.Context(), u.ID)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if n >= mobileMaxDevices {
		writeError(w, http.StatusBadRequest, "En fazla 20 mobil cihaz bağlayabilirsiniz; kullanmadıklarınızı iptal edin")
		return
	}
	role := u.Role
	if in.Access == mobileWatch {
		role = store.RoleViewer
	}
	secret := newKeySecret(mobileKeyPrefix)
	now := s.now().Unix()
	k := store.APIKey{
		UserID: u.ID, Name: "Mobil: " + in.DeviceName, Prefix: secret[:apiKeyShownLen], Role: role,
		Scope: store.ScopeMobile, CreatedAt: now, Hash: hashToken(secret),
	}
	d := store.MobileDevice{Name: in.DeviceName, Platform: in.Platform, AppVersion: in.AppVersion, Locale: in.Locale,
		Manage: in.Access == mobileManage, ConfirmKey: in.ConfirmKey, CreatedAt: now}
	if d.ConfirmKey != "" {
		d.ConfirmKeyAt = now
	}
	if err := s.store.CreateMobileDevice(r.Context(), &k, &d); err != nil {
		s.dbError(w, err)
		return
	}
	s.store.TouchLastLogin(r.Context(), u.ID)
	detail := in.Platform
	switch in.Access {
	case mobileWatch:
		detail += ", salt okunur"
	case mobileManage:
		detail += ", yönetim"
	}
	if via != "" {
		detail += ", " + via
	}
	s.audit(r, u, "mobile_device.login", "mobile_device", d.ID, d.Name, detail)
	d, _ = s.store.GetMobileDevice(r.Context(), d.ID)
	dv := s.viewMobile(r.Context(), d, true)
	writeJSON(w, http.StatusOK, map[string]any{
		"token": secret, "device": dv, "access": dv.Access,
		"user": viewOf(u), "role": role, "read_only": role == store.RoleViewer && u.Role != store.RoleViewer,
		"version": s.version,
	})
}

type mobileDeviceView struct {
	store.MobileDevice
	Current bool   `json:"current"` // isteği yapan cihaz
	Access  string `json:"access"`  // etkin düzey: watch | respond | manage
}

func (s *Server) viewMobile(ctx context.Context, d store.MobileDevice, current bool) mobileDeviceView {
	return mobileDeviceView{MobileDevice: d, Current: current, Access: mobileAccess(d, s.mobileManageSetting(ctx))}
}

// currentMobileDevice isteğin cihaz belirteci varsa cihazı döner.
func (s *Server) currentMobileDevice(r *http.Request) (store.MobileDevice, bool) {
	secret, ok := bearerAPIKey(r)
	if !ok || !strings.HasPrefix(secret, mobileKeyPrefix) || len(secret) > 100 {
		return store.MobileDevice{}, false
	}
	k, err := s.store.APIKeyByHash(r.Context(), hashToken(secret))
	if err != nil || k.Scope != store.ScopeMobile {
		return store.MobileDevice{}, false
	}
	d, err := s.store.MobileDeviceByKey(r.Context(), k.ID)
	return d, err == nil
}

// GET /api/mobile/devices: kendi cihazların; yönetici ?all=1 ile herkesinki.
func (s *Server) listMobileDevices(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	owner := u.ID
	if r.URL.Query().Get("all") == "1" {
		if u.Role != store.RoleAdmin {
			writeError(w, http.StatusForbidden, "Bu işlem için yetkiniz yok")
			return
		}
		owner = 0
	}
	list, err := s.store.ListMobileDevices(r.Context(), owner)
	if err != nil {
		s.dbError(w, err)
		return
	}
	cur, _ := s.currentMobileDevice(r)
	panelOn := s.mobileManageSetting(r.Context())
	out := make([]mobileDeviceView, len(list))
	for i, d := range list {
		out[i] = mobileDeviceView{MobileDevice: d, Current: cur.ID != 0 && d.ID == cur.ID, Access: mobileAccess(d, panelOn)}
	}
	writeJSON(w, http.StatusOK, out)
}

// DELETE /api/mobile/devices/{id}: sahibi veya yönetici; başkasınınki 404.
func (s *Server) revokeMobileDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	u := userFrom(r)
	d, err := s.store.GetMobileDevice(r.Context(), id)
	if err == nil && (d.RevokedAt != 0 || (d.UserID != u.ID && u.Role != store.RoleAdmin)) {
		err = store.ErrNotFound
	}
	if err != nil {
		s.dbError(w, err)
		return
	}
	if err := s.store.RevokeMobileDevice(r.Context(), d, s.now().Unix()); err != nil {
		s.dbError(w, err)
		return
	}
	detail := ""
	if d.UserID != u.ID {
		detail = "sahibi: " + d.Username
	}
	s.audit(r, store.User{}, "mobile_device.revoke", "mobile_device", d.ID, d.Name, detail)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// Push kaydı (APNs belirteci). Gönderim: iOS bildirim kanalı (ios_push.go).

var apnsTokenRe = regexp.MustCompile(`^[0-9a-fA-F]{32,200}$`)

func (s *Server) mobilePushSet(w http.ResponseWriter, r *http.Request) {
	d, ok := s.currentMobileDevice(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "Bu uç yalnızca mobil cihaz belirteciyle kullanılır")
		return
	}
	var in struct {
		Token      string `json:"token"`
		Env        string `json:"env"` // sandbox | production
		Locale     string `json:"locale"`
		Type       string `json:"type"` // "" | alert | activity | activity_start (545, ios_activity.go)
		IncidentID int64  `json:"incident_id"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !apnsTokenRe.MatchString(in.Token) || (in.Env != "sandbox" && in.Env != "production") || len(in.Locale) > 16 {
		writeError(w, http.StatusBadRequest, "Geçersiz push kaydı: token (onaltılık), env (sandbox|production)")
		return
	}
	switch in.Type {
	case "", "alert":
	case "activity", "activity_start":
		s.mobileActivitySet(w, r, d, in.Type, strings.ToLower(in.Token), in.Env, in.IncidentID)
		return
	default:
		writeError(w, http.StatusBadRequest, "Geçersiz push türü: alert, activity, activity_start")
		return
	}
	if err := s.store.SetMobilePush(r.Context(), d.ID, strings.ToLower(in.Token), in.Env, in.Locale); err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) mobilePushClear(w http.ResponseWriter, r *http.Request) {
	d, ok := s.currentMobileDevice(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "Bu uç yalnızca mobil cihaz belirteciyle kullanılır")
		return
	}
	if typ := r.URL.Query().Get("type"); typ == "activity" || typ == "activity_start" {
		s.mobileActivityClear(w, r, d, typ)
		return
	}
	if err := s.store.SetMobilePush(r.Context(), d.ID, "", "", ""); err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/mobile/maintenance: hızlı bakım. Şimdi başlayan, `minutes` dakika
// süren tek seferlik pencere (bitirme: POST /api/maintenance/{id}/end).
func (s *Server) mobileQuickMaintenance(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title       string  `json:"title"`
		Minutes     int     `json:"minutes"`
		AllMonitors bool    `json:"all_monitors"`
		MonitorIDs  []int64 `json:"monitor_ids"`
		AllServers  bool    `json:"all_servers"`
		ServerIDs   []int64 `json:"server_ids"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	switch {
	case in.Minutes < 1 || in.Minutes > mobileMaxMinutes:
		writeError(w, http.StatusBadRequest, "Süre 1-1440 dakika olmalı")
		return
	case !in.AllMonitors && !in.AllServers && len(in.MonitorIDs) == 0 && len(in.ServerIDs) == 0:
		writeError(w, http.StatusBadRequest, "En az bir monitör veya sunucu seçin")
		return
	case utf8.RuneCountInString(in.Title) > 200:
		writeError(w, http.StatusBadRequest, "Başlık en fazla 200 karakter olabilir")
		return
	}
	if in.Title == "" {
		in.Title = "Hızlı bakım"
	}
	now := s.now().UTC().Truncate(time.Minute)
	const layout = "2006-01-02T15:04"
	m, ok := s.toMaintenance(w, r, maintenanceInput{
		Title: in.Title, Strategy: store.MaintOnce, Timezone: "UTC",
		Start: now.Format(layout), End: now.Add(time.Duration(in.Minutes) * time.Minute).Format(layout),
		AllMonitors: in.AllMonitors, MonitorIDs: in.MonitorIDs, AllServers: in.AllServers, ServerIDs: in.ServerIDs,
	})
	if !ok {
		return
	}
	if err := s.store.CreateMaintenance(r.Context(), &m); err != nil {
		s.dbError(w, err)
		return
	}
	s.maintenanceChanged(r, m.ID, m)
	s.audit(r, store.User{}, "maintenance.create", "maintenance", m.ID, m.Title, m.Strategy+", "+strconv.Itoa(in.Minutes)+" dk")
	s.subNotifyMaintenance(r.Context(), m)
	s.respondMaintenance(w, r, m.ID, http.StatusCreated)
}

// Ana ekran ------------------------------------------------------------------------

// capture bir işleyicinin JSON yanıtını yakalar (tek istekte birleşik görünüm).
// Unwrap dil yazıcısını açık tutar: yakalanan yanıt isteğin diliyle yerelleşir.
type capture struct {
	http.ResponseWriter
	hdr    http.Header
	buf    bytes.Buffer
	status int
}

func (c *capture) Header() http.Header         { return c.hdr }
func (c *capture) Write(b []byte) (int, error) { return c.buf.Write(b) }
func (c *capture) WriteHeader(code int)        { c.status = code }
func (c *capture) Unwrap() http.ResponseWriter { return c.ResponseWriter }

// call h'yi sorgu dizesiyle çağırır; başarılıysa JSON gövdesini döner.
func callJSON(w http.ResponseWriter, r *http.Request, h http.HandlerFunc, query string) (json.RawMessage, int) {
	c := &capture{ResponseWriter: w, hdr: http.Header{}, status: http.StatusOK}
	r2 := r.Clone(r.Context())
	r2.URL = &url.URL{Path: r.URL.Path, RawQuery: query}
	h(c, r2)
	return json.RawMessage(bytes.TrimSpace(c.buf.Bytes())), c.status
}

type mobileProblemMonitor struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	Status         int    `json:"status"`
	OpenIncidentID *int64 `json:"open_incident_id"`
	// Pings son 30 kontrolün yanıt süresi (ms, eskiden yeniye); başarısız ya da
	// ölçümsüz kontrol null. LocStates çok konumlu monitörde konum durumları.
	Pings     []*int64      `json:"pings"`
	LocStates []locationDot `json:"loc_states"`
}

type mobileProblemServer struct {
	ID     int64    `json:"id"`
	Name   string   `json:"name"`
	State  string   `json:"state"`
	Firing []string `json:"firing"`
	// FiringDetail her tetiklenen kuralın metrik, bölüm, anlık değer, eşik, birim, seviyesi.
	FiringDetail []servers.FiringDetail `json:"firing_detail"`
	LastSeenAt   int64                  `json:"last_seen_at"`
}

// GET /api/mobile/home: özet, açık olaylar, sorunlu monitör/sunucular ve süren
// bakımlar tek istekte. Görünürlük/rol mevcut uçlarla aynıdır (aynı işleyiciler).
func (s *Server) mobileHome(w http.ResponseWriter, r *http.Request) {
	fail := func(body json.RawMessage, code int) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(code)
		w.Write(body)
	}
	incidents, code := callJSON(w, r, s.listIncidents, "open=1&limit="+strconv.Itoa(mobileHomeLimit))
	if code != http.StatusOK {
		fail(incidents, code)
		return
	}

	u := userFrom(r)
	vis := visibleTo(u)
	now := s.now()
	// Saatlik özet (en ağır okuma) monitör listesi ve günlük kadranla paralel.
	type hourlyRes struct {
		m   map[int64][]store.Bucket
		err error
	}
	hch := make(chan hourlyRes, 1)
	go func() {
		m, err := s.store.HourlyAll(r.Context(), hourStart(now))
		hch <- hourlyRes{m, err}
	}()
	getHourly := sync.OnceValues(func() (map[int64][]store.Bucket, error) {
		res := <-hch
		return res.m, res.err
	})
	monitors, err := s.store.ListMonitors(r.Context())
	if err != nil {
		s.dbError(w, err)
		return
	}
	problems := []mobileProblemMonitor{}
	moreMonitors := false
	var down, visible []store.Monitor
	for _, m := range monitors {
		if !vis.can(m.ID) {
			continue
		}
		visible = append(visible, m)
		if m.Active && m.Status == store.StatusDown && !s.engine.InMaintenance(m.ID, now) {
			down = append(down, m)
		}
	}
	dial, err := s.mobileDialFor(r.Context(), vis, visible, getHourly, now)
	if err != nil {
		s.dbError(w, err)
		return
	}
	hourly, err := getHourly()
	if err != nil {
		s.dbError(w, err)
		return
	}
	summary, err := s.summaryOf(r, monitors, hourly, now)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if len(down) > mobileHomeMonitor {
		down, moreMonitors = down[:mobileHomeMonitor], true
	}
	if len(down) > 0 {
		views, err := s.buildViews(r, down)
		if err != nil {
			s.dbError(w, err)
			return
		}
		for _, v := range views {
			locs := v.LocStates
			if locs == nil {
				locs = []locationDot{}
			}
			problems = append(problems, mobileProblemMonitor{ID: v.ID, Name: v.Name, Type: v.Type, Status: v.Status,
				OpenIncidentID: v.OpenIncidentID, Pings: mobilePings(v.Pings), LocStates: locs})
		}
	}

	badServers := []mobileProblemServer{}
	if !(u.Restricted() && len(u.ServerIDs) == 0) {
		raw, code := callJSON(w, r, s.listServers, "")
		if code != http.StatusOK {
			fail(raw, code)
			return
		}
		var list struct {
			Servers []struct {
				mobileProblemServer
				Active        bool `json:"active"`
				InMaintenance bool `json:"in_maintenance"`
			} `json:"servers"`
		}
		if json.Unmarshal(raw, &list) == nil {
			for _, sv := range list.Servers {
				bad := sv.State == "offline" || sv.State == "unavailable" || len(sv.Firing) > 0
				if sv.Active && !sv.InMaintenance && bad {
					if sv.Firing == nil {
						sv.Firing = []string{}
					}
					if sv.FiringDetail == nil {
						sv.FiringDetail = []servers.FiringDetail{}
					}
					badServers = append(badServers, sv.mobileProblemServer)
				}
			}
		}
	}

	maint := []maintenanceView{}
	if list, err := s.store.ListMaintenance(r.Context()); err == nil {
		for _, m := range list {
			if m, ok := visibleMaintenance(vis, m); ok {
				if v := s.maintenanceView(m); v.Status == "active" {
					maint = append(maint, v)
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"time": now.Unix(), "summary": summary, "open_incidents": incidents,
		"problem_monitors": problems, "problem_monitors_more": moreMonitors,
		"problem_servers": badServers, "maintenance": maint,
		"dial": dial, "monitors": s.mobileRows(visible, hourly, now),
	})
}

// POST /api/mobile/devices/current/manage {on, password}: isteği yapan cihazın
// yönetim izni. Açmak parola ister (ve panel anahtarı açık olmalı); kapatmak
// onaysızdır. Yalnız mobil belirteçle.
func (s *Server) mobileCurrentManage(w http.ResponseWriter, r *http.Request) {
	d, ok := s.currentMobileDevice(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "Bu uç yalnız mobil cihaz belirteciyle kullanılır")
		return
	}
	var in struct {
		On       bool   `json:"on"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	u := userFrom(r)
	if in.On {
		if !s.mobileManageSetting(r.Context()) {
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": "Mobil yönetim bu panelde kapalı", "code": "mobile_manage_off",
			})
			return
		}
		owner, err := s.store.UserByID(r.Context(), u.ID)
		if err != nil {
			s.dbError(w, err)
			return
		}
		if owner.OIDC && owner.PasswordHash == "" {
			writeError(w, http.StatusBadRequest, "Parolası olmayan hesapta yönetim izni panelden açılır")
			return
		}
		if !s.checkPassword(w, r, owner, in.Password) {
			return
		}
	}
	s.setMobileManage(w, r, d, in.On)
}

// PUT /api/mobile/devices/{id}/manage {on}: yönetici her cihazı, sahibi kendi
// cihazını (yalnız web oturumuyla) açıp kapatabilir. Başkasınınki sahibine 404.
func (s *Server) mobileDeviceManage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		On bool `json:"on"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	u := userFrom(r)
	d, err := s.store.GetMobileDevice(r.Context(), id)
	if err == nil && (d.RevokedAt != 0 || (d.UserID != u.ID && u.Role != store.RoleAdmin)) {
		err = store.ErrNotFound
	}
	if err != nil {
		s.dbError(w, err)
		return
	}
	if u.Role != store.RoleAdmin && u.APIKeyName != "" {
		writeError(w, http.StatusForbidden, "Bu işlem için yetkiniz yok")
		return
	}
	if in.On && !s.mobileManageSetting(r.Context()) {
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "Mobil yönetim bu panelde kapalı", "code": "mobile_manage_off",
		})
		return
	}
	s.setMobileManage(w, r, d, in.On)
}

func (s *Server) setMobileManage(w http.ResponseWriter, r *http.Request, d store.MobileDevice, on bool) {
	ownerRole := ""
	if on {
		owner, err := s.store.UserByID(r.Context(), d.UserID)
		if err != nil {
			s.dbError(w, err)
			return
		}
		ownerRole = owner.Role
	}
	if err := s.store.SetMobileManage(r.Context(), d, on, ownerRole); err != nil {
		s.dbError(w, err)
		return
	}
	if d.Manage != on {
		action := "mobile_device.manage_off"
		if on {
			action = "mobile_device.manage_on"
		}
		s.audit(r, store.User{}, action, "mobile_device", d.ID, d.Name, d.Username)
	}
	d, err := s.store.GetMobileDevice(r.Context(), d.ID)
	if err != nil {
		s.dbError(w, err)
		return
	}
	cur, _ := s.currentMobileDevice(r)
	writeJSON(w, http.StatusOK, s.viewMobile(r.Context(), d, cur.ID == d.ID))
}

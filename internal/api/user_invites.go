package api

// Kullanıcı davet bağlantısı (ÜRÜN-79).
//
//	POST   /api/users/invites           {"email","role","display_name"}  yönetici; bağlantıyı döner, sistem e-postası varsa gönderir
//	GET    /api/users/invites           bekleyen davetler (yönetici)
//	DELETE /api/users/invites/{id}      daveti geri al (yönetici)
//	GET    /api/invite/{token}          kimliksiz: davetin e-postası ve rolü (geçersizse 404 invite_invalid)
//	POST   /api/invite/accept           kimliksiz: {"token","username","display_name","password"} hesabı açar
//
// Belirteç 72 saat geçerli, tek kullanımlık; DB'de yalnız SHA-256 özeti. Aynı
// e-postaya yeni davet eskisini geçersiz kılar. Davetli kendi şifresini seçtiği
// için ilk girişte şifre değişimi istenmez; rol davetteki roldür, izleyici
// tüm izleyicileri görür (kısıtı yönetici sonradan verir). Yöneticinin
// parolayla kullanıcı ekleme yolu (POST /api/users) aynen kalır.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
	"golang.org/x/crypto/bcrypt"
)

const inviteLifetime = 72 * time.Hour

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("POST /api/users/invites", s.admin(s.createInvite))
		mux.Handle("GET /api/users/invites", s.admin(s.listInvites))
		mux.Handle("DELETE /api/users/invites/{id}", s.admin(s.deleteInvite))
		mux.HandleFunc("GET /api/invite/{token}", s.inviteInfo)
		mux.HandleFunc("POST /api/invite/accept", s.acceptInvite)
	})
}

func (s *Server) createInvite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email       string `json:"email"`
		Role        string `json:"role"`
		DisplayName string `json:"display_name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	email, err := normalizeEmail(in.Email)
	if err != nil || email == "" {
		writeError(w, http.StatusBadRequest, "E-posta adresi geçersiz")
		return
	}
	if store.RoleRank(in.Role) == 0 {
		writeError(w, http.StatusBadRequest, "Rol yönetici (admin), editör (editor) veya izleyici (viewer) olmalı")
		return
	}
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if utf8.RuneCountInString(in.DisplayName) > 100 {
		writeError(w, http.StatusBadRequest, "Görünen ad en fazla 100 karakter olabilir")
		return
	}
	if _, err := s.store.UserByEmail(r.Context(), email); err == nil {
		writeError(w, http.StatusConflict, "Bu e-posta adresiyle bir kullanıcı zaten var")
		return
	} else if !errors.Is(err, store.ErrNotFound) {
		s.dbError(w, err)
		return
	}
	actor := userFrom(r)
	now := s.now()
	token := randomToken(32)
	inv := store.UserInvite{Email: email, Role: in.Role, DisplayName: in.DisplayName, InvitedBy: actor.Username,
		CreatedAt: now.Unix(), ExpiresAt: now.Add(inviteLifetime).Unix()}
	if err := s.store.CreateInvite(r.Context(), hashToken(token), &inv); err != nil {
		s.dbError(w, err)
		return
	}
	// E-postaya giren bağlantı yalnız güvenilir kökle; yöneticiye dönen bağlantı
	// onun gördüğü adresle de olabilir (kopyalayıp kendisi iletir).
	base, baseOK := s.mailBase(r)
	if !baseOK {
		base = s.externalURL(r)
	}
	link := base + "/#/davet/" + url.PathEscape(token)
	mailed := false
	if ch, ok := s.systemMailer(r.Context()); ok && baseOK {
		mailed = true
		lang := requestLang(r)
		inviter := actor.DisplayName
		if inviter == "" {
			inviter = actor.Username
		}
		subject, text, html := inviteMail(lang, inviter, link, int(inviteLifetime.Hours()))
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := s.mailer(ctx, ch.Config, email, subject, text, html); err != nil {
				s.log.Error("davet e-postası gönderilemedi", "e-posta", email, "hata", notify.SanitizeSendError("email", ch.Config, err))
			}
		}()
	}
	detail := "rol: " + inv.Role
	if mailed {
		detail += "; e-postayla gönderildi"
	}
	s.audit(r, store.User{}, "user.invite", "user", 0, email, detail)
	writeJSON(w, http.StatusCreated, map[string]any{"invite": inv, "link": link, "mailed": mailed})
}

func inviteMail(lang, inviter, link string, hours int) (subject, text, html string) {
	subject = i18n.T(lang, "mail.invite.subject")
	notes := []string{i18n.T(lang, "mail.invite.intro", inviter), i18n.T(lang, "mail.invite.expires", hours), i18n.T(lang, "mail.invite.ignore")}
	text = subject + "\n\n" + strings.Join(notes, "\n") + "\n\n" + link + "\n"
	html = notify.RenderMail(lang, i18n.T(lang, "mail.invite.status"), subject, notes, nil, link, i18n.T(lang, "mail.invite.button"))
	return subject, text, html
}

func (s *Server) listInvites(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.PendingInvites(r.Context(), s.now().Unix())
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) deleteInvite(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz kimlik")
		return
	}
	inv, err := s.store.DeleteInvite(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Davet bulunamadı")
		return
	} else if err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "user.invite_revoke", "user", 0, inv.Email, "rol: "+inv.Role)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// inviteGuard IP başına hatalı belirteç denemesini sınırlar; geçemezse yanıtı yazar.
func (s *Server) inviteGuard(w http.ResponseWriter, r *http.Request) (key string, ok bool) {
	key = "invite-ip:" + clientIP(r)
	if allowed, wait := s.limiter.allowKeys(s.now(), key); !allowed {
		w.Header().Set("Retry-After", fmt.Sprint(int(wait.Seconds())+1))
		writeError(w, http.StatusTooManyRequests, "Çok fazla hatalı deneme. "+fmt.Sprint(int(wait.Minutes())+1)+" dakika sonra tekrar deneyin.")
		return key, false
	}
	return key, true
}

func (s *Server) inviteInvalid(w http.ResponseWriter, key string) {
	s.limiter.failKey(key, loginMaxPerIP, s.now())
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "Davet bağlantısı geçersiz, kullanılmış ya da süresi dolmuş; yöneticinizden yenisini isteyin", "code": "invite_invalid"})
}

func (s *Server) inviteInfo(w http.ResponseWriter, r *http.Request) {
	key, ok := s.inviteGuard(w, r)
	if !ok {
		return
	}
	token := r.PathValue("token")
	if token == "" || len(token) > 128 {
		s.inviteInvalid(w, key)
		return
	}
	inv, err := s.store.InviteByHash(r.Context(), hashToken(token), s.now().Unix())
	if errors.Is(err, store.ErrNotFound) {
		s.inviteInvalid(w, key)
		return
	} else if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"email": inv.Email, "role": inv.Role, "display_name": inv.DisplayName,
		"invited_by": inv.InvitedBy, "expires_at": inv.ExpiresAt})
}

func (s *Server) acceptInvite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token       string `json:"token"`
		Username    string `json:"username"`
		DisplayName string `json:"display_name"`
		Password    string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	key, ok := s.inviteGuard(w, r)
	if !ok {
		return
	}
	if in.Token == "" || len(in.Token) > 128 {
		s.inviteInvalid(w, key)
		return
	}
	h := hashToken(in.Token)
	now := s.now().Unix()
	inv, err := s.store.InviteByHash(r.Context(), h, now)
	if errors.Is(err, store.ErrNotFound) {
		s.inviteInvalid(w, key)
		return
	} else if err != nil {
		s.dbError(w, err)
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	if !usernameRe.MatchString(in.Username) {
		writeError(w, http.StatusBadRequest, "Kullanıcı adı 3-32 karakter olmalı; harf, rakam, nokta, tire ve alt çizgi kullanılabilir")
		return
	}
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if in.DisplayName == "" {
		in.DisplayName = inv.DisplayName
	}
	if utf8.RuneCountInString(in.DisplayName) > 100 {
		writeError(w, http.StatusBadRequest, "Görünen ad en fazla 100 karakter olabilir")
		return
	}
	if err := validatePassword(in.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.store.UserByName(r.Context(), in.Username); err == nil {
		writeError(w, http.StatusConflict, "Bu kullanıcı adı zaten kullanılıyor")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcryptCost)
	if err != nil {
		s.dbError(w, err)
		return
	}
	u := store.User{Username: in.Username, DisplayName: in.DisplayName, Role: inv.Role, Email: inv.Email}
	switch err := s.store.AcceptInvite(r.Context(), h, &u, string(hash), now); {
	case errors.Is(err, store.ErrNotFound):
		s.inviteInvalid(w, key)
		return
	case errors.Is(err, store.ErrEmailTaken):
		writeError(w, http.StatusConflict, err.Error())
		return
	case store.IsUniqueViolation(err):
		writeError(w, http.StatusConflict, "Bu kullanıcı adı zaten kullanılıyor")
		return
	case err != nil:
		s.dbError(w, err)
		return
	}
	s.limiter.reset(key)
	s.audit(r, u, "user.invite_accept", "user", u.ID, u.Username, "rol: "+u.Role+"; davet eden: "+inv.InvitedBy)
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "username": u.Username})
}

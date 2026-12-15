package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Kişisel iletişim yolları (ÜRÜN-11a, docs/NOBET-TASARIM.md 6): kullanıcı
// kendi adımlarını okur/yazar; yönetici başkasınınkini yalnız okur. Pro
// nöbet kanalı bu adımları kullanır; ücretsiz sürümde yalnız kayıttır.
func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("GET /api/auth/contacts", s.auth(s.getMyContacts))
		mux.Handle("PUT /api/auth/contacts", s.auth(s.putMyContacts))
		mux.Handle("GET /api/users/{id}/contacts", s.admin(s.getUserContacts))
	})
}

func (s *Server) getMyContacts(w http.ResponseWriter, r *http.Request) {
	cs, err := s.store.UserContacts(r.Context(), userFrom(r).ID)
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cs)
}

func (s *Server) getUserContacts(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.store.UserByID(r.Context(), id); err != nil {
		s.dbError(w, err)
		return
	}
	cs, err := s.store.UserContacts(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cs)
}

func (s *Server) putMyContacts(w http.ResponseWriter, r *http.Request) {
	var in []store.UserContact
	if !readJSON(w, r, &in) {
		return
	}
	u := userFrom(r)
	cs, msg, err := s.validateContacts(r, u, in)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if err := s.store.SetUserContacts(r.Context(), u.ID, cs); err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "user.contacts_update", "user", u.ID, u.Username, contactsDetail(cs))
	writeJSON(w, http.StatusOK, cs)
}

// validateContacts adımları denetler ve olağanlaştırır (boşluk, küçük harf).
// Kurallar: en çok 5 adım, gecikme 0-60 dk ve sırayla azalmaz, aynı yöntem
// iki kez yok, e-posta adımı için hesapta adres, kanal adımı var olan kanal.
func (s *Server) validateContacts(r *http.Request, u store.User, in []store.UserContact) ([]store.UserContact, string, error) {
	if len(in) > store.MaxContactSteps {
		return nil, fmt.Sprintf("En çok %d adım", store.MaxContactSteps), nil
	}
	out := make([]store.UserContact, 0, len(in))
	seen := map[string]bool{}
	prev := 0
	for i, c := range in {
		c.Method = strings.ToLower(strings.TrimSpace(c.Method))
		switch {
		case c.Method == store.ContactIOS, c.Method == store.ContactWebPush:
		case c.Method == store.ContactEmail:
			if u.Email == "" {
				return nil, "E-posta adımı için hesabınızda e-posta adresi yok", nil
			}
		case c.ChannelID() > 0:
			id := c.ChannelID()
			c.Method = fmt.Sprintf("%s:%d", store.ContactChannel, id) // "channel:007" -> "channel:7"
			ok, err := s.store.ExistingNotificationIDs(r.Context(), []int64{id})
			if err != nil {
				return nil, "", err
			}
			if !ok[id] {
				return nil, fmt.Sprintf("%d. adım: kanal bulunamadı", i+1), nil
			}
		default:
			return nil, fmt.Sprintf("%d. adım: bilinmeyen yöntem", i+1), nil
		}
		if c.DelayMin < 0 || c.DelayMin > store.MaxContactDelay {
			return nil, fmt.Sprintf("%d. adım: gecikme 0-%d dk olmalı", i+1, store.MaxContactDelay), nil
		}
		if c.DelayMin < prev {
			return nil, fmt.Sprintf("%d. adım: gecikme önceki adımdan küçük olamaz", i+1), nil
		}
		if seen[c.Method] {
			return nil, fmt.Sprintf("%d. adım: aynı yöntem iki kez", i+1), nil
		}
		seen[c.Method] = true
		prev = c.DelayMin
		out = append(out, c)
	}
	return out, "", nil
}

// contactsDetail işlem kaydı ayrıntısı: "ios+0, email+5".
func contactsDetail(cs []store.UserContact) string {
	parts := make([]string, len(cs))
	for i, c := range cs {
		parts[i] = fmt.Sprintf("%s+%d", c.Method, c.DelayMin)
	}
	return strings.Join(parts, ", ")
}

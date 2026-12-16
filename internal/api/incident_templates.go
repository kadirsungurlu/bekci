package api

// Olay güncellemesi şablonları (ÜRÜN-43).
//
//	GET    /api/incident-templates       liste (editör+)
//	POST   /api/incident-templates       ekle (editör+)
//	PUT    /api/incident-templates/{id}  değiştir (editör+)
//	DELETE /api/incident-templates/{id}  sil (editör+)
//
// Şablon yalnız formu doldurur; olaya bağ kalmaz, şablon değişince eski
// güncellemeler değişmez.

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("GET /api/incident-templates", s.editor(s.listIncidentTemplates))
		mux.Handle("POST /api/incident-templates", s.editor(s.createIncidentTemplate))
		mux.Handle("PUT /api/incident-templates/{id}", s.editor(s.updateIncidentTemplate))
		mux.Handle("DELETE /api/incident-templates/{id}", s.editor(s.deleteIncidentTemplate))
	})
}

const maxTemplateName = 80

type incidentTemplateInput struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	State string `json:"state"`
	Body  string `json:"body"`
}

// normalizeTemplate şablon alanlarını doğrular; başlık isteğe bağlı
// (güncelleme formunda başlık yok), aşama ve metin güncellemeyle aynı kurallar.
func normalizeTemplate(in incidentTemplateInput) (store.IncidentTemplate, error) {
	var t store.IncidentTemplate
	t.Name = strings.TrimSpace(in.Name)
	if n := utf8.RuneCountInString(t.Name); n < 1 || n > maxTemplateName {
		return t, badInput(fmt.Sprintf("Şablon adı 1-%d karakter olmalı", maxTemplateName))
	}
	t.Title = strings.TrimSpace(in.Title)
	if utf8.RuneCountInString(t.Title) > maxIncidentTitle {
		return t, badInput("Olay başlığı en fazla 200 karakter olabilir")
	}
	up, err := normalizeUpdate(incidentUpdateInput{State: in.State, Body: in.Body})
	if err != nil {
		return t, err
	}
	t.State, t.Body = up.State, up.Body
	if t.Title == "" && t.Body == "" {
		return t, badInput("Şablonda başlık ya da metin olmalı")
	}
	return t, nil
}

func (s *Server) listIncidentTemplates(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListIncidentTemplates(r.Context())
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createIncidentTemplate(w http.ResponseWriter, r *http.Request) {
	var in incidentTemplateInput
	if !readJSON(w, r, &in) {
		return
	}
	t, err := normalizeTemplate(in)
	if err != nil {
		s.writeInputError(w, err)
		return
	}
	n, err := s.store.CountIncidentTemplates(r.Context())
	if err != nil {
		s.dbError(w, err)
		return
	}
	if n >= store.MaxIncidentTemplates {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("En çok %d şablon olabilir", store.MaxIncidentTemplates))
		return
	}
	now := s.now().Unix()
	t.CreatedAt, t.UpdatedAt = now, now
	if err := s.store.CreateIncidentTemplate(r.Context(), &t); err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "incident_template.create", "incident_template", t.ID, t.Name, "")
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) updateIncidentTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in incidentTemplateInput
	if !readJSON(w, r, &in) {
		return
	}
	t, err := normalizeTemplate(in)
	if err != nil {
		s.writeInputError(w, err)
		return
	}
	old, err := s.store.GetIncidentTemplate(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	t.ID, t.CreatedAt, t.UpdatedAt = id, old.CreatedAt, s.now().Unix()
	if err := s.store.UpdateIncidentTemplate(r.Context(), t); err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "incident_template.update", "incident_template", id, t.Name, "")
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) deleteIncidentTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	old, err := s.store.GetIncidentTemplate(r.Context(), id)
	if err == nil {
		err = s.store.DeleteIncidentTemplate(r.Context(), id)
	}
	if err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "incident_template.delete", "incident_template", id, old.Name, strconv.FormatInt(id, 10))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

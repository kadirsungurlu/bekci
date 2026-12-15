package api

// Olay iç notları ve olay sonrası (postmortem) metni (ÜRÜN-9).
//
//	GET    /api/incidents/{id}/notes           iç notlar (editör+)
//	POST   /api/incidents/{id}/notes           {"body": "…"} not ekle (editör+)
//	DELETE /api/incidents/{id}/notes/{nid}     notu sil (yazan ya da yönetici)
//	GET    /api/incidents/{id}/postmortem      olay sonrası metni (olayı gören herkes)
//	PUT    /api/incidents/{id}/postmortem      {"body": "…", "published": bool} (editör+)
//
// İç notlar genel sayfaya, bildirimlere ve RSS'e hiç çıkmaz. Olay sonrası
// metni Markdown'dır; published açıksa olayın göründüğü genel durum
// sayfalarında olayın altında düz metin olarak yayınlanır. Boş metin kaydı siler.

import (
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kadirsungurlu/bekci/internal/store"
)

const (
	maxNoteBody       = 5000
	maxPostmortemBody = 20000
)

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("GET /api/incidents/{id}/notes", s.editor(s.listIncidentNotes))
		mux.Handle("POST /api/incidents/{id}/notes", s.editor(s.addIncidentNote))
		mux.Handle("DELETE /api/incidents/{id}/notes/{nid}", s.editor(s.deleteIncidentNote))
		mux.Handle("GET /api/incidents/{id}/postmortem", s.auth(s.getPostmortem))
		mux.Handle("PUT /api/incidents/{id}/postmortem", s.editor(s.putPostmortem))
	})
}

// visibleIncident olayı okur ve kullanıcının görüp görmediğini denetler.
func (s *Server) visibleIncident(w http.ResponseWriter, r *http.Request) (store.Incident, bool) {
	id, ok := pathID(w, r)
	if !ok {
		return store.Incident{}, false
	}
	inc, err := s.store.GetIncident(r.Context(), id)
	if err == nil && !s.canSeeIncident(r.Context(), userFrom(r), inc) {
		err = store.ErrNotFound
	}
	if err != nil {
		s.dbError(w, err)
		return inc, false
	}
	return inc, true
}

func (s *Server) listIncidentNotes(w http.ResponseWriter, r *http.Request) {
	inc, ok := s.visibleIncident(w, r)
	if !ok {
		return
	}
	notes, err := s.store.IncidentNotes(r.Context(), inc.ID)
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, notes)
}

func (s *Server) addIncidentNote(w http.ResponseWriter, r *http.Request) {
	inc, ok := s.visibleIncident(w, r)
	if !ok {
		return
	}
	var in struct {
		Body string `json:"body"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	body := strings.TrimSpace(in.Body)
	if n := utf8.RuneCountInString(body); n < 1 || n > maxNoteBody {
		writeError(w, http.StatusBadRequest, "Not 1-5000 karakter olmalı")
		return
	}
	u := userFrom(r)
	n := store.IncidentNote{IncidentID: inc.ID, Time: s.now().Unix(), Body: body, UserID: u.ID, Username: u.Username}
	if err := s.store.AddIncidentNote(r.Context(), &n); err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "incident.note_add", "incident", inc.ID, incidentLabel(inc), "")
	writeJSON(w, http.StatusCreated, n)
}

func (s *Server) deleteIncidentNote(w http.ResponseWriter, r *http.Request) {
	inc, ok := s.visibleIncident(w, r)
	if !ok {
		return
	}
	nid, err := strconv.ParseInt(r.PathValue("nid"), 10, 64)
	if err != nil || nid <= 0 {
		writeError(w, http.StatusNotFound, "Bulunamadı")
		return
	}
	n, err := s.store.GetIncidentNote(r.Context(), inc.ID, nid)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if u := userFrom(r); u.Role != store.RoleAdmin && (n.UserID == 0 || n.UserID != u.ID) {
		writeError(w, http.StatusForbidden, "Başkasının notunu yalnızca yönetici silebilir")
		return
	}
	if err := s.store.DeleteIncidentNote(r.Context(), inc.ID, nid); err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "incident.note_delete", "incident", inc.ID, incidentLabel(inc), "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) getPostmortem(w http.ResponseWriter, r *http.Request) {
	inc, ok := s.visibleIncident(w, r)
	if !ok {
		return
	}
	p, err := s.store.GetPostmortem(r.Context(), inc.ID)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if !canSeeConfig(userFrom(r)) {
		p.UpdatedBy = ""
		if !p.Published {
			p = store.Postmortem{} // izleyici yalnız yayınlanmış metni görür
		}
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) putPostmortem(w http.ResponseWriter, r *http.Request) {
	inc, ok := s.visibleIncident(w, r)
	if !ok {
		return
	}
	var in struct {
		Body      string `json:"body"`
		Published bool   `json:"published"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	body := strings.TrimSpace(in.Body)
	if utf8.RuneCountInString(body) > maxPostmortemBody {
		writeError(w, http.StatusBadRequest, "Olay sonrası metni en çok 20000 karakter olabilir")
		return
	}
	p := store.Postmortem{Body: body, Published: in.Published && body != "", UpdatedAt: s.now().Unix(), UpdatedBy: userFrom(r).Username}
	if err := s.store.SetPostmortem(r.Context(), inc.ID, p); err != nil {
		s.dbError(w, err)
		return
	}
	if body == "" {
		p = store.Postmortem{}
	}
	s.pagesChanged(r.Context())
	act := "unpublished"
	if p.Published {
		act = "published"
	}
	s.audit(r, store.User{}, "incident.postmortem", "incident", inc.ID, incidentLabel(inc), act)
	s.publishIncident(r.Context(), inc, nil, false)
	writeJSON(w, http.StatusOK, p)
}

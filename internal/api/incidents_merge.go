package api

// Olay birleştirme (ÜRÜN-72, docs/TASARIM-OLAY-BIRLESTIRME-72.md).
//
//	POST /api/incidents/merge          {"parent_id": 1, "ids": [2, 3]}  olayları ebeveyn altına bağla (editör+)
//	POST /api/incidents/{id}/unmerge                                     çocuğu ebeveyninden ayır (editör+)
//	GET  /api/incidents/{id}/children                                    ebeveyne bağlı olaylar
//
// Kullanıcı ebeveyni ve her çocuğu görebilmeli (müşteri kapsamı, mesh
// yalnız yönetici); göremediği olay 404. Birleştirme bildirim göndermez;
// ebeveynin onay/susturması açık çocuklara kopyalanır ve sonraki onaylar
// çocuklara yayılır (store/incident_merge.go).

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("POST /api/incidents/merge", s.editor(s.mergeIncidents))
		mux.Handle("POST /api/incidents/{id}/unmerge", s.editor(s.unmergeIncident))
		mux.Handle("GET /api/incidents/{id}/children", s.auth(s.incidentChildren))
	})
}

// mergeTarget olayı okur; yoksa ya da kullanıcı göremiyorsa ErrNotFound.
func (s *Server) mergeTarget(r *http.Request, id int64) (store.Incident, error) {
	inc, err := s.store.GetIncident(r.Context(), id)
	if err == nil && !s.canSeeIncident(r.Context(), userFrom(r), inc) {
		err = store.ErrNotFound
	}
	return inc, err
}

func (s *Server) mergeError(w http.ResponseWriter, err error) {
	var me *store.MergeError
	if errors.As(err, &me) {
		writeError(w, http.StatusBadRequest, me.Msg)
		return
	}
	s.dbError(w, err)
}

func (s *Server) mergeIncidents(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ParentID int64   `json:"parent_id"`
		IDs      []int64 `json:"ids"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.ParentID <= 0 || len(in.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "Ebeveyn olay ve en az bir olay seçilmeli")
		return
	}
	if len(in.IDs) > store.MaxMergeChildren {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Tek seferde en çok %d olay birleştirilebilir", store.MaxMergeChildren))
		return
	}
	parent, err := s.mergeTarget(r, in.ParentID)
	if err != nil {
		s.dbError(w, err)
		return
	}
	kids := make([]store.Incident, 0, len(in.IDs))
	for _, id := range in.IDs {
		c, err := s.mergeTarget(r, id)
		if err != nil {
			s.dbError(w, err)
			return
		}
		kids = append(kids, c)
	}
	done, err := s.store.MergeIncidents(r.Context(), parent.ID, in.IDs, userFrom(r).Username, s.now().Unix())
	if err != nil {
		s.mergeError(w, err)
		return
	}
	if len(done) > 0 {
		labels := make([]string, 0, len(done))
		for _, c := range kids {
			for _, d := range done {
				if c.ID == d {
					labels = append(labels, fmt.Sprintf("#%d %s", c.ID, incidentLabel(c)))
					s.publishChanged(r, c.ID)
					break
				}
			}
		}
		s.audit(r, store.User{}, "incident.merge", "incident", parent.ID, incidentLabel(parent), strings.Join(labels, ", "))
	}
	s.respondIncident(w, r, parent.ID)
}

func (s *Server) unmergeIncident(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	inc, err := s.mergeTarget(r, id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	parent, err := s.store.UnmergeIncident(r.Context(), inc.ID, userFrom(r).Username, s.now().Unix())
	if err != nil {
		s.mergeError(w, err)
		return
	}
	s.audit(r, store.User{}, "incident.unmerge", "incident", inc.ID, incidentLabel(inc), fmt.Sprintf("#%d", parent))
	s.publishChanged(r, parent)
	s.respondIncident(w, r, inc.ID)
}

func (s *Server) incidentChildren(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.mergeTarget(r, id); err != nil {
		s.dbError(w, err)
		return
	}
	list, err := s.store.IncidentChildren(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	u := userFrom(r)
	out := make([]store.Incident, 0, len(list))
	for _, c := range list {
		if s.canSeeIncident(r.Context(), u, c) {
			out = append(out, c)
		}
	}
	localizeIncidents(responseLang(w), out)
	writeJSON(w, http.StatusOK, out)
}

// publishChanged olayın güncel satırını canlı akışa yazar (hata yok sayılır).
func (s *Server) publishChanged(r *http.Request, id int64) {
	if inc, err := s.store.GetIncident(r.Context(), id); err == nil {
		s.publishIncident(r.Context(), inc, nil, false)
	}
}

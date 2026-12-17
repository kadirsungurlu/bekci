package api

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// İzleyici listesinde kayıtlı süzgeç görünümleri (ÜRÜN-108), kullanıcı başına.
func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("GET /api/auth/list-views", s.auth(s.getListViews))
		mux.Handle("PUT /api/auth/list-views", s.auth(s.putListViews))
	})
}

const (
	maxListViews      = 20
	maxListViewName   = 60
	maxListViewSearch = 200
)

var (
	listViewFilters = map[string]bool{"all": true, "down": true, "up": true, "maint": true, "paused": true, "partial": true}
	listViewSorts   = map[string]bool{"status": true, "name": true, "uptime": true}
)

func (s *Server) getListViews(w http.ResponseWriter, r *http.Request) {
	v, err := s.store.ListViews(r.Context(), userFrom(r).ID)
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"views": v})
}

// putListViews: PUT /api/auth/list-views {"views": [...]}; liste bütünüyle değişir.
func (s *Server) putListViews(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Views []store.ListView `json:"views"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if len(in.Views) > maxListViews {
		writeError(w, http.StatusBadRequest, "En çok 20 görünüm kaydedilebilir")
		return
	}
	seen := map[string]bool{}
	out := make([]store.ListView, 0, len(in.Views))
	for _, v := range in.Views {
		v.Name = strings.TrimSpace(v.Name)
		v.Search = strings.TrimSpace(v.Search)
		key := strings.ToLower(v.Name)
		switch {
		case v.Name == "" || utf8.RuneCountInString(v.Name) > maxListViewName:
			writeError(w, http.StatusBadRequest, "Görünüm adı 1-60 karakter olmalı")
			return
		case seen[key]:
			writeError(w, http.StatusBadRequest, "Aynı adla iki görünüm olamaz")
			return
		case !listViewFilters[v.Filter] || !listViewSorts[v.Sort]:
			writeError(w, http.StatusBadRequest, "Geçersiz süzgeç ya da sıralama")
			return
		case utf8.RuneCountInString(v.Search) > maxListViewSearch || len(v.Tag) > 20 || strings.Trim(v.Tag, "0123456789") != "":
			writeError(w, http.StatusBadRequest, "Geçersiz arama ya da etiket")
			return
		}
		seen[key] = true
		out = append(out, v)
	}
	if err := s.store.SaveListViews(r.Context(), userFrom(r).ID, out); err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"views": out})
}

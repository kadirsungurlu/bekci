package api

// İzleyici şablonları (ÜRÜN-70).
//
//	GET    /api/monitor-templates       liste (editör+)
//	POST   /api/monitor-templates       ekle (editör+)
//	PUT    /api/monitor-templates/{id}  değiştir (editör+)
//	DELETE /api/monitor-templates/{id}  sil (editör+)
//
// Şablon yalnız yeni izleyici formunu doldurur; izleyiciye bağ kalmaz. Ayarlar
// burada yalnız biçim olarak denetlenir; asıl doğrulama izleyici kaydında.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("GET /api/monitor-templates", s.editor(s.listMonitorTemplates))
		mux.Handle("POST /api/monitor-templates", s.editor(s.createMonitorTemplate))
		mux.Handle("PUT /api/monitor-templates/{id}", s.editor(s.updateMonitorTemplate))
		mux.Handle("DELETE /api/monitor-templates/{id}", s.editor(s.deleteMonitorTemplate))
	})
}

// monitorTemplateTag şablondaki etiket (değer isteğe bağlı).
type monitorTemplateTag struct {
	TagID int64  `json:"tag_id"`
	Value string `json:"value"`
}

// monitorTemplateSettings şablonun taşıdığı ortak izleyici ayarları; nil alan
// "şablonda yok, formdaki değer kalsın" demektir.
type monitorTemplateSettings struct {
	Type            string                `json:"type,omitempty"`
	Interval        *int                  `json:"interval,omitempty"`
	RetryInterval   *int                  `json:"retry_interval,omitempty"`
	MaxRetries      *int                  `json:"max_retries,omitempty"`
	Timeout         *int                  `json:"timeout,omitempty"`
	ResendEvery     *int                  `json:"resend_every,omitempty"`
	NotificationIDs *[]int64              `json:"notification_ids,omitempty"`
	Tags            *[]monitorTemplateTag `json:"tags,omitempty"`
	Locations       *store.LocationSetup  `json:"locations,omitempty"`
}

type monitorTemplateInput struct {
	Name     string                  `json:"name"`
	Settings monitorTemplateSettings `json:"settings"`
}

type monitorTemplateView struct {
	store.MonitorTemplate
	Settings monitorTemplateSettings `json:"settings"`
}

var monitorTypeRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

const maxTemplateList = 100

func validateTemplateSettings(st *monitorTemplateSettings) error {
	if st.Type != "" && !monitorTypeRe.MatchString(st.Type) {
		return badInput("Geçersiz izleyici türü")
	}
	for _, v := range []struct {
		p   *int
		max int
		msg string
	}{
		{st.Interval, 7 * 86400, "Aralık"},
		{st.RetryInterval, 7 * 86400, "Tekrar deneme aralığı"},
		{st.MaxRetries, 100, "Tekrar sayısı"},
		{st.Timeout, 3600, "Zaman aşımı"},
		{st.ResendEvery, 100000, "Yeniden gönderim"},
	} {
		if v.p != nil && (*v.p < 0 || *v.p > v.max) {
			return badInput(fmt.Sprintf("%s 0-%d aralığında olmalı", v.msg, v.max))
		}
	}
	if st.NotificationIDs != nil && len(*st.NotificationIDs) > maxTemplateList {
		return badInput("Şablonda en çok 100 kanal olabilir")
	}
	if st.Tags != nil {
		if len(*st.Tags) > maxTemplateList {
			return badInput("Şablonda en çok 100 etiket olabilir")
		}
		for i, tg := range *st.Tags {
			(*st.Tags)[i].Value = strings.TrimSpace(tg.Value)
			if tg.TagID <= 0 || utf8.RuneCountInString((*st.Tags)[i].Value) > 200 {
				return badInput("Geçersiz etiket")
			}
		}
	}
	if l := st.Locations; l != nil {
		if l.DownWhen == "" {
			l.DownWhen = store.DownWhenAny
		}
		if !store.ValidDownWhen(l.DownWhen) || len(l.ProbeIDs) > maxTemplateList {
			return badInput("Geçersiz konum ayarı")
		}
	}
	return nil
}

func normalizeMonitorTemplate(in monitorTemplateInput) (store.MonitorTemplate, error) {
	var t store.MonitorTemplate
	t.Name = strings.TrimSpace(in.Name)
	if n := utf8.RuneCountInString(t.Name); n < 1 || n > maxTemplateName {
		return t, badInput(fmt.Sprintf("Şablon adı 1-%d karakter olmalı", maxTemplateName))
	}
	if err := validateTemplateSettings(&in.Settings); err != nil {
		return t, err
	}
	b, err := json.Marshal(in.Settings)
	if err != nil {
		return t, badInput("Geçersiz şablon")
	}
	t.Settings = string(b)
	return t, nil
}

func monitorTemplateOut(t store.MonitorTemplate) monitorTemplateView {
	v := monitorTemplateView{MonitorTemplate: t}
	_ = json.Unmarshal([]byte(t.Settings), &v.Settings)
	return v
}

func (s *Server) listMonitorTemplates(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListMonitorTemplates(r.Context())
	if err != nil {
		s.dbError(w, err)
		return
	}
	out := make([]monitorTemplateView, 0, len(list))
	for _, t := range list {
		out = append(out, monitorTemplateOut(t))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createMonitorTemplate(w http.ResponseWriter, r *http.Request) {
	var in monitorTemplateInput
	if !readJSON(w, r, &in) {
		return
	}
	t, err := normalizeMonitorTemplate(in)
	if err != nil {
		s.writeInputError(w, err)
		return
	}
	n, err := s.store.CountMonitorTemplates(r.Context())
	if err != nil {
		s.dbError(w, err)
		return
	}
	if n >= store.MaxMonitorTemplates {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("En çok %d şablon olabilir", store.MaxMonitorTemplates))
		return
	}
	now := s.now().Unix()
	t.CreatedAt, t.UpdatedAt = now, now
	if err := s.store.CreateMonitorTemplate(r.Context(), &t); err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "monitor_template.create", "monitor_template", t.ID, t.Name, "")
	writeJSON(w, http.StatusCreated, monitorTemplateOut(t))
}

func (s *Server) updateMonitorTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in monitorTemplateInput
	if !readJSON(w, r, &in) {
		return
	}
	t, err := normalizeMonitorTemplate(in)
	if err != nil {
		s.writeInputError(w, err)
		return
	}
	old, err := s.store.GetMonitorTemplate(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	t.ID, t.CreatedAt, t.UpdatedAt = id, old.CreatedAt, s.now().Unix()
	if err := s.store.UpdateMonitorTemplate(r.Context(), t); err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "monitor_template.update", "monitor_template", id, t.Name, "")
	writeJSON(w, http.StatusOK, monitorTemplateOut(t))
}

func (s *Server) deleteMonitorTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	old, err := s.store.GetMonitorTemplate(r.Context(), id)
	if err == nil {
		err = s.store.DeleteMonitorTemplate(r.Context(), id)
	}
	if err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "monitor_template.delete", "monitor_template", id, old.Name, strconv.FormatInt(id, 10))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

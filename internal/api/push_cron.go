package api

import (
	"net/http"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
)

// Push monitörünün cron modu için önizleme: formda ifadenin sonraki üç
// beklenen zamanı gösterilir. Kaydetmez; hata, kayıttaki doğrulamanın aynısı.
func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("GET /api/monitors/push-cron-preview", s.editor(s.pushCronPreview))
	})
}

func (s *Server) pushCronPreview(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tz := q.Get("tz")
	if tz == "" {
		tz = check.DefaultTimezone
	}
	sched, err := check.CompileCron(q.Get("cron"), tz)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	loc, _ := check.LoadLocation(tz)
	next := []string{}
	for _, t := range check.CronNext(sched, time.Now(), 3) {
		next = append(next, t.In(loc).Format(time.RFC3339))
	}
	writeJSON(w, http.StatusOK, map[string]any{"next": next, "tz": tz})
}

package api

import (
	"context"
	"encoding/csv"
	"net/http"
	"strconv"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// auditCSVMax işlem kaydı CSV dışa aktarımındaki en fazla satır (ÜRÜN-55);
// daha fazlası için süzgeç (tarih aralığı, kullanıcı, eylem) daraltılır.
const auditCSVMax = 50000

// allAudit süzgece uyan kayıtları kimliğe göre sayfalayarak toplar.
func (s *Server) allAudit(ctx context.Context, f store.AuditFilter) ([]store.AuditEntry, error) {
	var out []store.AuditEntry
	f.Limit, f.Offset = 500, 0
	for len(out) < auditCSVMax {
		page, err := s.store.ListAuditFiltered(ctx, f)
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if len(page) < f.Limit {
			break
		}
		f.Before = page[len(page)-1].ID
	}
	if len(out) > auditCSVMax {
		out = out[:auditCSVMax]
	}
	return out, nil
}

// writeAuditCSV işlem kaydını CSV yazar (UTF-8 BOM, yerel saat RFC 3339,
// ayrıntı yanıt dilinde). Kullanıcı girdisi taşıyan hücreler csvCell ile
// formül olarak çalışmaz.
func (s *Server) writeAuditCSV(w http.ResponseWriter, lang string, list []store.AuditEntry) {
	name := "islem-kaydi"
	if lang == i18n.EN {
		name = "audit-log"
	}
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="`+name+`-`+s.now().Format("2006-01-02")+`.csv"`)
	h.Set("Cache-Control", "no-store")
	w.Write([]byte("\xEF\xBB\xBF"))
	cw := csv.NewWriter(w)
	cw.Write([]string{"id", "time", "user", "action", "target_type", "target_id", "target_name", "detail", "ip"})
	for _, e := range list {
		tid := ""
		if e.TargetID != 0 {
			tid = strconv.FormatInt(e.TargetID, 10)
		}
		cw.Write([]string{strconv.FormatInt(e.ID, 10), time.Unix(e.Time, 0).Local().Format(time.RFC3339),
			csvCell(e.Username), e.Action, e.TargetType, tid, csvCell(e.TargetName),
			csvCell(i18n.AuditDetail(lang, e.Detail)), csvCell(e.IP)})
	}
	cw.Flush()
}

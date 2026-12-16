package api

import (
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// TestAuditCSV: GET /api/audit?format=csv süzgeçli, sayfa sınırı olmadan
// (500'lük parçalar) tüm kayıtları yazar; formül hücresi ' önekli; yönetici dışı 403.
func TestAuditCSV(t *testing.T) {
	admin, srv := setupAdminSrv(t)
	u := store.User{ID: 1, Username: "kadir"}
	for i := 0; i < 520; i++ {
		srv.audit(httptest.NewRequest("GET", "/", nil), u, "monitor.create", "monitor", int64(i+1), fmt.Sprintf("m%d", i), "")
	}
	srv.audit(httptest.NewRequest("GET", "/", nil), u, "monitor.delete", "monitor", 9, "=HYPERLINK(1)", "")
	rows, hdr := admin.csv(t, "/api/audit?format=csv&action=monitor.create")
	if len(rows) != 521 || rows[0][0] != "id" || rows[0][3] != "action" {
		t.Fatalf("satır %d, başlık %v", len(rows), rows[0])
	}
	if cd := hdr.Get("Content-Disposition"); cd == "" {
		t.Error("Content-Disposition yok")
	}
	rows, _ = admin.csv(t, "/api/audit?format=csv&action=monitor.delete")
	if len(rows) != 2 || rows[1][6] != "'=HYPERLINK(1)" {
		t.Fatalf("formül hücresi: %v", rows)
	}
	viewer, _ := admin.newUser("izleyen", store.RoleViewer, nil)
	viewer.mustDo("GET", "/api/audit?format=csv", nil, nil, 403)
}

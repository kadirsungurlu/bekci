package api

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// testScope store.RegisterUserScope eklenti noktasının sınaması için tek kayıt.
var (
	testScopeOnce sync.Once
	testScopeUser atomic.Int64
	testScopeMon  atomic.Int64
)

func registerTestScope() {
	testScopeOnce.Do(func() {
		store.RegisterUserScope(func(_ context.Context, _ *store.Store, id int64) (store.UserScope, bool, error) {
			if id == 0 || id != testScopeUser.Load() {
				return store.UserScope{}, false, nil
			}
			return store.UserScope{Restrict: true, MonitorIDs: []int64{testScopeMon.Load()}}, true, nil
		})
	})
}

// Eklenti kapsamı (Pro müşteri): kayıtta kısıtsız editör olan kullanıcı kapsam
// verilince kısıtlı izleyici olur, yalnız kapsamdaki monitörü görür; diğerine 404.
func TestUserScopeHook(t *testing.T) {
	registerTestScope()
	t.Cleanup(func() { testScopeUser.Store(0) })
	admin := setupAdmin(t)
	mine := admin.push("Kapsamdaki")
	other := admin.push("Kapsam dışı")
	c, u := admin.newUser("kapsamli", store.RoleEditor, nil)

	var list []monitorView
	c.mustDo("GET", "/api/monitors", nil, &list, 200)
	if len(list) != 2 {
		t.Fatalf("kapsam yokken editör hepsini görmeli: %d", len(list))
	}
	testScopeMon.Store(mine.ID)
	testScopeUser.Store(u.ID)
	c.mustDo("GET", "/api/monitors", nil, &list, 200)
	if len(list) != 1 || list[0].ID != mine.ID {
		t.Fatalf("kapsamlı kullanıcı yalnız kendi monitörünü görmeli: %+v", list)
	}
	if got := c.do("GET", fmt.Sprintf("/api/monitors/%d", other.ID), nil, nil); got != 404 {
		t.Errorf("kapsam dışı monitör: %d, 404 bekleniyordu", got)
	}
	// Editör yetkisi de düşer: monitör ekleyemez.
	if got := c.do("POST", "/api/monitors", map[string]any{"name": "x", "type": "push"}, nil); got != 403 {
		t.Errorf("kapsamlı kullanıcı monitör ekleyebildi: %d", got)
	}
}

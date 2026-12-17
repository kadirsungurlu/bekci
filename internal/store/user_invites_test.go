package store

import (
	"context"
	"errors"
	"testing"
)

// ÜRÜN-79: davet tek kullanımlık, aynı e-postaya yeni davet eskisini siler,
// kabul kullanıcıyı zorunlu şifre değişimi olmadan açar.
func TestUserInvites(t *testing.T) {
	ctx := context.Background()
	for name, s := range checkStores(t) {
		t.Run(name, func(t *testing.T) {
			inv := UserInvite{Email: "Ayse@Ornek.com", Role: RoleEditor, InvitedBy: "kadir", CreatedAt: 1000, ExpiresAt: 5000}
			if err := s.CreateInvite(ctx, "h1", &inv); err != nil || inv.ID == 0 {
				t.Fatalf("davet: %v %+v", err, inv)
			}
			inv2 := UserInvite{Email: "ayse@ornek.com", Role: RoleViewer, CreatedAt: 1100, ExpiresAt: 5000}
			if err := s.CreateInvite(ctx, "h2", &inv2); err != nil {
				t.Fatal(err)
			}
			if _, err := s.InviteByHash(ctx, "h1", 1200); !errors.Is(err, ErrNotFound) {
				t.Fatalf("eski davet silinmeli: %v", err)
			}
			if _, err := s.InviteByHash(ctx, "h2", 6000); !errors.Is(err, ErrNotFound) {
				t.Fatalf("süresi dolan davet: %v", err)
			}
			list, err := s.PendingInvites(ctx, 1200)
			if err != nil || len(list) != 1 || list[0].Role != RoleViewer {
				t.Fatalf("bekleyen: %v %+v", err, list)
			}
			u := User{Username: "ayse", Role: RoleViewer, Email: "ayse@ornek.com"}
			if err := s.AcceptInvite(ctx, "h2", &u, "x", 1300); err != nil || u.ID == 0 {
				t.Fatalf("kabul: %v", err)
			}
			if err := s.AcceptInvite(ctx, "h2", &User{Username: "ayse2", Role: RoleViewer}, "x", 1301); !errors.Is(err, ErrNotFound) {
				t.Fatalf("ikinci kabul: %v", err)
			}
			got, err := s.UserByName(ctx, "ayse")
			if err != nil || got.MustChangePassword || got.Email != "ayse@ornek.com" || !got.AllMonitors {
				t.Fatalf("kullanıcı: %v %+v", err, got)
			}
			if _, err := s.DeleteInvite(ctx, inv2.ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("kullanılmış davet geri alınamaz: %v", err)
			}
		})
	}
}

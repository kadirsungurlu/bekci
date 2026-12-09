package store

import (
	"context"
	"slices"
)

// UserScope bir eklentinin (Pro müşteri kaydı) kullanıcı görünürlüğüne katkısı.
// Restrict doğruysa kullanıcı, kayıttaki rolü ve all_monitors bayrağı ne olursa
// olsun kısıtlı izleyici sayılır (yönetici hariç: eklenti yöneticiye kapsam vermez);
// MonitorIDs ve ServerIDs etkin görünür kümeye eklenir. Kısıt kapalı-güvenlidir:
// eklenti hata verirse kullanıcı yüklenemez (oturum açılmaz), açık kalmaz.
type UserScope struct {
	Restrict   bool
	MonitorIDs []int64
	ServerIDs  []int64
}

// UserScopeFunc kullanıcının kapsamını döner; ok=false kapsam yok demektir.
type UserScopeFunc func(ctx context.Context, s *Store, userID int64) (sc UserScope, ok bool, err error)

var userScopeHooks []UserScopeFunc

// RegisterUserScope kullanıcı kapsamı eklentisi kaydeder (init içinde).
func RegisterUserScope(f UserScopeFunc) { userScopeHooks = append(userScopeHooks, f) }

// userScope kayıtlı eklentilerin birleşik kapsamı.
func (s *Store) userScope(ctx context.Context, userID int64) (UserScope, bool, error) {
	var out UserScope
	found := false
	for _, f := range userScopeHooks {
		sc, ok, err := f(ctx, s, userID)
		if err != nil {
			return UserScope{}, false, err
		}
		if !ok {
			continue
		}
		found = true
		out.Restrict = out.Restrict || sc.Restrict
		out.MonitorIDs = append(out.MonitorIDs, sc.MonitorIDs...)
		out.ServerIDs = append(out.ServerIDs, sc.ServerIDs...)
	}
	return out, found, nil
}

// applyRestriction kullanıcının kısıtını yükler: önce eklenti kapsamı (rolü
// izleyiciye indirebilir), sonra açık seçim + etiket kuralları, en son kapsamdaki
// monitör ve sunucular etkin kümeye eklenir. ScopeServerIDs kalıcı seçime yazılmaz.
func (s *Store) applyRestriction(ctx context.Context, u *User) error {
	sc, ok, err := s.userScope(ctx, u.ID)
	if err != nil {
		return err
	}
	if ok && sc.Restrict && u.Role != RoleAdmin {
		u.Role, u.AllMonitors, u.Scoped = RoleViewer, false, true
	}
	if !u.Restricted() {
		return nil
	}
	if u.Scoped {
		// Kapsamlı kullanıcı yalnız kapsamı görür: müşteriye atanmadan önceki
		// kişisel seçim (user_monitors/user_tags/user_servers) birleşmez,
		// yoksa eski seçimdeki başka müşterinin kaynağı görünür kalır.
		u.MonitorIDs = unionIDs([]int64{}, sc.MonitorIDs)
		u.ScopeServerIDs = unionIDs(nil, sc.ServerIDs)
		u.ServerIDs = unionIDs([]int64{}, sc.ServerIDs)
		return nil
	}
	if err := s.loadRestriction(ctx, u); err != nil {
		return err
	}
	if ok {
		u.MonitorIDs = unionIDs(u.MonitorIDs, sc.MonitorIDs)
		u.ScopeServerIDs = unionIDs(nil, sc.ServerIDs)
		u.ServerIDs = unionIDs(u.ServerIDs, sc.ServerIDs)
	}
	return nil
}

// persistedServers kullanıcının kalıcı sunucu seçiminden kapsamdan gelenleri
// çıkarır: yönetici kapsamlı kullanıcıyı düzenleyip kaydettiğinde müşteri
// sunucuları kişisel seçime sızmaz (müşteriden çıkarılınca erişim de biter).
func (s *Store) persistedServers(ctx context.Context, userID int64, ids []int64) ([]int64, error) {
	if len(userScopeHooks) == 0 || len(ids) == 0 {
		return ids, nil
	}
	sc, ok, err := s.userScope(ctx, userID)
	if err != nil || !ok {
		return ids, err
	}
	return slices.DeleteFunc(slices.Clone(ids), func(id int64) bool { return slices.Contains(sc.ServerIDs, id) }), nil
}

func unionIDs(a, b []int64) []int64 {
	out := append([]int64{}, a...)
	for _, id := range b {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

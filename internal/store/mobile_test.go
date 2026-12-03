package store

import (
	"context"
	"testing"
)

func TestMobileDevices(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	mk := func(name string) *User {
		u := &User{Username: name, Role: RoleAdmin}
		if err := s.CreateUser(ctx, u, "x"); err != nil {
			t.Fatal(err)
		}
		return u
	}
	a, b := mk("ayse"), mk("bora")
	add := func(u *User, hash, name string) MobileDevice {
		t.Helper()
		k := APIKey{UserID: u.ID, Name: "Mobil: " + name, Prefix: "ubm_abcd", Role: u.Role, Scope: ScopeMobile, CreatedAt: 10, Hash: hash}
		d := MobileDevice{Name: name, Platform: "ios", AppVersion: "1.0", CreatedAt: 10}
		if err := s.CreateMobileDevice(ctx, &k, &d); err != nil {
			t.Fatal(err)
		}
		if d.ID == 0 || k.ID == 0 {
			t.Fatalf("kimlikler: %+v %+v", d, k)
		}
		return d
	}
	d1, d2, d3 := add(a, "h1", "iPhone"), add(a, "h2", "iPad"), add(b, "h3", "Telefon")

	if n, _ := s.CountMobileDevices(ctx, a.ID); n != 2 {
		t.Errorf("sayı: %d", n)
	}
	mine, err := s.ListMobileDevices(ctx, a.ID)
	if err != nil || len(mine) != 2 || mine[0].Username != "ayse" {
		t.Fatalf("kendi liste: %+v %v", mine, err)
	}
	if all, _ := s.ListMobileDevices(ctx, 0); len(all) != 3 {
		t.Errorf("tümü: %d", len(all))
	}
	if d, err := s.MobileDeviceByKey(ctx, d1.KeyID); err != nil || d.ID != d1.ID {
		t.Errorf("anahtardan: %+v %v", d, err)
	}

	if err := s.SetMobilePush(ctx, d1.ID, "abcdef", "sandbox", "tr"); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.GetMobileDevice(ctx, d1.ID); g.PushToken != "abcdef" || g.PushEnv != "sandbox" || !g.Push {
		t.Errorf("push: %+v", g)
	}

	// iptal: anahtar da iptal olur, push temizlenir, listeden düşer
	if err := s.RevokeMobileDevice(ctx, d1, 99); err != nil {
		t.Fatal(err)
	}
	if k, _ := s.APIKeyByHash(ctx, "h1"); k.RevokedAt != 99 {
		t.Errorf("anahtar iptal: %+v", k)
	}
	if g, _ := s.GetMobileDevice(ctx, d1.ID); g.PushToken != "" {
		t.Errorf("push kalmış: %+v", g)
	}
	if n, _ := s.CountMobileDevices(ctx, a.ID); n != 1 {
		t.Errorf("iptal sonrası sayı: %d", n)
	}

	// kullanıcı bazında toplu iptal başkasına dokunmaz
	if err := s.RevokeUserMobileDevices(ctx, a.ID, 100); err != nil {
		t.Fatal(err)
	}
	if k, _ := s.APIKeyByHash(ctx, "h2"); k.RevokedAt != 100 {
		t.Errorf("toplu iptal: %+v", k)
	}
	if k, _ := s.APIKeyByHash(ctx, "h3"); k.RevokedAt != 0 {
		t.Errorf("başkası iptal olmamalı: %+v", k)
	}
	_ = d2
	_ = d3

	// kullanıcı silinince cihaz ve anahtar da gider (CASCADE)
	if err := s.DeleteUser(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.ListMobileDevices(ctx, 0); len(all) != 0 {
		t.Errorf("cascade: %+v", all)
	}
}

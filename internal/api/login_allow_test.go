package api

import "testing"

// TestLoginAllowNets (ÜRÜN-62): izin listesi doluyken dışarıdan giriş ve çerez
// oturumu reddedilir; kaydeden kendini dışarıda bırakamaz; kurtarma anahtarı.
func TestLoginAllowNets(t *testing.T) {
	a := newEnv(t)
	a.fwd = "203.0.113.9"
	a.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	// Geçersiz ağ 400; kendi adresini içermeyen liste 400.
	a.mustDo("PUT", "/api/settings", map[string]any{"login_allow_nets": []string{"yanlis"}}, nil, 400)
	a.mustDo("PUT", "/api/settings", map[string]any{"login_allow_nets": []string{"198.51.100.0/24"}}, nil, 400)
	var st struct {
		Nets     []string `json:"login_allow_nets"`
		ClientIP string   `json:"client_ip"`
	}
	a.mustDo("PUT", "/api/settings", map[string]any{"login_allow_nets": []string{" 203.0.113.77/24", "198.51.100.7", "203.0.113.0/24"}}, &st, 200)
	if len(st.Nets) != 2 || st.Nets[0] != "203.0.113.0/24" || st.Nets[1] != "198.51.100.7/32" {
		t.Fatalf("liste kanonik değil: %v", st.Nets)
	}
	a.mustDo("GET", "/api/settings", nil, &st, 200)
	if st.ClientIP != "203.0.113.9" {
		t.Fatalf("client_ip: %q", st.ClientIP)
	}
	// Aynı oturum dışarıdan: 403; auth/state kullanıcı göstermez; giriş 403.
	a.fwd = "192.0.2.50"
	if code := a.do("GET", "/api/monitors", nil, nil); code != 403 {
		t.Fatalf("dışarıdan oturum: %d", code)
	}
	var as map[string]any
	a.mustDo("GET", "/api/auth/state", nil, &as, 200)
	if as["user"] != nil {
		t.Fatalf("auth/state kullanıcı göstermemeli: %v", as["user"])
	}
	a.mustDo("POST", "/api/auth/login", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 403)
	// Listedeki adres ve loopback açık.
	a.fwd = "198.51.100.7"
	a.mustDo("GET", "/api/monitors", nil, nil, 200)
	a.fwd = ""
	a.mustDo("GET", "/api/monitors", nil, nil, 200)
	// Kurtarma anahtarı.
	t.Setenv("LOGIN_ALLOW_OFF", "1")
	a.fwd = "192.0.2.50"
	a.mustDo("GET", "/api/monitors", nil, nil, 200)
	a.mustDo("PUT", "/api/settings", map[string]any{"login_allow_nets": []string{}}, nil, 200)
}

func TestIPInLoginNets(t *testing.T) {
	nets := []string{"10.0.0.0/8", "2001:db8::/32"}
	for ip, want := range map[string]bool{
		"10.1.2.3": true, "11.0.0.1": false, "::ffff:10.9.9.9": true,
		"2001:db8::5": true, "2001:db9::5": false, "127.0.0.1": true, "::1": true, "bozuk": false,
	} {
		if got := ipInLoginNets(ip, nets); got != want {
			t.Errorf("%s: %v, beklenen %v", ip, got, want)
		}
	}
	if !ipInLoginNets("8.8.8.8", nil) {
		t.Error("boş liste her yere açık olmalı")
	}
}

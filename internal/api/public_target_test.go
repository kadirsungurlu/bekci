package api

import "testing"

// GUV-Ş5: genel sayfadaki hedef metni kullanıcı adı/şifre taşımaz.
func TestPublicTargetStripsUser(t *testing.T) {
	for in, want := range map[string]string{
		"https://u:p@ornek.com/a?x=1#y": "https://ornek.com/a",
		"dbuser@10.0.0.5:5432/uygulama": "10.0.0.5:5432/uygulama",
		"a@b@[::1]:3306":                "[::1]:3306",
		"db.ornek.com:5432/uygulama":    "db.ornek.com:5432/uygulama",
		"mongodb://u:p@m.ornek.com/db":  "mongodb://m.ornek.com/db",
		"web (unix:///var/run/x.sock)":  "web (unix:///var/run/x.sock)",
		"Push":                          "Push",
	} {
		if got := publicTarget(in); got != want {
			t.Errorf("publicTarget(%q) = %q, %q bekleniyordu", in, got, want)
		}
	}
}

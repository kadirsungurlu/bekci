package netguard

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestPolicyBlocked(t *testing.T) {
	def := Policy{}
	priv := Policy{BlockPrivate: true}
	allow := Policy{AllowLinkLocal: true}
	cases := []struct {
		ip                 string
		def, priv, allowLL bool
	}{
		{"169.254.169.254", true, true, false},
		{"fe80::1", true, true, false},
		{"fd00:ec2::254", true, true, false},
		{"::ffff:169.254.169.254", true, true, false},
		{"127.0.0.1", false, true, false},
		{"10.1.2.3", false, true, false},
		{"192.168.1.1", false, true, false},
		{"100.64.0.1", false, true, false},
		{"fd12::1", false, true, false},
		{"0.0.0.0", false, true, false},
		{"8.8.8.8", false, false, false},
		{"2606:4700::1111", false, false, false},
	}
	for _, c := range cases {
		ip := netip.MustParseAddr(c.ip)
		if got := def.Blocked(ip); got != c.def {
			t.Errorf("default %s = %v, want %v", c.ip, got, c.def)
		}
		if got := priv.Blocked(ip); got != c.priv {
			t.Errorf("private %s = %v, want %v", c.ip, got, c.priv)
		}
		if got := allow.Blocked(ip); got != c.allowLL {
			t.Errorf("allow-ll %s = %v, want %v", c.ip, got, c.allowLL)
		}
	}
}

// Yönlendirme ile engelli adrese gidiş de bağlantı anında durur.
func TestDialBlocksAfterRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	}))
	defer srv.Close()
	old := Set(Policy{})
	defer Set(old)
	cl := &http.Client{Transport: &http.Transport{DialContext: DialContext}}
	_, err := cl.Get(srv.URL)
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("want ErrBlocked, got %v", err)
	}
	// Loopback varsayılanda açık, BLOCK_PRIVATE ile kapalı.
	if _, err := cl.Get(srv.URL + "/x"); !errors.Is(err, ErrBlocked) {
		// /x de yönlendirir; burada hâlâ metadata engeli beklenir
		t.Fatalf("want ErrBlocked, got %v", err)
	}
	Set(Policy{BlockPrivate: true})
	if _, err := (&net.Dialer{Control: Control}).DialContext(context.Background(), "tcp", srv.Listener.Addr().String()); !errors.Is(err, ErrBlocked) {
		t.Fatalf("private: want ErrBlocked, got %v", err)
	}
}

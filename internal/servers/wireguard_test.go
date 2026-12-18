package servers

import (
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
)

func TestStalestWG(t *testing.T) {
	list := []metrics.WGPeer{
		{Iface: "wg0", Peer: "AAAAAAAA", Age: 90},
		{Iface: "wg0", Peer: "BBBBBBBB", Age: 6000, Never: true},                // yol savaşçısı: sayılmaz
		{Iface: "wg1", Peer: "CCCC/+==", Age: 1200, Keepalive: 25},              // site: sayılır
		{Iface: "wg1", Peer: "DDDDDDDD", Age: 7200, Never: true, Keepalive: 25}, // hiç bağlanmadı, keepalive açık
	}
	if n, v, ok := stalestWG(list, ""); !ok || n != "wg1/DDDDDDDD" || v != 120 {
		t.Fatalf("tümü: %s %v %v", n, v, ok)
	}
	if n, v, _ := stalestWG(list, "wg0"); n != "wg0/BBBBBBBB" || v != 100 {
		t.Fatalf("süzgeçle hiç bağlanmayan sayılır: %s %v", n, v)
	}
	if n, v, _ := stalestWG(list, "wg1/CCCC/+=="); n != "wg1/CCCC/+==" || v != 20 {
		t.Fatalf("eş süzgeci: %s %v", n, v)
	}
	if n, _, _ := stalestWG(list, "wg1/CCCC/+==tamanahtarxx="); n != "wg1/CCCC/+==" {
		t.Fatalf("tam anahtar süzgeci: %s", n)
	}
	if _, _, ok := stalestWG(list, "wg9"); ok {
		t.Fatal("olmayan arayüz eşleşti")
	}
	p := pointOf(0, &metrics.Stats{WireGuard: &list}, nil)
	if v, ok := p.value(MetricWGPeer, "wg0"); !ok || v != 100 {
		t.Fatalf("value: %v %v", v, ok)
	}
	if _, ok := pointOf(0, &metrics.Stats{}, nil).value(MetricWGPeer, ""); ok {
		t.Fatal("bilinmiyorken değerlendirildi")
	}
	if !WGFilterValid("wg0/AbC+/=") || WGFilterValid("wg0 x") || WGFilterValid("") {
		t.Fatal("süzgeç doğrulama")
	}
}

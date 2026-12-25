package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const pveJSON = `{"data":[
{"type":"node","node":"pve1","status":"online"},
{"type":"node","node":"pve2","status":"offline"},
{"type":"qemu","vmid":100,"name":"web","node":"pve1","status":"running"},
{"type":"lxc","vmid":101,"name":"db","node":"pve1","status":"stopped"},
{"type":"qemu","vmid":102,"node":"pve2","status":"unknown"},
{"type":"storage","storage":"local","node":"pve1","status":"available","shared":0,"disk":50,"maxdisk":100},
{"type":"storage","storage":"nfs","node":"pve1","status":"available","shared":1,"disk":95,"maxdisk":100},
{"type":"storage","storage":"nfs","node":"pve2","status":"unknown","shared":1,"disk":0,"maxdisk":0}
]}`

func pveRun(t *testing.T, cfg map[string]any) Result {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "PVEAPIToken=bekci@pve!izle=gizli" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/api2/json/cluster/resources" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(pveJSON))
	}))
	t.Cleanup(srv.Close)
	base := map[string]any{"url": srv.URL + "/api2/json/", "token_id": "bekci@pve!izle", "token_secret": "gizli"}
	for k, v := range cfg {
		base[k] = v
	}
	b, _ := json.Marshal(base)
	n, err := proxmoxChecker{}.Normalize(b)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	return proxmoxChecker{}.Check(context.Background(), n)
}

func TestProxmox(t *testing.T) {
	cases := []struct {
		cfg  map[string]any
		up   bool
		want string
	}{
		{map[string]any{}, false, "Düğüm çevrimiçi değil: pve2"},
		{map[string]any{"nodes": "pve1"}, true, "1 düğüm çevrimiçi"},
		{map[string]any{"nodes": "pve3"}, false, "Düğüm bulunamadı: pve3"},
		{map[string]any{"nodes": "pve1", "vmids": "100"}, true, "1 düğüm çevrimiçi, 1 VM/CT çalışıyor"},
		{map[string]any{"nodes": "pve1", "vmids": "100, 101,102"}, false, "Çalışmayan VM/CT: 101 db (stopped), 102 (unknown)"},
		{map[string]any{"nodes": "pve1", "vmids": "999"}, false, "VM/CT bulunamadı: 999"},
		{map[string]any{"nodes": "pve1", "max_storage_pct": 90}, false, "Depolama doluluk sınırı (%90) aşıldı: nfs %95"},
		{map[string]any{"nodes": "pve1", "max_storage_pct": 96}, true, "en dolu depolama nfs %95"},
		{map[string]any{"nodes": "pve1", "token_secret": "yanlis"}, false, "Kimlik doğrulama başarısız"},
	}
	for _, c := range cases {
		r := pveRun(t, c.cfg)
		if r.Up != c.up || !strings.Contains(r.Message, c.want) {
			t.Errorf("%v: up=%v msg=%q, want up=%v %q", c.cfg, r.Up, r.Message, c.up, c.want)
		}
	}
}

// Proxmox VE 9.3 yanıtlarından: yetkisiz belirteç yalnız düğümleri görür, erişilemeyen depolama
// "unknown" ve disk alanları olmadan gelir, pvestatd çalışmıyorsa düğüm de "unknown" olur.
func TestProxmoxVerdict(t *testing.T) {
	node := pveRes{Type: "node", Node: "pve1", Status: "online"}
	node2 := pveRes{Type: "node", Node: "pve2", Status: "online"}
	vm := pveRes{Type: "qemu", VMID: 100, Name: "web", Node: "pve1", Status: "running"}
	paused := pveRes{Type: "qemu", VMID: 100, Name: "web", Node: "pve1", Status: "paused"}
	local := pveRes{Type: "storage", Storage: "local", Node: "pve1", Status: "available", Disk: 50, MaxDisk: 100}
	usb := pveRes{Type: "storage", Storage: "usb", Node: "pve2", Status: "unknown"}
	cases := []struct {
		name string
		c    ProxmoxConfig
		res  []pveRes
		up   bool
		want string
	}{
		{"yetkisiz, yalnız düğüm", ProxmoxConfig{}, []pveRes{node}, true, "1 düğüm çevrimiçi"},
		{"yetkisiz, depolama", ProxmoxConfig{MaxStoragePct: 90}, []pveRes{node}, false, "Belirteç hiçbir depolama görmüyor"},
		{"yetkisiz, VM", ProxmoxConfig{VMIDs: "100"}, []pveRes{node}, false, "Belirteç hiçbir VM/CT görmüyor (aranan: 100)"},
		{"VM yok", ProxmoxConfig{VMIDs: "999"}, []pveRes{node, vm}, false, "VM/CT bulunamadı: 999"},
		{"duraklatılmış", ProxmoxConfig{VMIDs: "100"}, []pveRes{node, paused}, false, "Çalışmayan VM/CT: 100 web (paused)"},
		{"erişilemeyen depolama", ProxmoxConfig{MaxStoragePct: 90}, []pveRes{node, node2, local, usb}, false, "Depolamaya erişilemiyor: usb@pve2"},
		{"süzgeç dışı depolama", ProxmoxConfig{Nodes: "pve1", MaxStoragePct: 90}, []pveRes{node, node2, local, usb}, true, "en dolu depolama local@pve1 %50"},
		{"sınır yok", ProxmoxConfig{}, []pveRes{node, node2, local, usb}, true, "2 düğüm çevrimiçi"},
		{"pvestatd durmuş", ProxmoxConfig{}, []pveRes{{Type: "node", Node: "pve1", Status: "unknown"}}, false, "Düğümün durumu bilinmiyor: pve1"},
	}
	for _, c := range cases {
		r := pveVerdict(c.c, c.res, 1)
		if r.Up != c.up || !strings.Contains(r.Message, c.want) {
			t.Errorf("%s: up=%v msg=%q, want up=%v %q", c.name, r.Up, r.Message, c.up, c.want)
		}
	}
}

func TestProxmoxRedirect(t *testing.T) {
	srv := httptest.NewServer(http.RedirectHandler("https://pve:8006/", http.StatusMovedPermanently))
	defer srv.Close()
	b, _ := json.Marshal(ProxmoxConfig{URL: srv.URL, TokenID: "a@pve!b", TokenSecret: "x"})
	if r := (proxmoxChecker{}).Check(context.Background(), b); r.Up || !strings.Contains(r.Message, "adresi https:// ile yazın") {
		t.Fatalf("%+v", r)
	}
}

func TestProxmoxNormalize(t *testing.T) {
	bad := []map[string]any{
		{"url": "", "token_id": "a@pve!b", "token_secret": "x"},
		{"url": "ftp://pve", "token_id": "a@pve!b", "token_secret": "x"},
		{"url": "https://pve:8006/x", "token_id": "a@pve!b", "token_secret": "x"},
		{"url": "https://pve:8006", "token_id": "root@pam", "token_secret": "x"},
		{"url": "https://pve:8006", "token_id": "a@pve!b", "token_secret": ""},
		{"url": "https://pve:8006", "token_id": "a@pve!b", "token_secret": "x", "vmids": "12"},
		{"url": "https://pve:8006", "token_id": "a@pve!b", "token_secret": "x", "nodes": "a b"},
		{"url": "https://pve:8006", "token_id": "a@pve!b", "token_secret": "x", "max_storage_pct": 101},
	}
	for _, c := range bad {
		b, _ := json.Marshal(c)
		if _, err := (proxmoxChecker{}).Normalize(b); err == nil {
			t.Errorf("%v: hata bekleniyordu", c)
		}
	}
	b, _ := json.Marshal(map[string]any{"url": " https://pve:8006/#v1:0:=node%2Fpve1:4:::::: ", "token_id": "root@pam!bekci", "token_secret": "u-u-i-d", "vmids": "100,100, 105", "nodes": "pve1,,pve1"})
	n, err := proxmoxChecker{}.Normalize(b)
	if err != nil {
		t.Fatal(err)
	}
	var c ProxmoxConfig
	json.Unmarshal(n, &c)
	if c.URL != "https://pve:8006" || c.VMIDs != "100,105" || c.Nodes != "pve1" {
		t.Fatalf("%+v", c)
	}
}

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
	b, _ := json.Marshal(map[string]any{"url": " https://pve:8006/ ", "token_id": "root@pam!bekci", "token_secret": "u-u-i-d", "vmids": "100,100, 105", "nodes": "pve1,,pve1"})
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

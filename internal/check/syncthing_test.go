package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestSyncthingNormalize(t *testing.T) {
	n, err := (syncthingChecker{}).Normalize(json.RawMessage(`{"url":"http://s.example.com:8384/","api_key":" k ","devices":" a , ,b ","folders":"f1"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c SyncthingConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://s.example.com:8384" || c.APIKey != "k" || c.Devices != "a,b" || c.Folders != "f1" {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":"","api_key":"k"}`, `{"url":"ftp://x","api_key":"k"}`, `{"url":"http://x"}`,
		`{"url":"http://u:p@x","api_key":"k"}`, `{"url":"http://x?a=1","api_key":"k"}`, `{"url":"http://x","api_key":"a\nb"}`,
		`{"url":"http://x","api_key":"k","max_disconnected":-1}`, `{"url":"http://x","api_key":"k","max_folder_errors":-1}`}
	for _, s := range bad {
		if _, err := (syncthingChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestSyncthingVerdict(t *testing.T) {
	devs := []stDevice{
		{ID: "SELF000-X", Name: "ben"},
		{ID: "AAAAAAA-1", Name: "nas"},
		{ID: "BBBBBBB-2", Name: "dizustu"},
		{ID: "CCCCCCC-3", Name: "eski", Paused: true},
	}
	conns := map[string]stConn{"AAAAAAA-1": {Connected: true}, "BBBBBBB-2": {}, "CCCCCCC-3": {}}
	folders := []stFolder{
		{ID: "f1", Label: "Belgeler", State: "idle"},
		{ID: "f2", Label: "Yedek", State: "error", Err: "folder marker missing"},
		{ID: "f3", Label: "Foto", State: "syncing", Errors: 3, FirstErr: "a.jpg: permission denied"},
		{ID: "f4", Paused: true},
	}
	cases := []struct {
		name string
		c    SyncthingConfig
		up   bool
		msg  string
	}{
		{"denetim yok", SyncthingConfig{}, true, "çalışıyor (SELF000)"},
		{"cihaz kopuk", SyncthingConfig{CheckDevices: true}, false, "1/2 cihaz bağlı değil (sınır 0): dizustu"},
		{"cihaz sınır içinde", SyncthingConfig{CheckDevices: true, MaxDisconnected: 1}, true, "sınır içinde: dizustu"},
		{"cihaz süzgeci kısa kimlik", SyncthingConfig{CheckDevices: true, Devices: "aaaaaaa"}, true, "1 cihaz bağlı"},
		{"cihaz bulunamadı", SyncthingConfig{CheckDevices: true, Devices: "nas,yok"}, false, "cihaz bulunamadı: yok"},
		{"duraklatılmış süzgeçte", SyncthingConfig{CheckDevices: true, Devices: "eski"}, true, "0 cihaz bağlı"},
		{"klasör hata", SyncthingConfig{CheckFolders: true}, false, "1/3 klasör hata durumunda: Yedek: folder marker missing"},
		{"öğe hatası", SyncthingConfig{CheckFolders: true, Folders: "f1,foto"}, false, "Foto klasöründe 3 öğe eşitlenemiyor (sınır 0): a.jpg: permission denied"},
		{"klasör sınır", SyncthingConfig{CheckFolders: true, MaxFolderErrors: 5, Folders: "f3,belgeler"}, true, "2 klasör sağlıklı"},
		{"klasör bulunamadı", SyncthingConfig{CheckFolders: true, Folders: "zz"}, false, "klasör bulunamadı: zz"},
		{"ikisi", SyncthingConfig{CheckDevices: true, CheckFolders: true, MaxDisconnected: 1, Folders: "f1"}, true, "sınır içinde: dizustu; 1 klasör sağlıklı"},
		{"ikisi sağlıklı", SyncthingConfig{CheckDevices: true, CheckFolders: true, Devices: "nas", Folders: "f1"}, true, "1 cihaz bağlı, 1 klasör sağlıklı"},
	}
	for _, c := range cases {
		r := syncthingVerdict(c.c, "SELF000-X", devs, conns, folders, 1)
		if r.Up != c.up || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
	}
}

func TestSyncthingCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "k" {
			http.Error(w, "CSRF Error", 403)
			return
		}
		switch r.URL.Path {
		case "/rest/system/status":
			w.Write([]byte(`{"myID":"SELF000-X"}`))
		case "/rest/config/devices":
			w.Write([]byte(`[{"deviceID":"SELF000-X","name":"ben"},{"deviceID":"AAAAAAA-1","name":"nas"}]`))
		case "/rest/system/connections":
			w.Write([]byte(`{"connections":{"AAAAAAA-1":{"connected":true}}}`))
		case "/rest/config/folders":
			w.Write([]byte(`[{"id":"f1","label":"Belgeler"}]`))
		case "/rest/db/status":
			if r.URL.Query().Get("folder") != "f1" {
				http.Error(w, "no such folder", 404)
				return
			}
			w.Write([]byte(`{"state":"idle","errors":2}`))
		case "/rest/folder/errors":
			w.Write([]byte(`{"errors":[{"path":"x.txt","error":"denied"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		n, err := (syncthingChecker{}).Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return (syncthingChecker{}).Check(context.Background(), n)
	}
	if r := run(`{"url":"` + srv.URL + `","api_key":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 403") {
		t.Errorf("anahtar: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","api_key":"k","check_devices":true,"check_folders":true}`); r.Up || !strings.Contains(r.Message, "Belgeler klasöründe 2 öğe eşitlenemiyor (sınır 0): x.txt: denied") {
		t.Errorf("hata: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","api_key":"k","check_devices":true,"check_folders":true,"max_folder_errors":2}`); !r.Up || !strings.Contains(r.Message, "1 cihaz bağlı, 1 klasör sağlıklı") {
		t.Errorf("sağlıklı: %+v", r)
	}
}

// Gerçek Syncthing: BEKCI_TEST_SYNCTHING=http://127.0.0.1:8384 BEKCI_TEST_SYNCTHING_KEY=...
func TestSyncthingGercek(t *testing.T) {
	u := os.Getenv("BEKCI_TEST_SYNCTHING")
	if u == "" {
		t.Skip("BEKCI_TEST_SYNCTHING yok")
	}
	n, err := (syncthingChecker{}).Normalize(json.RawMessage(`{"url":"` + u + `","api_key":"` + os.Getenv("BEKCI_TEST_SYNCTHING_KEY") + `","check_devices":true,"check_folders":true}`))
	if err != nil {
		t.Fatal(err)
	}
	r := (syncthingChecker{}).Check(context.Background(), n)
	t.Logf("up=%v %s", r.Up, r.Message)
}

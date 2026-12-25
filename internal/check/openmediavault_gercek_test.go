package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

// OpenMediaVault 8.9.5-1 (Synchrony) gerçek yanıtlarından kısaltılmış örnekler.
const (
	omvGercekGiris   = `{"username":"izle","status":"authenticated","permissions":{"role":"admin"},"sessionid":"s"}`
	omvGercekFS      = `{"total":2,"data":[{"devicefile":"\/dev\/disk\/by-uuid\/319f","label":"arsiv","type":"ext4","mountpoint":"\/srv\/dev-disk-by-uuid-319f","mounted":true,"_used":false,"status":1,"percentage":80,"used":"200.09 MiB","available":"54525952"},{"devicefile":"\/dev\/disk\/by-uuid\/3307","label":"nvdisk","type":"ext4","mountpoint":"\/srv\/dev-disk-by-uuid-3307","mounted":true,"_used":false,"status":1,"percentage":1}]}`
	omvGercekBagsiz  = `{"total":1,"data":[{"devicefile":"\/dev\/disk\/by-uuid\/319f","label":"arsiv","mountpoint":"\/srv\/dev-disk-by-uuid-319f","mounted":false,"_used":false,"status":1,"percentage":-1,"used":"-1"}]}`
	omvGercekEksik   = `{"total":1,"data":[{"devicefile":"\/dev\/disk\/by-uuid\/319fc11b-338b-4c82-a857-81d5835b6711","label":"","mountpoint":"\/srv\/dev-disk-by-uuid-319fc11b-338b-4c82-a857-81d5835b6711","mounted":false,"_used":false,"status":3,"percentage":-1,"used":"-1"}]}`
	omvGercekSmart   = `{"total":1,"data":[{"devicename":"nvme0n1","canonicaldevicefile":"\/dev\/nvme0n1","devicefile":"\/dev\/disk\/by-id\/nvme-QEMU_NVMe_Ctrl_1","overallstatus":"GOOD"}]}`
	omvGercekRaid    = `{"total":1,"data":[{"name":"","devicefile":"\/dev\/md0","level":"raid1","numdevices":2,"devices":["\/dev\/vdb","\/dev\/vdc"],"state":"clean","syncaction":"idle"}]}`
	omvGercekYok     = `RPC service 'RaidMgmt' not found.`
	omvGercekYanlis  = `Incorrect username or password.`
	omvGercekYetki   = `Invalid context role.`
	omvGercekEngined = `Failed to connect to socket: No such file or directory`
)

// omvSunucu yöntem -> yanıt; "!" ile başlayan yanıt OMV hatasıdır. Tanımsız servis
// OMV 8 gibi HTTP 404 + JSON hata döndürür.
func omvSunucu(t *testing.T, y map[string]string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Service, Method string }
		json.NewDecoder(r.Body).Decode(&req)
		v, ok := y[req.Service+"."+req.Method]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			v = "!RPC service '" + req.Service + "' not found."
		}
		if m, hata := strings.CutPrefix(v, "!"); hata {
			b, _ := json.Marshal(m)
			w.Write([]byte(`{"response":null,"error":{"code":0,"message":` + string(b) + `,"trace":"#0 gizli.inc"}}`))
			return
		}
		w.Write([]byte(`{"response":` + v + `,"error":null}`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestOpenMediaVaultGercekYanitlar(t *testing.T) {
	raid := func(state string) string { return strings.Replace(omvGercekRaid, `"clean"`, state, 1) }
	for _, tc := range []struct {
		ad      string
		ek      map[string]string
		up      bool
		msg, en string
	}{
		{"sağlıklı", nil, true, "OpenMediaVault çalışıyor: 2 dosya sistemi; en dolu %80 (arsiv); SMART 1 disk; RAID 1 dizi; OpenMediaVault sürümü 8.9.5-1 (Synchrony)", ""},
		{"bağlı değil", map[string]string{"FileSystemMgmt.getList": omvGercekBagsiz}, false, "OpenMediaVault: bağlı olmayan dosya sistemi 1: arsiv", ""},
		{"eksik", map[string]string{"FileSystemMgmt.getList": omvGercekEksik}, false,
			"OpenMediaVault: eksik dosya sistemi 1: /srv/dev-disk-by-uuid-319fc11b-338b-4c82-a857-81d5835b6711", ""},
		{"hazırlanıyor", map[string]string{"FileSystemMgmt.getList": strings.Replace(omvGercekBagsiz, `"status":1`, `"status":2`, 1)}, true, "hazırlanan dosya sistemi 1", "filesystems being prepared 1"},
		{"smart", map[string]string{"Smart.getList": strings.Replace(omvGercekSmart, "GOOD", "BAD_STATUS", 1)}, false, "OpenMediaVault: SMART kötü disk 1: /dev/nvme0n1 (BAD_STATUS)", ""},
		{"smart durumu false", map[string]string{"Smart.getList": strings.Replace(omvGercekSmart, `"GOOD"`, "false", 1)}, true, "SMART 1 disk", ""},
		{"bozuk dizi", map[string]string{"MdMgmt.getList": raid(`"clean, degraded"`)}, false, "OpenMediaVault: bozuk RAID 1: /dev/md0 (clean, degraded)", ""},
		{"yeniden kuruluyor", map[string]string{"MdMgmt.getList": raid(`"clean, degraded, recovering (0.6% (2048\/306176) finish=9.8min speed=512K\/sec)"`)}, false, "OpenMediaVault: bozuk RAID 1: /dev/md0 (clean, degraded, recovering)", ""},
		{"eşitleniyor", map[string]string{"MdMgmt.getList": raid(`"active, resyncing (3.1% (9/306) finish=1min)"`)}, true, "eşitlenen RAID 1", ""},
		{"dizi durumu false", map[string]string{"MdMgmt.getList": raid(`false`)}, true, "RAID 1 dizi", ""},
		{"omv 6 dizi", map[string]string{"MdMgmt.getList": "!RPC service 'MdMgmt' not found.", "RaidMgmt.getList": raid(`"clean, degraded"`)}, false, "bozuk RAID 1", ""},
		{"eklenti yok", map[string]string{"MdMgmt.getList": "!RPC service 'MdMgmt' not found.", "RaidMgmt.getList": "!" + omvGercekYok}, true, "SMART 1 disk; OpenMediaVault sürümü", ""},
		{"raid hatası görünür", map[string]string{"MdMgmt.getList": "!Failed to execute command"}, true, "RAID okunamadı: Failed to execute command", "could not read RAID: Failed"},
		{"smart hatası görünür", map[string]string{"Smart.getList": "!Failed to execute command"}, true, "SMART okunamadı: Failed to execute command", "could not read SMART: Failed"},
		{"omv 6/7 girişi", map[string]string{"Session.login": `{"authenticated":true,"username":"izle"}`}, true, "OpenMediaVault çalışıyor", ""},
		{"iki adımlı", map[string]string{"Session.login": `{"username":"izle","status":"challengeRequired"}`}, false, "iki adımlı doğrulama istiyor", "two-factor"},
		{"yanlış parola", map[string]string{"Session.login": "!" + omvGercekYanlis}, false, "parolayı reddetti", "rejected"},
		{"engined kapalı", map[string]string{"Session.login": "!" + omvGercekEngined}, false, "OpenMediaVault oturum açamadı: Failed to connect to socket", "could not sign in"},
		{"yetkisiz", map[string]string{"FileSystemMgmt.getList": "!" + omvGercekYetki}, false, "(yönetici yetkisi gerekir): Invalid context role.", ""},
	} {
		y := map[string]string{"Session.login": omvGercekGiris, "Session.logout": "null", "FileSystemMgmt.getList": omvGercekFS,
			"Smart.getList": omvGercekSmart, "MdMgmt.getList": omvGercekRaid, "System.getInformation": `{"version":"8.9.5-1 (Synchrony)"}`}
		for k, v := range tc.ek {
			y[k] = v
		}
		ck := openmediavaultChecker{}
		r := ck.Check(context.Background(), mustNorm(t, ck, `{"url":"`+omvSunucu(t, y)+`/#/login","username":"izle","password":"p"}`))
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) || strings.Contains(r.Message, "gizli") {
			t.Errorf("%s: %v %q", tc.ad, r.Up, r.Message)
		}
		if e := i18n.Message("en", r.Message); tc.en != "" && !strings.Contains(e, tc.en) {
			t.Errorf("%s çeviri: %q", tc.ad, e)
		}
	}
}

// "Yalnız güvenli bağlantı" açıkken nginx http isteğini https'e yönlendirir; https
// bağlantı noktasına http ile gidilirse 400 döner.
func TestOpenMediaVaultTLSBekliyor(t *testing.T) {
	for _, kod := range []int{http.StatusMovedPermanently, http.StatusBadRequest} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if kod == http.StatusMovedPermanently {
				w.Header().Set("Location", "https://nas.local/rpc.php")
			}
			w.WriteHeader(kod)
			w.Write([]byte("<center>The plain HTTP request was sent to HTTPS port</center>"))
		}))
		ck := openmediavaultChecker{}
		r := ck.Check(context.Background(), mustNorm(t, ck, `{"url":"`+srv.URL+`","password":"p"}`))
		srv.Close()
		if r.Up || !strings.Contains(r.Message, "https:// ile yazın") || !strings.Contains(i18n.Message("en", r.Message), "expects TLS") {
			t.Errorf("%d: %+v", kod, r)
		}
	}
}

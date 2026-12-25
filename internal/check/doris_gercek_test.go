package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

// Gövdeler Apache Doris 4.0.5 (2 FE + 1 BE) üzerinde 2026-12-25 ölçüldü.
func TestDorisGercek(t *testing.T) {
	const (
		saglik  = `{"msg":"success","code":0,"data":{"online_backend_num":1,"total_backend_num":1},"count":0}`
		beKapal = `{"msg":"success","code":0,"data":{"online_backend_num":0,"total_backend_num":1},"count":0}`
		kolon   = `"columnNames":["Name","Host","EditLogPort","HttpPort","QueryPort","RpcPort","ArrowFlightSqlPort","Role","IsMaster","ClusterId","Join","Alive","ReplayedJournalId","LastStartTime","LastHeartbeat","IsHelper","ErrMsg","Version","CurrentConnected","LiveSince"]`
		fe1     = `["fe_a","172.29.72.11","9010","8030","9030","9020","8070","FOLLOWER","true","232461850","true","true","36","2026-12-25 07:14:19","2026-12-25 07:15:51","true","","doris-4.0.5-rc01-59de8c4c524","Yes","\\N"]`
		fe2     = `["fe_b","172.29.72.12","9010","8030","9030","9020","8070","OBSERVER","false","232461850","true","true","36","2026-12-25 07:17:19","2026-12-25 07:17:51","false","","doris-4.0.5-rc01-59de8c4c524","No","\\N"]`
		fe2Olu  = `["fe_b","172.29.72.12","9010","8030","9030","9020","8070","OBSERVER","false","232461850","true","false","36","2026-12-25 07:17:19","2026-12-25 07:17:51","false","","doris-4.0.5-rc01-59de8c4c524","No","\\N"]`
		red     = `{"msg":"Unauthorized","code":401,"data":"Access denied for user 'dar@172.29.72.1' (using password: YES)","count":0}`
		xmlden  = `{"msg":"success","code":"0","data":{"columnNames":{"columnNames":["Name","Host","Alive"]},"rows":{"rows":["fe_a","172.29.72.11","true"]}},"count":"0"}`
	)
	list := func(rows string) string {
		return `{"msg":"success","code":0,"data":{` + kolon + `,"rows":[` + rows + `]},"count":0}`
	}
	fe := DorisConfig{MinBackends: 1, CheckFrontends: true, Username: "dar", Password: "x"}
	yalniz := DorisConfig{MinBackends: 1}
	for _, tc := range []struct {
		name, health, fes string
		code              int
		cfg               DorisConfig
		up                bool
		want              string
	}{
		{"sağlıklı", saglik, "", 200, yalniz, true, "Doris çalışıyor: BE 1/1 çevrim içi"},
		{"FE sağlıklı", saglik, list(fe1 + "," + fe2), 200, fe, true, "Doris çalışıyor: BE 1/1 çevrim içi, FE 2/2 çalışıyor"},
		{"FE kapalı", saglik, list(fe1 + "," + fe2Olu), 200, fe, false, "Doris: kapalı FE 1/2, en çok 0 (172.29.72.12)"},
		{"BE kapalı", beKapal, "", 200, yalniz, false, "Doris: kapalı BE 1/1, en çok 0; çevrim içi BE 0, en az 1"},
		{"yanlış parola", saglik, red, 200, fe, false, "Doris erişimi reddetti (kod 401): kullanıcı adı ve parolayı denetleyin"},
		{"açılıyor", `{"msg":"Server is not ready","code":503,"data":null,"count":0}`, "", 503, yalniz, false, "Doris FE henüz hazır değil (HTTP 503): açılıyor ya da kümeye katılamadı"},
		{"BE portu", `{"status": "OK","msg": "OK"}`, "", 200, yalniz, false, "Doris BE yanıt verdi: BE değil FE HTTP adresini (varsayılan 8030) girin"},
		{"web sayfası", "\n<!-- Licensed --><html></html>", "", 200, yalniz, false, "Doris API yerine web sayfası döndü: yalnız FE kök adresini girin"},
		{"gövdede hata", `{"msg":"boom","code":500,"data":"x"}`, "", 200, yalniz, false, "Doris hata döndürdü (kod 500): boom"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/health" {
				w.WriteHeader(tc.code)
				w.Write([]byte(tc.health))
				return
			}
			// Ana olmayan FE, Accept başlığı yoksa bozuk biçimli yanıt verir.
			if r.Header.Get("Accept") == "" {
				w.Write([]byte(xmlden))
				return
			}
			w.Write([]byte(tc.fes))
		}))
		tc.cfg.URL = srv.URL
		raw, _ := json.Marshal(tc.cfg)
		r := dorisChecker{}.Check(context.Background(), raw)
		srv.Close()
		if r.Up != tc.up || r.Message != tc.want {
			t.Errorf("%s: %+v, beklenen %q", tc.name, r, tc.want)
		}
		if en := i18n.Message("en", r.Message); en == r.Message {
			t.Errorf("%s: çeviri yok: %q", tc.name, r.Message)
		}
	}
}

func TestDorisPanoAdresi(t *testing.T) {
	for in, want := range map[string]string{
		"http://d:8030/Playground/structure/db?x=1#a": "http://d:8030",
		"http://d:8030/System?path=/frontends":        "http://d:8030",
		"http://d:8030/login":                         "http://d:8030",
		"https://v/doris/home":                        "https://v/doris",
		"http://d:8030/":                              "http://d:8030",
	} {
		raw, err := dorisChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `","min_backends":1}`))
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		var c DorisConfig
		json.Unmarshal(raw, &c)
		if c.URL != want {
			t.Errorf("%s -> %s, beklenen %s", in, c.URL, want)
		}
	}
}

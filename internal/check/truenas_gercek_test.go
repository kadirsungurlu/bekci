package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coder/websocket"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

// truenasSahte 25.04+ JSON-RPC sunucusu (gövdeler gerçek TrueNAS 27.0.1'den): yöntem -> "result" ya da "error" parçası.
func truenasSahte(t *testing.T, yanit map[string]string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("anahtar HTTP başlığında gitti: %s", r.URL.Path)
		}
		switch r.URL.Path {
		case "/api/versions":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`["v25.04.0", "v25.04.1", "v25.04.2", "v25.10.0", "v25.10.1", "v25.10.2", "v25.10.3", "v25.10.4", "v25.10.5", "v27.0.0"]`))
		case "/api/current":
			c, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer c.CloseNow()
			if yanit["kapat"] != "" {
				c.Close(websocket.StatusPolicyViolation, "You are not allowed to access this resource")
				return
			}
			for {
				_, b, err := c.Read(r.Context())
				if err != nil {
					return
				}
				var q struct {
					ID     int    `json:"id"`
					Method string `json:"method"`
					Params []any  `json:"params"`
				}
				json.Unmarshal(b, &q)
				body := yanit[q.Method]
				if q.Method == "auth.login_with_api_key" && body == "" {
					body = `"result": false`
					if len(q.Params) == 1 && q.Params[0] == "1-gizli" {
						body = `"result": true`
					}
				}
				// Araya giren bildirim yok sayılmalı.
				c.Write(r.Context(), websocket.MessageText, []byte(`{"jsonrpc": "2.0", "method": "collection_update", "params": {"msg": "added"}}`))
				id, _ := json.Marshal(q.ID)
				c.Write(r.Context(), websocket.MessageText, []byte(`{"jsonrpc": "2.0", `+body+`, "id": `+string(id)+`}`))
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

func TestTrueNASGercek(t *testing.T) {
	saglam := map[string]string{
		"pool.query":     `"result": [{"id": 1, "name": "tank", "status": "ONLINE", "healthy": true, "warning": false}]`,
		"alert.list":     `"result": []`,
		"system.version": `"result": "TrueNAS-27.0.1"`,
	}
	ile := func(kv ...string) map[string]string {
		m := map[string]string{}
		for k, v := range saglam {
			m[k] = v
		}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	buyuk := `"result": [{"level": "INFO", "klass": "X", "dismissed": false, "text": "` + strings.Repeat("a", 100<<10) + `"}]`
	for _, tc := range []struct {
		name  string
		yanit map[string]string
		token string
		up    bool
		want  string
	}{
		{"sağlıklı", saglam, "1-gizli", true, "TrueNAS çalışıyor: 1 havuz; TrueNAS sürümü TrueNAS-27.0.1"},
		{"büyük yanıt", ile("alert.list", buyuk), "1-gizli", true, "TrueNAS çalışıyor: 1 havuz; TrueNAS sürümü TrueNAS-27.0.1"},
		{"bozuk havuz", ile("pool.query", `"result": [{"id": 1, "name": "tank", "status": "DEGRADED", "healthy": false, "warning": false, "status_code": "OFFLINE_DEV"}]`, "alert.list", `"result": [{"level": "CRITICAL", "klass": "VolumeStatus", "dismissed": false}, {"level": "WARNING", "klass": "SyslogNg", "dismissed": false}]`), "1-gizli", false, "TrueNAS: 1/1 havuz sorunlu: tank (DEGRADED); TrueNAS: 1 kritik uyarı: VolumeStatus"},
		{"yanlış anahtar", saglam, "1-yanlis", false, "TrueNAS API anahtarını reddetti: anahtar yanlış, süresi dolmuş ya da iptal edilmiş (düz HTTP ile kullanılan anahtarı TrueNAS iptal eder) ya da kullanıcısının TrueNAS yetkisi yok"},
		{"yetki yok", ile("pool.query", `"error": {"code": -32001, "message": "Method call error", "data": {"error": 207, "errname": "ENOTAUTHENTICATED", "reason": "[ENOTAUTHENTICATED] Not authenticated"}}`), "1-gizli", false, "TrueNAS erişimi reddetti (pool.query): anahtarın kullanıcısına salt okunur yönetici (Read-Only Admin) rolü verin"},
		{"izin listesi", ile("kapat", "1"), "1-gizli", false, "TrueNAS bağlantıyı kapattı: bu adresin web arayüzüne erişim izni yok (izinli IP listesi)"},
	} {
		srv := httptest.NewTLSServer(truenasSahte(t, tc.yanit))
		raw, _ := json.Marshal(TrueNASConfig{URL: srv.URL, Token: tc.token, IgnoreTLS: true})
		r := truenasChecker{}.Check(context.Background(), raw)
		srv.Close()
		if r.Up != tc.up || r.Message != tc.want {
			t.Errorf("%s: %+v, beklenen %q", tc.name, r, tc.want)
		}
		if en := i18n.Message("en", r.Message); en == r.Message || strings.Contains(en, "anahtar") {
			t.Errorf("%s: çeviri: %q", tc.name, en)
		}
	}
}

// Düz HTTP'de kullanılan anahtarı TrueNAS iptal eder: anahtar hiç gönderilmemeli.
func TestTrueNASDuzHTTP(t *testing.T) {
	ws := false
	h := truenasSahte(t, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws = ws || r.URL.Path != "/api/versions"
		h.ServeHTTP(w, r)
	}))
	defer srv.Close()
	raw, _ := json.Marshal(TrueNASConfig{URL: srv.URL, Token: "1-gizli"})
	r := truenasChecker{}.Check(context.Background(), raw)
	if r.Up || ws || r.Message != "TrueNAS düz HTTP ile kullanılan API anahtarını iptal eder; anahtar gönderilmedi, adresi https:// ile yazın" {
		t.Fatalf("%+v ws=%v", r, ws)
	}
	if en := i18n.Message("en", r.Message); en == r.Message {
		t.Fatal("çeviri yok")
	}
}

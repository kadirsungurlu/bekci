package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNiFiCheck(t *testing.T) {
	var cluster, status string
	var lastAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/nifi-api/access/token":
			if r.Method != http.MethodPost || r.FormValue("username") != "izle" || r.FormValue("password") != "gizli" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte("jwt.abc.def"))
			return
		}
		lastAuth = r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/nifi-api/flow/cluster/summary":
			if cluster == "403" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Write([]byte(cluster))
		case "/nifi-api/flow/status":
			w.Write([]byte(status))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := nifiChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return nifiChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/nifi/"`
	single := `{"clusterSummary":{"connectedNodes":null,"connectedNodeCount":0,"totalNodeCount":0,"connectedToCluster":false,"clustered":false}}`
	three := `{"clusterSummary":{"connectedNodeCount":3,"totalNodeCount":3,"connectedToCluster":true,"clustered":true}}`
	ok := `{"controllerStatus":{"activeThreadCount":1,"flowFilesQueued":12,"runningCount":8,"stoppedCount":2,"invalidCount":0,"disabledCount":1}}`
	cases := []struct {
		name, cfg, cluster, status string
		up                         bool
		msg                        string
	}{
		{"tek düğüm", base + `}`, single, ok, true, "NiFi: çalışan 8, durmuş 2, geçersiz 0, kuyrukta 12 FlowFile"},
		{"küme", base + `}`, three, ok, true, "bağlı düğüm 3/3"},
		{"kopuk düğüm", base + `}`, `{"clusterSummary":{"connectedNodeCount":2,"totalNodeCount":3,"connectedToCluster":true,"clustered":true}}`, ok, false, "bağlı olmayan düğüm 1 (en çok 0)"},
		{"kopuk izinli", base + `,"max_disconnected":1}`, `{"clusterSummary":{"connectedNodeCount":2,"totalNodeCount":3,"connectedToCluster":true,"clustered":true}}`, ok, true, "bağlı düğüm 2/3"},
		{"bağlı değil", base + `,"max_disconnected":5}`, `{"clusterSummary":{"connectedNodeCount":2,"totalNodeCount":3,"connectedToCluster":false,"clustered":true}}`, ok, false, "kümeye bağlı değil"},
		{"geçersiz", base + `}`, single, `{"controllerStatus":{"invalidCount":3}}`, false, "geçersiz bileşen 3 (en çok 0)"},
		{"durmuş", base + `,"max_stopped":1}`, single, ok, false, "durmuş bileşen 2 (en çok 1)"},
		{"kuyruk", base + `,"max_queued":10}`, single, ok, false, "kuyruktaki FlowFile 12 (en çok 10)"},
		{"403", base + `}`, "403", ok, false, "HTTP 403"},
		{"bozuk", base + `}`, `{}`, ok, false, "okunamadı"},
		{"bozuk durum", base + `}`, single, `{}`, false, "okunamadı"},
		{"404", `{"url":"` + srv.URL + `/yok"}`, single, ok, false, "HTTP 404"},
	}
	for _, tc := range cases {
		cluster, status = tc.cluster, tc.status
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	cluster, status = single, ok
	if r := run(base + `,"token":"Bearer sabit.tok"}`); !r.Up || lastAuth != "Bearer sabit.tok" {
		t.Errorf("belirteç: up=%v auth=%q msg=%q", r.Up, lastAuth, r.Message)
	}
	if r := run(base + `,"username":"izle","password":"gizli"}`); !r.Up || lastAuth != "Bearer jwt.abc.def" {
		t.Errorf("parola: up=%v auth=%q msg=%q", r.Up, lastAuth, r.Message)
	}
	if r := run(base + `,"username":"izle","password":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Errorf("yanlış parola: up=%v msg=%q", r.Up, r.Message)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x","max_invalid":-1}`, `{"url":"http://x","token":"a","username":"b"}`, `{"url":"http://x","token":"a b"}`} {
		if _, err := (nifiChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçersiz kabul edildi: %s", bad)
		}
	}
}

// Gerçek NiFi 2.7.2 (SAĞLAM-41b): pano adresi köke iner, yanlış parola 400 verir.
func TestNiFiPanoAdresiVeParola(t *testing.T) {
	for in, want := range map[string]string{
		"https://n:8443/nifi/#/process-groups/root":       "https://n:8443",
		"https://n:8443/nifi/?processGroupId=root":        "https://n:8443",
		"https://n:8443/nifi-api/flow/status":             "https://n:8443",
		"https://x.example/araclar/nifi/#/process-groups": "https://x.example/araclar",
		"https://n:8443/":                                 "https://n:8443",
	} {
		n, err := (nifiChecker{}).Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		var c NiFiConfig
		json.Unmarshal(n, &c)
		if c.URL != want {
			t.Errorf("%s -> %s, beklenen %s", in, c.URL, want)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte("The supplied username and password are not valid."))
	}))
	defer srv.Close()
	raw, _ := (nifiChecker{}).Normalize(json.RawMessage(`{"url":"` + srv.URL + `","username":"admin","password":"x"}`))
	if r := (nifiChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "parolası yanlış") {
		t.Fatalf("yanlış parola: %+v", r)
	}
}

package check

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestAzureAgentsCheck(t *testing.T) {
	body := ""
	okAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(":pat_ok"))
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("api-version") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Header.Get("Authorization") != okAuth {
			if strings.HasPrefix(r.URL.Path, "/acme") {
				http.Redirect(w, r, "https://login.example/_signin", http.StatusFound)
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/acme/_apis/distributedtask/pools":
			if strings.EqualFold(r.URL.Query().Get("poolName"), "Linux") {
				w.Write([]byte(`{"count":1,"value":[{"id":7,"name":"Linux"}]}`))
				return
			}
			w.Write([]byte(`{"count":0,"value":[]}`))
		case "/acme/_apis/distributedtask/pools/7/agents", "/tfs/Coll/_apis/distributedtask/pools/3/agents":
			if r.URL.Query().Get("includeAssignedRequest") != "true" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Write([]byte(body))
		case "/acme/_apis/distributedtask/pools/9/agents":
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"message":"TF400813: not authorized"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := azureAgentsChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return azureAgentsChecker{}.Check(context.Background(), raw)
	}
	base := `"url":"` + srv.URL + `/acme/","token":"pat_ok"`
	cfg := `{` + base + `,"pool":"linux"}`
	body = `{"count":3,"value":[{"name":"a1","status":"online","enabled":true,"assignedRequest":{"requestId":5}},{"name":"a2","status":"online","enabled":true},{"name":"eski","status":"offline","enabled":false}]}`
	ok := "Azure DevOps: 2 ajan çevrimiçi (1 meşgul)"
	if r := run(cfg); !r.Up || r.Message != ok {
		t.Fatalf("temiz: %+v", r)
	}
	if en := i18n.Message("en", ok); en != "Azure DevOps: 2 agents online (1 busy)" {
		t.Fatalf("çeviri: %q", en)
	}
	body = `{"count":3,"value":[{"name":"a1","status":"online","enabled":true},{"name":"zz","status":"offline","enabled":true},{"name":"ab","status":"offline"}]}`
	down := "Azure DevOps: 2 ajan çevrimdışı: ab, zz"
	if r := run(cfg); r.Up || r.Message != down {
		t.Fatalf("çevrimdışı: %+v", r)
	}
	if en := i18n.Message("en", down); en != "Azure DevOps: 2 agents offline: ab, zz" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(`{` + base + `,"pool":"7","min_online":1}`); !r.Up {
		t.Fatalf("min 1: %+v", r)
	}
	if r := run(`{` + base + `,"pool":"7","min_online":2}`); r.Up || r.Message != "Azure DevOps: 1 ajan çevrimiçi, en az 2 olmalı" {
		t.Fatalf("min 2: %+v", r)
	}
	if r := run(`{` + base + `,"pool":"7","agents":" A1 "}`); !r.Up || r.Message != "Azure DevOps: 1 ajan çevrimiçi (0 meşgul)" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(`{` + base + `,"pool":"7","agents":"a1,yok"}`); r.Up || r.Message != "Azure DevOps: ajan bulunamadı: yok" {
		t.Fatalf("süzgeç yok: %+v", r)
	}
	body = `{"count":2,"value":[{"name":"a1","status":"online"},{"name":"kapali","status":"online","enabled":false}]}`
	if r := run(`{` + base + `,"pool":"7","agents":"a1,kapali"}`); r.Up || r.Message != "Azure DevOps: ajan devre dışı: kapali" {
		t.Fatalf("süzgeç devre dışı: %+v", r)
	}
	body = `{"count":1,"value":[{"name":"kapali","status":"offline","enabled":false}]}`
	if r := run(cfg); r.Up || r.Message != "Azure DevOps: havuzda etkin ajan yok" {
		t.Fatalf("boş: %+v", r)
	}
	// Azure DevOps Server koleksiyon yolu, sayısal havuz kimliği
	body = `{"count":1,"value":[{"name":"w","status":"online","enabled":true}]}`
	if r := run(`{"url":"` + srv.URL + `/tfs/Coll","token":"pat_ok","pool":"3"}`); !r.Up {
		t.Fatalf("server: %+v", r)
	}
	if r := run(`{` + base + `,"pool":"Windows"}`); r.Up || r.Message != "Azure DevOps: ajan havuzu bulunamadı: Windows" {
		t.Fatalf("havuz yok: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/acme","token":"yanlis","pool":"7"}`); r.Up || r.Message != "Azure DevOps erişim belirteci reddedildi (oturum açma sayfasına yönlendirdi)" {
		t.Fatalf("yanlış PAT: %+v", r)
	} else if en := i18n.Message("en", r.Message); en != "Azure DevOps access token rejected (redirected to the sign-in page)" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(`{"url":"` + srv.URL + `/baska","token":"yanlis","pool":"7"}`); r.Up || r.Message != "Azure DevOps erişim belirteci reddedildi (HTTP 401)" {
		t.Fatalf("401: %+v", r)
	}
	if r := run(`{` + base + `,"pool":"9"}`); r.Up || r.Message != "Azure DevOps erişimi reddetti (HTTP 403): TF400813: not authorized" {
		t.Fatalf("403: %+v", r)
	}
	if r := run(`{` + base + `,"pool":"8"}`); r.Up || !strings.Contains(r.Message, "bulunamadı") {
		t.Fatalf("404: %+v", r)
	}
	body = `<html>giris</html>`
	if r := run(cfg); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("Azure değil: %+v", r)
	}
}

func TestAzureAgentsNormalize(t *testing.T) {
	raw, err := azureAgentsChecker{}.Normalize(json.RawMessage(`{"url":" https://dev.azure.com/acme/ ","pool":" Linux ","token":" p ","agents":" a , ,b "}`))
	var c AzureAgentsConfig
	json.Unmarshal(raw, &c)
	if err != nil || c.URL != "https://dev.azure.com/acme" || c.Pool != "Linux" || c.Token != "p" || c.Agents != "a,b" {
		t.Fatalf("%+v %v", c, err)
	}
	if tg := (azureAgentsChecker{}).Target(raw); tg != "acme / Linux" {
		t.Fatalf("hedef: %q", tg)
	}
	for _, bad := range []string{`{}`, `{"url":"https://dev.azure.com/a","token":"x"}`, `{"url":"https://dev.azure.com/a","pool":"p"}`, `{"url":"ftp://h","pool":"p","token":"x"}`, `{"url":"https://u:p@h","pool":"p","token":"x"}`, `{"url":"https://h","pool":"p","token":"a b"}`, `{"url":"https://h","pool":"p","token":"x","min_online":-1}`} {
		if _, err := (azureAgentsChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}

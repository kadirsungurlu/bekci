package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestBuildkiteAgentsCheck(t *testing.T) {
	body := ""
	var many []string
	for i := 0; i < 130; i++ {
		many = append(many, fmt.Sprintf(`{"name":"a%d","connection_state":"connected","meta_data":["queue=default"],"job":null}`, i))
	}
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer bk_ok" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"message":"Authentication required"}`))
			return
		}
		if r.URL.Query().Get("per_page") != "100" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/v2/organizations/acme/agents":
			w.Write([]byte(body))
		case "/v2/organizations/buyuk/agents":
			var rs []string
			if r.URL.Query().Get("page") == "1" {
				rs = many[:100]
				w.Header().Set("Link", `<x?page=2>; rel="next"`)
			} else {
				rs = many[100:]
			}
			fmt.Fprintf(w, `[%s]`, strings.Join(rs, ","))
		case "/v2/organizations/kapsam/agents":
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"message":"Your access token doesn't have the read_agents scope"}`))
		case "/v2/organizations/yonlen/agents":
			w.Header().Set("Location", "https://buildkite.com/login")
			w.WriteHeader(http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"message":"No organization found"}`))
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := buildkiteAgentsChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return buildkiteAgentsChecker{}.Check(context.Background(), raw)
	}
	base := `"api_url":"` + srv.URL + `/","token":"bk_ok"`
	cfg := `{` + base + `,"org":"acme"}`
	body = `[{"name":"b1","connection_state":"connected","meta_data":["queue=default","os=linux"],"job":{"id":"j1"}},{"name":"b2","connection_state":"connected","meta_data":["queue=deploy"],"job":null}]`
	if r := run(cfg); !r.Up || r.Message != "Buildkite: 2 ajan bağlı (1 meşgul)" {
		t.Fatalf("hepsi bağlı: %+v", r)
	} else if en := i18n.Message("en", r.Message); en != "Buildkite: 2 agents connected (1 busy)" {
		t.Fatalf("çeviri: %q", en)
	}
	// meta süzgeci: yalnız deploy kuyruğu
	if r := run(`{` + base + `,"org":"acme","meta":"queue = deploy"}`); !r.Up || r.Message != "Buildkite: 1 ajan bağlı (0 meşgul)" {
		t.Fatalf("meta: %+v", r)
	}
	if r := run(`{` + base + `,"org":"acme","meta":"queue=gpu"}`); r.Up || r.Message != "Buildkite: bağlı ajan yok" {
		t.Fatalf("meta eşleşmez: %+v", r)
	}
	// ad süzgeci: listede olmayan ajan bağlantısı kopmuş sayılır
	if r := run(`{` + base + `,"org":"acme","agents":"B1, b3"}`); r.Up || r.Message != "Buildkite: ajan bağlı değil ya da bulunamadı: b3" {
		t.Fatalf("ad yok: %+v", r)
	} else if en := i18n.Message("en", r.Message); en != "Buildkite: agent not connected or not found: b3" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(`{` + base + `,"org":"acme","agents":"b1,b2"}`); !r.Up {
		t.Fatalf("ad var: %+v", r)
	}
	body = `[{"name":"b1","connection_state":"connected","job":null},{"name":"b2","connection_state":"stopping","job":null}]`
	if r := run(cfg); r.Up || r.Message != "Buildkite: 1 ajan bağlı değil: b2 (stopping)" {
		t.Fatalf("durmakta: %+v", r)
	}
	if r := run(`{` + base + `,"org":"acme","agents":"b2"}`); r.Up || r.Message != "Buildkite: 1 ajan bağlı değil: b2 (stopping)" {
		t.Fatalf("ad durmakta: %+v", r)
	}
	if r := run(`{` + base + `,"org":"acme","min_online":1}`); !r.Up {
		t.Fatalf("min_online karşılandı: %+v", r)
	}
	if r := run(`{` + base + `,"org":"acme","min_online":2}`); r.Up || r.Message != "Buildkite: 1 ajan bağlı, en az 2 olmalı" {
		t.Fatalf("min_online: %+v", r)
	}
	body = `[]`
	if r := run(cfg); r.Up || r.Message != "Buildkite: bağlı ajan yok" {
		t.Fatalf("boş: %+v", r)
	}
	if r := run(`{` + base + `,"org":"buyuk"}`); !r.Up || r.Message != "Buildkite: 130 ajan bağlı (0 meşgul)" {
		t.Fatalf("sayfalama: %+v", r)
	}
	if r := run(`{"api_url":"` + srv.URL + `","token":"yanlis","org":"acme"}`); r.Up || r.Message != "Buildkite API belirteci reddedildi (HTTP 401)" {
		t.Fatalf("401: %+v", r)
	}
	if r := run(`{` + base + `,"org":"kapsam"}`); r.Up || !strings.Contains(r.Message, "HTTP 403): Your access token") {
		t.Fatalf("403: %+v", r)
	}
	if r := run(`{` + base + `,"org":"yok"}`); r.Up || !strings.Contains(r.Message, "kuruluş bulunamadı") {
		t.Fatalf("404: %+v", r)
	}
	if r := run(`{` + base + `,"org":"yonlen"}`); r.Up || !strings.Contains(r.Message, "yönlendirdi (HTTP 302 -> https://buildkite.com/login)") {
		t.Fatalf("302: %+v", r)
	}
	body = `{"message":"merhaba"}`
	if r := run(cfg); r.Up || !strings.Contains(r.Message, "okunamadı") || strings.Contains(r.Message, "bk_ok") {
		t.Fatalf("Buildkite değil: %+v", r)
	}
}

func TestBuildkiteAgentsNormalize(t *testing.T) {
	raw, err := buildkiteAgentsChecker{}.Normalize(json.RawMessage(`{"org":" acme ","token":" t ","agents":" a , ,b ","meta":" queue = deploy , os=linux "}`))
	var c BuildkiteAgentsConfig
	json.Unmarshal(raw, &c)
	if err != nil || c.APIURL != buildkiteAPIDefault || c.Org != "acme" || c.Token != "t" || c.Agents != "a,b" || c.Meta != "queue=deploy,os=linux" {
		t.Fatalf("%+v %v", c, err)
	}
	if tg := (buildkiteAgentsChecker{}).Target(raw); tg != "acme / queue=deploy,os=linux" {
		t.Fatalf("hedef: %q", tg)
	}
	for _, bad := range []string{`{}`, `{"org":"acme"}`, `{"token":"t"}`, `{"org":"a/b","token":"t"}`, `{"org":"a","token":"a b"}`, `{"org":"a","token":"t","meta":"queue"}`, `{"org":"a","token":"t","meta":"=x"}`, `{"org":"a","token":"t","min_online":-1}`, `{"org":"a","token":"t","api_url":"ftp://h"}`, `{"org":"a","token":"t","api_url":"https://u:p@h"}`} {
		if _, err := (buildkiteAgentsChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}

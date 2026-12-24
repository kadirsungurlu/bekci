package check

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestAzurePipelineCheck(t *testing.T) {
	body := ""
	okAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(":pat_ok"))
	var lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("api-version") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Header.Get("Authorization") != okAuth {
			http.Redirect(w, r, "https://login.example/_signin", http.StatusFound)
			return
		}
		switch r.URL.Path {
		case "/acme/Web App/_apis/build/definitions":
			q := r.URL.Query()
			if strings.EqualFold(q.Get("name"), "ci") && (q.Get("path") == "" || q.Get("path") == `\ekip`) {
				w.Write([]byte(`{"count":1,"value":[{"id":12,"name":"CI","path":"\\"}]}`))
				return
			}
			w.Write([]byte(`{"count":0,"value":[]}`))
		case "/acme/Web App/_apis/build/builds":
			q := r.URL.Query()
			if q.Get("definitions") != "12" || q.Get("statusFilter") != "completed" || q.Get("queryOrder") != "finishTimeDescending" || q.Get("$top") != "20" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			lastQuery = r.URL.RawQuery
			w.Write([]byte(body))
		case "/acme/Gizli/_apis/build/builds":
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"message":"TF400813: not authorized"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := azurePipelineChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return azurePipelineChecker{}.Check(context.Background(), raw)
	}
	fin := func(h int) string {
		return time.Now().Add(-time.Duration(h) * time.Hour).UTC().Format(time.RFC3339Nano)
	}
	base := `"url":"` + srv.URL + `/acme/","project":"Web App","token":"pat_ok"`
	cfg := `{` + base + `,"pipeline":"ci"}`

	body = `{"count":2,"value":[{"id":90,"buildNumber":"20261222.3","status":"completed","result":"succeeded","finishTime":"` + fin(2) + `"},{"id":89,"buildNumber":"20261222.2","status":"completed","result":"failed","finishTime":"` + fin(3) + `"}]}`
	r := run(cfg)
	if !r.Up || !strings.HasPrefix(r.Message, "Azure Pipelines: ci 20261222.3 sonuç succeeded, ") {
		t.Fatalf("temiz: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "Azure Pipelines: ci 20261222.3 result succeeded, ") || !strings.HasSuffix(en, " ago") {
		t.Fatalf("çeviri: %q", en)
	}
	if strings.Contains(lastQuery, "branchName") {
		t.Fatalf("dal verilmedi: %s", lastQuery)
	}
	// dal süzgeci + sayısal kimlik
	if r := run(`{` + base + `,"pipeline":"12","branch":"refs/heads/main"}`); !r.Up || !strings.Contains(lastQuery, "branchName=refs%2Fheads%2Fmain") {
		t.Fatalf("dal: %+v %s", r, lastQuery)
	}
	// klasör yolu
	if r := run(`{` + base + `,"pipeline":"ekip\\CI"}`); !r.Up {
		t.Fatalf("klasör: %+v", r)
	}
	body = `{"count":1,"value":[{"id":89,"buildNumber":"20261222.2","status":"completed","result":"failed","finishTime":"` + fin(3) + `"}]}`
	if r := run(cfg); r.Up || !strings.HasPrefix(r.Message, "Azure Pipelines: ci 20261222.2 başarısız: failed, ") {
		t.Fatalf("failed: %+v", r)
	} else if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "Azure Pipelines: ci 20261222.2 failed: failed, ") {
		t.Fatalf("çeviri: %q", en)
	}
	// canceled geçilir, canceled_down ile hata
	body = `{"count":2,"value":[{"id":91,"buildNumber":"b91","result":"canceled","finishTime":"` + fin(1) + `"},{"id":90,"buildNumber":"b90","result":"succeeded","finishTime":"` + fin(2) + `"}]}`
	if r := run(cfg); !r.Up || !strings.Contains(r.Message, "b90") {
		t.Fatalf("canceled geçilmeli: %+v", r)
	}
	if r := run(`{` + base + `,"pipeline":"ci","canceled_down":true}`); r.Up || !strings.Contains(r.Message, "b91 başarısız: canceled") {
		t.Fatalf("canceled_down: %+v", r)
	}
	// partiallySucceeded
	body = `{"count":1,"value":[{"id":92,"buildNumber":"b92","result":"partiallySucceeded","finishTime":"` + fin(1) + `"}]}`
	if r := run(cfg); !r.Up {
		t.Fatalf("partial up: %+v", r)
	}
	if r := run(`{` + base + `,"pipeline":"ci","partial_down":true}`); r.Up || !strings.Contains(r.Message, "partiallySucceeded") {
		t.Fatalf("partial_down: %+v", r)
	}
	// bayat
	body = `{"count":1,"value":[{"id":93,"buildNumber":"b93","result":"succeeded","finishTime":"` + fin(30) + `"}]}`
	if r := run(`{` + base + `,"pipeline":"ci","max_age_h":26}`); r.Up || !strings.Contains(r.Message, "en fazla 26 sa olmalı") {
		t.Fatalf("bayat: %+v", r)
	} else if en := i18n.Message("en", r.Message); !strings.Contains(en, "at most 26 h allowed") {
		t.Fatalf("çeviri: %q", en)
	}
	body = `{"count":0,"value":[]}`
	if r := run(cfg); r.Up || r.Message != "Azure Pipelines: ci için biten derleme yok" {
		t.Fatalf("boş: %+v", r)
	} else if en := i18n.Message("en", r.Message); en != "Azure Pipelines: no finished builds for ci" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(`{` + base + `,"pipeline":"yok"}`); r.Up || r.Message != "Azure Pipelines: boru hattı bulunamadı: yok" {
		t.Fatalf("boru hattı yok: %+v", r)
	} else if en := i18n.Message("en", r.Message); en != "Azure Pipelines: pipeline not found: yok" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(`{"url":"` + srv.URL + `/acme","project":"Web App","token":"yanlis","pipeline":"12"}`); r.Up || r.Message != "Azure DevOps erişim belirteci reddedildi (oturum açma sayfasına yönlendirdi)" {
		t.Fatalf("yanlış PAT: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/acme","project":"Gizli","token":"pat_ok","pipeline":"12"}`); r.Up || r.Message != "Azure DevOps erişimi reddetti (HTTP 403): TF400813: not authorized" {
		t.Fatalf("403: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/acme","project":"Yok","token":"pat_ok","pipeline":"12"}`); r.Up || r.Message != "Azure DevOps: kuruluş ya da proje bulunamadı" {
		t.Fatalf("404: %+v", r)
	} else if en := i18n.Message("en", r.Message); en != "Azure DevOps: organization or project not found" {
		t.Fatalf("çeviri: %q", en)
	}
	body = `<html>giris</html>`
	if r := run(`{` + base + `,"pipeline":"12"}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("Azure değil: %+v", r)
	}
}

func TestAzurePipelineNormalize(t *testing.T) {
	raw, err := azurePipelineChecker{}.Normalize(json.RawMessage(`{"url":" https://dev.azure.com/acme/ ","project":" Web ","pipeline":" \\ekip\\CI ","branch":" refs/heads/main ","token":" p "}`))
	var c AzurePipelineConfig
	json.Unmarshal(raw, &c)
	if err != nil || c.URL != "https://dev.azure.com/acme" || c.Project != "Web" || c.Pipeline != `ekip\CI` || c.Branch != "main" || c.Token != "p" {
		t.Fatalf("%+v %v", c, err)
	}
	if tg := (azurePipelineChecker{}).Target(raw); tg != `acme/Web / ekip\CI @main` {
		t.Fatalf("hedef: %q", tg)
	}
	for _, bad := range []string{`{}`,
		`{"url":"https://h","project":"p","token":"x"}`,
		`{"url":"https://h","pipeline":"c","token":"x"}`,
		`{"url":"https://dev.azure.com","project":"p","pipeline":"c"}`,
		`{"url":"https://h","project":"a/b","pipeline":"c","token":"x"}`,
		`{"url":"ftp://h","project":"p","pipeline":"c","token":"x"}`,
		`{"url":"https://u:p@h","project":"p","pipeline":"c","token":"x"}`,
		`{"url":"https://h","project":"p","pipeline":"c","token":"a b"}`,
		`{"url":"https://h","project":"p","pipeline":"c","token":"x","branch":"a b"}`,
		`{"url":"https://h","project":"p","pipeline":"c","token":"x","max_age_h":-1}`} {
		if _, err := (azurePipelineChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}

// Herkese açık proje belirteçsiz okunur; dal boşken çekme istekleri sayılmaz.
func TestAzurePipelineAcikProje(t *testing.T) {
	signin := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if signin {
			http.Redirect(w, r, "https://spsprodeus.example/_signin?realm=x", http.StatusFound)
			return
		}
		q := r.URL.Query()
		if (q.Get("branchName") == "") != strings.Contains(q.Get("reasonFilter"), "individualCI") {
			t.Errorf("süzgeç: %s", r.URL.RawQuery)
		}
		at := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
		w.Write([]byte(`{"count":2,"value":[
			{"id":2,"buildNumber":"2","status":"completed","result":"failed","sourceBranch":"refs/pull/5/merge","finishTime":"` + at + `"},
			{"id":1,"buildNumber":"1","status":"completed","result":"succeeded","sourceBranch":"refs/heads/main","finishTime":"` + at + `"}]}`))
	}))
	defer srv.Close()
	run := func(extra string) Result {
		raw, err := azurePipelineChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `/acme","project":"web","pipeline":"12"` + extra + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return azurePipelineChecker{}.Check(context.Background(), raw)
	}
	if r := run(""); !r.Up || !strings.Contains(r.Message, "sonuç succeeded") {
		t.Fatalf("çekme isteği geçilmedi: %+v", r)
	}
	run(`,"branch":"main"`)
	signin = true
	r := run("")
	if r.Up || !strings.Contains(r.Message, "oturum açma istiyor") || i18n.Message("en", r.Message) == r.Message {
		t.Fatalf("oturum açma: %+v", r)
	}
}

func TestAzurePipelineYapistir(t *testing.T) {
	for _, c := range [][3]string{
		{"https://dev.azure.com/acme/web/_build?definitionId=7&_a=summary", "web", "https://dev.azure.com/acme"},
		{"https://dev.azure.com/acme/web", "web", "https://dev.azure.com/acme"},
		{"https://acme.visualstudio.com/web/_build", "web", "https://acme.visualstudio.com"},
		{"https://tfs.ornek.com/tfs/Koleksiyon/web/_build", "web", "https://tfs.ornek.com/tfs/Koleksiyon"},
		{"https://tfs.ornek.com/tfs/Koleksiyon", "web", "https://tfs.ornek.com/tfs/Koleksiyon"},
	} {
		if got := azureKurulus(c[0], c[1]); got != c[2] {
			t.Fatalf("%s -> %s", c[0], got)
		}
	}
	raw, err := azurePipelineChecker{}.Normalize(json.RawMessage(`{"url":"https://dev.azure.com/acme/web/_build?definitionId=7","project":"web","pipeline":"https://dev.azure.com/acme/web/_build?definitionId=7"}`))
	var c AzurePipelineConfig
	json.Unmarshal(raw, &c)
	if err != nil || c.URL != "https://dev.azure.com/acme" || c.Pipeline != "7" {
		t.Fatalf("%+v %v", c, err)
	}
}

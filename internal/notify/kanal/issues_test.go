package kanal

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeGitHub bellekte issue tutan sahte GitHub API'si.
type fakeGitHub struct {
	mu     sync.Mutex
	issues map[int]map[string]any
	calls  []string
	auth   string
}

func (f *fakeGitHub) handler(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.auth = r.Header.Get("Authorization")
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	var body map[string]any
	b, _ := io.ReadAll(r.Body)
	json.Unmarshal(b, &body)
	p := strings.TrimPrefix(r.URL.Path, "/repos/o/r")
	switch {
	case r.Method == "GET" && p == "":
		io.WriteString(w, `{"id":1}`)
	case r.Method == "GET" && p == "/issues":
		if r.URL.Query().Get("labels") != issueLabel || r.URL.Query().Get("state") != "open" {
			http.Error(w, "süzgeç", 400)
			return
		}
		var out []map[string]any
		for n, it := range f.issues {
			if it["state"] == "open" {
				out = append(out, map[string]any{"number": n, "body": it["body"]})
			}
		}
		json.NewEncoder(w).Encode(out)
	case r.Method == "POST" && p == "/issues":
		n := len(f.issues) + 1
		body["state"] = "open"
		f.issues[n] = body
		w.WriteHeader(201)
		fmt.Fprintf(w, `{"number":%d}`, n)
	case r.Method == "POST" && strings.HasSuffix(p, "/comments"):
		w.WriteHeader(201)
		io.WriteString(w, `{}`)
	case r.Method == "PATCH" && strings.HasPrefix(p, "/issues/"):
		var n int
		fmt.Sscanf(p, "/issues/%d", &n)
		f.issues[n]["state"] = body["state"]
		io.WriteString(w, `{}`)
	default:
		http.NotFound(w, r)
	}
}

func TestGitHubIssue(t *testing.T) {
	f := &fakeGitHub{issues: map[int]map[string]any{}}
	srv := httptest.NewServer(http.HandlerFunc(f.handler))
	defer srv.Close()
	old := githubAPIDefault
	githubAPIDefault = srv.URL
	defer func() { githubAPIDefault = old }()
	cfg := map[string]any{"repo": "o/r", "token": "ghp_x", "labels": "ops, bekci,  prod"}

	if err := send(t, "github", cfg, Event{Kind: KindTest}); err != nil {
		t.Fatal(err)
	}
	if len(f.issues) != 0 {
		t.Fatal("test bildirimi kayıt açmamalı")
	}
	if err := send(t, "github", cfg, downEvent); err != nil {
		t.Fatal(err)
	}
	// Aynı sorunun ikinci bildirimi (hatırlatma) yeni kayıt açmaz, yorum yazar.
	rem := downEvent
	rem.Kind = KindReminder
	if err := send(t, "github", cfg, rem); err != nil {
		t.Fatal(err)
	}
	if len(f.issues) != 1 {
		t.Fatalf("kayıt sayısı %d", len(f.issues))
	}
	it := f.issues[1]
	if f.auth != "Bearer ghp_x" {
		t.Errorf("yetki başlığı: %q", f.auth)
	}
	labels := fmt.Sprint(it["labels"])
	if labels != "[bekci ops prod]" {
		t.Errorf("etiketler: %s", labels)
	}
	if !strings.Contains(it["body"].(string), "<!-- "+issueMarker(downEvent)+" -->") {
		t.Errorf("işaret yok: %s", it["body"])
	}
	if err := send(t, "github", cfg, upEvent); err != nil {
		t.Fatal(err)
	}
	if it["state"] != "closed" {
		t.Errorf("düzelince kapanmadı: %v (%v)", it["state"], f.calls)
	}
	// Kapalı kayıttan sonra yeni kesinti yeni kayıt açar.
	if err := send(t, "github", cfg, downEvent); err != nil {
		t.Fatal(err)
	}
	if len(f.issues) != 2 {
		t.Fatalf("yeni kesinti yeni kayıt açmadı: %d", len(f.issues))
	}
	// İlgisiz olay (ör. düzelmesi olmayan farklı izleyicinin up'ı) bir şey açmaz.
	other := upEvent
	other.MonitorID = 99
	if err := send(t, "github", cfg, other); err != nil {
		t.Fatal(err)
	}
	if f.issues[2]["state"] != "open" {
		t.Error("başka izleyicinin düzelmesi kaydı kapattı")
	}
}

func TestIssueNormalize(t *testing.T) {
	bad := map[string]string{
		"github": `{"repo":"yalniz","token":"x"}`,
		"jira":   `{"base_url":"https://x.atlassian.net","api_token":"t","project":"ops-1"}`,
	}
	for typ, raw := range bad {
		p, _ := Get(typ)
		if _, err := p.Normalize(json.RawMessage(raw)); err == nil {
			t.Errorf("%s geçersiz ayarı kabul etti", typ)
		}
	}
	p, _ := Get("jira")
	out, err := p.Normalize(json.RawMessage(`{"base_url":"https://x.atlassian.net/","api_token":"t","project":"ops","labels":"a b, c"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c jiraConfig
	json.Unmarshal(out, &c)
	if c.Project != "OPS" || c.IssueType != "Task" || c.BaseURL != "https://x.atlassian.net" || c.Labels != "a-b, c" {
		t.Errorf("normalize: %+v", c)
	}
	// Hedef değişince maskeli belirteç yeni adrese taşınamaz.
	if !DestinationChanged(map[string]any{"api_url": "https://kotu.example"}, map[string]any{}) {
		t.Error("api_url hedef sayılmalı")
	}
}

func TestJiraIssue(t *testing.T) {
	var mu sync.Mutex
	var calls []string
	open := map[string]bool{}
	var created map[string]any
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		auth = r.Header.Get("Authorization")
		calls = append(calls, r.Method+" "+r.URL.Path)
		b, _ := io.ReadAll(r.Body)
		switch {
		case r.URL.Path == "/rest/api/2/project/OPS":
			io.WriteString(w, `{}`)
		case r.URL.Path == "/rest/api/2/search/jql":
			// Data Center benzeri: yeni uç yok, eskisine düşmeli.
			http.NotFound(w, r)
		case r.URL.Path == "/rest/api/2/search":
			jql := r.URL.Query().Get("jql")
			var keys []string
			for k, v := range open {
				if v && strings.Contains(jql, `labels = "`+issueMarker(downEvent)+`"`) {
					keys = append(keys, fmt.Sprintf(`{"key":%q}`, k))
				}
			}
			fmt.Fprintf(w, `{"issues":[%s]}`, strings.Join(keys, ","))
		case r.Method == "POST" && r.URL.Path == "/rest/api/2/issue":
			json.Unmarshal(b, &created)
			open["OPS-1"] = true
			w.WriteHeader(201)
			io.WriteString(w, `{"key":"OPS-1"}`)
		case strings.HasSuffix(r.URL.Path, "/comment"):
			w.WriteHeader(201)
			io.WriteString(w, `{}`)
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/transitions"):
			io.WriteString(w, `{"transitions":[{"id":"11","to":{"statusCategory":{"key":"indeterminate"}}},{"id":"31","to":{"statusCategory":{"key":"done"}}}]}`)
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/transitions"):
			if !strings.Contains(string(b), `"31"`) {
				http.Error(w, "geçiş", 400)
				return
			}
			open["OPS-1"] = false
			w.WriteHeader(204)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	cfg := map[string]any{"base_url": srv.URL, "email": "a@b.c", "api_token": "tok", "project": "OPS", "issue_type": "Bug"}
	if err := send(t, "jira", cfg, Event{Kind: KindTest}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(auth, "Basic ") {
		t.Errorf("yetki: %q", auth)
	}
	if err := send(t, "jira", cfg, downEvent); err != nil {
		t.Fatal(err)
	}
	rem := downEvent
	rem.Kind = KindReminder
	if err := send(t, "jira", cfg, rem); err != nil {
		t.Fatal(err)
	}
	f := created["fields"].(map[string]any)
	if f["issuetype"].(map[string]any)["name"] != "Bug" || fmt.Sprint(f["labels"]) != "[bekci "+issueMarker(downEvent)+"]" {
		t.Errorf("alanlar: %v", f)
	}
	if err := send(t, "jira", cfg, upEvent); err != nil {
		t.Fatal(err)
	}
	if open["OPS-1"] {
		t.Errorf("düzelince kapanmadı: %v", calls)
	}
	n := 0
	for _, c := range calls {
		if c == "POST /rest/api/2/issue" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("kayıt açma sayısı %d", n)
	}
	// E-posta boşsa Bearer (Data Center PAT).
	delete(cfg, "email")
	if err := send(t, "jira", cfg, Event{Kind: KindTest}); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer tok" {
		t.Errorf("PAT yetkisi: %q", auth)
	}
}

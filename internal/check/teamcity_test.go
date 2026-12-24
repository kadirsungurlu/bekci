package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTeamCityCheck(t *testing.T) {
	status := http.StatusOK
	on := `{"count":2}`
	off := `{"count":1,"agent":[{"id":3,"name":"ajan-3"}]}`
	queue := `{"count":7}`
	guest := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := strings.CutPrefix(r.URL.Path, "/guestAuth"); ok && guest {
			r.URL.Path = p
		} else if r.Header.Get("Authorization") != "Bearer gizli" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		loc := r.URL.Query().Get("locator")
		switch {
		case r.URL.Path == "/app/rest/server":
			w.Write([]byte(`{"version":"2025.03 (build 186049)","versionMajor":2025}`))
		case r.URL.Path == "/app/rest/agents" && strings.Contains(loc, "connected:true"):
			w.Write([]byte(on))
		case r.URL.Path == "/app/rest/agents" && strings.Contains(loc, "connected:false"):
			w.Write([]byte(off))
		case r.URL.Path == "/app/rest/buildQueue":
			w.Write([]byte(queue))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := teamcityChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return teamcityChecker{}.Check(context.Background(), raw)
	}
	u := srv.URL
	if r := run(`{"url":"` + u + `"}`); r.Up || !strings.Contains(r.Message, "misafir erişimi kapalı") {
		t.Fatalf("misafir kapalı: %+v", r)
	}
	guest = true
	if r := run(`{"url":"` + u + `/agents?x=1","check_agents":true,"max_disconnected":1}`); !r.Up || !strings.Contains(r.Message, "bağlı ajan 2") {
		t.Fatalf("misafir: %+v", r)
	}
	guest = false
	if r := run(`{"url":"` + u + `/","token":"gizli"}`); !r.Up || r.Message != "TeamCity sağlıklı (2025.03 (build 186049))" {
		t.Fatalf("sunucu: %+v", r)
	}
	if r := run(`{"url":"` + u + `","token":"gizli","check_agents":true,"max_disconnected":1,"max_queue":10}`); !r.Up || !strings.Contains(r.Message, "bağlı ajan 2, bağlı olmayan 1, kuyrukta 7 derleme") {
		t.Fatalf("ajan+kuyruk: %+v", r)
	}
	if r := run(`{"url":"` + u + `","token":"gizli","check_agents":true,"min_connected":3,"max_queue":5}`); r.Up ||
		!strings.Contains(r.Message, "bağlı olmayan ajan 1 (en çok 0): ajan-3") ||
		!strings.Contains(r.Message, "bağlı ajan 2 (en az 3)") ||
		!strings.Contains(r.Message, "kuyrukta 7 derleme (en çok 5)") {
		t.Fatalf("sınırlar: %+v", r)
	}
	if r := run(`{"url":"` + u + `","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("belirteç: %+v", r)
	}
	status = http.StatusServiceUnavailable
	if r := run(`{"url":"` + u + `","token":"gizli"}`); r.Up || !strings.Contains(r.Message, "HTTP 503") {
		t.Fatalf("503: %+v", r)
	}
	status = http.StatusOK
	if r := run(`{"url":"` + u + `/alt","token":"gizli"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("404: %+v", r)
	}
}

func TestTeamCityRoot(t *testing.T) {
	for in, want := range map[string]string{
		"https://tc.example.com/":                                         "https://tc.example.com",
		"https://tc.example.com/teamcity":                                 "https://tc.example.com/teamcity",
		"https://tc.example.com/teamcity/buildConfiguration/A_B/12?m=1#x": "https://tc.example.com/teamcity",
		"https://tc.example.com/viewType.html?buildTypeId=A_B":            "https://tc.example.com",
		"https://tc.example.com/guestAuth/app/rest/server":                "https://tc.example.com",
		"https://tc.example.com/?a=1":                                     "https://tc.example.com/?a=1",
	} {
		if got := teamcityRoot(in); got != want {
			t.Fatalf("%s: %s, beklenen %s", in, got, want)
		}
	}
}

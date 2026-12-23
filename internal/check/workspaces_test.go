package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

const wsTestID = "ws-0123abcde"
const wsTestDir = "d-0123456789"

func TestWorkSpacesRef(t *testing.T) {
	cases := []struct{ in, id, region string }{
		{"WS-0123ABCDE", wsTestID, ""},
		{wsTestDir, wsTestDir, ""},
		{"arn:aws:workspaces:eu-central-1:123456789012:workspace/" + wsTestID, wsTestID, "eu-central-1"},
		{"arn:aws:workspaces:eu-west-1:123456789012:directory/" + wsTestDir, wsTestDir, "eu-west-1"},
		{"https://eu-west-1.console.aws.amazon.com/workspaces/v2/workspaces/" + wsTestID + "?region=eu-west-1", wsTestID, "eu-west-1"},
	}
	for _, c := range cases {
		id, r, ok := wsRef(c.in)
		if !ok || id != c.id || r != c.region {
			t.Fatalf("%s: %q %q %v", c.in, id, r, ok)
		}
	}
	for _, bad := range []string{"ws-12", "masaustu", "d-12345", "arn:aws:workspaces:eu-central-1:1:workspace/" + wsTestID, "https://example.com/workspaces/" + wsTestID} {
		if _, _, ok := wsRef(bad); ok {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
	if _, err := (workspacesChecker{}).Normalize(json.RawMessage(`{"workspace":"` + wsTestID + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"g"}`)); err == nil {
		t.Fatal("bölgesiz kimlik reddedilmeli")
	}
}

func TestWorkSpacesVerdict(t *testing.T) {
	now := time.Now()
	c := WorkSpacesConfig{Workspace: wsTestID}
	w := func(st, mode string) workspace {
		x := workspace{WorkspaceId: wsTestID, UserName: "ayse", State: st}
		x.WorkspaceProperties.RunningMode = mode
		return x
	}
	cases := []struct {
		st, mode string
		ok       bool
		has      string
	}{
		{"AVAILABLE", "", true, "kullanılabilir"},
		{"STOPPED", "AUTO_STOP", true, "otomatik durdurmada"},
		{"STOPPED", "ALWAYS_ON", false, "durduruldu (STOPPED)"},
		{"UNHEALTHY", "", false, "sorunlu (UNHEALTHY)"},
		{"SUSPENDED", "", false, "sorunlu (SUSPENDED)"},
		{"TERMINATED", "", false, "sorunlu (TERMINATED)"},
		{"REBOOTING", "", true, "bekleniyor"},
		{"GARIP", "", false, "GARIP durumunda"},
	}
	for _, k := range cases {
		ok, msg := wsVerdict(w(k.st, k.mode), c, time.Time{}, now)
		if ok != k.ok || !strings.Contains(msg, k.has) || !strings.Contains(msg, wsTestID+" (ayse)") {
			t.Fatalf("%s/%s: %v %s", k.st, k.mode, ok, msg)
		}
	}
	e := w("ERROR", "")
	e.ErrorCode, e.ErrorMessage = "ResourceLimitExceeded", "Yetersiz kapasite"
	if ok, msg := wsVerdict(e, c, time.Time{}, now); ok || !strings.HasSuffix(msg, "sorunlu (ERROR): Yetersiz kapasite") {
		t.Fatalf("hata iletisi: %v %s", ok, msg)
	}
	c.StoppedOK = true
	if ok, _ := wsVerdict(w("STOPPED", "ALWAYS_ON"), c, time.Time{}, now); !ok {
		t.Fatal("stopped_ok durdurulanı geçirmeli")
	}
	c.TransientMaxMin = 10
	if ok, msg := wsVerdict(w("STARTING", ""), c, now.Add(-15*time.Minute), now); ok || !strings.Contains(msg, "15 dakikadır STARTING") {
		t.Fatalf("geçici sınır: %v %s", ok, msg)
	}
	// dizin toplaması
	v := func(x workspace) (bool, string) { return wsVerdict(x, WorkSpacesConfig{}, time.Time{}, now) }
	if ok, msg := wsDirVerdict(wsTestDir, nil, v); ok || !strings.Contains(msg, "bulunamadı") {
		t.Fatalf("boş dizin: %v %s", ok, msg)
	}
	var list []workspace
	for i := 0; i < 8; i++ {
		x := w("AVAILABLE", "")
		if i > 0 {
			x.State = "UNHEALTHY"
		}
		list = append(list, x)
	}
	if ok, msg := wsDirVerdict(wsTestDir, list[:1], v); !ok || !strings.Contains(msg, "1 masaüstü sağlıklı") {
		t.Fatalf("sağlıklı dizin: %v %s", ok, msg)
	}
	if ok, msg := wsDirVerdict(wsTestDir, list[:2], v); ok || !strings.Contains(msg, "sorunlu (UNHEALTHY)") {
		t.Fatalf("tek sorunlu: %v %s", ok, msg)
	}
	if ok, msg := wsDirVerdict(wsTestDir, list, v); ok || !strings.Contains(msg, "7/8 masaüstü sorunlu") || !strings.HasSuffix(msg, ", …") {
		t.Fatalf("çok sorunlu: %v %s", ok, msg)
	}
}

func TestWorkSpacesCheck(t *testing.T) {
	var bodies []string
	pages := map[string]string{}
	code := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 1024)
		n, _ := r.Body.Read(b)
		got := string(b[:n])
		bodies = append(bodies, got)
		if r.Method != http.MethodPost || r.Header.Get("X-Amz-Target") != "WorkspacesService.DescribeWorkspaces" || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/workspaces/aws4_request") {
			w.WriteHeader(400)
			return
		}
		if code != 0 {
			w.WriteHeader(code)
		}
		key := ""
		if strings.Contains(got, "NextToken") {
			key = "2"
		}
		w.Write([]byte(pages[key]))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	ch := workspacesChecker{}
	run := func(target string) Result {
		bodies = nil
		cfg := `{"workspace":"` + target + `","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize: %v", err)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	pages[""] = `{"Workspaces":[{"WorkspaceId":"` + wsTestID + `","UserName":"ayse","State":"AVAILABLE"}]}`
	r := run(wsTestID)
	if !r.Up || r.Message != "WorkSpaces: "+wsTestID+" (ayse) masaüstü kullanılabilir" || len(bodies) != 1 || bodies[0] != `{"WorkspaceIds":["`+wsTestID+`"]}` {
		t.Fatalf("kullanılabilir: %+v %v", r, bodies)
	}
	if en(r) != "WorkSpaces: desktop "+wsTestID+" (ayse) is available" {
		t.Fatalf("en: %s", en(r))
	}
	if ch.Target(json.RawMessage(`{"workspace":"`+wsTestID+`","region":"eu-central-1"}`)) != "WorkSpaces "+wsTestID+" (eu-central-1)" {
		t.Fatal("hedef")
	}
	pages[""] = `{"Workspaces":[]}`
	if r = run(wsTestID); r.Up || en(r) != "WorkSpaces: "+wsTestID+" was not found in region eu-central-1" {
		t.Fatalf("bulunamadı: %+v %s", r, en(r))
	}
	// dizin: iki sayfa
	pages[""] = `{"Workspaces":[{"WorkspaceId":"ws-aaaaaaaa1","State":"AVAILABLE"}],"NextToken":"t2"}`
	pages["2"] = `{"Workspaces":[{"WorkspaceId":"ws-aaaaaaaa2","State":"STOPPED","WorkspaceProperties":{"RunningMode":"AUTO_STOP"}}]}`
	if r = run(wsTestDir); !r.Up || len(bodies) != 2 || !strings.Contains(bodies[0], `"DirectoryId":"`+wsTestDir+`"`) || en(r) != "WorkSpaces: all 2 desktops in directory "+wsTestDir+" are healthy" {
		t.Fatalf("dizin: %+v %v %s", r, bodies, en(r))
	}
	pages["2"] = `{"Workspaces":[{"WorkspaceId":"ws-aaaaaaaa2","State":"IMPAIRED"},{"WorkspaceId":"ws-aaaaaaaa3","State":"ERROR"}]}`
	if r = run(wsTestDir); r.Up || en(r) != "WorkSpaces: 2/3 desktops in directory "+wsTestDir+" have problems: ws-aaaaaaaa2 IMPAIRED, ws-aaaaaaaa3 ERROR" {
		t.Fatalf("dizin sorunlu: %+v %s", r, en(r))
	}
	code, pages[""] = 400, `{"__type":"AccessDeniedException"}`
	if r = run(wsTestID); r.Up || !strings.Contains(r.Message, "workspaces:DescribeWorkspaces") {
		t.Fatalf("erişim: %+v", r)
	}
	code, pages[""] = 0, `<html></html>`
	if r = run(wsTestID); r.Up || !strings.Contains(r.Message, "gibi görünmüyor") {
		t.Fatalf("html: %+v", r)
	}
}

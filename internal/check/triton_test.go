package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTritonNormalize(t *testing.T) {
	c := tritonChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x","model":"a/b"}`, `{"url":"http://x","version":"1"}`, `{"url":"http://x","model":"m","version":"v1"}`, `{"url":"http://x","token":"a\nb"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:8000/ ","model":" resnet ","version":" 2 "}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:8000"`) || !strings.Contains(string(out), `"model":"resnet"`) || !strings.Contains(string(out), `"version":"2"`) {
		t.Fatalf("%s %v", out, err)
	}
	for _, in := range []string{"http://x:8000/v2", "http://x:8000/v2/health/ready", "http://x:8000/v2/models/resnet/ready?a=1"} {
		out, err := c.Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		if err != nil || !strings.Contains(string(out), `"url":"http://x:8000"`) {
			t.Errorf("%s: %s %v", in, out, err)
		}
	}
}

func TestTritonCheck(t *testing.T) {
	ready := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" && r.Header.Get("Authorization") != "Bearer gizli" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/v2/health/ready":
			w.WriteHeader(ready)
		case "/v2":
			w.Write([]byte(`{"name":"triton","version":"2.52.0","extensions":[]}`))
		case "/v2/models/resnet/ready", "/v2/models/resnet/versions/1/ready":
			w.WriteHeader(200)
		case "/v2/models/resnet/versions/2/ready", "/v2/models/bert/ready":
			w.WriteHeader(400)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := tritonChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return tritonChecker{}.Check(context.Background(), raw)
	}
	u := srv.URL
	if r := run(`{"url":"` + u + `"}`); !r.Up || !strings.Contains(r.Message, "2.52.0") {
		t.Fatalf("up olmalı: %+v", r)
	}
	if r := run(`{"url":"` + u + `","model":"resnet","token":"gizli"}`); !r.Up {
		t.Fatalf("model hazır: %+v", r)
	}
	if r := run(`{"url":"` + u + `","model":"resnet","version":"1"}`); !r.Up {
		t.Fatalf("sürüm hazır: %+v", r)
	}
	if r := run(`{"url":"` + u + `","model":"resnet","version":"2"}`); r.Up || !strings.Contains(r.Message, "resnet v2") {
		t.Fatalf("sürüm hazır değil: %+v", r)
	}
	if r := run(`{"url":"` + u + `","model":"bert"}`); r.Up || !strings.Contains(r.Message, "bert") {
		t.Fatalf("model hazır değil: %+v", r)
	}
	if r := run(`{"url":"` + u + `","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "401") {
		t.Fatalf("kimlik: %+v", r)
	}
	ready = http.StatusBadRequest
	if r := run(`{"url":"` + u + `"}`); r.Up || !strings.Contains(r.Message, "hazır değil") {
		t.Fatalf("400: %+v", r)
	}
}

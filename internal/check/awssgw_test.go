package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestAWSSGWNormalize(t *testing.T) {
	ch := awsSGWChecker{}
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli"`
	n, err := ch.Normalize(json.RawMessage(`{"gateways":"https://eu-west-1.console.aws.amazon.com/storagegateway/home?region=eu-west-1#/gateways/sgw-12a3456b\narn:aws:storagegateway:eu-west-1:123456789012:gateway/sgw-aabbccdd, SGW-12A3456B",` + base + `}`))
	if err != nil {
		t.Fatal(err)
	}
	var c AWSSGWConfig
	json.Unmarshal(n, &c)
	if c.Region != "eu-west-1" || c.Gateways != "sgw-12A3456B\narn:aws:storagegateway:eu-west-1:123456789012:gateway/sgw-AABBCCDD" {
		t.Fatalf("%+v", c)
	}
	if got := ch.Target(n); got != "Storage Gateway sgw-12A3456B +1 (eu-west-1)" {
		t.Fatal(got)
	}
	for _, bad := range []string{
		`{"gateways":"",` + base + `,"region":"eu-west-1"}`,
		`{"gateways":"ag",` + base + `,"region":"eu-west-1"}`,
		`{"gateways":"arn:aws:s3:::x",` + base + `,"region":"eu-west-1"}`,
		`{"gateways":"sgw-12A3456B",` + base + `}`,
		`{"gateways":"sgw-12A3456B",` + base + `,"region":"eu-west-1","end_days":-1}`,
		`{"gateways":"sgw-12A3456B",` + base + `,"region":"eu-west-1","api_url":"https://h/yol"}`,
		`{"gateways":"https://console.aws.amazon.com/storagegateway/home#/gateways/",` + base + `,"region":"eu-west-1"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçmemeliydi: %s", bad)
		}
	}
}

func TestAWSSGWVerdict(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	c := AWSSGWConfig{}
	ok := sgwGateway{ref: "sgw-1", Name: "dosya", State: "RUNNING", Type: "FILE_S3"}
	if up, m := sgwVerdict([]sgwGateway{ok}, c, now); !up || m != "Storage Gateway: dosya çalışıyor (FILE_S3)" {
		t.Fatal(up, m)
	}
	upd := ok
	upd.NextUpdate = "2026-12-30"
	if up, m := sgwVerdict([]sgwGateway{upd}, c, now); !up || m != "Storage Gateway: dosya çalışıyor (FILE_S3); yazılım güncellemesi var (2026-12-30)" {
		t.Fatal(up, m)
	}
	shut := sgwGateway{ref: "sgw-2", State: "SHUTDOWN"}
	if up, m := sgwVerdict([]sgwGateway{shut}, c, now); up || m != "Storage Gateway: 1/1 ağ geçidi sorunlu: sgw-2: kapalı (SHUTDOWN)" {
		t.Fatal(up, m)
	}
	if up, m := sgwVerdict([]sgwGateway{ok, shut}, AWSSGWConfig{ShutdownOK: true}, now); !up || m != "Storage Gateway: 1 ağ geçidi çalışıyor, 1 kapalı" {
		t.Fatal(up, m)
	}
	off := sgwGateway{ref: "sgw-3", errCode: "GatewayNotConnected"}
	if up, m := sgwVerdict([]sgwGateway{ok, off, {ref: "sgw-4", missing: true}}, c, now); up || m != "Storage Gateway: 2/3 ağ geçidi sorunlu: sgw-3: AWS'ye bağlı değil (çevrimdışı); sgw-4: bulunamadı" {
		t.Fatal(up, m)
	}
	end := ok
	end.UpdatesEnd = sgwDate{T: now.Add(10 * 24 * time.Hour)}
	if up, _ := sgwVerdict([]sgwGateway{end}, c, now); !up {
		t.Fatal("end_days kapalıyken düşmemeli")
	}
	if up, m := sgwVerdict([]sgwGateway{end}, AWSSGWConfig{EndDays: 30}, now); up || !strings.Contains(m, "dosya: yazılım güncellemeleri 10 gün sonra bitiyor (2027-01-02)") {
		t.Fatal(up, m)
	}
	dep := ok
	dep.Deprecation = sgwDate{T: now.Add(-24 * time.Hour)}
	if up, m := sgwVerdict([]sgwGateway{dep}, AWSSGWConfig{EndDays: 30}, now); up || !strings.Contains(m, "dosya: kullanımdan kalktı (2026-12-22)") {
		t.Fatal(up, m)
	}
	if up, m := sgwVerdict([]sgwGateway{ok, ok}, c, now); !up || m != "Storage Gateway: 2 ağ geçidinin tümü çalışıyor" {
		t.Fatal(up, m)
	}
	var d sgwDate
	json.Unmarshal([]byte(`"2027-06-30"`), &d)
	if d.T.Format("2006-01-02") != "2027-06-30" {
		t.Fatal(d.T)
	}
}

func TestAWSSGWCheck(t *testing.T) {
	code, errBody := 0, ""
	var ops []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		op := strings.TrimPrefix(r.Header.Get("X-Amz-Target"), "StorageGateway_20130630.")
		if r.Header.Get("Content-Type") != "application/x-amz-json-1.1" || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/storagegateway/aws4_request") {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"UnrecognizedClientException"}`))
			return
		}
		ops = append(ops, op)
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(errBody))
			return
		}
		switch op {
		case "ListGateways":
			var in struct{ Marker string }
			json.Unmarshal(b, &in)
			if in.Marker == "" {
				w.Write([]byte(`{"Gateways":[{"GatewayARN":"arn:aws:storagegateway:eu-central-1:123456789012:gateway/sgw-AAAA1111","GatewayId":"sgw-AAAA1111"}],"Marker":"m2"}`))
				return
			}
			w.Write([]byte(`{"Gateways":[{"GatewayARN":"arn:aws:storagegateway:eu-central-1:123456789012:gateway/sgw-BBBB2222","GatewayId":"sgw-BBBB2222"}]}`))
		case "DescribeGatewayInformation":
			var in struct{ GatewayARN string }
			json.Unmarshal(b, &in)
			switch {
			case strings.HasSuffix(in.GatewayARN, "sgw-BBBB2222"):
				w.WriteHeader(400)
				w.Write([]byte(`{"__type":"InvalidGatewayRequestException","message":"The specified gateway is not connected.","error":{"errorCode":"GatewayNotConnected"}}`))
			case strings.HasSuffix(in.GatewayARN, "sgw-CCCC3333"):
				w.WriteHeader(400)
				w.Write([]byte(`{"__type":"InvalidGatewayRequestException","message":"The specified gateway was not found.","error":{"errorCode":"GatewayNotFound"}}`))
			default:
				w.Write([]byte(`{"GatewayARN":"` + in.GatewayARN + `","GatewayName":"yedek","GatewayState":"RUNNING","GatewayType":"FILE_S3","SoftwareUpdatesEndDate":"2030-01-01"}`))
			}
		}
	}))
	defer srv.Close()
	ch := awsSGWChecker{}
	run := func(gws string) Result {
		ops = nil
		n, err := ch.Normalize(json.RawMessage(`{"gateways":"` + gws + `","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		return ch.Check(context.Background(), n)
	}
	if r := run("arn:aws:storagegateway:eu-central-1:123456789012:gateway/sgw-AAAA1111"); !r.Up || r.Message != "Storage Gateway: yedek çalışıyor (FILE_S3)" || len(ops) != 1 {
		t.Fatal(r, ops)
	}
	if r := run(`sgw-aaaa1111\nsgw-bbbb2222\nsgw-dddd4444\narn:aws:storagegateway:eu-central-1:123456789012:gateway/sgw-CCCC3333`); r.Up || r.Message != "Storage Gateway: 3/4 ağ geçidi sorunlu: sgw-BBBB2222: AWS'ye bağlı değil (çevrimdışı); sgw-DDDD4444: bulunamadı; sgw-CCCC3333: bulunamadı" || strings.Join(ops, ",") != "ListGateways,ListGateways,DescribeGatewayInformation,DescribeGatewayInformation,DescribeGatewayInformation" {
		t.Fatal(r, ops)
	} else if en := i18n.Message("en", r.Message); en != "Storage Gateway: 3/4 gateways have problems: sgw-BBBB2222: not connected to AWS (offline); sgw-DDDD4444: not found; sgw-CCCC3333: not found" {
		t.Fatal(en)
	}
	code, errBody = 400, `{"__type":"AccessDeniedException"}`
	if r := run("sgw-AAAA1111"); r.Up || !strings.Contains(r.Message, "storagegateway:DescribeGatewayInformation") {
		t.Fatal(r)
	}
	code, errBody = 500, `<html>`
	if r := run("arn:aws:storagegateway:eu-central-1:123456789012:gateway/sgw-AAAA1111"); r.Up || r.Message != "Yanıt Storage Gateway API'si gibi görünmüyor (HTTP 500)" {
		t.Fatal(r)
	}
}

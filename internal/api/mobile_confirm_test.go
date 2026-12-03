package api

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func newConfirmKey(t *testing.T) (*ecdsa.PrivateKey, string) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return k, base64.StdEncoding.EncodeToString(der)
}

// signConfirm X-Bekci-Onay başlığı üretir (uygulamanın yaptığı gibi).
func signConfirm(t *testing.T, k *ecdsa.PrivateKey, method, uri string, unix int64, body []byte) string {
	t.Helper()
	h := sha256.Sum256(confirmMessage(method, uri, unix, body))
	sig, err := ecdsa.SignASN1(rand.Reader, k, h[:])
	if err != nil {
		t.Fatal(err)
	}
	return "v1." + strconv.FormatInt(unix, 10) + "." + base64.StdEncoding.EncodeToString(sig)
}

// confirmReq imzalı (onay != "") ya da imzasız mobil istek; gövde birebir imzalanan bayt.
func (e *env) confirmReq(method, path, tok, onay string, body []byte) (int, string) {
	e.t.Helper()
	hdr := bearer(tok)
	if onay != "" {
		hdr[confirmHeader] = onay
	}
	var b any
	if body != nil {
		b = json.RawMessage(body)
	}
	st, _, data := e.rawReq(method, path, hdr, b)
	var out struct {
		Code   string `json:"code"`
		Reason string `json:"reason"`
	}
	json.Unmarshal(data, &out)
	if st == 428 && out.Code != "confirm_required" {
		e.t.Fatalf("428 kodu: %s", data)
	}
	return st, out.Reason
}

// rawReqBody imzalı mobil istek; durum ve gövde.
func (e *env) rawReqBody(method, path, tok, onay string, body []byte) (int, []byte) {
	e.t.Helper()
	hdr := bearer(tok)
	hdr[confirmHeader] = onay
	st, _, data := e.rawReq(method, path, hdr, json.RawMessage(body))
	return st, data
}

func TestDangerousMobileTable(t *testing.T) {
	yes := [][3]string{
		{"DELETE", "/api/monitors/3", ""}, {"POST", "/api/monitors/bulk", `{"action":"delete","ids":[1]}`},
		{"POST", "/api/monitors/bulk", `bozuk`}, {"DELETE", "/api/maintenance/2", ""}, {"DELETE", "/api/incidents/4", ""},
		{"DELETE", "/api/announcements/5", ""}, {"DELETE", "/api/tags/1", ""}, {"PUT", "/api/users/3", "{}"},
		{"POST", "/api/users/3/2fa/reset", ""}, {"POST", "/api/probes/update-all", ""}, {"PUT", "/api/servers/7/checks/raid", "{}"},
		{"POST", "/api/mobile/devices/current/manage", `{"on":true,"password":"x"}`}, {"DELETE", "/api/mobile/devices/9", ""},
	}
	no := [][3]string{
		{"POST", "/api/monitors/bulk", `{"action":"pause","ids":[1]}`}, {"PUT", "/api/monitors/3", "{}"},
		{"POST", "/api/mobile/devices/current/manage", `{"on":false}`}, {"DELETE", "/api/mobile/devices/5", ""},
		{"POST", "/api/incidents/4/ack", ""}, {"DELETE", "/api/incidents/4/ack", ""}, {"POST", "/api/maintenance/2/end", ""},
		{"GET", "/api/monitors/3", ""}, {"POST", "/api/tags", "{}"}, {"DELETE", "/api/users/3", ""},
	}
	for _, c := range yes {
		if d, _ := dangerousMobile(c[0], c[1], []byte(c[2]), 5); !d {
			t.Errorf("%s %s %s tehlikeli olmalı", c[0], c[1], c[2])
		}
	}
	for _, c := range no {
		if d, _ := dangerousMobile(c[0], c[1], []byte(c[2]), 5); d {
			t.Errorf("%s %s %s tehlikeli olmamalı", c[0], c[1], c[2])
		}
	}
}

func TestMobileConfirmSignature(t *testing.T) {
	f := newFeatureEnv(t)
	admin := f.env
	priv, pub := newConfirmKey(t)
	st, lr, data := admin.mobileLogin(f, map[string]any{"username": "kadir", "password": "cok-gizli-sifre", "access": "manage",
		"device_name": "imzali", "confirm_key": pub})
	if st != 200 {
		t.Fatalf("giriş: %d %s", st, data)
	}
	tok := lr.Token
	tag := func(name string) int64 {
		var tg struct {
			ID int64 `json:"id"`
		}
		admin.mustDo("POST", "/api/tags", map[string]any{"name": name, "color": "#2563eb"}, &tg, 201)
		return tg.ID
	}
	now := f.s.now().Unix()
	t1 := tag("bir")
	p1 := fmt.Sprintf("/api/tags/%d", t1)

	// imzasız 428
	if code, reason := admin.confirmReq("DELETE", p1, tok, "", nil); code != 428 || reason != "missing" {
		t.Fatalf("imzasız: %d %s", code, reason)
	}
	// yanlış anahtar
	other, _ := newConfirmKey(t)
	if code, reason := admin.confirmReq("DELETE", p1, tok, signConfirm(t, other, "DELETE", p1, now, nil), nil); code != 428 || reason != "invalid" {
		t.Fatalf("yanlış anahtar: %d %s", code, reason)
	}
	// başka yola ait imza
	t2 := tag("iki")
	p2 := fmt.Sprintf("/api/tags/%d", t2)
	if code, _ := admin.confirmReq("DELETE", p1, tok, signConfirm(t, priv, "DELETE", p2, now, nil), nil); code != 428 {
		t.Fatalf("başka yol: %d", code)
	}
	// süresi geçmiş / ilerideki zaman
	for _, ts := range []int64{now - 120, now + 120} {
		if code, reason := admin.confirmReq("DELETE", p1, tok, signConfirm(t, priv, "DELETE", p1, ts, nil), nil); code != 428 || reason != "expired" {
			t.Fatalf("süre %d: %d %s", ts-now, code, reason)
		}
	}
	// bozuk başlık
	if code, reason := admin.confirmReq("DELETE", p1, tok, "v2.1.abc", nil); code != 428 || reason != "invalid" {
		t.Fatalf("bozuk: %d %s", code, reason)
	}
	// geçerli imza kabul
	onay := signConfirm(t, priv, "DELETE", p1, now, nil)
	if code, _ := admin.confirmReq("DELETE", p1, tok, onay, nil); code != 200 && code != 204 {
		t.Fatalf("geçerli: %d", code)
	}
	// aynı imza ikinci kez (yol aynı)
	if code, reason := admin.confirmReq("DELETE", p1, tok, onay, nil); code != 428 || reason != "replay" {
		t.Fatalf("tekrar: %d %s", code, reason)
	}
	// işlem kaydında Face ID notu
	var audit []store.AuditEntry
	admin.mustDo("GET", "/api/audit?action=tag.delete", nil, &audit, 200)
	found := false
	for _, a := range audit {
		found = found || strings.Contains(a.Detail, "Face ID")
	}
	if !found {
		t.Errorf("işlem kaydında onay notu yok: %+v", audit)
	}

	// gövdeli uç: toplu silme; başka gövdeye ait imza reddedilir
	var mon struct {
		ID int64 `json:"id"`
	}
	admin.mustDo("POST", "/api/monitors", map[string]any{"name": "m", "type": "push", "interval": 5000, "config": map[string]any{}}, &mon, 201)
	body := []byte(fmt.Sprintf(`{"action":"delete","ids":[%d]}`, mon.ID))
	wrong := []byte(fmt.Sprintf(`{"action":"delete","ids":[%d]}`, mon.ID+1))
	if code, _ := admin.confirmReq("POST", "/api/monitors/bulk", tok, signConfirm(t, priv, "POST", "/api/monitors/bulk", now, wrong), body); code != 428 {
		t.Fatalf("başka gövde: %d", code)
	}
	if code, _ := admin.confirmReq("POST", "/api/monitors/bulk", tok, signConfirm(t, priv, "POST", "/api/monitors/bulk", now, body), body); code != 200 {
		t.Fatalf("toplu silme: %d", code)
	}
	// tehlikeli olmayan uç imzasız geçer (toplu duraklatma, onay)
	if code, _ := admin.confirmReq("POST", "/api/monitors/bulk", tok, "", []byte(`{"action":"pause","ids":[]}`)); code == 428 {
		t.Fatal("duraklatma imza istememeli")
	}
	// web oturumu imzasız silebilir
	admin.mustDo("DELETE", p2, nil, nil, 200)

	// saat ilerler: süresi geçmiş
	f.clk.advance(2 * time.Minute)
	t3 := tag("uc")
	p3 := fmt.Sprintf("/api/tags/%d", t3)
	if code, reason := admin.confirmReq("DELETE", p3, tok, signConfirm(t, priv, "DELETE", p3, now, nil), nil); code != 428 || reason != "expired" {
		t.Fatalf("saat ilerledi: %d %s", code, reason)
	}
}

func TestMobileConfirmKeyRegistration(t *testing.T) {
	f := newFeatureEnv(t)
	admin := f.env
	st, lr, data := admin.mobileLogin(f, map[string]any{"username": "kadir", "password": "cok-gizli-sifre", "access": "manage", "device_name": "anahtarsiz"})
	if st != 200 {
		t.Fatalf("giriş: %d %s", st, data)
	}
	tok := lr.Token
	// geçersiz anahtarla giriş reddedilir
	if st, _, _ := admin.mobileLogin(f, map[string]any{"username": "kadir", "password": "cok-gizli-sifre", "confirm_key": "MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE"}); st != 400 {
		t.Fatalf("kırpık anahtar: %d", st)
	}
	f.resetLimiter()
	var tg struct {
		ID int64 `json:"id"`
	}
	admin.mustDo("POST", "/api/tags", map[string]any{"name": "a", "color": "#2563eb"}, &tg, 201)
	p := fmt.Sprintf("/api/tags/%d", tg.ID)
	// anahtarsız cihaz: yönetim düzeyi tehlikeli uç 428 no_key
	if code, reason := admin.confirmReq("DELETE", p, tok, "", nil); code != 428 || reason != "no_key" {
		t.Fatalf("anahtarsız: %d %s", code, reason)
	}
	priv, pub := newConfirmKey(t)
	// parolasız ve yanlış anahtar 400
	if code, _ := admin.mobile("POST", "/api/mobile/devices/current/key", tok, map[string]any{"key": pub}); code == 200 {
		t.Fatal("parolasız kayıt")
	}
	f.resetLimiter()
	if code, _ := admin.mobile("POST", "/api/mobile/devices/current/key", tok, map[string]any{"key": "abc", "password": "cok-gizli-sifre"}); code != 400 {
		t.Fatalf("bozuk anahtar: %d", code)
	}
	// web oturumuyla kullanılamaz
	admin.mustDo("POST", "/api/mobile/devices/current/key", map[string]any{"key": pub, "password": "cok-gizli-sifre"}, nil, 400)
	if code, body := admin.mobile("POST", "/api/mobile/devices/current/key", tok, map[string]any{"key": pub, "password": "cok-gizli-sifre"}); code != 200 {
		t.Fatalf("kayıt: %d %s", code, body)
	}
	now := f.s.now().Unix()
	if code, _ := admin.confirmReq("DELETE", p, tok, signConfirm(t, priv, "DELETE", p, now, nil), nil); code != 200 {
		t.Fatalf("kayıttan sonra: %d", code)
	}
	var audit []store.AuditEntry
	admin.mustDo("GET", "/api/audit?action=mobile_device.key", nil, &audit, 200)
	if len(audit) != 1 {
		t.Fatalf("işlem kaydı: %+v", audit)
	}
	var info struct {
		Features map[string]bool `json:"features"`
	}
	_, _, ib := admin.rawReq("GET", "/api/mobile/info", nil, nil)
	json.Unmarshal(ib, &info)
	if !info.Features["confirm_sig"] {
		t.Fatal("info confirm_sig yok")
	}
}

// TestConfirmMessageVector sabit test vektörü: iOS birim testi
// (mobil/ios/Tests/BekciTests.swift testConfirmMessageVector) aynı metni ve
// özetleri bekler. Biri değişirse ikisi birlikte değişmeli.
func TestConfirmMessageVector(t *testing.T) {
	cases := []struct{ method, uri, body, msg, digest string }{
		{"POST", "/api/mobile/devices/current/manage", `{"on":true,"password":"parola"}`,
			"bekci-onay-v1\nPOST\n/api/mobile/devices/current/manage\n1764806400\n04c04e3058364c78c798602f5f088a5adf65ee5a64714824c2d1c3f0536b6dae",
			"cf8741f258b62012dd856a4db789b296517ca45e3c5d32c50390697ea3f57841"},
		{"DELETE", "/api/mobile/devices/7", "",
			"bekci-onay-v1\nDELETE\n/api/mobile/devices/7\n1764806400\ne3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
			"7d8d04a9e1dba8aa46c34fd3fb42c868beb36d9251835b17a468aa488a975408"},
	}
	for _, c := range cases {
		m := confirmMessage(c.method, c.uri, 1764806400, []byte(c.body))
		if string(m) != c.msg {
			t.Fatalf("metin:\n%q\nbeklenen\n%q", m, c.msg)
		}
		if h := sha256.Sum256(m); hex.EncodeToString(h[:]) != c.digest {
			t.Fatalf("özet %x", h)
		}
	}
}

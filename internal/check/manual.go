package check

import (
	"context"
	"encoding/json"
)

// TypeManual elle izleyici (ÜRÜN-101): uygulama denetim yapmaz; durum
// POST /api/monitors/{id}/manual ile (arayüz düğmeleri ya da betik)
// "çalışıyor" / "çalışmıyor" olarak belirlenir. Ajan işi yoktur.
const TypeManual = "manual"

// ManualMsgMax elle verilen açıklamanın en uzun hali (karakter).
const ManualMsgMax = 500

type manualChecker struct{}

func init() { Register(TypeManual, manualChecker{}) }

func (manualChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c struct{}
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	return json.RawMessage(`{}`), nil
}

// Check çağrılmaz (motor zamanlayıcısı boşta); güvenlik için bekleme döner.
func (manualChecker) Check(context.Context, json.RawMessage) Result {
	return Result{Pending: true, PingMs: -1, Message: "Durum elle belirlenir"}
}

func (manualChecker) Target(json.RawMessage) string { return "Elle" }

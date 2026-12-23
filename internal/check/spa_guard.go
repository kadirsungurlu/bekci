package check

import (
	"bytes"
	"fmt"
)

// htmlPage, sağlık ucundan dönen gövdenin bir HTML/XML sayfası olup olmadığını
// söyler. Sağlık uçları boş, düz metin ya da JSON döner; her yola 200 ile web
// sayfası dönen bir sunucu (yanlış adres, ters vekil arkasındaki başka uygulama)
// "çalışıyor" sayılmasın diye kullanılır.
func htmlPage(b []byte) bool {
	b = bytes.TrimSpace(b)
	return len(b) > 0 && b[0] == '<'
}

// htmlPageMsg, htmlPage durumunda gösterilecek ortak iletidir.
func htmlPageMsg(product string) string {
	return fmt.Sprintf("Yanıt %s sağlık ucu gibi görünmüyor (HTML sayfa döndü): adresi denetleyin", product)
}

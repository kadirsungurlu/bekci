package check

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// SAĞLAM-2: kayıtlı her türe sahte sunucudan anlamsız yanıtlar verilir; hiçbiri
// "çalışıyor" dememeli. Yeni tür kayda girince kendiliğinden kapsanır.
var anlamsizGovdeler = []struct{ ad, ctype, body string }{
	{"bos-nesne", "application/json", `{}`},
	{"bos-dizi", "application/json", `[]`},
	{"bos-govde", "application/json", ``},
	{"html-giris", "text/html; charset=utf-8", `<!doctype html><html><head><title>Giriş</title></head><body><form action="/login"><input name="password" type="password"></form></body></html>`},
	{"hata-nesnesi", "application/json", `{"error":"x"}`},
}

func turDenemeAyari(u, host, port string) map[string]any {
	return map[string]any{
		"url": u, "api_url": u, "endpoint": u, "base_url": u, "server": u,
		"host": host, "hostname": host, "port": port, "address": host + ":" + port,
		"token": "x", "api_key": "x", "api_token": "x", "key": "x", "secret": "x",
		"username": "x", "user": "x", "password": "x",
		"access_key": "AKIAIOSFODNN7EXAMPLE", "secret_key": "gizli", "region": "eu-west-1",
	}
}

func TestTumTurlerAnlamsizYanit(t *testing.T) {
	var mu sync.Mutex
	cur := anlamsizGovdeler[0]
	// Her türe ayrı sahte sunucu: hangi türün gerçekten sahte sunucuya
	// ulaştığı (isabet) ayrı sayılır; ulaşmayan tür raporda görünür.
	isabet := map[string]int{}
	sunucular := map[string]*httptest.Server{}
	for _, ty := range Types() {
		ty := ty
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			b := cur
			isabet[ty]++
			mu.Unlock()
			w.Header().Set("Content-Type", b.ctype)
			w.Write([]byte(b.body))
		}))
		defer srv.Close()
		sunucular[ty] = srv
	}
	// Taban adresi paket değişkeninde olan türler sahte sunucuya yönlenir.
	for ty, v := range turTabanAdres {
		eski := *v.p
		*v.p = sunucular[ty].URL + v.ek
		defer func() { *v.p = eski }()
	}
	defer turTabanIslevAyarla(sunucular)()
	var normHata []string
	var wg sync.WaitGroup
	sonuc := map[string][]string{}
	sonMesaj := map[string]string{}
	for _, b := range anlamsizGovdeler {
		mu.Lock()
		cur = b
		mu.Unlock()
		for _, ty := range Types() {
			if _, ok := tumTurIstisna[ty]; ok {
				continue
			}
			srv := sunucular[ty]
			host, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
			c, _ := Get(ty)
			n, err := turNormalize(c, turAyar(ty, srv.URL, host, port))
			if err != nil {
				if b.ad == "bos-nesne" {
					normHata = append(normHata, ty+": "+err.Error())
					if !tumTurKapsamDisi[ty] {
						t.Errorf("%s ortak ayarla kurulamadı, test kapsamı dışında kaldı (tumTurKapsamDisi ya da turDenemeAyari): %v", ty, err)
					}
				}
				continue
			}
			if b.ad == "bos-nesne" && tumTurKapsamDisi[ty] {
				t.Errorf("%s artık ortak ayarla kuruluyor: tumTurKapsamDisi listesinden çıkarın", ty)
			}
			// Türler aynı gövdeyle paralel denenir: ağ dışı (TCP, UDP)
			// türlerin zaman aşımları toplanıp testi uzatmasın.
			wg.Add(1)
			go func(ty string, c Checker, n json.RawMessage) {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				r := c.Check(ctx, n)
				cancel()
				mu.Lock()
				sonMesaj[ty] = r.Message
				mu.Unlock()
				if r.Up {
					mu.Lock()
					sonuc[ty] = append(sonuc[ty], b.ad+" -> "+r.Message)
					mu.Unlock()
				}
			}(ty, c, n)
		}
		wg.Wait()
	}
	turler := make([]string, 0, len(sonuc))
	for k := range sonuc {
		turler = append(turler, k)
	}
	sort.Strings(turler)
	if os.Getenv("BEKCI_TUR_RAPOR") != "" {
		f, _ := os.Create(os.Getenv("BEKCI_TUR_RAPOR"))
		for _, k := range turler {
			f.WriteString("UP " + k + " | " + strings.Join(sonuc[k], " ; ") + "\n")
		}
		for _, s := range normHata {
			f.WriteString("NORM " + s + "\n")
		}
		for _, ty := range Types() {
			if _, ok := tumTurIstisna[ty]; !ok && isabet[ty] == 0 {
				f.WriteString("ISABETSIZ " + ty + " | " + sonMesaj[ty] + "\n")
			}
		}
		f.Close()
	}
	for _, k := range turler {
		t.Errorf("%s anlamsız yanıtı çalışıyor saydı: %s", k, strings.Join(sonuc[k], " ; "))
	}
}

// turTabanAdres: taban adresi paket değişkeninde olan türler (ek: yol).
var turTabanAdres = map[string]struct {
	p  *string
	ek string
}{
	"cfpages_deploy":    {&cfPagesAPI, ""},
	"ct":                {&ctBaseURL, "/"},
	"doapp_deploy":      {&doAPI, ""},
	"flyio_machines":    {&flyioAPI, ""},
	"heroku_release":    {&herokuAPI, ""},
	"koyeb_deploy":      {&koyebAPI, ""},
	"netlify_deploy":    {&netlifyAPI, ""},
	"northflank_build":  {&northflankAPI, ""},
	"railway_deploy":    {&railwayAPI, "/graphql/v2"},
	"render_deploy":     {&renderAPI, ""},
	"snds":              {&sndsBaseURL, "/snds/"},
	"vercel_deployment": {&vercelAPI, ""},
}

// turTabanIslev: taban adresi bölgeye/sağlayıcıya göre işlevle kurulan türler.
func turTabanIslevAyarla(sunucular map[string]*httptest.Server) func() {
	sa, sp := scalingoAuthURL, scalingoAPIURL
	ua, up := upsunAuthURL, upsunAPIURL
	s, u := sunucular["scalingo_deploy"].URL, sunucular["upsun_activity"].URL
	scalingoAuthURL = s
	scalingoAPIURL = func(string) string { return s }
	upsunAuthURL = func(string) string { return u }
	upsunAPIURL = func(string) string { return u }
	return func() { scalingoAuthURL, scalingoAPIURL, upsunAuthURL, upsunAPIURL = sa, sp, ua, up }
}

// turNormalize bilinmeyen alanları ayıklayarak ayarı türe uydurur.
func turNormalize(c Checker, cfg map[string]any) (json.RawMessage, error) {
	for {
		raw, _ := json.Marshal(cfg)
		n, err := c.Normalize(raw)
		if err == nil {
			return n, nil
		}
		msg := err.Error()
		// Sayı bekleyen alan (ör. port): metni sayıya çevirip yeniden dene.
		if j := strings.Index(msg, "Go struct field "); j >= 0 && strings.HasSuffix(msg, "of type int") {
			f := msg[j+len("Go struct field "):]
			f = f[strings.IndexByte(f, '.')+1:]
			f = f[:strings.IndexByte(f, ' ')]
			if v, ok := cfg[f].(string); ok {
				if n, e := strconv.Atoi(v); e == nil {
					cfg[f] = n
					continue
				}
			}
			return nil, err
		}
		i := strings.Index(msg, `unknown field "`)
		if i < 0 {
			return nil, err
		}
		f := msg[i+len(`unknown field "`):]
		f = f[:strings.IndexByte(f, '"')]
		if _, ok := cfg[f]; !ok {
			return nil, err
		}
		delete(cfg, f)
	}
}

// Gövdeye bakması gerekmeyen türler (bağlantı ya da durum kodu yeterli).
// Yalnız durum koduna bakan sağlık uçlarının HTML sayfa koruması
// TestHealthHTMLPageIsDown'da ayrıca denenir.
var tumTurIstisna = map[string]string{
	"tcp":          "yalnız bağlantı; gövde okunmaz",
	"ct":           "crt.sh okunamazsa denetim atlanır (KARAR 2026-12-16); [] = geçerli sertifika yok",
	"http_steps":   "doğrulamasız adım 2xx ile geçer; kural kullanıcının",
	"snds":         "boş CSV = engelli IP yok; JSON/HTML yanıt reddedilir",
	"http":         "durum kodu ve isteğe bağlı anahtar sözcük; gövde kuralı kullanıcının",
	"incoming":     "gelen uyarı; kendisi istek atmaz",
	"ping":         "ICMP; HTTP gövdesi yok",
	"apisix":       "control API boş listeyi {} ya da [] döner (Lua cjson); gerçek yanıt",
	"arr":          "/api/v3/health [] = sorun yok; gerçek yanıt",
	"glances":      "/api/4/alert [] = süren uyarı yok; gerçek yanıt",
	"netbird":      "eş listesi []; 0 eş gerçek durum",
	"truenas":      "havuz listesi []; 0 havuz gerçek durum",
	"xenorchestra": "ana makine listesi []; gerçek durum",
	"coolify":      "uygulama listesi []; 0 uygulama gerçek durum",
	"cockroach":    "/health?ready=1 yalnız durum kodu (gövde boş)",
	"jitsi":        "/about/health yalnız durum kodu (gövde boş)",
	"minio":        "/minio/health/cluster yalnız durum kodu ve başlık",
	"pinot":        "/health yalnız durum kodu",
	"quickwit":     "/health/readyz yalnız durum kodu",
	"tgi":          "/health yalnız durum kodu (gövde boş)",
	"triton":       "/v2/health/ready yalnız durum kodu (gövde boş)",
	"vllm":         "/health yalnız durum kodu (gövde boş)",
}

// Ortak deneme ayarıyla kurulamayan türler. Diğer her tür ortak ayarla ya da
// tum_turler_ayar_test.go turOzelAyar ile kurulur; yeni tür buraya EKLENMEZ.
var tumTurKapsamDisi = map[string]bool{
	"group": true, // alt monitör kimliği ister, kendisi istek atmaz
}

package api

import (
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/notify"
)

// identityFields kayıtlı gizli bilginin kimin adına ya da nasıl gönderildiğini
// belirleyen alan adları. Gizli alanı olan bir türde bunlardan biri varsa
// monitorSecretBound'a da yazılmalıdır; yoksa düzenleyen kişi gizliyi hiç
// görmeden başka hesap/kiracı için kullanabilir ya da TLS doğrulamasını kapatabilir.
var identityFields = []string{
	"user", "username", "login", "email", "api_user", "smtp_user", "imap_user",
	"tenant", "tenant_id", "owner", "client_id", "access_key", "bind_dn",
	"ignore_tls", "tls_ca", "sslmode",
}

// checkConfigFields internal/check kaynağından tür -> ayar alanları (json adları)
// eşlemesini çıkarır: Normalize'ın çözdüğü yapı, bulunamazsa türün
// kaydedildiği dosyadaki dışa açık *Config yapıları.
func checkConfigFields(t *testing.T) map[string][]string {
	t.Helper()
	pkgs, err := parser.ParseDir(token.NewFileSet(), filepath.Join("..", "check"),
		func(fi fs.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	structs := map[string]*ast.StructType{}
	decoded := map[string]string{} // denetleyici türü -> ayar yapısı
	type reg struct{ checker, file string }
	regs := map[string]reg{}
	fileConfigs := map[string][]string{}
	for name, f := range pkgs["check"].Files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.TypeSpec:
				if s, ok := x.Type.(*ast.StructType); ok {
					structs[x.Name.Name] = s
					if x.Name.IsExported() && strings.HasSuffix(x.Name.Name, "Config") {
						fileConfigs[name] = append(fileConfigs[name], x.Name.Name)
					}
				}
			case *ast.CallExpr:
				id, ok := x.Fun.(*ast.Ident)
				if !ok || id.Name != "Register" || len(x.Args) != 2 {
					return true
				}
				if lit, ok := x.Args[0].(*ast.BasicLit); ok {
					typ, _ := strconv.Unquote(lit.Value)
					r := reg{file: name}
					if c, ok := x.Args[1].(*ast.CompositeLit); ok {
						if ct, ok := c.Type.(*ast.Ident); ok {
							r.checker = ct.Name
						}
					}
					regs[typ] = r
				}
			case *ast.FuncDecl:
				if x.Name.Name != "Normalize" || x.Recv == nil || x.Body == nil {
					return true
				}
				recv, _ := x.Recv.List[0].Type.(*ast.Ident)
				if recv == nil {
					return true
				}
				ast.Inspect(x.Body, func(m ast.Node) bool {
					if v, ok := m.(*ast.ValueSpec); ok && decoded[recv.Name] == "" {
						if id, ok := v.Type.(*ast.Ident); ok && strings.HasSuffix(id.Name, "Config") {
							decoded[recv.Name] = id.Name
						}
					}
					return true
				})
			}
			return true
		})
	}
	var fields func(string) []string
	fields = func(name string) []string {
		s := structs[name]
		if s == nil {
			return nil
		}
		var out []string
		for _, f := range s.Fields.List {
			if f.Tag == nil {
				if id, ok := f.Type.(*ast.Ident); ok && len(f.Names) == 0 {
					out = append(out, fields(id.Name)...)
				}
				continue
			}
			tag, _ := strconv.Unquote(f.Tag.Value)
			key, _, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ",")
			out = append(out, key)
		}
		return out
	}
	out := map[string][]string{}
	for typ, r := range regs {
		if c := decoded[r.checker]; c != "" {
			out[typ] = fields(c)
			continue
		}
		for _, c := range fileConfigs[r.file] {
			out[typ] = append(out[typ], fields(c)...)
		}
	}
	return out
}

func TestSecretIdentityFieldsBound(t *testing.T) {
	all := checkConfigFields(t)
	for typ, secrets := range monitorSecrets {
		if typ == typeHTTPSteps {
			continue // adımların kendi koruması var (monitor_steps.go)
		}
		fields := all[typ]
		if len(fields) == 0 {
			t.Errorf("%s: ayar alanları kaynaktan okunamadı", typ)
			continue
		}
		for _, f := range fields {
			if slices.Contains(identityFields, f) && !slices.Contains(secrets, f) && !slices.Contains(monitorSecretBound[typ], f) {
				t.Errorf("%s: %q monitorSecretBound'da yok; maskeli gizli alan korunurken değiştirilebilir", typ, f)
			}
		}
	}
}

func TestMergeSecretsIdentityChange(t *testing.T) {
	for _, tc := range []struct{ typ, old, same, changed string }{
		{"traccar", `{"url":"https://gps.example.com","user":"izle@example.com","password":"gizli"}`,
			`{"url":"https://gps.example.com","user":"izle@example.com","password":"` + notify.Mask + `","max_offline":2}`,
			`{"url":"https://gps.example.com","user":"admin@example.com","password":"` + notify.Mask + `"}`},
		{"loki", `{"url":"https://loki.example.com","tenant":"a","username":"u","password":"gizli"}`,
			`{"url":"https://loki.example.com","tenant":"a","username":"u","password":"` + notify.Mask + `","max_unhealthy":1}`,
			`{"url":"https://loki.example.com","tenant":"b","username":"u","password":"` + notify.Mask + `"}`},
		{"github_queue", `{"owner":"acme","repo":"site","token":"gizli"}`,
			`{"owner":"acme","repo":"site","token":"` + notify.Mask + `"}`,
			`{"owner":"baska","repo":"site","token":"` + notify.Mask + `"}`},
	} {
		got, err := mergeMonitorSecrets(tc.typ, json.RawMessage(tc.same), json.RawMessage(tc.old))
		if err != nil || !strings.Contains(string(got), "gizli") {
			t.Errorf("%s: kimlik aynıyken gizli korunmalı: %s %v", tc.typ, got, err)
		}
		if _, err := mergeMonitorSecrets(tc.typ, json.RawMessage(tc.changed), json.RawMessage(tc.old)); !errors.Is(err, notify.ErrSecretBound) {
			t.Errorf("%s: kimlik değişince gizli yeniden istenmeli, gelen: %v", tc.typ, err)
		}
	}
}

package check

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// SAĞLAM-85: iş/derleme türlerinde hiç biten çalıştırma yoksa sonuç DOWN olmalı
// (hiç çalışmamış ya da hep süren iş sessiz kalmasın). Paketteki bütün kaynak
// dosyalarını gezer; "biten ... yok" iletisini true (up) ile döndüren her yer
// testi düşürür. Yeni tür eklenince kendiliğinden kapsanır.
var bitenYokRe = regexp.MustCompile(`\bbiten\b[^"]*\byok\b`)

// Bilinçli istisnalar: dosya:satır değil dosya adı + gerekçe.
var bitenYokIstisna = map[string]string{}

func TestBitenYokDown(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	checked := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		if _, ok := bitenYokIstisna[f]; ok {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		af, err := parser.ParseFile(fset, f, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(af, func(n ast.Node) bool {
			var args []ast.Expr
			switch x := n.(type) {
			case *ast.ReturnStmt:
				args = x.Results
			case *ast.CallExpr:
				args = x.Args
			default:
				return true
			}
			if len(args) < 2 {
				return true
			}
			id, ok := args[0].(*ast.Ident)
			if !ok || (id.Name != "true" && id.Name != "false") {
				return true
			}
			msg := ""
			ast.Inspect(args[1], func(m ast.Node) bool {
				if bl, ok := m.(*ast.BasicLit); ok && bl.Kind == token.STRING && msg == "" {
					if s, err := strconv.Unquote(bl.Value); err == nil && bitenYokRe.MatchString(s) {
						msg = s
					}
				}
				return true
			})
			if msg == "" {
				return true
			}
			checked++
			if id.Name == "true" {
				t.Errorf("%s: %q up döndürüyor; hiç biten çalıştırma yoksa DOWN olmalı (SAĞLAM-85)", fset.Position(id.Pos()), msg)
			}
			return true
		})
	}
	if checked < 30 {
		t.Fatalf("yalnız %d 'biten ... yok' dönüşü bulundu; tarama bozulmuş olabilir", checked)
	}
	t.Logf("%d 'biten ... yok' dönüşü denetlendi", checked)
}

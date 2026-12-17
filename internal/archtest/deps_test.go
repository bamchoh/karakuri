// Package archtest は、パッケージの依存の決まり（CLAUDE.md の「依存の向き」）を確かめるテストだけを持つ。
// 以前は決まりを文書に書くだけで、破っても気づけなかった（#154 MD17）
package archtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const module = "karakuri/"

// imports は、internal の下のパッケージ（"internal/application" の形）ごとの、テストでないファイルの import
func imports(t *testing.T) map[string][]string {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(filepath.Dir(root), filepath.Dir(path))
		pkg := filepath.ToSlash(rel)
		for _, im := range f.Imports {
			p, _ := strconv.Unquote(im.Path.Value)
			out[pkg] = append(out[pkg], p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) < 10 {
		t.Fatalf("パッケージが少なすぎる（%d）。探す場所が違う", len(out))
	}
	return out
}

func under(pkg, dir string) bool { return pkg == dir || strings.HasPrefix(pkg, dir+"/") }

func TestDependencyRules(t *testing.T) {
	for pkg, ims := range imports(t) {
		for _, im := range ims {
			// Wails（画面）を知っているのは main パッケージ（app.go・main.go・events.go）だけ
			if strings.HasPrefix(im, "github.com/wailsapp/") {
				t.Errorf("%s が %s を import している（Wails は main パッケージだけ）", pkg, im)
			}
			if !strings.HasPrefix(im, module) {
				continue
			}
			target := strings.TrimPrefix(im, module)
			switch {
			// ホストはプロトコルを知らない（プロトコルを知っているのは app.go と internal/protocols/protocols.go だけ）
			case (under(pkg, "internal/application") || under(pkg, "internal/infrastructure") || under(pkg, "internal/domain")) &&
				under(target, "internal/protocols"):
				t.Errorf("%s が %s を import している（ホストはプロトコルを import しない）", pkg, im)
			// ドメインは、ほかの層を知らない
			case under(pkg, "internal/domain") &&
				(under(target, "internal/application") || under(target, "internal/infrastructure")):
				t.Errorf("%s が %s を import している（ドメインはほかの層を import しない）", pkg, im)
			// プロトコルの実装は domain/protocol と、共通の部品（serialport・netconn）と、自分の中だけ
			case under(pkg, "internal/protocols") && pkg != "internal/protocols":
				own := strings.Join(strings.SplitN(pkg, "/", 4)[:3], "/") // internal/protocols/<名前>
				ok := under(target, "internal/domain/protocol") ||
					under(target, "internal/protocols/serialport") ||
					under(target, "internal/protocols/netconn") ||
					under(target, own)
				if !ok {
					t.Errorf("%s が %s を import している（プロトコルの実装は domain/protocol と共通の部品だけ）", pkg, im)
				}
			}
		}
	}
}

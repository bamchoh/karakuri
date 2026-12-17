package httpapi

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"karakuri/internal/application"
)

// openapi.json の各操作が、ハンドラーが返しうる 400 / 404 を書いていること（#154 MD12）。
// ハンドラーのソースを読み、writeError(w, http.StatusBadRequest, ...) などを呼ぶか（呼ぶ関数を、たどって）で決める。
func TestOpenAPI_DocumentsErrorStatuses(t *testing.T) {
	funcs := parseServerFuncs(t)
	can := func(status string) map[string]bool { return reachable(funcs, status) }
	can400, can404 := can("StatusBadRequest"), can("StatusNotFound")

	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"` // パスの項目には parameters（配列）もある
	}
	raw, err := os.ReadFile("openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}

	var missing []string
	for _, rt := range routeHandlers(t, funcs) {
		rawOp, ok := spec.Paths[rt.path][strings.ToLower(rt.method)]
		if !ok {
			continue // 一覧の突き合わせは TestOpenAPI_MatchesRoutes
		}
		var op struct {
			Responses map[string]json.RawMessage `json:"responses"`
		}
		if err := json.Unmarshal(rawOp, &op); err != nil {
			t.Fatal(err)
		}
		for status, can := range map[string]map[string]bool{"400": can400, "404": can404} {
			if _, ok := op.Responses[status]; can[rt.handler] && !ok {
				missing = append(missing, rt.method+" "+rt.path+" に "+status+" がない（"+rt.handler+"）")
			}
		}
	}
	sort.Strings(missing)
	for _, m := range missing {
		t.Error(m)
	}
}

// parseServerFuncs は、このパッケージのテスト以外のファイルの関数を、名前で返す
func parseServerFuncs(t *testing.T) map[string]*ast.FuncDecl {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	funcs := map[string]*ast.FuncDecl{}
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil {
				funcs[fn.Name.Name] = fn
			}
		}
	}
	return funcs
}

// reachable は、http.<status> を書く関数と、それを（たどって）呼ぶ関数の名前を返す
func reachable(funcs map[string]*ast.FuncDecl, status string) map[string]bool {
	calls := map[string][]string{}
	result := map[string]bool{}
	for name, fn := range funcs {
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok && id.Name == "http" && x.Sel.Name == status {
					result[name] = true
				}
			case *ast.CallExpr:
				switch f := x.Fun.(type) {
				case *ast.Ident:
					calls[name] = append(calls[name], f.Name)
				case *ast.SelectorExpr:
					calls[name] = append(calls[name], f.Sel.Name)
				}
			}
			return true
		})
	}
	// writeJSON などは status を引数で受けるだけなので、書く関数として数えない
	delete(result, "writeJSON")
	for changed := true; changed; {
		changed = false
		for name, callees := range calls {
			if result[name] {
				continue
			}
			for _, c := range callees {
				if result[c] {
					result[name], changed = true, true
					break
				}
			}
		}
	}
	return result
}

type routeHandler struct{ method, path, handler string }

// routeHandlers は routes() の表から、メソッド・パス・ハンドラーの名前を読む
func routeHandlers(t *testing.T, funcs map[string]*ast.FuncDecl) []routeHandler {
	t.Helper()
	fn, ok := funcs["routes"]
	if !ok {
		t.Fatal("routes() がない")
	}
	var out []routeHandler
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok || len(lit.Elts) != 3 {
			return true
		}
		m, ok1 := lit.Elts[0].(*ast.BasicLit)
		p, ok2 := lit.Elts[1].(*ast.BasicLit)
		h, ok3 := lit.Elts[2].(*ast.SelectorExpr)
		if ok1 && ok2 && ok3 {
			out = append(out, routeHandler{strings.Trim(m.Value, `"`), strings.Trim(p.Value, `"`), h.Sel.Name})
		}
		return true
	})
	if len(out) == 0 {
		t.Fatal("routes() の表を読めない")
	}
	return out
}

// openapi.json の MemoryArea が、API が返すエリア（application.MemoryAreaDTO）の項目をすべて書いていること（#154 MD12）
func TestOpenAPI_MemoryAreaHasAllFields(t *testing.T) {
	var spec struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	raw, err := os.ReadFile("openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	props := spec.Components.Schemas["MemoryArea"].Properties
	typ := reflect.TypeOf(application.MemoryAreaDTO{})
	for i := 0; i < typ.NumField(); i++ {
		name := strings.Split(typ.Field(i).Tag.Get("json"), ",")[0]
		if _, ok := props[name]; !ok {
			t.Errorf("MemoryArea に %s がない", name)
		}
	}
	if len(props) != typ.NumField() {
		t.Errorf("MemoryArea の項目の数 %d が、MemoryAreaDTO の %d と違う", len(props), typ.NumField())
	}
}

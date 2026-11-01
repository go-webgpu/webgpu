package wgpu

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// TestABICallArity checks every call of a native proc in the package against its C
// prototype: the call must pass exactly one argument per C parameter.
//
// Since goffi v0.6.6, CallFunction rejects a call whose argument count differs from
// its prepared call interface, and the unix loader prepares that interface from the
// first call of each proc. A proc called with another count somewhere else would
// fail there, and a count that differs from the prototype is a wrong call on every
// platform. Before goffi v0.6.6 the extra or missing arguments went unnoticed.
func TestABICallArity(t *testing.T) {
	protos := parsePrototypes(t)
	src := readBindingSources(t)

	fset := token.NewFileSet()
	checked := 0
	for name, body := range src.files {
		f, err := parser.ParseFile(fset, name, body, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			// Locals bound to a proc through an interface: proc, ok := procX.(float32Proc).
			alias := map[string]string{}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				as, ok := n.(*ast.AssignStmt)
				if !ok || len(as.Lhs) == 0 || len(as.Rhs) != 1 {
					return true
				}
				ta, ok := as.Rhs[0].(*ast.TypeAssertExpr)
				if !ok {
					return true
				}
				if x, ok := ta.X.(*ast.Ident); ok && src.procs[x.Name] != "" {
					if lhs, ok := as.Lhs[0].(*ast.Ident); ok {
						alias[lhs.Name] = x.Name
					}
				}
				return true
			})

			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || !strings.HasPrefix(sel.Sel.Name, "Call") {
					return true
				}
				recv, ok := sel.X.(*ast.Ident)
				if !ok {
					return true
				}
				proc := recv.Name
				if a, aliased := alias[proc]; aliased {
					proc = a
				}
				symbol := src.procs[proc]
				if symbol == "" {
					return true
				}
				pos := fset.Position(call.Pos())
				if call.Ellipsis.IsValid() {
					t.Errorf("%s: %s.%s(... ) spreads a slice; the argument count must be visible", pos, proc, sel.Sel.Name)
					return true
				}
				p, ok := protos[symbol]
				if !ok {
					t.Errorf("%s: %s calls %s, which neither header declares", pos, proc, symbol)
					return true
				}
				if len(call.Args) != len(p.params) {
					t.Errorf("%s: %s passes %d arguments, %s takes %d", pos, proc, len(call.Args), symbol, len(p.params))
				}
				checked++
				return true
			})
		}
	}
	if checked < 100 {
		t.Fatalf("checked only %d proc calls; the parser missed the call sites", checked)
	}
	t.Logf("checked %d proc calls", checked)
}

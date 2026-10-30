package wgpu

import (
	"bufio"
	"bytes"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestABIFFIAddressesPinned type-checks the package's non-test files (as built for
// the current GOOS/GOARCH) and fails on any conversion of an unsafe.Pointer to
// uintptr outside ffi_pin.go. Such a uintptr reaches native code through Proc.Call
// without keeping its object in place (see ffiPins); go through pins.ptr instead.
func TestABIFFIAddressesPinned(t *testing.T) {
	goFiles := goList(t, "{{range .GoFiles}}{{.}}\n{{end}}", ".")
	exports := map[string]string{}
	for _, line := range goList(t, "{{.ImportPath}}\t{{.Export}}", "-export", "-deps", ".") {
		if path, file, ok := strings.Cut(line, "\t"); ok && file != "" {
			exports[path] = file
		}
	}

	fset := token.NewFileSet()
	var files []*ast.File
	for _, name := range goFiles {
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	lookup := func(path string) (io.ReadCloser, error) {
		file, ok := exports[path]
		if !ok {
			return nil, os.ErrNotExist
		}
		return os.Open(file)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	conf := types.Config{Importer: importer.ForCompiler(fset, "gc", lookup)}
	if _, err := conf.Check("github.com/go-webgpu/webgpu/wgpu", fset, files, info); err != nil {
		t.Fatalf("type-check: %v", err)
	}

	for _, f := range files {
		name := filepath.Base(fset.Position(f.Pos()).Filename)
		if name == "ffi_pin.go" {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			if fun, ok := info.Types[call.Fun]; !ok || !fun.IsType() || !types.Identical(fun.Type, types.Typ[types.Uintptr]) {
				return true
			}
			if types.Identical(info.TypeOf(call.Args[0]), types.Typ[types.UnsafePointer]) {
				t.Errorf("%s: unsafe.Pointer converted to uintptr outside ffi_pin.go; use pins.ptr", fset.Position(call.Pos()))
			}
			return true
		})
	}
}

func goList(t *testing.T, format string, args ...string) []string {
	t.Helper()
	cmd := exec.Command("go", append([]string{"list", "-f", format}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list %v: %v\n%s", args, err, stderr.String())
	}
	var lines []string
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

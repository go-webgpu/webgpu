package wgpu

// unimplemented_guard_test.go fails if the binding calls a C entry point that
// wgpu-native exports only as an unimplemented!() stub: such a call panics inside a
// non-unwinding extern "C" function and aborts the whole process (v0.5.0-v0.5.5:
// Buffer.MapState and MappedRange.Bytes called wgpuBufferGetMapState).
//
// The stub list comes from the vendored wgpu-native src/unimplemented.rs
// (testdata/upstream/github.com/gfx-rs/wgpu-native, see its PROVENANCE); the
// proc-to-symbol mapping and the call sites come from this package's own source.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	rustExternFnRE = regexp.MustCompile(`pub extern "C" fn (wgpu\w+)\s*\(`)
	newProcRE      = regexp.MustCompile(`(proc\w+)\s*=\s*wgpuLib\.NewProc\("(wgpu\w+)"\)`)
)

// unimplementedEntryPoints returns the wgpu* functions whose body is unimplemented!().
func unimplementedEntryPoints(t *testing.T) map[string]bool {
	t.Helper()
	path := filepath.Join(upstreamTestdata, "github.com", "gfx-rs", "wgpu-native", "src", "unimplemented.rs")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read vendored unimplemented.rs: %v", err)
	}
	text := string(src)
	locs := rustExternFnRE.FindAllStringSubmatchIndex(text, -1)
	stubs := make(map[string]bool)
	for i, loc := range locs {
		end := len(text)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		if strings.Contains(text[loc[1]:end], "unimplemented!") {
			stubs[text[loc[2]:loc[3]]] = true
		}
	}
	return stubs
}

func TestABIUnimplementedEntryPoints(t *testing.T) {
	stubs := unimplementedEntryPoints(t)
	if !stubs["wgpuBufferGetMapState"] {
		t.Fatalf("parser found %d stubs but not wgpuBufferGetMapState; check the vendored file", len(stubs))
	}

	b := readBindingSources(t)
	for proc, symbol := range b.procs {
		if !stubs[symbol] {
			continue
		}
		for _, f := range b.callers(proc) {
			t.Errorf("%s calls %s (%s), which wgpu-native v29 leaves unimplemented!() — the call aborts the process", f, proc, symbol)
		}
	}
}

// bindingSources is this package's non-test source, with its proc declarations.
type bindingSources struct {
	files map[string]string // file name → source
	procs map[string]string // Go proc variable → C symbol
}

func readBindingSources(t *testing.T) *bindingSources {
	t.Helper()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	b := &bindingSources{files: make(map[string]string), procs: make(map[string]string)}
	for _, f := range names {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		b.files[f] = string(src)
		for _, m := range newProcRE.FindAllStringSubmatch(string(src), -1) {
			b.procs[m[1]] = m[2]
		}
	}
	if len(b.procs) == 0 {
		t.Fatal("no wgpuLib.NewProc declarations found")
	}
	return b
}

// callers returns the files that call proc.
// callers returns the files that use proc. Any reference counts except its
// declaration, its NewProc assignment and its entry in byValueDecls: a proc may be
// called through an interface it implements (procX.(float32Proc) then
// proc.CallFloat32), so matching only "procX.Call(" misses calls.
func (b *bindingSources) callers(proc string) []string {
	use := regexp.MustCompile(`\b` + proc + `\b`)
	notCall := regexp.MustCompile(`(?m)^\s*` + proc + `\s+Proc\b|\b` + proc + `\s*=\s*wgpuLib\.NewProc\(|&` + proc + `,`)
	var out []string
	for f, src := range b.files {
		if len(use.FindAllStringIndex(src, -1)) > len(notCall.FindAllStringIndex(src, -1)) {
			out = append(out, f)
		}
	}
	return out
}

// calledSymbols returns the C symbols the package calls.
func (b *bindingSources) calledSymbols() map[string]bool {
	out := make(map[string]bool)
	for proc, symbol := range b.procs {
		if len(b.callers(proc)) > 0 {
			out[symbol] = true
		}
	}
	return out
}

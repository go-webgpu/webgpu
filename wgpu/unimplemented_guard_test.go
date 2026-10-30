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

	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	sources := make(map[string]string)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		sources[f] = string(b)
	}

	procs := make(map[string]string) // Go proc variable → C symbol
	for _, src := range sources {
		for _, m := range newProcRE.FindAllStringSubmatch(src, -1) {
			procs[m[1]] = m[2]
		}
	}
	if len(procs) == 0 {
		t.Fatal("no wgpuLib.NewProc declarations found")
	}

	for proc, symbol := range procs {
		if !stubs[symbol] {
			continue
		}
		call := regexp.MustCompile(`\b` + proc + `\.Call\w*\(`)
		for f, src := range sources {
			if call.MatchString(src) {
				t.Errorf("%s calls %s (%s), which wgpu-native v29 leaves unimplemented!() — the call aborts the process", f, proc, symbol)
			}
		}
	}
}

package wgpu

// by_value_abi_test.go checks the structs webgpu.h passes or returns by value
// (card 0073). Call sites pass a pointer to such a struct; the loader must turn it
// into what the platform ABI expects (loader.go byValueDecls, winByValueArgs, and
// goffi StructType on unix). v0.5.0-v0.5.5 passed the pointer everywhere, which only
// Win64 (and AArch64 for structs over 16 bytes) read correctly.

import (
	"bufio"
	"math"
	"os"
	"regexp"
	"strings"
	"testing"
	"unsafe"

	"github.com/go-webgpu/goffi/types"
)

var (
	// webgpu.h: "WGPU_EXPORT <ret> wgpuX(<params>) WGPU_FUNCTION_ATTRIBUTE;".
	// wgpu.h: "    <ret> wgpuX(<params>);" inside its extern "C" block.
	cPrototypeRE       = regexp.MustCompile(`^WGPU_EXPORT (.+?)\s*\b(wgpu\w+)\((.*)\) WGPU_FUNCTION_ATTRIBUTE;`)
	cNativePrototypeRE = regexp.MustCompile(`^    (\w[\w *]*?)\s*\b(wgpu\w+)\((.*)\);$`)
	cParamRE           = regexp.MustCompile(`^(\w+)\s*(\*?)\s*\w*$`)
)

type cPrototype struct {
	ret    cMember
	params []cMember
}

// parsePrototypes returns the function prototypes of webgpu.h and wgpu.h by name.
func parsePrototypes(t *testing.T) map[string]cPrototype {
	t.Helper()
	out := make(map[string]cPrototype)
	parseProtoFile(t, webgpuHeaderPath, cPrototypeRE, out)
	n := len(out)
	if n < 100 {
		t.Fatalf("parsed only %d prototypes from %s", n, webgpuHeaderPath)
	}
	parseProtoFile(t, wgpuNativeHeaderPath, cNativePrototypeRE, out)
	if len(out)-n < 20 {
		t.Fatalf("parsed only %d prototypes from %s", len(out)-n, wgpuNativeHeaderPath)
	}
	return out
}

func parseProtoFile(t *testing.T, path string, re *regexp.Regexp, out map[string]cPrototype) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open vendored header: %v", err)
	}
	defer f.Close()
	strip := regexp.MustCompile(`\b(WGPU_NULLABLE|const|struct)\b`)
	parse := func(s string) cMember {
		s = strings.Join(strings.Fields(strip.ReplaceAllString(s, "")), " ")
		s = strings.ReplaceAll(s, " *", "*")
		s = strings.ReplaceAll(s, "*", " * ")
		s = strings.Join(strings.Fields(s), " ")
		m := cParamRE.FindStringSubmatch(strings.Replace(s, " * ", "* ", 1))
		if m == nil {
			m = cParamRE.FindStringSubmatch(strings.TrimSuffix(s, " *") + "*")
		}
		if m == nil {
			t.Fatalf("cannot parse C declaration %q", s)
		}
		return cMember{typ: m[1], ptr: m[2] != ""}
	}

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		m := re.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		if _, dup := out[m[2]]; dup {
			t.Fatalf("%s: %s is declared again", path, m[2])
		}
		p := cPrototype{ret: parse(m[1])}
		if params := strings.TrimSpace(m[3]); params != "void" && params != "" {
			for _, s := range strings.Split(params, ",") {
				p.params = append(p.params, parse(s))
			}
		}
		out[m[2]] = p
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
}

// isStruct reports whether typ (after typedef aliases) is a struct passed by value.
func (l *cLayouts) isStruct(typ string) (string, bool) {
	for {
		if _, ok := l.members[typ]; ok {
			return typ, true
		}
		target, ok := l.alias[typ]
		if !ok {
			return "", false
		}
		typ = target
	}
}

// classify says how a C type of webgpu.h / wgpu.h travels by value: "int" (integers,
// enums, flags, handles, callbacks), "float", "double", "struct", or "" when the
// headers do not define it.
func (l *cLayouts) classify(typ string) string {
	for {
		switch {
		case typ == "float" || typ == "double":
			return typ
		case l.pointer[typ] || l.scalar[typ]:
			return "int"
		}
		if _, ok := cBuiltinSizes[typ]; ok {
			return "int"
		}
		if _, ok := l.members[typ]; ok {
			return "struct"
		}
		target, ok := l.alias[typ]
		if !ok {
			return ""
		}
		typ = target
	}
}

func allInteger(d *types.TypeDescriptor) bool {
	for _, m := range d.Members {
		if m.Kind == types.FloatType || m.Kind == types.DoubleType || (m.Kind == types.StructType && !allInteger(m)) {
			return false
		}
	}
	return true
}

func TestABIHeaderByValueStructs(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("struct layouts are checked for 64-bit targets")
	}
	l := parseHeaderLayouts(t)
	protos := parsePrototypes(t)
	src := readBindingSources(t)
	called := src.calledSymbols()

	// Symbols the binding calls through float32Proc (float return).
	callsFloat32 := make(map[string]bool)
	for _, body := range src.files {
		for _, m := range regexp.MustCompile(`\b(proc\w+)\.\(float32Proc\)`).FindAllStringSubmatch(body, -1) {
			callsFloat32[src.procs[m[1]]] = true
		}
	}
	for symbol := range callsFloat32 {
		if p := protos[symbol]; p.ret.ptr || l.classify(p.ret.typ) != "float" {
			t.Errorf("%s is called through float32Proc but returns %+v", symbol, p.ret)
		}
	}

	// Parser self-check: MapAsync returns WGPUFuture (an 8-byte struct) and takes its
	// callback info by value as parameter 4.
	if p := protos["wgpuBufferMapAsync"]; len(p.params) != 5 || p.ret.typ != "WGPUFuture" || p.params[4].ptr {
		t.Fatalf("parser misread wgpuBufferMapAsync: %+v", p)
	}

	decls := make(map[string]byValueDecl)
	for _, d := range byValueDecls() {
		decls[d.name] = d
	}

	for symbol := range called {
		p, ok := protos[symbol]
		if !ok {
			t.Errorf("the binding calls %s, which neither webgpu.h nor wgpu.h declares", symbol)
			continue
		}
		// Returns. A struct over 8 bytes goes through a hidden sret pointer on Win64 (over
		// 16 on SysV), which shifts every argument; Proc.Call cannot do that. A float
		// comes back in XMM0 / V0, which only float32Proc.CallFloat32 reads.
		if !p.ret.ptr && p.ret.typ != "void" {
			switch l.classify(p.ret.typ) {
			case "struct":
				name, _ := l.isStruct(p.ret.typ)
				if s := l.layout(t, name); s.size > 8 {
					t.Errorf("%s returns %s by value (%d bytes): needs sret handling in the loader", symbol, name, s.size)
				}
			case "float":
				if !callsFloat32[symbol] {
					t.Errorf("%s returns a float: call it through float32Proc.CallFloat32, not Proc.Call", symbol)
				}
			case "double":
				t.Errorf("%s returns a double: the loader has no double-return path", symbol)
			case "":
				t.Errorf("%s returns %s, a type this check cannot classify", symbol, p.ret.typ)
			}
		}
		for i, param := range p.params {
			if param.ptr {
				continue
			}
			class := l.classify(param.typ)
			if class == "" {
				t.Errorf("%s parameter %d has type %s, which this check cannot classify", symbol, i, param.typ)
				continue
			}
			if fk, isFloat := map[string]types.TypeKind{"float": types.FloatType, "double": types.DoubleType}[class]; isFloat {
				// Floats travel in FP registers on SysV and AArch64 (card 0073 follow-up).
				if got, ok := decls[symbol].args[i]; !ok || got.Kind != fk {
					t.Errorf("%s takes a %s as parameter %d, but byValueDecls does not declare it as one", symbol, class, i)
				}
				continue
			}
			if class != "struct" {
				continue
			}
			name, _ := l.isStruct(param.typ)
			want := l.layout(t, name).size
			got, ok := decls[symbol].args[i]
			switch {
			case !ok:
				t.Errorf("%s takes %s (%d bytes) by value as parameter %d, but byValueDecls has no entry for it", symbol, name, want, i)
			case got.Kind != types.StructType || got.Size != want:
				t.Errorf("%s parameter %d: declared kind %d size %d, want a %d-byte struct (%s)", symbol, i, got.Kind, got.Size, want, name)
			case !allInteger(got):
				t.Errorf("%s parameter %d: winByValueArgs handles all-integer structs only", symbol, i)
			}
		}
	}

	declRE := regexp.MustCompile(`\{"(wgpu\w+)", &(proc\w+), `)
	for _, m := range declRE.FindAllStringSubmatch(src.files["loader.go"], -1) {
		if src.procs[m[2]] != m[1] {
			t.Errorf("byValueDecls pairs %s with %s, which loads %q", m[1], m[2], src.procs[m[2]])
		}
	}
	for name, d := range decls {
		if !called[name] {
			t.Errorf("byValueDecls lists %s, which the package does not call", name)
		}
		for i, got := range d.args {
			if _, ok := protos[name]; !ok || i >= len(protos[name].params) {
				t.Errorf("byValueDecls: %s has no parameter %d", name, i)
				continue
			}
			param := protos[name].params[i]
			wantFloat := map[types.TypeKind]string{types.FloatType: "float", types.DoubleType: "double"}[got.Kind]
			if wantFloat != "" && (param.typ != wantFloat || param.ptr) {
				t.Errorf("byValueDecls: %s parameter %d declared %s, webgpu.h has %+v", name, i, wantFloat, param)
			}
		}
	}
}

func TestABIWinByValueArgs(t *testing.T) {
	label := "marker"
	sv := StringView{Data: uintptr(unsafe.Pointer(unsafe.StringData(label))), Length: uintptr(len(label))}
	info := RequestAdapterCallbackInfo{Mode: CallbackModeAllowProcessEvents, Callback: 0xc0de, Userdata1: 42}
	small := uint64(0x1122334455667788)
	svAddr := uintptr(unsafe.Pointer(&sv))
	infoAddr := uintptr(unsafe.Pointer(&info))
	smallAddr := uintptr(unsafe.Pointer(&small))
	smallType := cStruct64(8, types.UInt64TypeDescriptor)

	byValue := map[int]*types.TypeDescriptor{1: stringViewArgType, 2: callbackInfoArgType, 3: smallType}
	args := []uintptr{0x1000, svAddr, infoAddr, smallAddr}

	tests := []struct {
		goarch string
		want   []uintptr
	}{
		// Win64: 8-byte struct in the slot, larger ones as a pointer to the copy.
		{"amd64", []uintptr{0x1000, svAddr, infoAddr, uintptr(small)}},
		// Windows arm64: up to 16 bytes in one or two slots, larger as a pointer.
		{"arm64", []uintptr{0x1000, sv.Data, sv.Length, infoAddr, uintptr(small)}},
	}
	for _, tt := range tests {
		got := winByValueArgs(tt.goarch, byValue, args)
		if len(got) != len(tt.want) {
			t.Errorf("%s: got %d args %#x, want %#x", tt.goarch, len(got), got, tt.want)
			continue
		}
		for i := range got {
			if got[i] != tt.want[i] {
				t.Errorf("%s: arg %d = %#x, want %#x", tt.goarch, i, got[i], tt.want[i])
			}
		}
	}
	if got := winByValueArgs("amd64", byValue, []uintptr{0x1000, 0}); got[1] != 0 {
		t.Errorf("a null struct pointer must pass through, got %#x", got[1])
	}

	// A float is its bits in the slot, never an address to read a struct from.
	floats := map[int]*types.TypeDescriptor{1: types.FloatTypeDescriptor}
	bits := uintptr(math.Float32bits(640))
	if got := winByValueArgs("amd64", floats, []uintptr{0x1000, bits}); len(got) != 2 || got[1] != bits {
		t.Errorf("amd64 float arg: got %#x, want [0x1000 %#x]", got, bits)
	}
}

func TestABIWinNeedsFFI(t *testing.T) {
	viewport := map[int]*types.TypeDescriptor{1: types.FloatTypeDescriptor}
	structs := map[int]*types.TypeDescriptor{1: stringViewArgType}
	for _, tt := range []struct {
		goarch  string
		byValue map[int]*types.TypeDescriptor
		want    bool
	}{
		{"amd64", viewport, false}, // stdcall mirrors the slots into XMM0-3
		{"arm64", viewport, true},  // V registers: syscall cannot set them
		{"arm64", structs, false},  // winByValueArgs handles all-integer structs
		{"amd64", nil, false},
	} {
		if got := winNeedsFFI(tt.goarch, tt.byValue); got != tt.want {
			t.Errorf("winNeedsFFI(%s, %v) = %v, want %v", tt.goarch, tt.byValue, got, tt.want)
		}
	}
}

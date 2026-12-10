package wgpu

// abi_header_layout_test.go computes the C layout of webgpu.h structs from the
// vendored header (testdata/upstream/github.com/webgpu-native/webgpu-headers) and
// checks every Go struct this package hands to wgpu-native against it: field count,
// order, offset and size, and the total size. A field missing on the Go side shifts
// everything after it, which wgpu-native reads as garbage (v0.5.0-v0.5.5:
// bindGroupLayoutEntryWire lacked bindingArraySize, so every explicit bind group
// layout aborted; vertexAttributeWire lacked nextInChain).
//
// Layout rules are the C rules for 64-bit targets (LP64 and LLP64 agree on every type
// webgpu.h uses); the Go wire structs carry explicit 64-bit padding, so the test is
// skipped on 32-bit targets.

import (
	"bufio"
	"os"
	"reflect"
	"regexp"
	"strings"
	"structs"
	"testing"
	"unsafe"

	"github.com/gogpu/gputypes"
)

type cField struct {
	name         string
	offset, size uintptr
}

type cStruct struct {
	fields      []cField
	size, align uintptr
}

type cLayouts struct {
	members map[string][]cMember // struct name → raw members
	alias   map[string]string    // typedef alias → target type
	scalar  map[string]bool      // enums (32-bit)
	pointer map[string]bool      // object handles and callback types
	// unions holds the members of each nested union, keyed "<struct>.<member name>".
	unions map[string][]cMember
	// nested lists the structs the parser does not lay out because they hold a nested
	// struct body. layout fails on them, so a check that ever needs one fails instead
	// of using a wrong layout.
	nested map[string]bool
	done   map[string]*cStruct
}

type cMember struct {
	typ   string
	ptr   bool
	name  string
	array uintptr // 0 when not an array
}

var (
	// webgpu.h opens a struct as "typedef struct WGPUX {", wgpu.h puts the brace on the
	// next line.
	cStructStartRE = regexp.MustCompile(`^typedef struct (WGPU\w+)(?: \{|$)`)
	cStructEndRE   = regexp.MustCompile(`^\} (WGPU\w+)`)
	cMemberRE      = regexp.MustCompile(`^(\w+)\s*(\*?)\s*(\w+)(?:\[(\d+)\])?$`)
	cAliasRE       = regexp.MustCompile(`^typedef (\w+) (WGPU\w+);`)
	cHandleRE      = regexp.MustCompile(`^typedef struct \w+\s*\*\s*(WGPU\w+)[\s;]`)
	cEnumRE        = regexp.MustCompile(`^typedef enum (WGPU\w+)`)
	cCallbackRE    = regexp.MustCompile(`^typedef [\w ]+\*?\s*\(\*\s*(WGPU\w+)\)`)
)

func parseHeaderLayouts(t *testing.T) *cLayouts {
	t.Helper()
	l := &cLayouts{
		members: make(map[string][]cMember),
		alias:   make(map[string]string),
		scalar:  make(map[string]bool),
		pointer: make(map[string]bool),
		unions:  make(map[string][]cMember),
		nested:  make(map[string]bool),
		done:    make(map[string]*cStruct),
	}
	for _, path := range abiHeaderPaths {
		l.parseHeader(t, path)
	}
	return l
}

func (l *cLayouts) parseHeader(t *testing.T, path string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open vendored header: %v", err)
	}
	defer f.Close()
	strip := regexp.MustCompile(`\b(WGPU_NULLABLE|const|struct)\b`)

	parseMember := func(line, s string) cMember {
		s = strings.Join(strings.Fields(strip.ReplaceAllString(strings.TrimSuffix(s, ";"), "")), " ")
		m := cMemberRE.FindStringSubmatch(s)
		if m == nil {
			t.Fatalf("%s: cannot parse member %q", path, line)
		}
		mem := cMember{typ: m[1], ptr: m[2] != "", name: m[3]}
		if m[4] != "" {
			var n uintptr
			for _, c := range m[4] {
				n = n*10 + uintptr(c-'0')
			}
			mem.array = n
		}
		return mem
	}

	var current string
	// A nested "union { ... } name;" (wgpu.h WGPUNativeDisplayHandle) becomes a member
	// of type "<struct>.<name>", laid out from l.unions.
	var inUnion bool
	var unionMembers []cMember
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if current != "" {
			if m := cStructEndRE.FindStringSubmatch(line); m != nil {
				if inUnion {
					t.Fatalf("%s: struct %s ends inside a union", path, current)
				}
				current = ""
				continue
			}
			s := strings.TrimSpace(line)
			switch {
			case s == "union" || s == "union {":
				inUnion, unionMembers = true, nil
				continue
			case inUnion && s == "{":
				continue
			case inUnion && strings.HasPrefix(s, "}"):
				name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(s, "}"), ";"))
				typ := current + "." + name
				l.unions[typ] = unionMembers
				l.members[current] = append(l.members[current], cMember{typ: typ, name: name})
				inUnion = false
				continue
			case strings.HasPrefix(s, "struct") && !strings.HasSuffix(s, ";"):
				// A nested struct body; a member such as "struct WGPUChainedStruct * next;"
				// ends with ';'. None exists in the headers today.
				l.nested[current] = true
			}
			if l.nested[current] {
				continue // skip to the struct's end; its members are not laid out
			}
			if !strings.HasPrefix(line, "    ") || !strings.HasSuffix(s, ";") ||
				strings.HasPrefix(s, "*") || strings.HasPrefix(s, "/") {
				continue
			}
			if inUnion {
				unionMembers = append(unionMembers, parseMember(line, s))
				continue
			}
			l.members[current] = append(l.members[current], parseMember(line, s))
			continue
		}
		switch {
		case cStructStartRE.MatchString(line):
			current = cStructStartRE.FindStringSubmatch(line)[1]
			l.members[current] = nil
		case cHandleRE.MatchString(line):
			l.pointer[cHandleRE.FindStringSubmatch(line)[1]] = true
		case cEnumRE.MatchString(line):
			l.scalar[cEnumRE.FindStringSubmatch(line)[1]] = true
		case cCallbackRE.MatchString(line):
			l.pointer[cCallbackRE.FindStringSubmatch(line)[1]] = true
		case cAliasRE.MatchString(line):
			m := cAliasRE.FindStringSubmatch(line)
			l.alias[m[2]] = m[1]
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read vendored header %s: %v", path, err)
	}
}

var cBuiltinSizes = map[string]uintptr{
	"char": 1, "uint8_t": 1, "int8_t": 1,
	"uint16_t": 2, "int16_t": 2,
	"uint32_t": 4, "int32_t": 4, "int": 4, "float": 4,
	"uint64_t": 8, "int64_t": 8, "double": 8, "size_t": 8,
}

// sizeAlign returns the C size and alignment of a member type on a 64-bit target.
func (l *cLayouts) sizeAlign(t *testing.T, typ string, ptr bool) (uintptr, uintptr) {
	t.Helper()
	if ptr || l.pointer[typ] {
		return 8, 8
	}
	if n, ok := cBuiltinSizes[typ]; ok {
		return n, n
	}
	if l.scalar[typ] {
		return 4, 4 // enums are 32-bit (Force32 = 0x7FFFFFFF)
	}
	if target, ok := l.alias[typ]; ok {
		return l.sizeAlign(t, target, false)
	}
	if members, ok := l.unions[typ]; ok {
		// A union is as large as its largest member, rounded up to its strictest
		// alignment.
		var size, align uintptr = 0, 1
		for _, m := range members {
			s, a := l.sizeAlign(t, m.typ, m.ptr)
			if m.array > 0 {
				s *= m.array
			}
			size, align = max(size, s), max(align, a)
		}
		return alignUp(size, align), align
	}
	if _, ok := l.members[typ]; ok {
		s := l.layout(t, typ)
		return s.size, s.align
	}
	t.Fatalf("unknown C type %q", typ)
	return 0, 0
}

func alignUp(n, a uintptr) uintptr { return (n + a - 1) &^ (a - 1) }

func (l *cLayouts) layout(t *testing.T, name string) *cStruct {
	t.Helper()
	if s, ok := l.done[name]; ok {
		return s
	}
	if l.nested[name] {
		t.Fatalf("struct %s holds a nested union or struct, which this parser does not lay out", name)
	}
	members, ok := l.members[name]
	if !ok {
		t.Fatalf("struct %s not found in %v", name, abiHeaderPaths)
	}
	s := &cStruct{align: 1}
	var off uintptr
	for _, m := range members {
		size, align := l.sizeAlign(t, m.typ, m.ptr)
		if m.array > 0 {
			size *= m.array
		}
		off = alignUp(off, align)
		s.fields = append(s.fields, cField{name: m.name, offset: off, size: size})
		off += size
		if align > s.align {
			s.align = align
		}
	}
	s.size = alignUp(off, s.align)
	l.done[name] = s
	return s
}

// goFields returns the named (non-padding) fields of a Go struct.
func goFields(typ reflect.Type) []cField {
	var out []cField
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if f.Name == "_" || strings.HasPrefix(f.Name, "_") {
			continue
		}
		out = append(out, cField{name: f.Name, offset: f.Offset, size: f.Type.Size()})
	}
	return out
}

type headerLayoutCase struct {
	header string // webgpu.h struct name
	goType any    // zero value of the Go struct sent across FFI
	// rename maps a Go field name (lower-cased) to the header member name where the
	// Go name differs by more than case.
	rename map[string]string
}

func headerLayoutCases() []headerLayoutCase {
	return []headerLayoutCase{
		{header: "WGPUStringView", goType: StringView{}},
		{header: "WGPUChainedStruct", goType: ChainedStruct{}},
		{header: "WGPUFuture", goType: Future{}},
		{header: "WGPURequestAdapterCallbackInfo", goType: RequestAdapterCallbackInfo{}},
		{header: "WGPURequestDeviceCallbackInfo", goType: RequestDeviceCallbackInfo{}},
		{header: "WGPUBufferMapCallbackInfo", goType: BufferMapCallbackInfo{}},
		{header: "WGPUDeviceLostCallbackInfo", goType: DeviceLostCallbackInfo{}},
		{header: "WGPUUncapturedErrorCallbackInfo", goType: UncapturedErrorCallbackInfo{}},
		{header: "WGPUPopErrorScopeCallbackInfo", goType: popErrorScopeCallbackInfo{}},
		{header: "WGPURequestAdapterOptions", goType: requestAdapterOptionsWire{}},
		{header: "WGPULimits", goType: limitsWire{}},
		{header: "WGPUSupportedFeatures", goType: SupportedFeatures{}},
		{header: "WGPUAdapterInfo", goType: AdapterInfo{}},
		{header: "WGPUInstanceDescriptor", goType: instanceDescriptorWire{}},
		{header: "WGPUInstanceLimits", goType: InstanceLimits{}},
		{header: "WGPUQueueDescriptor", goType: QueueDescriptor{}},
		{header: "WGPUShaderModuleDescriptor", goType: ShaderModuleDescriptor{}},
		{header: "WGPUShaderSourceWGSL", goType: ShaderSourceWGSL{}},
		{header: "WGPUShaderSourceSPIRV", goType: shaderSourceSPIRVWire{}},
		{header: "WGPURenderBundleDescriptor", goType: RenderBundleDescriptor{}},
		{header: "WGPUExtent3D", goType: gputypes.Extent3D{}},
		{header: "WGPUComputeState", goType: ProgrammableStageDescriptor{}},
		{header: "WGPUConstantEntry", goType: constantEntryWire{}},
		{header: "WGPUCommandBufferDescriptor", goType: CommandBufferDescriptor{}},
		{header: "WGPUDeviceDescriptor", goType: deviceDescriptorWire{}},
		{header: "WGPUBufferDescriptor", goType: bufferDescriptorWire{}},
		{header: "WGPUBufferBindingLayout", goType: bufferBindingLayoutWire{}},
		{header: "WGPUSamplerBindingLayout", goType: samplerBindingLayoutWire{}},
		{header: "WGPUTextureBindingLayout", goType: textureBindingLayoutWire{}},
		{header: "WGPUStorageTextureBindingLayout", goType: storageTextureBindingLayoutWire{}},
		{header: "WGPUBindGroupLayoutEntry", goType: bindGroupLayoutEntryWire{}},
		{header: "WGPUBindGroupLayoutDescriptor", goType: bindGroupLayoutDescriptorWire{}},
		{header: "WGPUBindGroupEntry", goType: bindGroupEntryWire{}},
		{header: "WGPUBindGroupDescriptor", goType: bindGroupDescriptorWire{}},
		{header: "WGPUPipelineLayoutDescriptor", goType: pipelineLayoutDescriptorWire{}},
		{header: "WGPUComputePipelineDescriptor", goType: computePipelineDescriptorWire{}},
		{header: "WGPUCommandEncoderDescriptor", goType: commandEncoderDescriptorWire{}},
		{header: "WGPUComputePassDescriptor", goType: computePassDescriptorWire{}},
		{header: "WGPUQuerySetDescriptor", goType: querySetDescriptor{}, rename: map[string]string{"querytype": "type"}},
		{header: "WGPUColor", goType: Color{}},
		{header: "WGPURenderPassColorAttachment", goType: renderPassColorAttachment{}},
		{header: "WGPURenderPassDepthStencilAttachment", goType: renderPassDepthStencilAttachment{}},
		{header: "WGPUPassTimestampWrites", goType: passTimestampWrites{}},
		{header: "WGPURenderPassDescriptor", goType: renderPassDescriptor{}},
		{header: "WGPURenderBundleEncoderDescriptor", goType: renderBundleEncoderDescriptorWire{}},
		{header: "WGPUVertexAttribute", goType: vertexAttributeWire{}},
		{header: "WGPUVertexBufferLayout", goType: vertexBufferLayoutWire{}},
		{header: "WGPUVertexState", goType: vertexState{}},
		{header: "WGPUPrimitiveState", goType: primitiveState{}},
		{header: "WGPUMultisampleState", goType: multisampleState{}},
		{header: "WGPUBlendComponent", goType: BlendComponent{}},
		{header: "WGPUBlendState", goType: BlendState{}},
		{header: "WGPUColorTargetState", goType: colorTargetStateWire{}},
		{header: "WGPUFragmentState", goType: fragmentState{}},
		{header: "WGPUStencilFaceState", goType: StencilFaceState{}},
		{header: "WGPUDepthStencilState", goType: depthStencilStateWire{}},
		{header: "WGPURenderPipelineDescriptor", goType: renderPipelineDescriptor{}},
		{header: "WGPUSamplerDescriptor", goType: samplerDescriptorWire{}},
		{header: "WGPUTextureDescriptor", goType: textureDescriptorWire{}},
		{header: "WGPUTextureViewDescriptor", goType: textureViewDescriptorWire{}},
		{header: "WGPUTexelCopyBufferLayout", goType: TexelCopyBufferLayout{}},
		{header: "WGPUTexelCopyBufferInfo", goType: TexelCopyBufferInfo{}},
		{header: "WGPUTexelCopyTextureInfo", goType: TexelCopyTextureInfo{}},
		{header: "WGPUSurfaceDescriptor", goType: surfaceDescriptor{}},
		{header: "WGPUSurfaceConfiguration", goType: surfaceConfigurationWire{}},
		{header: "WGPUSurfaceCapabilities", goType: surfaceCapabilitiesWire{}},
		{header: "WGPUSurfaceTexture", goType: surfaceTexture{}},
		{header: "WGPUSurfaceSourceAndroidNativeWindow", goType: surfaceSourceAndroidNativeWindow{}},
		// wgpu-native extensions (wgpu.h), chained by users through NextInChain.
		{header: "WGPUNativeLimits", goType: NativeLimits{}},
		{header: "WGPUPipelineLayoutExtras", goType: PipelineLayoutExtras{}},
		// wgpu-native extensions the binding chains itself.
		{header: "WGPUInstanceExtras", goType: instanceExtrasWire{}},
		{header: "WGPUNativeDisplayHandle", goType: nativeDisplayHandleWire{}},
	}
}

// TestABIHeaderUnionLayout checks the parser's union layout on the one union in the
// headers, against sizes worked out by hand: WGPUNativeDisplayHandle is a uint32 tag
// and a union whose largest members are {void*, int} (16 bytes, 8-aligned), so 24
// bytes; it ends WGPUInstanceExtras at offset 88, for 112 bytes.
func TestABIHeaderUnionLayout(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("C layouts are checked for 64-bit targets")
	}
	l := parseHeaderLayouts(t)
	dh := l.layout(t, "WGPUNativeDisplayHandle")
	if dh.size != 24 || dh.align != 8 || len(dh.fields) != 2 || dh.fields[1].offset != 8 || dh.fields[1].size != 16 {
		t.Errorf("WGPUNativeDisplayHandle: %+v, want 24 bytes with the 16-byte union at 8", dh)
	}
	ex := l.layout(t, "WGPUInstanceExtras")
	last := ex.fields[len(ex.fields)-1]
	if ex.size != 112 || last.name != "displayHandle" || last.offset != 88 {
		t.Errorf("WGPUInstanceExtras: size %d, last field %+v; want 112 bytes, displayHandle at 88", ex.size, last)
	}
}

// hostLayoutExempt lists the case types defined outside this module, where the
// structs.HostLayout marker cannot be added without editing the defining module.
// gputypes.Extent3D is sent across FFI as is, from github.com/gogpu/gputypes v0.5.1.
var hostLayoutExempt = map[reflect.Type]string{
	reflect.TypeOf(gputypes.Extent3D{}): "defined in github.com/gogpu/gputypes, not in this module",
}

func TestABIHeaderStructLayouts(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("wire structs carry 64-bit padding; the C layout check applies to 64-bit targets only")
	}
	l := parseHeaderLayouts(t)
	hostLayout := reflect.TypeOf(structs.HostLayout{})
	for _, c := range append(headerLayoutCases(), platformHeaderLayoutCases()...) {
		goType := reflect.TypeOf(c.goType)
		t.Run(c.header+"/"+goType.Name(), func(t *testing.T) {
			// Every type handed to wgpu-native declares its host C layout explicitly
			// with a leading "_ structs.HostLayout" field; the exemption covers the
			// type defined outside this module.
			if _, ok := hostLayoutExempt[goType]; !ok {
				if f := goType.Field(0); f.Type != hostLayout {
					t.Fatalf("%s: first field must be structs.HostLayout, got %s", c.header, f.Type)
				}
			}
			want := l.layout(t, c.header)
			got := goFields(goType)
			if goType.Size() != want.size {
				t.Errorf("size: Go %s is %d bytes, C %s is %d", goType.Name(), goType.Size(), c.header, want.size)
			}
			n := len(got)
			if len(want.fields) != n {
				t.Errorf("field count: Go has %d, C has %d", len(got), len(want.fields))
				if len(want.fields) < n {
					n = len(want.fields)
				}
			}
			for i := 0; i < n; i++ {
				g, w := got[i], want.fields[i]
				name := strings.ToLower(g.name)
				if r, ok := c.rename[name]; ok {
					name = strings.ToLower(r)
				}
				if name != strings.ToLower(w.name) || g.offset != w.offset || g.size != w.size {
					t.Errorf("field %d: Go %s @%d (%d B), C %s @%d (%d B)",
						i, g.name, g.offset, g.size, w.name, w.offset, w.size)
				}
			}
		})
	}
}

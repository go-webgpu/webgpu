package wgpu

// Pipeline-overridable constants: stageConstants builds the WGPUConstantEntry
// array, and CreateComputePipeline/CreateRenderPipeline carry its count and
// pointer into the stage wire structs. TestABI* names run in CI's no-GPU
// filter; the wire tests load the library for the proc table only.

import (
	"errors"
	"math"
	"strings"
	"testing"
	"unsafe"

	"github.com/gogpu/gputypes"
)

func TestABIConstantEntryLayout(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("constantEntryWire carries 64-bit padding; the C layout check applies to 64-bit targets only")
	}
	var entry constantEntryWire
	if size := unsafe.Sizeof(entry); size != 32 {
		t.Fatalf("constantEntryWire is %d bytes, want 32 (webgpu.h WGPUConstantEntry)", size)
	}
	if off := unsafe.Offsetof(entry.nextInChain); off != 0 {
		t.Errorf("nextInChain at %d, want 0", off)
	}
	if off := unsafe.Offsetof(entry.key); off != 8 {
		t.Errorf("key at %d, want 8", off)
	}
	if off := unsafe.Offsetof(entry.value); off != 24 {
		t.Errorf("value at %d, want 24", off)
	}
}

// constantKeyString reads a StringView built over pinned bytes.
func constantKeyString(sv StringView) string {
	if sv.Data == 0 || sv.Length == 0 {
		return ""
	}
	return string(unsafe.Slice((*byte)(ptrFromUintptr(sv.Data)), int(sv.Length)))
}

func TestABIConstantStageConstants(t *testing.T) {
	var pins ffiPins
	defer pins.unpin()

	t.Run("nil map", func(t *testing.T) {
		count, ptr, err := stageConstants(&pins, nil)
		if err != nil {
			t.Fatalf("stageConstants(nil): %v", err)
		}
		if count != 0 || ptr != 0 {
			t.Fatalf("stageConstants(nil) = %d, %#x, want 0, 0", count, ptr)
		}
	})

	t.Run("empty map", func(t *testing.T) {
		count, ptr, err := stageConstants(&pins, map[string]float64{})
		if err != nil {
			t.Fatalf("stageConstants(empty): %v", err)
		}
		if count != 0 || ptr != 0 {
			t.Fatalf("stageConstants(empty) = %d, %#x, want 0, 0", count, ptr)
		}
	})

	t.Run("one entry", func(t *testing.T) {
		count, ptr, err := stageConstants(&pins, map[string]float64{"factor": 7})
		if err != nil {
			t.Fatalf("stageConstants: %v", err)
		}
		if count != 1 || ptr == 0 {
			t.Fatalf("stageConstants = %d, %#x, want 1 entry and a pointer", count, ptr)
		}
		entry := *(*constantEntryWire)(ptrFromUintptr(ptr))
		if got := constantKeyString(entry.key); got != "factor" {
			t.Errorf("key = %q, want \"factor\"", got)
		}
		if entry.value != 7 {
			t.Errorf("value = %v, want 7", entry.value)
		}
		if entry.nextInChain != 0 {
			t.Errorf("nextInChain = %#x, want 0", entry.nextInChain)
		}
	})

	t.Run("sorted byte order", func(t *testing.T) {
		count, ptr, err := stageConstants(&pins, map[string]float64{"b": 2, "A": 10, "a": 20, "aa": 30})
		if err != nil {
			t.Fatalf("stageConstants: %v", err)
		}
		if count != 4 {
			t.Fatalf("count = %d, want 4", count)
		}
		entries := unsafe.Slice((*constantEntryWire)(ptrFromUintptr(ptr)), int(count))
		wantKeys := []string{"A", "a", "aa", "b"} // bytewise: 'A'(0x41) < 'a'(0x61) < "aa"
		wantValues := []float64{10, 20, 30, 2}
		for i := range wantKeys {
			if got := constantKeyString(entries[i].key); got != wantKeys[i] {
				t.Errorf("entry %d key = %q, want %q", i, got, wantKeys[i])
			}
			if entries[i].value != wantValues[i] {
				t.Errorf("entry %d value = %v, want %v", i, entries[i].value, wantValues[i])
			}
		}
	})

	t.Run("rejected values", func(t *testing.T) {
		cases := []struct {
			name string
			m    map[string]float64
			want string
		}{
			{"empty key", map[string]float64{"": 1}, "empty"},
			{"NaN", map[string]float64{"factor": math.NaN()}, `"factor"`},
			{"+Inf", map[string]float64{"factor": math.Inf(1)}, `"factor"`},
			{"-Inf", map[string]float64{"factor": math.Inf(-1)}, `"factor"`},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				count, ptr, err := stageConstants(&pins, tc.m)
				if err == nil {
					t.Fatalf("stageConstants(%v) returned no error", tc.m)
				}
				var wgpuErr *WGPUError
				if !errors.As(err, &wgpuErr) {
					t.Fatalf("error type %T, want *WGPUError", err)
				}
				if wgpuErr.Op != "" {
					t.Errorf("Op = %q, want empty (the caller tags it)", wgpuErr.Op)
				}
				if !strings.Contains(err.Error(), tc.want) {
					t.Errorf("error %q does not name %s", err, tc.want)
				}
				if count != 0 || ptr != 0 {
					t.Errorf("returned %d, %#x with an error, want 0, 0", count, ptr)
				}
			})
		}
	})
}

// capturingProc records the call and, through capture, copies whatever the
// test asserts out of the descriptor while the fake Call runs. The binding
// unpins the descriptor and the entry array when Create*Pipeline returns, so
// the test must not read them afterwards: they are unreachable from Go and the
// GC may reclaim them.
type capturingProc struct {
	calls   int
	argc    int
	ret     uintptr
	capture func(args []uintptr)
}

func (p *capturingProc) Call(args ...uintptr) (uintptr, uintptr, error) {
	p.calls++
	p.argc = len(args)
	if p.capture != nil {
		p.capture(args)
	}
	return p.ret, 0, nil
}

// captureConstantEntries copies a pinned WGPUConstantEntry array and its key
// bytes into Go-owned values. It must run inside the fake Call, before unpin.
func captureConstantEntries(ptr, count uintptr) (keys []string, values []float64) {
	if ptr == 0 || count == 0 {
		return nil, nil
	}
	entries := unsafe.Slice((*constantEntryWire)(ptrFromUintptr(ptr)), int(count))
	keys = make([]string, count)
	values = make([]float64, count)
	for i, entry := range entries {
		keys[i] = constantKeyString(entry.key)
		values[i] = entry.value
	}
	return keys, values
}

func TestABIPipelineConstantsComputeWire(t *testing.T) {
	requireProcTable(t)
	var captured struct {
		count  uintptr
		keys   []string
		values []float64
	}
	stub := &capturingProc{ret: 0x5e1ec7, capture: func(args []uintptr) {
		wire := *(*computePipelineDescriptorWire)(ptrFromUintptr(args[1]))
		captured.count = wire.Compute.ConstantCount
		captured.keys, captured.values = captureConstantEntries(wire.Compute.Constants, wire.Compute.ConstantCount)
	}}
	swapProc(t, &procDeviceCreateComputePipeline, stub)

	device := &Device{handle: 0x1000}
	module := &ShaderModule{handle: 0x2000}
	pipeline, err := device.CreateComputePipeline(&ComputePipelineDescriptor{
		Module:     module,
		EntryPoint: "main",
		Constants:  map[string]float64{"id9": 9, "factor": 7},
	})
	if err != nil {
		t.Fatalf("CreateComputePipeline: %v", err)
	}
	if pipeline.Handle() != stub.ret {
		t.Fatalf("Handle = %#x, want the fake %#x", pipeline.Handle(), stub.ret)
	}
	if stub.argc != 2 {
		t.Fatalf("native call got %d args, want 2", stub.argc)
	}
	if captured.count != 2 {
		t.Fatalf("ConstantCount = %d, want 2", captured.count)
	}
	wantKeys := []string{"factor", "id9"}
	wantValues := []float64{7, 9}
	for i := range wantKeys {
		if captured.keys[i] != wantKeys[i] || captured.values[i] != wantValues[i] {
			t.Errorf("entry %d = %q/%v, want %q/%v",
				i, captured.keys[i], captured.values[i], wantKeys[i], wantValues[i])
		}
	}
}

func TestABIPipelineConstantsRenderWire(t *testing.T) {
	requireProcTable(t)
	type stageCapture struct {
		count  uintptr
		ptr    uintptr
		keys   []string
		values []float64
	}
	var vertex, fragment stageCapture
	stub := &capturingProc{ret: 0xb0b0, capture: func(args []uintptr) {
		wire := *(*renderPipelineDescriptor)(ptrFromUintptr(args[1]))
		vertex.count, vertex.ptr = wire.vertex.constantCount, wire.vertex.constants
		vertex.keys, vertex.values = captureConstantEntries(wire.vertex.constants, wire.vertex.constantCount)
		if wire.fragment != 0 {
			frag := *(*fragmentState)(ptrFromUintptr(wire.fragment))
			fragment.count, fragment.ptr = frag.constantCount, frag.constants
			fragment.keys, fragment.values = captureConstantEntries(frag.constants, frag.constantCount)
		}
	}}
	swapProc(t, &procDeviceCreateRenderPipeline, stub)

	device := &Device{handle: 0x1000}
	module := &ShaderModule{handle: 0x2000}
	pipeline, err := device.CreateRenderPipeline(&RenderPipelineDescriptor{
		Vertex: VertexState{
			Module:     module,
			EntryPoint: "vs",
			Constants:  map[string]float64{"vk": 3},
		},
		Primitive: PrimitiveState{
			Topology:  gputypes.PrimitiveTopologyTriangleList,
			FrontFace: gputypes.FrontFaceCCW,
			CullMode:  gputypes.CullModeNone,
		},
		Multisample: MultisampleState{Count: 1, Mask: 0xFFFFFFFF},
		Fragment: &FragmentState{
			Module:     module,
			EntryPoint: "fs",
			Constants:  map[string]float64{"fk": 4},
			Targets: []ColorTargetState{{
				Format:    gputypes.TextureFormatRGBA8Unorm,
				WriteMask: gputypes.ColorWriteMaskAll,
			}},
		},
	})
	if err != nil {
		t.Fatalf("CreateRenderPipeline: %v", err)
	}
	if pipeline.Handle() != stub.ret {
		t.Fatalf("Handle = %#x, want the fake %#x", pipeline.Handle(), stub.ret)
	}
	if vertex.count != 1 {
		t.Fatalf("vertex constantCount = %d, want 1", vertex.count)
	}
	if len(vertex.keys) != 1 || vertex.keys[0] != "vk" || vertex.values[0] != 3 {
		t.Errorf("vertex entry = %v/%v, want [vk]/[3]", vertex.keys, vertex.values)
	}
	if fragment.count != 1 {
		t.Fatalf("fragment constantCount = %d, want 1", fragment.count)
	}
	if len(fragment.keys) != 1 || fragment.keys[0] != "fk" || fragment.values[0] != 4 {
		t.Errorf("fragment entry = %v/%v, want [fk]/[4]", fragment.keys, fragment.values)
	}

	// A stage without constants keeps the null pair: every override takes its
	// WGSL default.
	var bareVertex, bareFragment stageCapture
	stub2 := &capturingProc{ret: 0xb0b1, capture: func(args []uintptr) {
		wire := *(*renderPipelineDescriptor)(ptrFromUintptr(args[1]))
		bareVertex.count, bareVertex.ptr = wire.vertex.constantCount, wire.vertex.constants
		if wire.fragment != 0 {
			frag := *(*fragmentState)(ptrFromUintptr(wire.fragment))
			bareFragment.count, bareFragment.ptr = frag.constantCount, frag.constants
		}
	}}
	swapProc(t, &procDeviceCreateRenderPipeline, stub2)
	if _, err = device.CreateRenderPipeline(&RenderPipelineDescriptor{
		Vertex:      VertexState{Module: module, EntryPoint: "vs"},
		Primitive:   PrimitiveState{Topology: gputypes.PrimitiveTopologyTriangleList},
		Multisample: MultisampleState{Count: 1, Mask: 0xFFFFFFFF},
		Fragment: &FragmentState{
			Module:     module,
			EntryPoint: "fs",
			Targets:    []ColorTargetState{{Format: gputypes.TextureFormatRGBA8Unorm}},
		},
	}); err != nil {
		t.Fatalf("CreateRenderPipeline without constants: %v", err)
	}
	if bareVertex.count != 0 || bareVertex.ptr != 0 {
		t.Errorf("vertex without constants = %d, %#x, want 0, 0", bareVertex.count, bareVertex.ptr)
	}
	if bareFragment.count != 0 || bareFragment.ptr != 0 {
		t.Errorf("fragment without constants = %d, %#x, want 0, 0", bareFragment.count, bareFragment.ptr)
	}
}

// TestABIPipelineConstantErrors checks the public entry points: a bad constant
// is rejected in Go, tagged with the operation, and never reaches wgpu-native.
func TestABIPipelineConstantErrors(t *testing.T) {
	requireProcTable(t)
	device := &Device{handle: 0x1000}
	module := &ShaderModule{handle: 0x2000}

	t.Run("compute empty key", func(t *testing.T) {
		stub := &capturingProc{}
		swapProc(t, &procDeviceCreateComputePipeline, stub)
		_, err := device.CreateComputePipeline(&ComputePipelineDescriptor{
			Module:     module,
			EntryPoint: "main",
			Constants:  map[string]float64{"": 1},
		})
		requireConstantError(t, err, "CreateComputePipeline", "empty")
		if stub.calls != 0 {
			t.Errorf("native proc called %d times, want 0", stub.calls)
		}
	})

	t.Run("compute NaN", func(t *testing.T) {
		stub := &capturingProc{}
		swapProc(t, &procDeviceCreateComputePipeline, stub)
		_, err := device.CreateComputePipeline(&ComputePipelineDescriptor{
			Module:     module,
			EntryPoint: "main",
			Constants:  map[string]float64{"factor": math.NaN()},
		})
		requireConstantError(t, err, "CreateComputePipeline", `"factor"`)
		if stub.calls != 0 {
			t.Errorf("native proc called %d times, want 0", stub.calls)
		}
	})

	t.Run("render vertex +Inf", func(t *testing.T) {
		stub := &capturingProc{}
		swapProc(t, &procDeviceCreateRenderPipeline, stub)
		_, err := device.CreateRenderPipeline(&RenderPipelineDescriptor{
			Vertex: VertexState{
				Module:     module,
				EntryPoint: "vs",
				Constants:  map[string]float64{"vk": math.Inf(1)},
			},
			Primitive:   PrimitiveState{Topology: gputypes.PrimitiveTopologyTriangleList},
			Multisample: MultisampleState{Count: 1, Mask: 0xFFFFFFFF},
		})
		requireConstantError(t, err, "CreateRenderPipeline", `"vk"`)
		if stub.calls != 0 {
			t.Errorf("native proc called %d times, want 0", stub.calls)
		}
	})

	t.Run("render fragment -Inf", func(t *testing.T) {
		stub := &capturingProc{}
		swapProc(t, &procDeviceCreateRenderPipeline, stub)
		_, err := device.CreateRenderPipeline(&RenderPipelineDescriptor{
			Vertex:      VertexState{Module: module, EntryPoint: "vs"},
			Primitive:   PrimitiveState{Topology: gputypes.PrimitiveTopologyTriangleList},
			Multisample: MultisampleState{Count: 1, Mask: 0xFFFFFFFF},
			Fragment: &FragmentState{
				Module:     module,
				EntryPoint: "fs",
				Constants:  map[string]float64{"fk": math.Inf(-1)},
				Targets:    []ColorTargetState{{Format: gputypes.TextureFormatRGBA8Unorm}},
			},
		})
		requireConstantError(t, err, "CreateRenderPipeline", `"fk"`)
		if stub.calls != 0 {
			t.Errorf("native proc called %d times, want 0", stub.calls)
		}
	})
}

func requireConstantError(t *testing.T, err error, op, want string) {
	t.Helper()
	if err == nil {
		t.Fatal("no error, want a *WGPUError")
	}
	var wgpuErr *WGPUError
	if !errors.As(err, &wgpuErr) {
		t.Fatalf("error type %T (%v), want *WGPUError", err, err)
	}
	if wgpuErr.Op != op {
		t.Errorf("Op = %q, want %q", wgpuErr.Op, op)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error %q does not name %s", err, want)
	}
}

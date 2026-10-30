// loader.go provides cross-platform library loading abstractions.

package wgpu

import (
	"unsafe"

	"github.com/go-webgpu/goffi/types"
)

// Library represents a dynamically loaded library (DLL/SO/DYLIB).
// Platform-specific implementations handle the actual loading mechanism.
type Library interface {
	// NewProc retrieves a procedure (function) from the library.
	// Returns a Proc interface that can be used to call the function.
	NewProc(name string) Proc
}

// Proc represents a procedure (function pointer) from a dynamically loaded library.
// It abstracts platform-specific function calling mechanisms.
type Proc interface {
	// Call invokes the procedure with the given arguments.
	// Returns the result value and error (if any).
	// Arguments are passed as uintptr to match C ABI.
	Call(args ...uintptr) (uintptr, uintptr, error)
}

// byValueProc is implemented by platform loaders. webgpu.h passes a few structs by
// value (callback infos, StringView labels); call sites always pass a pointer to the
// struct (pinned), and the loader passes it the way the platform ABI wants a struct
// argument of that type. Win64 passes structs over 8 bytes as a pointer to a copy, so
// a pointer happens to be right there; SysV and AArch64 do not (card 0073).
type byValueProc interface {
	setByValue(args map[int]*types.TypeDescriptor)
}

// cStruct64 describes an all-integer C struct for goffi; members are pointer-sized or
// 32-bit, and offsets follow the C rules.
func cStruct64(size uintptr, members ...*types.TypeDescriptor) *types.TypeDescriptor {
	return &types.TypeDescriptor{Size: size, Alignment: 8, Kind: types.StructType, Members: members}
}

var (
	// WGPUStringView: data, length (16 bytes).
	stringViewArgType = cStruct64(16, types.PointerTypeDescriptor, types.UInt64TypeDescriptor)
	// WGPU*CallbackInfo: nextInChain, mode (uint32 + 4 padding), callback, userdata1,
	// userdata2 (40 bytes).
	callbackInfoArgType = cStruct64(40, types.PointerTypeDescriptor, types.UInt32TypeDescriptor,
		types.PointerTypeDescriptor, types.PointerTypeDescriptor, types.PointerTypeDescriptor)
	// WGPUSupportedFeatures: featureCount, features (16 bytes).
	supportedFeaturesArgType = cStruct64(16, types.UInt64TypeDescriptor, types.PointerTypeDescriptor)
	// WGPUAdapterInfo: nextInChain, 4 StringViews, 6 uint32 (96 bytes).
	adapterInfoArgType = cStruct64(96, types.PointerTypeDescriptor,
		stringViewArgType, stringViewArgType, stringViewArgType, stringViewArgType,
		types.UInt32TypeDescriptor, types.UInt32TypeDescriptor, types.UInt32TypeDescriptor,
		types.UInt32TypeDescriptor, types.UInt32TypeDescriptor, types.UInt32TypeDescriptor)
	// WGPUSurfaceCapabilities: nextInChain, usages, 3 x (count, array) (64 bytes).
	surfaceCapabilitiesArgType = cStruct64(64, types.PointerTypeDescriptor, types.UInt64TypeDescriptor,
		types.UInt64TypeDescriptor, types.PointerTypeDescriptor, types.UInt64TypeDescriptor,
		types.PointerTypeDescriptor, types.UInt64TypeDescriptor, types.PointerTypeDescriptor)
)

// byValueDecl names the by-value struct parameters of one webgpu.h function.
type byValueDecl struct {
	name string // webgpu.h function name
	proc *Proc
	args map[int]*types.TypeDescriptor // parameter index → struct type
}

// byValueDecls lists every function this package calls that takes a struct by value.
// TestABIHeaderByValueStructs derives the same list from the vendored webgpu.h and
// fails when they differ.
func byValueDecls() []byValueDecl {
	type args = map[int]*types.TypeDescriptor
	return []byValueDecl{
		{"wgpuInstanceRequestAdapter", &procInstanceRequestAdapter, args{2: callbackInfoArgType}},
		{"wgpuAdapterRequestDevice", &procAdapterRequestDevice, args{2: callbackInfoArgType}},
		{"wgpuBufferMapAsync", &procBufferMapAsync, args{4: callbackInfoArgType}},
		{"wgpuDevicePopErrorScope", &procDevicePopErrorScope, args{1: callbackInfoArgType}},
		{"wgpuCommandEncoderInsertDebugMarker", &procCommandEncoderInsertDebugMarker, args{1: stringViewArgType}},
		{"wgpuCommandEncoderPushDebugGroup", &procCommandEncoderPushDebugGroup, args{1: stringViewArgType}},
		{"wgpuRenderPassEncoderInsertDebugMarker", &procRenderPassEncoderInsertDebugMarker, args{1: stringViewArgType}},
		{"wgpuRenderPassEncoderPushDebugGroup", &procRenderPassEncoderPushDebugGroup, args{1: stringViewArgType}},
		{"wgpuSupportedFeaturesFreeMembers", &procSupportedFeaturesFreeMembers, args{0: supportedFeaturesArgType}},
		{"wgpuAdapterInfoFreeMembers", &procAdapterInfoFreeMembers, args{0: adapterInfoArgType}},
		{"wgpuSurfaceCapabilitiesFreeMembers", &procSurfaceCapabilitiesFreeMembers, args{0: surfaceCapabilitiesArgType}},
	}
}

// winByValueArgs rewrites by-value struct arguments for the Windows calling convention
// of goarch; args[i] holds the (pinned) address of the struct.
//   - amd64: a struct of 1, 2, 4 or 8 bytes travels as its bytes in the argument slot;
//     any other size as a pointer to a caller-owned copy, which args[i] already is.
//   - arm64: a struct of up to 16 bytes travels as its bytes in one or two slots; a
//     larger one as a pointer to a caller-owned copy. (HFAs use FP registers instead;
//     every declared struct is all-integer.)
func winByValueArgs(goarch string, byValue map[int]*types.TypeDescriptor, args []uintptr) []uintptr {
	out := make([]uintptr, 0, len(args)+len(byValue))
	for i, a := range args {
		t, ok := byValue[i]
		switch {
		case !ok || a == 0:
			out = append(out, a)
		case goarch == "amd64" && (t.Size == 1 || t.Size == 2 || t.Size == 4 || t.Size == 8):
			out = append(out, readStructBytes(a, 0, t.Size))
		case goarch == "arm64" && t.Size <= 16:
			for off := uintptr(0); off < t.Size; off += 8 {
				out = append(out, readStructBytes(a, off, min(8, t.Size-off)))
			}
		default:
			out = append(out, a)
		}
	}
	return out
}

// readStructBytes returns n (≤ 8) bytes at base+off as a little-endian word.
func readStructBytes(base, off, n uintptr) uintptr {
	p := unsafe.Add(ptrFromUintptr(base), off)
	switch n {
	case 1:
		return uintptr(*(*uint8)(p))
	case 2:
		return uintptr(*(*uint16)(p))
	case 3, 4:
		return uintptr(*(*uint32)(p))
	default:
		return *(*uintptr)(p)
	}
}

// declareByValue tells each loaded proc which of its arguments are by-value structs.
func declareByValue() {
	for _, d := range byValueDecls() {
		if p, ok := (*d.proc).(byValueProc); ok {
			p.setByValue(d.args)
		}
	}
}

// float32Proc is implemented by platform loaders for procedures whose native
// return type is float32. Proc.Call intentionally keeps the existing integer
// return contract for the rest of the WebGPU API; this narrow interface lets
// those procedures use the platform's floating-point return ABI instead.
type float32Proc interface {
	CallFloat32(args ...uintptr) (float32, error)
}

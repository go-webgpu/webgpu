package wgpu

import (
	"fmt"
	"structs"
	"unsafe"

	"github.com/gogpu/gputypes"
)

// InstanceDescriptor configures instance creation.
// Matches the gogpu/wgpu API for cross-project compatibility.
//
// Pass nil to CreateInstance for wgpu-native's defaults: all backends, and the
// instance flags of its build configuration.
type InstanceDescriptor struct {
	// Backends selects which GPU backends to enable, for example
	// gputypes.BackendsVulkan or gputypes.BackendsPrimary. Zero (BackendsNone) keeps
	// wgpu-native's default, all backends, as a nil descriptor does.
	Backends gputypes.Backends
	// Flags controls instance features like debug layers and validation; set flags
	// replace wgpu-native's defaults. Zero (InstanceFlagsNone) keeps the defaults of
	// the wgpu-native build, as a nil descriptor does.
	Flags gputypes.InstanceFlags
	// Display passes the platform display connection (X11 via Xlib, or Wayland)
	// to wgpu-native's GLES backend; the other backends ignore it. Zero means
	// none. The handle is the caller's C memory and must outlive the instance
	// and all its surfaces; nothing is pinned. Every surface created from the
	// instance must use the same connection.
	Display DisplayHandle
}

// instanceDescriptorWire is the FFI-compatible C-layout struct for wgpuCreateInstance.
// v29 layout: nextInChain(8)+requiredFeatureCount(8)+requiredFeatures(8)+requiredLimits(8) = 32 bytes.
// The v27 InstanceCapabilities/Features field is removed in v29.
type instanceDescriptorWire struct {
	_                    structs.HostLayout
	NextInChain          uintptr // *ChainedStruct
	RequiredFeatureCount uintptr // size_t
	RequiredFeatures     uintptr // *InstanceFeatureName (const)
	RequiredLimits       uintptr // *InstanceLimits (const, nullable)
}

// instanceExtrasWire is WGPUInstanceExtras (wgpu.h), chained to the instance
// descriptor to select backends and flags and to pass the display handle. The
// DX12 and GL fields stay zero, which wgpu-native reads as its defaults.
type instanceExtrasWire struct {
	_                       structs.HostLayout
	Chain                   ChainedStruct
	Backends                uint64 // WGPUInstanceBackend
	Flags                   uint64 // WGPUInstanceFlag
	Dx12ShaderCompiler      uint32
	Gles3MinorVersion       uint32
	GlFenceBehaviour        uint32
	_pad0                   [4]byte //nolint:unused // padding for FFI alignment
	DxcPath                 StringView
	DxcMaxShaderModel       uint32
	Dx12PresentationSystem  uint32
	BudgetForDeviceCreation uintptr // const uint8_t* (nullable)
	BudgetForDeviceLoss     uintptr // const uint8_t* (nullable)
	DisplayHandle           nativeDisplayHandleWire
}

// nativeDisplayHandleWire is WGPUNativeDisplayHandle (wgpu.h): a type tag and a
// 16-byte union of the Xlib, XCB and Wayland handles. Zero is
// WGPUNativeDisplayHandleType_None.
type nativeDisplayHandleWire struct {
	_    structs.HostLayout
	Type uint32
	_pad [4]byte //nolint:unused // padding for FFI alignment
	Data [16]byte
}

// InstanceLimits describes the limits required at instance creation.
// New in v29 — passed as RequiredLimits in instanceDescriptorWire.
type InstanceLimits struct {
	_                    structs.HostLayout
	NextInChain          uintptr // *ChainedStruct (nullable)
	TimedWaitAnyMaxCount uint64
}

// Bool is a WebGPU boolean (uint32).
type Bool uint32

const (
	// False is the WebGPU boolean false value (0).
	False Bool = 0
	// True is the WebGPU boolean true value (1).
	True Bool = 1
)

// ChainedStruct is used for struct chaining (both input and output).
// In v29 ChainedStructOut was unified with ChainedStruct — use ChainedStruct everywhere.
type ChainedStruct struct {
	_     structs.HostLayout
	Next  uintptr // *ChainedStruct
	SType uint32
}

// ChainedStructOut is kept for backward compatibility.
// Deprecated: Use ChainedStruct. In v29 there is no separate ChainedStructOut in C header.
type ChainedStructOut = ChainedStruct

// CreateInstance creates a new WebGPU instance.
// Pass nil for wgpu-native's default configuration (all backends). A descriptor
// with Backends, Flags or Display set chains WGPUInstanceExtras; unknown bits in
// Backends or Flags and a DisplayHandle with a nil pointer are an error.
func CreateInstance(desc *InstanceDescriptor) (*Instance, error) {
	if err := checkInit(); err != nil {
		return nil, err
	}

	// Convert Go-idiomatic descriptor to wire format.
	// When desc is nil, pass null to wgpu-native for default behavior.
	var pins ffiPins
	defer pins.unpin()
	var wirePtr uintptr
	var display DisplayHandle
	if desc != nil {
		display = desc.Display
		wire := instanceDescriptorWire{}
		// Backends, flags and the display handle travel in the wgpu-native
		// extension struct; with everything zero, nothing is chained and
		// wgpu-native uses its defaults.
		extras, chained, err := buildInstanceExtras(desc)
		if err != nil {
			return nil, err
		}
		if chained {
			wire.NextInChain = pins.ptr(unsafe.Pointer(&extras))
		}
		wirePtr = pins.ptr(unsafe.Pointer(&wire))
	}

	handle, _, _ := procCreateInstance.Call(wirePtr)
	if handle == 0 {
		return nil, &WGPUError{Op: "CreateInstance", Message: "failed to create instance"}
	}

	trackResource(handle, "Instance")
	return &Instance{handle: handle, display: display}, nil
}

// buildInstanceExtras builds WGPUInstanceExtras for the fields the descriptor
// carries. chained is false when every field is zero: then nothing goes on the
// nextInChain and wgpu-native uses its defaults, exactly as with a nil
// descriptor.
func buildInstanceExtras(desc *InstanceDescriptor) (extras instanceExtrasWire, chained bool, err error) {
	if desc.Backends == gputypes.BackendsNone && desc.Flags == gputypes.InstanceFlagsNone && desc.Display.IsZero() {
		return instanceExtrasWire{}, false, nil
	}
	backends, ok := toWGPUInstanceBackends(desc.Backends)
	if !ok {
		return instanceExtrasWire{}, false, &WGPUError{Op: "CreateInstance", Message: fmt.Sprintf("invalid backends %#x", desc.Backends)}
	}
	flags, ok := toWGPUInstanceFlags(desc.Flags)
	if !ok {
		return instanceExtrasWire{}, false, &WGPUError{Op: "CreateInstance", Message: fmt.Sprintf("invalid instance flags %#x", desc.Flags)}
	}
	display, err := desc.Display.wire()
	if err != nil {
		return instanceExtrasWire{}, false, err
	}
	return instanceExtrasWire{
		Chain:         ChainedStruct{SType: uint32(STypeInstanceExtras)},
		Backends:      backends,
		Flags:         flags,
		DisplayHandle: display,
	}, true, nil
}

// Release releases the instance resources.
func (i *Instance) Release() {
	if i.handle != 0 {
		untrackResource(i.handle)
		procInstanceRelease.Call(i.handle) //nolint:errcheck
		i.handle = 0
	}
}

// ProcessEvents processes pending async events.
func (i *Instance) ProcessEvents() {
	if i == nil || i.handle == 0 {
		return
	}
	procInstanceProcessEvents.Call(i.handle) //nolint:errcheck
}

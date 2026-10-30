package wgpu

// Go moves a goroutine stack when it grows (and may shrink it at a synchronous
// safe point). Only a Pointer converted to uintptr in the argument list of an
// assembly (or //go:uintptrescapes) function is kept on the heap and unmoved for the
// call (GOROOT src/unsafe/unsafe.go, rule 4). Proc.Call is an interface method with
// Go frames between the conversion and the syscall, so a stack object passed as
// uintptr can move before native code reads or writes it (gogpu LEAD-015).
//
// These tests stand in for native code with a Proc that grows the stack first and
// then writes through the pointer argument, as wgpu-native does for out-params.

import (
	"testing"
	"unsafe"

	"github.com/gogpu/gputypes"
)

// growStack uses ~256 KiB of stack, far beyond a new goroutine's 8 KiB, so the
// runtime copies the stack to a new location before it returns.
//
//go:noinline
func growStack(depth int) byte {
	var frame [4096]byte
	frame[depth%len(frame)] = byte(depth)
	if depth == 0 {
		return frame[0]
	}
	return growStack(depth-1) + frame[depth%len(frame)]
}

// stackGrowingProc grows the stack, then runs fn on the arguments.
type stackGrowingProc struct {
	fn func(args []uintptr) uintptr
}

func (p *stackGrowingProc) Call(args ...uintptr) (uintptr, uintptr, error) {
	growStack(64)
	return p.fn(args), 0, nil
}

// onFreshStack runs fn on a new goroutine, whose small initial stack must grow.
func onFreshStack(fn func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	<-done
}

func swapProc(t *testing.T, slot *Proc, p Proc) {
	t.Helper()
	saved := *slot
	*slot = p
	t.Cleanup(func() { *slot = saved })
}

func requireProcTable(t *testing.T) {
	t.Helper()
	if err := Init(); err != nil {
		t.Skipf("needs the wgpu-native library to load the proc table (set WGPU_NATIVE_PATH): %v", err)
	}
}

func TestABIStackGrowthAdapterInfoOutParam(t *testing.T) {
	requireProcTable(t)
	const vendorID = 0x10de
	swapProc(t, &procAdapterGetInfo, &stackGrowingProc{fn: func(args []uintptr) uintptr {
		(*AdapterInfo)(ptrFromUintptr(args[1])).VendorID = vendorID
		return uintptr(WGPUStatusSuccess)
	}})
	swapProc(t, &procAdapterInfoFreeMembers, &recordingProc{})

	var info *AdapterInfoGo
	var err error
	onFreshStack(func() {
		info, err = (&Adapter{handle: 0x1000}).Info()
	})
	if err != nil {
		t.Fatalf("Info failed: %v", err)
	}
	if info.VendorID != vendorID {
		t.Errorf("VendorID = %#x, want %#x: native code wrote into a moved stack", info.VendorID, vendorID)
	}
}

// nativeFeatures stands in for the C-allocated feature array; a package variable
// never moves.
var nativeFeatures = [1]FeatureName{FeatureNameDepthClipControl}

func writeSupportedFeatures(args []uintptr) {
	sf := (*SupportedFeatures)(ptrFromUintptr(args[1]))
	sf.FeatureCount = 1
	sf.Features = uintptr(unsafe.Pointer(&nativeFeatures[0]))
}

// TestABIStackGrowthOutParams covers every API whose out-param wgpu-native writes.
func TestABIStackGrowthOutParams(t *testing.T) {
	requireProcTable(t)
	const maxDim2D = 16384
	const textureHandle = 0x2000
	const usages = gputypes.TextureUsageRenderAttachment | gputypes.TextureUsageCopySrc

	tests := []struct {
		name  string
		proc  *Proc
		write func(args []uintptr) uintptr
		run   func(t *testing.T)
	}{
		{
			name: "Adapter.Features",
			proc: &procAdapterGetFeatures,
			write: func(args []uintptr) uintptr {
				writeSupportedFeatures(args)
				return 0
			},
			run: func(t *testing.T) {
				if got := (&Adapter{handle: 0x1000}).Features(); len(got) != 1 || got[0] != nativeFeatures[0] {
					t.Errorf("Features() = %v, want %v", got, nativeFeatures[:])
				}
			},
		},
		{
			name: "Device.Features",
			proc: &procDeviceGetFeatures,
			write: func(args []uintptr) uintptr {
				writeSupportedFeatures(args)
				return 0
			},
			run: func(t *testing.T) {
				if got := (&Device{handle: 0x1000}).Features(); len(got) != 1 || got[0] != nativeFeatures[0] {
					t.Errorf("Features() = %v, want %v", got, nativeFeatures[:])
				}
			},
		},
		{
			name: "AdapterLimits",
			proc: &procAdapterGetLimits,
			write: func(args []uintptr) uintptr {
				(*limitsWire)(ptrFromUintptr(args[1])).MaxTextureDimension2D = maxDim2D
				return uintptr(WGPUStatusSuccess)
			},
			run: func(t *testing.T) {
				if got := fetchAdapterLimits(0x1000).MaxTextureDimension2D; got != maxDim2D {
					t.Errorf("MaxTextureDimension2D = %d, want %d", got, maxDim2D)
				}
			},
		},
		{
			name: "DeviceLimits",
			proc: &procDeviceGetLimits,
			write: func(args []uintptr) uintptr {
				(*limitsWire)(ptrFromUintptr(args[1])).MaxTextureDimension2D = maxDim2D
				return uintptr(WGPUStatusSuccess)
			},
			run: func(t *testing.T) {
				if got := fetchDeviceLimits(0x1000).MaxTextureDimension2D; got != maxDim2D {
					t.Errorf("MaxTextureDimension2D = %d, want %d", got, maxDim2D)
				}
			},
		},
		{
			name: "Surface.GetCurrentTexture",
			proc: &procSurfaceGetCurrentTexture,
			write: func(args []uintptr) uintptr {
				st := (*surfaceTexture)(ptrFromUintptr(args[1]))
				st.texture = textureHandle
				st.status = SurfaceGetCurrentTextureStatusSuccessOptimal
				return 0
			},
			run: func(t *testing.T) {
				tex, _, err := (&Surface{handle: 0x1000}).GetCurrentTexture()
				if err != nil {
					t.Errorf("GetCurrentTexture failed: %v", err)
					return
				}
				if tex.Texture.handle != textureHandle {
					t.Errorf("texture handle = %#x, want %#x", tex.Texture.handle, textureHandle)
				}
			},
		},
		{
			name: "Surface.GetCapabilities",
			proc: &procSurfaceGetCapabilities,
			write: func(args []uintptr) uintptr {
				(*surfaceCapabilitiesWire)(ptrFromUintptr(args[2])).usages = uint64(usages)
				return uintptr(WGPUStatusSuccess)
			},
			run: func(t *testing.T) {
				caps, err := (&Surface{handle: 0x1000}).GetCapabilities(&Adapter{handle: 0x1000})
				if err != nil {
					t.Errorf("GetCapabilities failed: %v", err)
					return
				}
				if caps.Usages != usages {
					t.Errorf("Usages = %#x, want %#x", caps.Usages, usages)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			swapProc(t, tt.proc, &stackGrowingProc{fn: tt.write})
			swapProc(t, &procSupportedFeaturesFreeMembers, &recordingProc{})
			swapProc(t, &procSurfaceCapabilitiesFreeMembers, &recordingProc{})
			onFreshStack(func() { tt.run(t) })
		})
	}
}

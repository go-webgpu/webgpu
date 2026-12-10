//go:build darwin

package wgpu

import (
	"structs"
	"unsafe"
)

// surfaceSourceMetalLayer is the native structure for macOS surface creation - 24 bytes.
type surfaceSourceMetalLayer struct {
	_     structs.HostLayout
	chain ChainedStruct // 16 bytes: next (8) + sType (4) + padding (4)
	layer uintptr       // 8 bytes - CAMetalLayer*
}

// CreateSurfaceFromMetalLayer creates a surface from a CAMetalLayer.
// layer is the CAMetalLayer pointer from the native macOS view.
func (inst *Instance) CreateSurfaceFromMetalLayer(layer uintptr) (*Surface, error) {
	if err := checkInit(); err != nil {
		return nil, err
	}
	if inst == nil || inst.handle == 0 {
		return nil, &WGPUError{Op: "CreateSurface", Message: "instance is nil or released"}
	}

	// Build WGPUSurfaceSourceMetalLayer
	source := surfaceSourceMetalLayer{
		chain: ChainedStruct{
			Next:  0,
			SType: uint32(STypeSurfaceSourceMetalLayer),
		},
		layer: layer,
	}

	// Build WGPUSurfaceDescriptor with source chained
	var pins ffiPins
	defer pins.unpin()
	desc := surfaceDescriptor{
		nextInChain: pins.ptr(unsafe.Pointer(&source)),
		label:       EmptyStringView(),
	}

	handle, _, _ := procInstanceCreateSurface.Call(
		inst.handle,
		pins.ptr(unsafe.Pointer(&desc)),
	)
	if handle == 0 {
		return nil, &WGPUError{Op: "CreateSurface", Message: "failed to create surface"}
	}

	trackResource(handle, "Surface")
	return &Surface{handle: handle}, nil
}

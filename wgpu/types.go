package wgpu

import (
	"sync"
	"unsafe"
)

// ptrFromUintptr converts a uintptr to unsafe.Pointer without triggering go vet
// "possible misuse of unsafe.Pointer" warnings. This is the standard idiom for
// FFI code where uintptr values are C pointers not managed by Go's GC.
//
// This uses double-indirection: take the address of the local variable (rule 1),
// then reinterpret the bytes as an unsafe.Pointer.
//
//go:nosplit
func ptrFromUintptr(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

// Handle types — opaque wrappers around wgpu-native object pointers.
// Each type must be explicitly released via its Release method when no longer needed.

// Instance is the entry point to the WebGPU API.
// Create with [CreateInstance], release with [Instance.Release].
type Instance struct {
	handle  uintptr
	display DisplayHandle // from InstanceDescriptor.Display; surfaces must match it
}

// Adapter represents a physical GPU and its capabilities.
// Obtained via [Instance.RequestAdapter], release with [Adapter.Release].
type Adapter struct {
	handle uintptr
	limits Limits // cached at request time, returned by Limits() without FFI call

	// instance is the instance the adapter was requested from. It stays
	// unexported: it exists so the device can pump its callbacks through
	// Instance.ProcessEvents, not as public plumbing.
	instance *Instance
}

// Device is the logical connection to a GPU, used to create all other resources.
// Obtained via [Adapter.RequestDevice], release with [Device.Release].
type Device struct {
	handle uintptr
	limits Limits // cached at request time, returned by Limits() without FFI call

	// instance is the owning instance (set in RequestDevice); the pump for the
	// device-lost callback goes through Instance.ProcessEvents. Unexported and
	// with no accessor: the plumbing stays inside.
	instance *Instance
	// lostCallbackID keys the device in deviceLostCallbacks for the native
	// device-lost callback; 0 when no entry is bound.
	lostCallbackID uintptr

	// lostMu guards the one-way loss latch, the current registration and the
	// pending delivery. The callback is never invoked while it is held.
	lostMu       sync.Mutex
	lostInfo     DeviceLostInfo
	lost         bool
	lostCallback func(DeviceLostInfo)
	// lostPending reports that the current registration is owed one delivery,
	// made at the next observation point.
	lostPending bool

	// scopeMu guards scopeDepth, the mirror of the device's native scope
	// stack. It is never held across a native pop or the pop's callback:
	// wgpu-native aborts on a pop of an empty stack, so the depth is reserved
	// in Go before the native call.
	scopeMu    sync.Mutex
	scopeDepth int
}

// Queue is used to submit command buffers and write data to buffers/textures.
// Obtained via [Device.Queue], release with [Queue.Release].
type Queue struct {
	handle uintptr
	// device is the device the queue belongs to (set by Device.Queue); Submit
	// pumps the device callbacks through it.
	device *Device
}

// Buffer represents a block of GPU-accessible memory.
// Create with [Device.CreateBuffer], release with [Buffer.Release].
type Buffer struct {
	handle uintptr
	device *Device // retained for Map/Poll; set by CreateBuffer

	// Map state is tracked here, as wgpu-core does, because wgpu-native v29 leaves
	// wgpuBufferGetMapState unimplemented (calling it aborts the process).
	// mapGen identifies the current map request so a late callback from an
	// aborted request cannot overwrite a newer one. Guarded by mapMu.
	mapMu    sync.Mutex
	mapState BufferMapState // zero value means Unmapped
	mapGen   uint64
}

// Texture represents a GPU texture resource (1D, 2D, or 3D).
// Create with [Device.CreateTexture], release with [Texture.Release].
type Texture struct{ handle uintptr }

// TextureView is a view into a subset of a [Texture], used in bind groups and render passes.
// Create with [Texture.CreateView], release with [TextureView.Release].
type TextureView struct{ handle uintptr }

// Sampler defines how a shader samples a [Texture].
// Create with [Device.CreateSampler], release with [Sampler.Release].
type Sampler struct{ handle uintptr }

// ShaderModule holds compiled shader code (WGSL or SPIR-V).
// Create with [Device.CreateShaderModuleWGSL], release with [ShaderModule.Release].
type ShaderModule struct{ handle uintptr }

// BindGroupLayout defines the layout of resource bindings for a shader stage.
// Create with [Device.CreateBindGroupLayout], release with [BindGroupLayout.Release].
type BindGroupLayout struct{ handle uintptr }

// BindGroup binds actual GPU resources (buffers, textures, samplers) to shader slots.
// Create with [Device.CreateBindGroup], release with [BindGroup.Release].
type BindGroup struct{ handle uintptr }

// PipelineLayout defines the bind group layouts used by a pipeline.
// Create with [Device.CreatePipelineLayout], release with [PipelineLayout.Release].
type PipelineLayout struct{ handle uintptr }

// RenderPipeline is a compiled render pipeline configuration (shaders, vertex layout, blend state).
// Create with [Device.CreateRenderPipeline], release with [RenderPipeline.Release].
type RenderPipeline struct{ handle uintptr }

// ComputePipeline is a compiled compute pipeline configuration.
// Create with [Device.CreateComputePipeline], release with [ComputePipeline.Release].
type ComputePipeline struct{ handle uintptr }

// CommandEncoder records GPU commands into a [CommandBuffer].
// Create with [Device.CreateCommandEncoder], finalize with [CommandEncoder.Finish].
type CommandEncoder struct{ handle uintptr }

// CommandBuffer holds encoded GPU commands ready for submission via [Queue.Submit].
// Obtained from [CommandEncoder.Finish], release with [CommandBuffer.Release].
type CommandBuffer struct{ handle uintptr }

// RenderPassEncoder records draw commands within a render pass.
// Begin with [CommandEncoder.BeginRenderPass], end with [RenderPassEncoder.End].
type RenderPassEncoder struct{ handle uintptr }

// ComputePassEncoder records dispatch commands within a compute pass.
// Begin with [CommandEncoder.BeginComputePass], end with [ComputePassEncoder.End].
type ComputePassEncoder struct{ handle uintptr }

// Surface represents a platform window surface for presenting rendered frames.
// Create with platform-specific CreateSurface, release with [Surface.Release].
type Surface struct {
	handle uintptr
	// device is the device captured by Configure; Present pumps that device's
	// callbacks through it.
	device *Device
}

// QuerySet holds a set of GPU queries (occlusion or timestamp).
// Create with [Device.CreateQuerySet], release with [QuerySet.Release].
type QuerySet struct{ handle uintptr }

// RenderBundle is a pre-recorded set of render commands for efficient replay.
// Obtained from [RenderBundleEncoder.Finish], release with [RenderBundle.Release].
type RenderBundle struct{ handle uintptr }

// RenderBundleEncoder records render commands into a [RenderBundle].
// Create with [Device.CreateRenderBundleEncoder], finalize with [RenderBundleEncoder.Finish].
type RenderBundleEncoder struct{ handle uintptr }

// DrawIndirectArgs contains arguments for indirect (GPU-driven) draw calls.
// This struct must be written to a Buffer for use with DrawIndirect.
// Size: 16 bytes, must be aligned to 4 bytes.
type DrawIndirectArgs struct {
	VertexCount   uint32 // Number of vertices to draw
	InstanceCount uint32 // Number of instances to draw
	FirstVertex   uint32 // First vertex index
	FirstInstance uint32 // First instance index
}

// DrawIndexedIndirectArgs contains arguments for indirect indexed draw calls.
// This struct must be written to a Buffer for use with DrawIndexedIndirect.
// Size: 20 bytes, must be aligned to 4 bytes.
type DrawIndexedIndirectArgs struct {
	IndexCount    uint32 // Number of indices to draw
	InstanceCount uint32 // Number of instances to draw
	FirstIndex    uint32 // First index in the index buffer
	BaseVertex    int32  // Value added to vertex index before indexing into vertex buffer
	FirstInstance uint32 // First instance index
}

// DispatchIndirectArgs contains arguments for indirect compute dispatch.
// This struct must be written to a Buffer for use with DispatchWorkgroupsIndirect.
// Size: 12 bytes, must be aligned to 4 bytes.
type DispatchIndirectArgs struct {
	WorkgroupCountX uint32 // Number of workgroups in X dimension
	WorkgroupCountY uint32 // Number of workgroups in Y dimension
	WorkgroupCountZ uint32 // Number of workgroups in Z dimension
}

// Handle returns the underlying handle. For advanced use only.
func (i *Instance) Handle() uintptr { return i.handle }

// Handle returns the underlying handle. For advanced use only.
func (a *Adapter) Handle() uintptr { return a.handle }

// Handle returns the underlying handle. For advanced use only.
func (d *Device) Handle() uintptr { return d.handle }

// Handle returns the underlying handle. For advanced use only.
func (q *Queue) Handle() uintptr { return q.handle }

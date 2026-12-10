package wgpu

import (
	"fmt"
	"math"
	"structs"
	"unsafe"

	"github.com/gogpu/gputypes"
)

// DepthSliceUndefined is used for 2D textures in color attachments.
const DepthSliceUndefined uint32 = 0xFFFFFFFF

// buildColorAttachments converts the public attachments to the wire form.
func buildColorAttachments(atts []RenderPassColorAttachment) ([]renderPassColorAttachment, error) {
	native := make([]renderPassColorAttachment, len(atts))
	for i, ca := range atts {
		var viewHandle uintptr
		if ca.View != nil {
			viewHandle = ca.View.handle
		}
		var resolveHandle uintptr
		if ca.ResolveTarget != nil {
			resolveHandle = ca.ResolveTarget.handle
		}
		if err := validateColorAttachment(ca, i); err != nil {
			return nil, err
		}
		depthSlice := DepthSliceUndefined // CRITICAL for 2D textures!
		if ca.DepthSlice != nil {
			depthSlice = *ca.DepthSlice
		}
		native[i] = renderPassColorAttachment{
			nextInChain:   0,
			view:          viewHandle,
			depthSlice:    depthSlice,
			resolveTarget: resolveHandle,
			loadOp:        uint32(ca.LoadOp),
			storeOp:       uint32(ca.StoreOp),
			clearValue:    ca.ClearValue,
		}
	}
	return native, nil
}

// validateColorAttachment rejects ops wgpu-native would panic on. A nil view is
// a documented "hole" in the colorAttachments array (webgpu.h): wgpu-native
// skips the entry and never converts its ops, so they are not validated.
func validateColorAttachment(ca RenderPassColorAttachment, i int) error {
	// 0xFFFFFFFF is the wire's "undefined" sentinel; a caller passing it through
	// the pointer means something else, so reject it instead of reading it as
	// undefined. Checked before the hole shortcut so the rule is uniform.
	// Carries the validation filter like wgpu-core's own errors.
	if ca.DepthSlice != nil && *ca.DepthSlice == DepthSliceUndefined {
		return &WGPUError{Op: "BeginRenderPass", Type: ErrorTypeValidation,
			Message: fmt.Sprintf("attachment %d: DepthSlice must not be 0xFFFFFFFF; use nil for undefined", i)}
	}
	if ca.View == nil {
		return nil
	}
	// wgpu-native's map_store_op returns None for Undefined, and the call panics
	// across the C boundary; reject unknown values here.
	if ca.LoadOp != gputypes.LoadOpLoad && ca.LoadOp != gputypes.LoadOpClear {
		return &WGPUError{Op: "BeginRenderPass", Message: fmt.Sprintf("attachment %d: invalid load op %d", i, ca.LoadOp)}
	}
	if ca.StoreOp != gputypes.StoreOpStore && ca.StoreOp != gputypes.StoreOpDiscard {
		return &WGPUError{Op: "BeginRenderPass", Message: fmt.Sprintf("attachment %d: invalid store op %d", i, ca.StoreOp)}
	}
	return nil
}

// validateDepthStencilAttachment rejects ops wgpu-native would panic on. Unlike
// a color attachment, Undefined is legal here: the wire converts it to "no
// load/store" (a format without that aspect), and only a value outside the enum
// reaches the panicking map_store_op.
func validateDepthStencilAttachment(ds *RenderPassDepthStencilAttachment) error {
	if ds.View == nil {
		return &WGPUError{Op: "BeginRenderPass", Message: "depth attachment: view is nil"}
	}
	if ds.DepthLoadOp != gputypes.LoadOpUndefined && ds.DepthLoadOp != gputypes.LoadOpLoad && ds.DepthLoadOp != gputypes.LoadOpClear {
		return &WGPUError{Op: "BeginRenderPass", Message: fmt.Sprintf("depth attachment: invalid load op %d", ds.DepthLoadOp)}
	}
	if ds.DepthStoreOp != gputypes.StoreOpUndefined && ds.DepthStoreOp != gputypes.StoreOpStore && ds.DepthStoreOp != gputypes.StoreOpDiscard {
		return &WGPUError{Op: "BeginRenderPass", Message: fmt.Sprintf("depth attachment: invalid store op %d", ds.DepthStoreOp)}
	}
	if ds.StencilLoadOp != gputypes.LoadOpUndefined && ds.StencilLoadOp != gputypes.LoadOpLoad && ds.StencilLoadOp != gputypes.LoadOpClear {
		return &WGPUError{Op: "BeginRenderPass", Message: fmt.Sprintf("stencil attachment: invalid load op %d", ds.StencilLoadOp)}
	}
	if ds.StencilStoreOp != gputypes.StoreOpUndefined && ds.StencilStoreOp != gputypes.StoreOpStore && ds.StencilStoreOp != gputypes.StoreOpDiscard {
		return &WGPUError{Op: "BeginRenderPass", Message: fmt.Sprintf("stencil attachment: invalid store op %d", ds.StencilStoreOp)}
	}
	return nil
}

// TimestampLocationUndefined indicates no timestamp write at this location.
const TimestampLocationUndefined uint32 = 0xFFFFFFFF

// Color represents RGBA color with double precision.
type Color struct {
	_          structs.HostLayout
	R, G, B, A float64
}

// renderPassColorAttachment is the native structure for color attachments.
// Uses uint32 for LoadOp/StoreOp with wgpu-native converted values.
type renderPassColorAttachment struct {
	_             structs.HostLayout
	nextInChain   uintptr // 8 bytes
	view          uintptr // 8 bytes (WGPUTextureView)
	depthSlice    uint32  // 4 bytes - MUST be DepthSliceUndefined for 2D!
	_pad1         [4]byte //nolint:unused // 4 bytes padding
	resolveTarget uintptr // 8 bytes (WGPUTextureView, nullable)
	loadOp        uint32  // 4 bytes - wgpu-native converted value
	storeOp       uint32  // 4 bytes - wgpu-native converted value
	clearValue    Color   // 32 bytes (4 * float64)
}

// renderPassDescriptor is the native structure for render pass descriptor.
type renderPassDescriptor struct {
	_                      structs.HostLayout
	nextInChain            uintptr    // 8 bytes
	label                  StringView // 16 bytes
	colorAttachmentCount   uintptr    // 8 bytes (size_t)
	colorAttachments       uintptr    // 8 bytes (pointer to array)
	depthStencilAttachment uintptr    // 8 bytes (nullable)
	occlusionQuerySet      uintptr    // 8 bytes (nullable)
	timestampWrites        uintptr    // 8 bytes (nullable)
}

// RenderPassColorAttachment describes a color attachment for a render pass.
type RenderPassColorAttachment struct {
	View          *TextureView
	ResolveTarget *TextureView // For MSAA, nil otherwise
	LoadOp        gputypes.LoadOp
	StoreOp       gputypes.StoreOp
	ClearValue    Color
	// DepthSlice selects the slice for a 3D-view attachment. nil means
	// undefined (a 2D view); a non-nil 0xFFFFFFFF is an error, never read as
	// undefined. Setting it on a view that is not 3D is rejected by wgpu-core.
	DepthSlice *uint32
}

// RenderPassDepthStencilAttachment describes a depth/stencil attachment (user API).
type RenderPassDepthStencilAttachment struct {
	View              *TextureView
	DepthLoadOp       gputypes.LoadOp
	DepthStoreOp      gputypes.StoreOp
	DepthClearValue   float32
	DepthReadOnly     bool
	StencilLoadOp     gputypes.LoadOp
	StencilStoreOp    gputypes.StoreOp
	StencilClearValue uint32
	StencilReadOnly   bool
}

// renderPassDepthStencilAttachment is the native structure (48 bytes).
// v29 added nextInChain as the first field.
// Uses uint32 for LoadOp/StoreOp with wgpu-native converted values.
type renderPassDepthStencilAttachment struct {
	_                 structs.HostLayout
	nextInChain       uintptr
	view              uintptr
	depthLoadOp       uint32 // wgpu-native converted value
	depthStoreOp      uint32 // wgpu-native converted value
	depthClearValue   float32
	depthReadOnly     Bool
	stencilLoadOp     uint32 // wgpu-native converted value
	stencilStoreOp    uint32 // wgpu-native converted value
	stencilClearValue uint32
	stencilReadOnly   Bool
}

// passTimestampWrites is the native structure for v29 WGPUPassTimestampWrites.
// v29: nextInChain added as FIRST field; unifies former RenderPassTimestampWrites and ComputePassTimestampWrites.
// Layout: nextInChain(8) + querySet(8) + beginningOfPassWriteIndex(4) + endOfPassWriteIndex(4) = 24 bytes.
type passTimestampWrites struct {
	_                         structs.HostLayout
	nextInChain               uintptr // 8 bytes (NEW in v29)
	querySet                  uintptr // 8 bytes (WGPUQuerySet)
	beginningOfPassWriteIndex uint32  // 4 bytes
	endOfPassWriteIndex       uint32  // 4 bytes
}

// PassTimestampWrites describes timestamp writes for a render or compute pass.
// v29: Unified struct — replaces separate RenderPassTimestampWrites and ComputePassTimestampWrites.
type PassTimestampWrites struct {
	QuerySet                  *QuerySet
	BeginningOfPassWriteIndex uint32 // Use TimestampLocationUndefined to disable
	EndOfPassWriteIndex       uint32 // Use TimestampLocationUndefined to disable
}

// RenderPassTimestampWrites is a deprecated alias for PassTimestampWrites.
// Deprecated: Use PassTimestampWrites. Renamed in wgpu-native v29.
type RenderPassTimestampWrites = PassTimestampWrites

// RenderPassDescriptor describes a render pass.
type RenderPassDescriptor struct {
	Label                  string
	ColorAttachments       []RenderPassColorAttachment
	DepthStencilAttachment *RenderPassDepthStencilAttachment
	TimestampWrites        *RenderPassTimestampWrites
}

// BeginRenderPass begins a render pass.
// Returns an error if the FFI call fails, encoder is nil, or desc has no color attachments.
func (enc *CommandEncoder) BeginRenderPass(desc *RenderPassDescriptor) (*RenderPassEncoder, error) {
	if err := checkInit(); err != nil {
		return nil, err
	}
	if enc == nil || enc.handle == 0 {
		return nil, &WGPUError{Op: "BeginRenderPass", Message: "encoder is nil or released"}
	}
	if desc == nil {
		return nil, &WGPUError{Op: "BeginRenderPass", Message: "descriptor is nil"}
	}
	if len(desc.ColorAttachments) == 0 {
		return nil, &WGPUError{Op: "BeginRenderPass", Message: "no color attachments"}
	}

	var pins ffiPins
	defer pins.unpin()

	// Build native color attachments
	nativeColorAttachments, err := buildColorAttachments(desc.ColorAttachments)
	if err != nil {
		return nil, err
	}

	// Build depth/stencil attachment if present
	var depthStencilPtr uintptr
	if desc.DepthStencilAttachment != nil {
		if err := validateDepthStencilAttachment(desc.DepthStencilAttachment); err != nil {
			return nil, err
		}

		depthRO := False
		if desc.DepthStencilAttachment.DepthReadOnly {
			depthRO = True
		}
		stencilRO := False
		if desc.DepthStencilAttachment.StencilReadOnly {
			stencilRO = True
		}

		nativeDepthStencil := renderPassDepthStencilAttachment{
			view:              desc.DepthStencilAttachment.View.handle,
			depthLoadOp:       uint32(desc.DepthStencilAttachment.DepthLoadOp),
			depthStoreOp:      uint32(desc.DepthStencilAttachment.DepthStoreOp),
			depthClearValue:   desc.DepthStencilAttachment.DepthClearValue,
			depthReadOnly:     depthRO,
			stencilLoadOp:     uint32(desc.DepthStencilAttachment.StencilLoadOp),
			stencilStoreOp:    uint32(desc.DepthStencilAttachment.StencilStoreOp),
			stencilClearValue: desc.DepthStencilAttachment.StencilClearValue,
			stencilReadOnly:   stencilRO,
		}
		depthStencilPtr = pins.ptr(unsafe.Pointer(&nativeDepthStencil))
	}

	// Build timestamp writes if present (v29: passTimestampWrites with nextInChain)
	var timestampWritesPtr uintptr
	if desc.TimestampWrites != nil {
		nativeTimestampWrites := passTimestampWrites{
			nextInChain:               0,
			querySet:                  desc.TimestampWrites.QuerySet.handle,
			beginningOfPassWriteIndex: desc.TimestampWrites.BeginningOfPassWriteIndex,
			endOfPassWriteIndex:       desc.TimestampWrites.EndOfPassWriteIndex,
		}
		timestampWritesPtr = pins.ptr(unsafe.Pointer(&nativeTimestampWrites))
	}

	nativeDesc := renderPassDescriptor{
		nextInChain:            0,
		label:                  pins.stringView(desc.Label),
		colorAttachmentCount:   uintptr(len(nativeColorAttachments)),
		colorAttachments:       pinSlice(&pins, nativeColorAttachments),
		depthStencilAttachment: depthStencilPtr,
		occlusionQuerySet:      0,
		timestampWrites:        timestampWritesPtr,
	}

	handle, _, _ := procCommandEncoderBeginRenderPass.Call(
		enc.handle,
		pins.ptr(unsafe.Pointer(&nativeDesc)),
	)
	if handle == 0 {
		return nil, &WGPUError{Op: "BeginRenderPass", Message: "wgpu returned null handle"}
	}
	trackResource(handle, "RenderPassEncoder")
	return &RenderPassEncoder{handle: handle}, nil
}

// SetPipeline sets the render pipeline for this pass.
func (rpe *RenderPassEncoder) SetPipeline(pipeline *RenderPipeline) {
	mustInit()
	if rpe == nil || rpe.handle == 0 || pipeline == nil || pipeline.handle == 0 {
		return
	}
	procRenderPassEncoderSetPipeline.Call(rpe.handle, pipeline.handle) //nolint:errcheck
}

// SetBindGroup sets a bind group for this pass.
func (rpe *RenderPassEncoder) SetBindGroup(groupIndex uint32, group *BindGroup, dynamicOffsets []uint32) {
	mustInit()
	if rpe == nil || rpe.handle == 0 || group == nil || group.handle == 0 {
		return
	}

	var pins ffiPins
	defer pins.unpin()
	procRenderPassEncoderSetBindGroup.Call( //nolint:errcheck
		rpe.handle,
		uintptr(groupIndex),
		group.handle,
		uintptr(len(dynamicOffsets)),
		pinSlice(&pins, dynamicOffsets),
	)
}

// SetVertexBuffer sets a vertex buffer for this pass.
func (rpe *RenderPassEncoder) SetVertexBuffer(slot uint32, buffer *Buffer, offset, size uint64) {
	mustInit()
	if rpe == nil || rpe.handle == 0 || buffer == nil || buffer.handle == 0 {
		return
	}
	procRenderPassEncoderSetVertexBuffer.Call( //nolint:errcheck
		rpe.handle,
		uintptr(slot),
		buffer.handle,
		uintptr(offset),
		uintptr(size),
	)
}

// SetIndexBuffer sets the index buffer for this pass.
func (rpe *RenderPassEncoder) SetIndexBuffer(buffer *Buffer, format gputypes.IndexFormat, offset, size uint64) {
	mustInit()
	if rpe == nil || rpe.handle == 0 || buffer == nil || buffer.handle == 0 {
		return
	}
	procRenderPassEncoderSetIndexBuffer.Call( //nolint:errcheck
		rpe.handle,
		buffer.handle,
		uintptr(format),
		uintptr(offset),
		uintptr(size),
	)
}

// Draw draws primitives.
func (rpe *RenderPassEncoder) Draw(vertexCount, instanceCount, firstVertex, firstInstance uint32) {
	mustInit()
	if rpe == nil || rpe.handle == 0 {
		return
	}
	procRenderPassEncoderDraw.Call( //nolint:errcheck
		rpe.handle,
		uintptr(vertexCount),
		uintptr(instanceCount),
		uintptr(firstVertex),
		uintptr(firstInstance),
	)
}

// DrawIndexed draws indexed primitives.
func (rpe *RenderPassEncoder) DrawIndexed(indexCount, instanceCount, firstIndex uint32, baseVertex int32, firstInstance uint32) {
	mustInit()
	if rpe == nil || rpe.handle == 0 {
		return
	}
	procRenderPassEncoderDrawIndexed.Call( //nolint:errcheck
		rpe.handle,
		uintptr(indexCount),
		uintptr(instanceCount),
		uintptr(firstIndex),
		uintptr(baseVertex),
		uintptr(firstInstance),
	)
}

// DrawIndirect draws primitives using parameters from a GPU buffer.
// indirectBuffer must contain a DrawIndirectArgs structure:
//   - vertexCount (uint32)
//   - instanceCount (uint32)
//   - firstVertex (uint32)
//   - firstInstance (uint32)
func (rpe *RenderPassEncoder) DrawIndirect(indirectBuffer *Buffer, indirectOffset uint64) {
	mustInit()
	if rpe == nil || rpe.handle == 0 || indirectBuffer == nil || indirectBuffer.handle == 0 {
		return
	}
	procRenderPassEncoderDrawIndirect.Call( //nolint:errcheck
		rpe.handle,
		indirectBuffer.handle,
		uintptr(indirectOffset),
	)
}

// DrawIndexedIndirect draws indexed primitives using parameters from a GPU buffer.
// indirectBuffer must contain a DrawIndexedIndirectArgs structure:
//   - indexCount (uint32)
//   - instanceCount (uint32)
//   - firstIndex (uint32)
//   - baseVertex (int32)
//   - firstInstance (uint32)
func (rpe *RenderPassEncoder) DrawIndexedIndirect(indirectBuffer *Buffer, indirectOffset uint64) {
	mustInit()
	if rpe == nil || rpe.handle == 0 || indirectBuffer == nil || indirectBuffer.handle == 0 {
		return
	}
	procRenderPassEncoderDrawIndexedIndirect.Call( //nolint:errcheck
		rpe.handle,
		indirectBuffer.handle,
		uintptr(indirectOffset),
	)
}

// SetViewport sets the viewport used during the rasterization stage.
// x, y: top-left corner of the viewport in pixels
// width, height: dimensions of the viewport in pixels
// minDepth, maxDepth: depth range for the viewport (typically 0.0 to 1.0)
func (rpe *RenderPassEncoder) SetViewport(x, y, width, height, minDepth, maxDepth float32) {
	mustInit()
	if rpe == nil || rpe.handle == 0 {
		return
	}
	procRenderPassEncoderSetViewport.Call( //nolint:errcheck
		rpe.handle,
		uintptr(math.Float32bits(x)),
		uintptr(math.Float32bits(y)),
		uintptr(math.Float32bits(width)),
		uintptr(math.Float32bits(height)),
		uintptr(math.Float32bits(minDepth)),
		uintptr(math.Float32bits(maxDepth)),
	)
}

// SetScissorRect sets the scissor rectangle used during the rasterization stage.
// Pixels outside the scissor rectangle will be discarded.
// x, y: top-left corner of the scissor rectangle in pixels
// width, height: dimensions of the scissor rectangle in pixels
func (rpe *RenderPassEncoder) SetScissorRect(x, y, width, height uint32) {
	mustInit()
	if rpe == nil || rpe.handle == 0 {
		return
	}
	procRenderPassEncoderSetScissorRect.Call( //nolint:errcheck
		rpe.handle,
		uintptr(x),
		uintptr(y),
		uintptr(width),
		uintptr(height),
	)
}

// SetBlendConstant sets the blend constant color used by blend operations.
// Errors are reported via Device error scopes.
func (rpe *RenderPassEncoder) SetBlendConstant(color *Color) {
	mustInit()
	if rpe == nil || rpe.handle == 0 || color == nil {
		return
	}
	var pins ffiPins
	defer pins.unpin()
	procRenderPassEncoderSetBlendConstant.Call( //nolint:errcheck
		rpe.handle,
		pins.ptr(unsafe.Pointer(color)),
	)
}

// SetStencilReference sets the stencil reference value used by stencil operations.
func (rpe *RenderPassEncoder) SetStencilReference(reference uint32) {
	mustInit()
	if rpe == nil || rpe.handle == 0 {
		return
	}
	procRenderPassEncoderSetStencilReference.Call( //nolint:errcheck
		rpe.handle,
		uintptr(reference),
	)
}

// InsertDebugMarker inserts a single debug marker label into the render pass.
// This is useful for GPU debugging tools to identify specific command points.
func (rpe *RenderPassEncoder) InsertDebugMarker(markerLabel string) {
	mustInit()
	if rpe == nil || rpe.handle == 0 {
		return
	}
	if markerLabel == "" {
		return
	}
	var pins ffiPins
	defer pins.unpin()
	label := pins.stringView(markerLabel)
	procRenderPassEncoderInsertDebugMarker.Call( //nolint:errcheck
		rpe.handle,
		pins.ptr(unsafe.Pointer(&label)),
	)
}

// PushDebugGroup begins a labeled debug group in the render pass.
// Use PopDebugGroup to end the group. Groups can be nested.
func (rpe *RenderPassEncoder) PushDebugGroup(groupLabel string) {
	mustInit()
	if rpe == nil || rpe.handle == 0 {
		return
	}
	if groupLabel == "" {
		return
	}
	var pins ffiPins
	defer pins.unpin()
	label := pins.stringView(groupLabel)
	procRenderPassEncoderPushDebugGroup.Call( //nolint:errcheck
		rpe.handle,
		pins.ptr(unsafe.Pointer(&label)),
	)
}

// PopDebugGroup ends the current debug group in the render pass.
// Must match a preceding PushDebugGroup call.
func (rpe *RenderPassEncoder) PopDebugGroup() {
	mustInit()
	if rpe == nil || rpe.handle == 0 {
		return
	}
	procRenderPassEncoderPopDebugGroup.Call(rpe.handle) //nolint:errcheck
}

// End ends the render pass.
func (rpe *RenderPassEncoder) End() {
	mustInit()
	if rpe == nil || rpe.handle == 0 {
		return
	}
	procRenderPassEncoderEnd.Call(rpe.handle) //nolint:errcheck
}

// Release releases the render pass encoder.
func (rpe *RenderPassEncoder) Release() {
	if rpe.handle != 0 {
		untrackResource(rpe.handle)
		procRenderPassEncoderRelease.Call(rpe.handle) //nolint:errcheck
		rpe.handle = 0
	}
}

// Handle returns the underlying handle. For advanced use only.
func (rpe *RenderPassEncoder) Handle() uintptr { return rpe.handle }

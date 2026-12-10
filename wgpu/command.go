package wgpu

import (
	"structs"
	"unsafe"

	"github.com/gogpu/gputypes"
)

// CommandEncoderDescriptor describes a command encoder to create.
type CommandEncoderDescriptor struct {
	Label string
}

// commandEncoderDescriptorWire is the FFI-compatible C-layout struct for wgpu-native.
// nextInChain(8)+label(16) = 24 bytes.
type commandEncoderDescriptorWire struct {
	_           structs.HostLayout
	NextInChain uintptr    // *ChainedStruct
	Label       StringView // 16 bytes
}

// CommandBufferDescriptor describes a command buffer.
type CommandBufferDescriptor struct {
	_           structs.HostLayout
	NextInChain uintptr // *ChainedStruct
	Label       StringView
}

// ComputePassTimestampWrites is a deprecated alias for PassTimestampWrites.
// Deprecated: Use PassTimestampWrites. Renamed in wgpu-native v29.
type ComputePassTimestampWrites = PassTimestampWrites

// computePassDescriptorWire is the native FFI structure for ComputePassDescriptor.
// v29: timestampWrites field is *WGPUPassTimestampWrites (unified, not separate ComputePassTimestampWrites).
type computePassDescriptorWire struct {
	_               structs.HostLayout
	nextInChain     uintptr    // 8 bytes
	label           StringView // 16 bytes
	timestampWrites uintptr    // 8 bytes (*passTimestampWrites, nullable)
}

// ComputePassDescriptor describes a compute pass (user-facing API).
type ComputePassDescriptor struct {
	Label           string
	TimestampWrites *PassTimestampWrites // optional; use PassTimestampWrites (was ComputePassTimestampWrites)
}

// CreateCommandEncoder creates a command encoder.
// Returns an error if the FFI call fails or the device is nil.
func (d *Device) CreateCommandEncoder(desc *CommandEncoderDescriptor) (*CommandEncoder, error) {
	if err := checkInit(); err != nil {
		return nil, err
	}
	if d == nil || d.handle == 0 {
		return nil, &WGPUError{Op: "CreateCommandEncoder", Message: "device is nil or released"}
	}
	var pins ffiPins
	defer pins.unpin()
	var descPtr uintptr
	if desc != nil {
		wire := commandEncoderDescriptorWire{
			Label: pins.stringView(desc.Label),
		}
		descPtr = pins.ptr(unsafe.Pointer(&wire))
	}
	handle, _, _ := procDeviceCreateCommandEncoder.Call(
		d.handle,
		descPtr,
	)
	if handle == 0 {
		return nil, &WGPUError{Op: "CreateCommandEncoder", Message: "wgpu returned null handle"}
	}
	trackResource(handle, "CommandEncoder")
	return &CommandEncoder{handle: handle}, nil
}

// BeginComputePass begins a compute pass.
// Returns an error if the FFI call fails or the encoder is nil.
func (enc *CommandEncoder) BeginComputePass(desc *ComputePassDescriptor) (*ComputePassEncoder, error) {
	if err := checkInit(); err != nil {
		return nil, err
	}
	if enc == nil || enc.handle == 0 {
		return nil, &WGPUError{Op: "BeginComputePass", Message: "encoder is nil or released"}
	}

	var pins ffiPins
	defer pins.unpin()

	var wireDesc computePassDescriptorWire
	var wireTimestamp passTimestampWrites
	var descPtr uintptr

	if desc != nil {
		wireDesc.nextInChain = 0
		wireDesc.label = pins.stringView(desc.Label)
		if desc.TimestampWrites != nil {
			wireTimestamp = passTimestampWrites{
				nextInChain:               0,
				querySet:                  desc.TimestampWrites.QuerySet.handle,
				beginningOfPassWriteIndex: desc.TimestampWrites.BeginningOfPassWriteIndex,
				endOfPassWriteIndex:       desc.TimestampWrites.EndOfPassWriteIndex,
			}
			wireDesc.timestampWrites = pins.ptr(unsafe.Pointer(&wireTimestamp))
		}
		descPtr = pins.ptr(unsafe.Pointer(&wireDesc))
	}

	handle, _, _ := procCommandEncoderBeginComputePass.Call(
		enc.handle,
		descPtr,
	)
	if handle == 0 {
		return nil, &WGPUError{Op: "BeginComputePass", Message: "wgpu returned null handle"}
	}
	trackResource(handle, "ComputePassEncoder")
	return &ComputePassEncoder{handle: handle}, nil
}

// CopyBufferToBuffer copies data between buffers.
func (enc *CommandEncoder) CopyBufferToBuffer(src *Buffer, srcOffset uint64, dst *Buffer, dstOffset uint64, size uint64) {
	mustInit()
	if enc == nil || enc.handle == 0 || src == nil || src.handle == 0 || dst == nil || dst.handle == 0 {
		return
	}
	procCommandEncoderCopyBufferToBuffer.Call( //nolint:errcheck
		enc.handle,
		src.handle,
		uintptr(srcOffset),
		dst.handle,
		uintptr(dstOffset),
		uintptr(size),
	)
}

// ClearBuffer clears a region of a buffer to zeros.
// size = 0 means clear from offset to end of buffer.
func (enc *CommandEncoder) ClearBuffer(buffer *Buffer, offset, size uint64) {
	mustInit()
	if enc == nil || enc.handle == 0 || buffer == nil || buffer.handle == 0 {
		return
	}
	procCommandEncoderClearBuffer.Call( //nolint:errcheck
		enc.handle,
		buffer.handle,
		uintptr(offset),
		uintptr(size),
	)
}

// InsertDebugMarker inserts a single debug marker label.
// This is useful for GPU debugging tools to identify specific command points.
func (enc *CommandEncoder) InsertDebugMarker(markerLabel string) {
	mustInit()
	if enc == nil || enc.handle == 0 {
		return
	}
	if markerLabel == "" {
		return
	}
	var pins ffiPins
	defer pins.unpin()
	label := pins.stringView(markerLabel)
	procCommandEncoderInsertDebugMarker.Call( //nolint:errcheck
		enc.handle,
		pins.ptr(unsafe.Pointer(&label)),
	)
}

// PushDebugGroup begins a labeled debug group.
// Use PopDebugGroup to end the group. Groups can be nested.
func (enc *CommandEncoder) PushDebugGroup(groupLabel string) {
	mustInit()
	if enc == nil || enc.handle == 0 {
		return
	}
	if groupLabel == "" {
		return
	}
	var pins ffiPins
	defer pins.unpin()
	label := pins.stringView(groupLabel)
	procCommandEncoderPushDebugGroup.Call( //nolint:errcheck
		enc.handle,
		pins.ptr(unsafe.Pointer(&label)),
	)
}

// PopDebugGroup ends the current debug group.
// Must match a preceding PushDebugGroup call.
func (enc *CommandEncoder) PopDebugGroup() {
	mustInit()
	if enc == nil || enc.handle == 0 {
		return
	}
	procCommandEncoderPopDebugGroup.Call(enc.handle) //nolint:errcheck
}

// CopyBufferToTexture copies data from a buffer to a texture using low-level wire types.
// Errors are reported via Device error scopes, not as return values.
func (enc *CommandEncoder) CopyBufferToTexture(source *TexelCopyBufferInfo, destination *TexelCopyTextureInfo, copySize *gputypes.Extent3D) {
	mustInit()
	if enc == nil || enc.handle == 0 || source == nil || destination == nil || copySize == nil {
		return
	}
	var pins ffiPins
	defer pins.unpin()
	procCommandEncoderCopyBufferToTexture.Call( //nolint:errcheck
		enc.handle,
		pins.ptr(unsafe.Pointer(source)),
		pins.ptr(unsafe.Pointer(destination)),
		pins.ptr(unsafe.Pointer(copySize)),
	)
}

// CopyTextureToBuffer copies data from a texture to a buffer.
// Accepts gogpu/wgpu-compatible types: src *Texture, dst *Buffer, regions []BufferTextureCopy.
// Each region specifies the buffer layout, texture subresource origin, and copy extent.
// Errors are reported via Device error scopes, not as return values.
func (enc *CommandEncoder) CopyTextureToBuffer(src *Texture, dst *Buffer, regions []BufferTextureCopy) {
	mustInit()
	if enc == nil || enc.handle == 0 || src == nil || dst == nil || len(regions) == 0 {
		return
	}
	var pins ffiPins
	defer pins.unpin()
	for i := range regions {
		r := &regions[i]
		srcWire := r.TextureBase.toWire()
		dstWire := TexelCopyBufferInfo{
			Layout: TexelCopyBufferLayout{
				Offset:       r.BufferLayout.Offset,
				BytesPerRow:  r.BufferLayout.BytesPerRow,
				RowsPerImage: r.BufferLayout.RowsPerImage,
			},
			Buffer: dst.handle,
		}
		size := r.Size
		procCommandEncoderCopyTextureToBuffer.Call( //nolint:errcheck
			enc.handle,
			pins.ptr(unsafe.Pointer(&srcWire)),
			pins.ptr(unsafe.Pointer(&dstWire)),
			pins.ptr(unsafe.Pointer(&size)),
		)
	}
}

// CopyTextureToBufferRaw copies data from a texture to a buffer using low-level wire types.
// Prefer [CopyTextureToBuffer] for new code.
func (enc *CommandEncoder) CopyTextureToBufferRaw(source *TexelCopyTextureInfo, destination *TexelCopyBufferInfo, copySize *gputypes.Extent3D) {
	mustInit()
	if enc == nil || enc.handle == 0 || source == nil || destination == nil || copySize == nil {
		return
	}
	var pins ffiPins
	defer pins.unpin()
	procCommandEncoderCopyTextureToBuffer.Call( //nolint:errcheck
		enc.handle,
		pins.ptr(unsafe.Pointer(source)),
		pins.ptr(unsafe.Pointer(destination)),
		pins.ptr(unsafe.Pointer(copySize)),
	)
}

// CopyTextureToTexture copies data from one texture to another.
// Accepts gogpu/wgpu-compatible types: src *Texture, dst *Texture, regions []TextureCopy.
// Each region specifies the source and destination subresource origins and copy extent.
// Errors are reported via Device error scopes, not as return values.
func (enc *CommandEncoder) CopyTextureToTexture(src, dst *Texture, regions []TextureCopy) {
	mustInit()
	if enc == nil || enc.handle == 0 || src == nil || dst == nil || len(regions) == 0 {
		return
	}
	var pins ffiPins
	defer pins.unpin()
	for i := range regions {
		r := &regions[i]
		srcWire := r.Source.toWire()
		dstWire := r.Destination.toWire()
		size := r.Size
		procCommandEncoderCopyTextureToTexture.Call( //nolint:errcheck
			enc.handle,
			pins.ptr(unsafe.Pointer(&srcWire)),
			pins.ptr(unsafe.Pointer(&dstWire)),
			pins.ptr(unsafe.Pointer(&size)),
		)
	}
}

// CopyTextureToTextureRaw copies data from one texture to another using low-level wire types.
// Prefer [CopyTextureToTexture] for new code.
func (enc *CommandEncoder) CopyTextureToTextureRaw(source *TexelCopyTextureInfo, destination *TexelCopyTextureInfo, copySize *gputypes.Extent3D) {
	mustInit()
	if enc == nil || enc.handle == 0 || source == nil || destination == nil || copySize == nil {
		return
	}
	var pins ffiPins
	defer pins.unpin()
	procCommandEncoderCopyTextureToTexture.Call( //nolint:errcheck
		enc.handle,
		pins.ptr(unsafe.Pointer(source)),
		pins.ptr(unsafe.Pointer(destination)),
		pins.ptr(unsafe.Pointer(copySize)),
	)
}

// Finish finishes recording and returns a command buffer.
// The optional desc argument allows setting a label; pass nothing for defaults.
// This variadic signature matches the gogpu/wgpu API for compatibility.
// Returns an error if the FFI call fails or the encoder is nil.
func (enc *CommandEncoder) Finish(desc ...*CommandBufferDescriptor) (*CommandBuffer, error) {
	if err := checkInit(); err != nil {
		return nil, err
	}
	if enc == nil || enc.handle == 0 {
		return nil, &WGPUError{Op: "CommandEncoder.Finish", Message: "encoder is nil or released"}
	}
	var pins ffiPins
	defer pins.unpin()
	var descPtr uintptr
	if len(desc) > 0 && desc[0] != nil {
		descPtr = pins.ptr(unsafe.Pointer(desc[0]))
	}
	handle, _, _ := procCommandEncoderFinish.Call(
		enc.handle,
		descPtr,
	)
	if handle == 0 {
		return nil, &WGPUError{Op: "CommandEncoder.Finish", Message: "wgpu returned null handle"}
	}
	trackResource(handle, "CommandBuffer")
	return &CommandBuffer{handle: handle}, nil
}

// Release releases the command encoder.
func (enc *CommandEncoder) Release() {
	if enc.handle != 0 {
		untrackResource(enc.handle)
		procCommandEncoderRelease.Call(enc.handle) //nolint:errcheck
		enc.handle = 0
	}
}

// WriteTimestamp writes a timestamp to a query.
// Note: This is a wgpu-native extension. Prefer pass-level timestamps
// via RenderPassTimestampWrites or ComputePassTimestampWrites when possible.
func (enc *CommandEncoder) WriteTimestamp(querySet *QuerySet, queryIndex uint32) {
	mustInit()
	if enc == nil || enc.handle == 0 || querySet == nil || querySet.handle == 0 {
		return
	}
	procCommandEncoderWriteTimestamp.Call( //nolint:errcheck
		enc.handle,
		querySet.handle,
		uintptr(queryIndex),
	)
}

// ResolveQuerySet resolves query results to a buffer.
// The buffer must have BufferUsageQueryResolve usage.
func (enc *CommandEncoder) ResolveQuerySet(querySet *QuerySet, firstQuery, queryCount uint32, destination *Buffer, destinationOffset uint64) {
	mustInit()
	if enc == nil || enc.handle == 0 || querySet == nil || querySet.handle == 0 || destination == nil || destination.handle == 0 {
		return
	}
	procCommandEncoderResolveQuerySet.Call( //nolint:errcheck
		enc.handle,
		querySet.handle,
		uintptr(firstQuery),
		uintptr(queryCount),
		destination.handle,
		uintptr(destinationOffset),
	)
}

// Handle returns the underlying handle.
func (enc *CommandEncoder) Handle() uintptr { return enc.handle }

// SetPipeline sets the compute pipeline.
func (cpe *ComputePassEncoder) SetPipeline(pipeline *ComputePipeline) {
	mustInit()
	if cpe == nil || cpe.handle == 0 || pipeline == nil || pipeline.handle == 0 {
		return
	}
	procComputePassEncoderSetPipeline.Call( //nolint:errcheck
		cpe.handle,
		pipeline.handle,
	)
}

// SetBindGroup sets a bind group.
func (cpe *ComputePassEncoder) SetBindGroup(groupIndex uint32, group *BindGroup, dynamicOffsets []uint32) {
	mustInit()
	if cpe == nil || cpe.handle == 0 || group == nil || group.handle == 0 {
		return
	}
	var pins ffiPins
	defer pins.unpin()
	procComputePassEncoderSetBindGroup.Call( //nolint:errcheck
		cpe.handle,
		uintptr(groupIndex),
		group.handle,
		uintptr(len(dynamicOffsets)),
		pinSlice(&pins, dynamicOffsets),
	)
}

// DispatchWorkgroups dispatches compute work.
func (cpe *ComputePassEncoder) DispatchWorkgroups(x, y, z uint32) {
	mustInit()
	if cpe == nil || cpe.handle == 0 {
		return
	}
	procComputePassEncoderDispatchWorkgroups.Call( //nolint:errcheck
		cpe.handle,
		uintptr(x),
		uintptr(y),
		uintptr(z),
	)
}

// DispatchWorkgroupsIndirect dispatches compute work using parameters from a GPU buffer.
// indirectBuffer must contain a DispatchIndirectArgs structure:
//   - workgroupCountX (uint32)
//   - workgroupCountY (uint32)
//   - workgroupCountZ (uint32)
func (cpe *ComputePassEncoder) DispatchWorkgroupsIndirect(indirectBuffer *Buffer, indirectOffset uint64) {
	mustInit()
	if cpe == nil || cpe.handle == 0 || indirectBuffer == nil || indirectBuffer.handle == 0 {
		return
	}
	procComputePassEncoderDispatchWorkgroupsIndirect.Call( //nolint:errcheck
		cpe.handle,
		indirectBuffer.handle,
		uintptr(indirectOffset),
	)
}

// End ends the compute pass.
func (cpe *ComputePassEncoder) End() {
	mustInit()
	if cpe == nil || cpe.handle == 0 {
		return
	}
	procComputePassEncoderEnd.Call(cpe.handle) //nolint:errcheck
}

// Release releases the compute pass encoder.
func (cpe *ComputePassEncoder) Release() {
	if cpe.handle != 0 {
		untrackResource(cpe.handle)
		procComputePassEncoderRelease.Call(cpe.handle) //nolint:errcheck
		cpe.handle = 0
	}
}

// Handle returns the underlying handle.
func (cpe *ComputePassEncoder) Handle() uintptr { return cpe.handle }

// Submit submits command buffers for execution.
// Returns the submission index (uint64) and nil on success. The submission
// index can be used with Device.Poll to track when work completes.
// Matches gogpu/wgpu Queue.Submit(commands ...*CommandBuffer) (uint64, error).
//
// Submit is one of the device's observation points: a device loss the binding
// has already latched is delivered to the Device.SetLostCallback registration
// before the native submit. wgpu-native v29 routes any device error in
// wgpuQueueSubmit through a fatal path (src/lib.rs:3034), so a loss that only
// the submit would discover can abort the process; delivering first keeps an
// already-reported loss from being lost to that abort.
func (q *Queue) Submit(commands ...*CommandBuffer) (uint64, error) {
	mustInit()
	if q == nil || q.handle == 0 || len(commands) == 0 {
		return 0, nil
	}
	if q.device != nil {
		q.device.deliverLost()
	}
	if q.handle == 0 || (q.device != nil && q.device.handle == 0) {
		// The lost callback released the queue or the device; answer as for a
		// released object and do not call into native with a zero handle.
		return 0, nil
	}
	handles := make([]uintptr, len(commands))
	for i, cmd := range commands {
		if cmd != nil {
			handles[i] = cmd.handle
		}
	}
	// wgpuQueueSubmitForIndex is a wgpu-native extension that returns WGPUSubmissionIndex (uint64).
	// This enables callers to poll for GPU completion of a specific submission.
	var pins ffiPins
	defer pins.unpin()
	submissionIndex, _, _ := procQueueSubmitForIndex.Call(
		q.handle,
		uintptr(len(handles)),
		pinSlice(&pins, handles),
	)
	return uint64(submissionIndex), nil
}

// GetTimestampPeriod returns the duration of one GPU timestamp tick in
// nanoseconds, as reported by wgpu-native. It returns zero for a nil or
// released queue, or when the native call is unavailable.
func (q *Queue) GetTimestampPeriod() float32 {
	if q == nil || q.handle == 0 {
		return 0
	}
	if procQueueGetTimestampPeriod == nil {
		return 0
	}

	proc, ok := procQueueGetTimestampPeriod.(float32Proc)
	if !ok {
		return 0
	}
	period, err := proc.CallFloat32(q.handle)
	if err != nil {
		return 0
	}
	return period
}

// Release releases the command buffer.
func (cb *CommandBuffer) Release() {
	if cb.handle != 0 {
		untrackResource(cb.handle)
		procCommandBufferRelease.Call(cb.handle) //nolint:errcheck
		cb.handle = 0
	}
}

// Handle returns the underlying handle.
func (cb *CommandBuffer) Handle() uintptr { return cb.handle }

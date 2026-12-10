package wgpu

import (
	"context"
	"fmt"
	"structs"
	"sync"
	"unsafe"

	"github.com/go-webgpu/goffi/ffi"
	"github.com/gogpu/gputypes"
)

const (
	// mappedRangeOffsetAlignment is WebGPU's MAP_ALIGNMENT: the offset of a
	// mapped range must be a multiple of 8.
	mappedRangeOffsetAlignment = 8
	// mappedRangeSizeAlignment is WebGPU's COPY_BUFFER_ALIGNMENT: the size of a
	// mapped range must be a multiple of 4.
	mappedRangeSizeAlignment = 4
)

// MapMode specifies the mapping mode for MapAsync.
type MapMode uint64

const (
	// MapModeNone indicates no mapping mode (default).
	MapModeNone MapMode = 0x0000000000000000
	// MapModeRead maps the buffer for reading via GetMappedRange.
	MapModeRead MapMode = 0x0000000000000001
	// MapModeWrite maps the buffer for writing via GetMappedRange.
	MapModeWrite MapMode = 0x0000000000000002
)

// MapAsyncStatus is the status returned by MapAsync callback.
type MapAsyncStatus uint32

const (
	// MapAsyncStatusSuccess indicates the buffer was successfully mapped.
	MapAsyncStatusSuccess MapAsyncStatus = 0x00000001
	// MapAsyncStatusCallbackCancelled indicates the callback was cancelled.
	MapAsyncStatusCallbackCancelled MapAsyncStatus = 0x00000002
	// MapAsyncStatusError indicates a mapping error occurred.
	MapAsyncStatusError MapAsyncStatus = 0x00000003
	// MapAsyncStatusAborted indicates the mapping was aborted (e.g., buffer destroyed).
	MapAsyncStatusAborted MapAsyncStatus = 0x00000004

	// Deprecated: use MapAsyncStatusCallbackCancelled.
	MapAsyncStatusInstanceDropped = MapAsyncStatusCallbackCancelled
)

// BufferMapCallbackInfo holds callback configuration for MapAsync.
type BufferMapCallbackInfo struct {
	_           structs.HostLayout
	NextInChain uintptr // *ChainedStruct
	Mode        CallbackMode
	Callback    uintptr // Function pointer
	Userdata1   uintptr
	Userdata2   uintptr
}

// mapRequest holds state for an async map request.
type mapRequest struct {
	done    chan struct{}
	status  MapAsyncStatus
	message string

	// buf and gen link the request to the buffer's tracked map state; tracked is
	// false when the buffer was not Unmapped at MapAsync time (wgpu-native fails
	// such a request, and the existing state must stay).
	buf     *Buffer
	gen     uint64
	tracked bool
}

var (
	// mapRequests is the global registry for pending map requests.
	// Protected by mapRequestsMu for concurrent access.
	mapRequests   = make(map[uintptr]*mapRequest)
	mapRequestsMu sync.Mutex
	mapRequestID  uintptr

	// mapCallbackPtr is the callback function pointer (created once).
	// Protected by mapCallbackOnce for concurrent initialization.
	mapCallbackPtr  uintptr
	mapCallbackOnce sync.Once
)

// handleMapCallback completes a request after the platform callback entry
// normalizes the ABI-specific WGPUStringView representation.
func handleMapCallback(status uintptr, message StringView, userdata1 uintptr) uintptr {
	// Find and complete the request
	mapRequestsMu.Lock()
	req, ok := mapRequests[userdata1]
	if ok {
		delete(mapRequests, userdata1)
	}
	mapRequestsMu.Unlock()

	if ok && req != nil {
		req.status = MapAsyncStatus(status)
		req.message = stringViewToString(message)
		// Resolve the tracked state before close, so a waiter sees Mapped.
		if req.tracked {
			req.buf.mapStateResolve(req.gen, req.status == MapAsyncStatusSuccess)
		}
		close(req.done)
	}
	return 0
}

// mapStateBegin moves an Unmapped buffer to Pending for a new map request and
// returns the request's generation. ok is false if the buffer is already Pending
// or Mapped.
func (b *Buffer) mapStateBegin() (gen uint64, ok bool) {
	b.mapMu.Lock()
	defer b.mapMu.Unlock()
	if b.mapState != 0 && b.mapState != BufferMapStateUnmapped {
		return 0, false
	}
	b.mapGen++
	b.mapState = BufferMapStatePending
	return b.mapGen, true
}

// mapStateResolve records the outcome of the map request with generation gen.
// A stale request (the buffer was unmapped, destroyed or mapped again since) is ignored.
func (b *Buffer) mapStateResolve(gen uint64, success bool) {
	b.mapMu.Lock()
	defer b.mapMu.Unlock()
	if gen != b.mapGen || b.mapState != BufferMapStatePending {
		return
	}
	if success {
		b.mapState = BufferMapStateMapped
	} else {
		b.mapState = BufferMapStateUnmapped
	}
}

// mapStateSet sets the state directly (MappedAtCreation, Unmap, Destroy, Release)
// and invalidates any pending request.
func (b *Buffer) mapStateSet(state BufferMapState) {
	b.mapMu.Lock()
	defer b.mapMu.Unlock()
	b.mapGen++
	b.mapState = state
}

// initMapCallback creates the platform-correct C callback function pointer.
func initMapCallback() {
	mapCallbackPtr = ffi.NewCallback(mapCallbackEntry)
}

// BufferDescriptor describes a GPU buffer to create.
type BufferDescriptor struct {
	Label            string               // Buffer label for debugging
	Usage            gputypes.BufferUsage // How the buffer will be used
	Size             uint64               // Size in bytes
	MappedAtCreation bool                 // If true, buffer is mapped when created
}

// bufferDescriptorWire is the FFI-compatible C-layout struct for wgpu-native.
// CRITICAL: layout must match WGPUBufferDescriptor exactly.
// nextInChain(8)+label(16)+usage(8)+size(8)+mappedAtCreation(4)+pad(4) = 48 bytes.
type bufferDescriptorWire struct {
	_                structs.HostLayout
	NextInChain      uintptr              // *ChainedStruct
	Label            StringView           // Buffer label for debugging
	Usage            gputypes.BufferUsage // How the buffer will be used
	Size             uint64               // Size in bytes
	MappedAtCreation Bool                 // If true, buffer is mapped when created
	_pad             [4]byte              //nolint:unused // padding for FFI alignment
}

// CreateBuffer creates a new GPU buffer.
// Returns an error if the FFI call fails or the device/descriptor is nil.
func (d *Device) CreateBuffer(desc *BufferDescriptor) (*Buffer, error) {
	if err := checkInit(); err != nil {
		return nil, err
	}
	if d == nil || d.handle == 0 {
		return nil, &WGPUError{Op: "CreateBuffer", Message: "device is nil or released"}
	}
	if desc == nil {
		return nil, &WGPUError{Op: "CreateBuffer", Message: "descriptor is nil"}
	}
	var pins ffiPins
	defer pins.unpin()
	wire := bufferDescriptorWire{
		Label:            pins.stringView(desc.Label),
		Usage:            desc.Usage,
		Size:             desc.Size,
		MappedAtCreation: boolToWGPU(desc.MappedAtCreation),
	}
	handle, _, _ := procDeviceCreateBuffer.Call(
		d.handle,
		pins.ptr(unsafe.Pointer(&wire)),
	)
	if handle == 0 {
		return nil, &WGPUError{Op: "CreateBuffer", Message: "wgpu returned null handle"}
	}
	trackResource(handle, "Buffer")
	b := &Buffer{handle: handle, device: d}
	if desc.MappedAtCreation {
		b.mapState = BufferMapStateMapped
	}
	return b, nil
}

// GetMappedRange returns a pointer to the mapped buffer data.
// The buffer must be mapped (either via MapAsync or MappedAtCreation).
// offset and size specify the range to access.
// Returns nil if the buffer is not mapped or the range is invalid.
func (b *Buffer) GetMappedRange(offset, size uint64) unsafe.Pointer {
	mustInit()
	if b == nil || b.handle == 0 {
		return nil
	}
	if err := b.validateMappedRange(offset, size); err != nil {
		return nil
	}
	ptr, _, _ := procBufferGetMappedRange.Call(
		b.handle,
		uintptr(offset),
		uintptr(size),
	)
	if ptr == 0 {
		return nil
	}
	return ptrFromUintptr(ptr)
}

// Unmap unmaps the buffer, making the mapped memory inaccessible.
// For buffers created with MappedAtCreation, this commits the data to the GPU.
// Returns nil on success. Matches gogpu/wgpu Buffer.Unmap() error signature.
func (b *Buffer) Unmap() error {
	mustInit()
	if b == nil || b.handle == 0 {
		return nil
	}
	procBufferUnmap.Call(b.handle) //nolint:errcheck
	// Unmapping a Pending buffer aborts its request; the late callback is stale.
	b.mapStateSet(BufferMapStateUnmapped)
	// wgpu-native returns void for wgpuBufferUnmap; always nil per WebGPU spec.
	return nil
}

// validateMappedRange reports why [offset, offset+size) cannot be requested
// from wgpu-native. wgpuBufferGetMappedRange turns every error into a fatal
// panic across the C boundary (handle_error_fatal), so the checks run in Go
// first: the buffer must be mapped, the offset a multiple of 8, the size a
// multiple of 4, and the range inside the buffer.
func (b *Buffer) validateMappedRange(offset, size uint64) error {
	if b.MapState() != BufferMapStateMapped {
		return &WGPUError{Op: "Buffer.GetMappedRange", Message: "buffer is not mapped"}
	}
	if offset%mappedRangeOffsetAlignment != 0 {
		return &WGPUError{Op: "Buffer.GetMappedRange", Message: fmt.Sprintf("offset %d is not a multiple of %d", offset, mappedRangeOffsetAlignment)}
	}
	if size%mappedRangeSizeAlignment != 0 {
		return &WGPUError{Op: "Buffer.GetMappedRange", Message: fmt.Sprintf("size %d is not a multiple of %d", size, mappedRangeSizeAlignment)}
	}
	if total := b.Size(); offset > total || size > total-offset {
		return &WGPUError{Op: "Buffer.GetMappedRange", Message: fmt.Sprintf("range [%d, %d) exceeds the buffer size %d", offset, offset+size, total)}
	}
	return nil
}

// Size returns the size of the buffer in bytes.
func (b *Buffer) Size() uint64 {
	mustInit()
	if b == nil || b.handle == 0 {
		return 0
	}
	size, _, _ := procBufferGetSize.Call(b.handle)
	return uint64(size)
}

// MapAsyncBlocking maps a buffer for reading or writing, blocking until complete.
// Deprecated: Use [Buffer.Map] for blocking mapping or [Buffer.MapAsync] for non-blocking.
// This method is retained for backward compatibility.
func (b *Buffer) MapAsyncBlocking(device *Device, mode MapMode, offset, size uint64) error {
	if device != nil && b.device == nil {
		b.device = device
	}
	return b.Map(context.Background(), mode, offset, size)
}

// Destroy destroys the buffer, making it invalid.
func (b *Buffer) Destroy() {
	mustInit()
	if b.handle != 0 {
		procBufferDestroy.Call(b.handle) //nolint:errcheck
		b.mapStateSet(BufferMapStateUnmapped)
	}
}

// Release releases the buffer reference.
func (b *Buffer) Release() {
	if b.handle != 0 {
		untrackResource(b.handle)
		procBufferRelease.Call(b.handle) //nolint:errcheck
		b.handle = 0
		b.mapStateSet(BufferMapStateUnmapped)
	}
}

// WriteBuffer writes data to a buffer.
// Returns nil on success. In this FFI implementation errors are surfaced through
// the Device uncaptured-error callback; the signature matches gogpu/wgpu for API compatibility.
func (q *Queue) WriteBuffer(buffer *Buffer, offset uint64, data []byte) error {
	mustInit()
	if q == nil || q.handle == 0 || buffer == nil || buffer.handle == 0 || len(data) == 0 {
		return nil
	}
	var pins ffiPins
	defer pins.unpin()
	procQueueWriteBuffer.Call( //nolint:errcheck
		q.handle,
		buffer.handle,
		uintptr(offset),
		pinSlice(&pins, data),
		uintptr(len(data)),
	)
	return nil
}

// WriteBufferTyped writes typed data to a buffer.
// The data pointer should point to the first element, size is total byte size.
func (q *Queue) WriteBufferRaw(buffer *Buffer, offset uint64, data unsafe.Pointer, size uint64) {
	mustInit()
	if q == nil || q.handle == 0 || buffer == nil || buffer.handle == 0 || size == 0 {
		return
	}
	var pins ffiPins
	defer pins.unpin()
	procQueueWriteBuffer.Call( //nolint:errcheck
		q.handle,
		buffer.handle,
		uintptr(offset),
		pins.ptr(data),
		uintptr(size),
	)
}

// Usage returns the usage flags of this buffer.
func (b *Buffer) Usage() gputypes.BufferUsage {
	mustInit()
	if b == nil || b.handle == 0 {
		return gputypes.BufferUsageNone
	}
	usage, _, _ := procBufferGetUsage.Call(b.handle)
	return gputypes.BufferUsage(usage)
}

// MapState returns the current mapping state of this buffer.
//
// The state is tracked in Go from CreateBuffer (MappedAtCreation), MapAsync/Map,
// their completion, Unmap, Destroy and Release, without a native call:
// wgpu-native v29 leaves wgpuBufferGetMapState unimplemented.
func (b *Buffer) MapState() BufferMapState {
	if b == nil || b.handle == 0 {
		return BufferMapStateUnmapped
	}
	b.mapMu.Lock()
	defer b.mapMu.Unlock()
	if b.mapState == 0 {
		return BufferMapStateUnmapped
	}
	return b.mapState
}

// Handle returns the underlying handle. For advanced use only.
func (b *Buffer) Handle() uintptr { return b.handle }

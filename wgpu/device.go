package wgpu

import (
	"structs"
	"sync"
	"unsafe"

	"github.com/go-webgpu/goffi/ffi"
	"github.com/gogpu/gputypes"
)

// RequestDeviceCallbackInfo holds callback configuration for RequestDevice.
type RequestDeviceCallbackInfo struct {
	_           structs.HostLayout
	NextInChain uintptr // *ChainedStruct
	Mode        CallbackMode
	Callback    uintptr // Function pointer
	Userdata1   uintptr
	Userdata2   uintptr
}

// deviceRequest holds state for an async device request.
type deviceRequest struct {
	done chan struct{}
	// instance is the adapter's owning instance, stored on the device for the
	// error scope's event processing.
	instance *Instance
	// lostCallbackID keys the new device in deviceLostCallbacks; the
	// device-lost callback is registered with it at creation.
	lostCallbackID uintptr
	device         *Device
	status         RequestDeviceStatus
	message        string
}

var (
	// deviceRequests is the global registry for pending device requests.
	// Protected by deviceRequestsMu for concurrent access.
	deviceRequests   = make(map[uintptr]*deviceRequest)
	deviceRequestsMu sync.Mutex
	deviceRequestID  uintptr

	// deviceCallbackPtr is the callback function pointer (created once).
	// Protected by deviceCallbackOnce for concurrent initialization.
	deviceCallbackPtr  uintptr
	deviceCallbackOnce sync.Once
)

// handleDeviceCallback completes a request after the platform callback entry
// normalizes the ABI-specific WGPUStringView representation.
func handleDeviceCallback(status uintptr, device uintptr, message StringView, userdata1 uintptr) uintptr {
	// Find and complete the request
	deviceRequestsMu.Lock()
	req, ok := deviceRequests[userdata1]
	if ok {
		delete(deviceRequests, userdata1)
	}
	deviceRequestsMu.Unlock()

	if ok && req != nil {
		req.status = RequestDeviceStatus(status)
		if device != 0 && RequestDeviceStatus(status) == RequestDeviceStatusSuccess {
			trackResource(device, "Device")
			req.device = &Device{
				handle:         device,
				instance:       req.instance,
				lostCallbackID: req.lostCallbackID,
			}
			// Bind the device-lost registry key now that the Device object
			// exists; a callback that fires before this point has no device to
			// report to, and one that fires later finds the entry.
			bindDeviceLostCallback(req.lostCallbackID, req.device)
		}
		req.message = stringViewToString(message)
		close(req.done)
	}
	return 0
}

// initDeviceCallback creates the platform-correct C callback function pointer.
func initDeviceCallback() {
	deviceCallbackPtr = ffi.NewCallback(deviceCallbackEntry)
}

// RequestDevice requests a GPU device from the adapter.
// This is a synchronous wrapper that blocks until the device is available.
func (a *Adapter) RequestDevice(options *DeviceDescriptor) (*Device, error) {
	if err := checkInit(); err != nil {
		return nil, err
	}
	if a == nil || a.handle == 0 {
		return nil, &WGPUError{Op: "RequestDevice", Message: "adapter is nil or released"}
	}

	// Initialize callbacks once
	deviceCallbackOnce.Do(initDeviceCallback)
	deviceLostCallbackOnce.Do(initDeviceLostCallback)

	// Create request state. The device-lost registry key is allocated before
	// the call so the descriptor carries it; the entry itself is bound when
	// the Device object exists.
	req := &deviceRequest{
		done:           make(chan struct{}),
		instance:       a.instance,
		lostCallbackID: nextDeviceLostCallbackID(),
	}

	// Register request
	deviceRequestsMu.Lock()
	deviceRequestID++
	reqID := deviceRequestID
	deviceRequests[reqID] = req
	deviceRequestsMu.Unlock()

	var pins ffiPins
	defer pins.unpin()

	// Convert Go-idiomatic descriptor to wire format. The descriptor is built
	// even without options: the device-lost callback travels in it, and a nil
	// descriptor would leave wgpu-native without one.
	desc := DeviceDescriptor{}
	if options != nil {
		desc = *options
	}
	wire := deviceDescriptorWire{
		Label:                pins.stringView(desc.Label),
		RequiredFeatureCount: uintptr(len(desc.RequiredFeatures)),
		RequiredFeatures:     pinSlice(&pins, desc.RequiredFeatures),
		DeviceLostCallbackInfo: DeviceLostCallbackInfo{
			Mode:      CallbackModeAllowProcessEvents,
			Callback:  deviceLostCallbackPtr,
			Userdata1: req.lostCallbackID,
		},
	}
	if desc.RequiredLimits != nil {
		reqLimitsWire := limitsToWire(desc.RequiredLimits)
		wire.RequiredLimits = pins.ptr(unsafe.Pointer(&reqLimitsWire))
	}
	optionsPtr := pins.ptr(unsafe.Pointer(&wire))

	// Prepare callback info
	callbackInfo := RequestDeviceCallbackInfo{
		NextInChain: 0,
		Mode:        CallbackModeAllowProcessEvents,
		Callback:    deviceCallbackPtr,
		Userdata1:   reqID,
		Userdata2:   0,
	}

	// Call wgpuAdapterRequestDevice
	procAdapterRequestDevice.Call( //nolint:errcheck
		a.handle,
		optionsPtr,
		pins.ptr(unsafe.Pointer(&callbackInfo)),
	)

	// Process events until callback fires
	for {
		select {
		case <-req.done:
			// Callback completed
			if req.status != RequestDeviceStatusSuccess {
				msg := req.message
				if msg == "" {
					msg = "device request failed"
				}
				return nil, &WGPUError{Op: "RequestDevice", Message: msg}
			}
			// Cache limits at creation time so Limits() returns value without FFI.
			if req.device != nil {
				req.device.limits = fetchDeviceLimits(req.device.handle)
			}
			return req.device, nil
		default:
			// Brief pause to avoid busy spinning
			// In real usage, you'd call instance.ProcessEvents()
		}
	}
}

// fetchDeviceLimits calls wgpuDeviceGetLimits and converts the wire struct to public Limits.
// Returns zero-value Limits on failure (non-fatal: limits remain valid defaults).
func fetchDeviceLimits(handle uintptr) Limits {
	var wire limitsWire
	var pins ffiPins
	defer pins.unpin()
	status, _, _ := procDeviceGetLimits.Call(
		handle,
		pins.ptr(unsafe.Pointer(&wire)),
	)
	if WGPUStatus(status) != WGPUStatusSuccess {
		return Limits{}
	}
	return limitsFromWire(&wire)
}

// Queue returns the default queue for the device.
func (d *Device) Queue() *Queue {
	mustInit()
	if d == nil || d.handle == 0 {
		return nil
	}
	handle, _, _ := procDeviceGetQueue.Call(d.handle)
	if handle == 0 {
		return nil
	}
	trackResource(handle, "Queue")
	return &Queue{handle: handle, device: d}
}

// Poll polls the device for completed work.
// If wait is true, blocks until there is work to process.
// Returns true if the queue is empty.
// This is a wgpu-native extension.
//
// Poll is one of the device's observation points: a device loss the binding has
// already latched is delivered to the Device.SetLostCallback registration
// before the native poll. wgpu-native v29 routes any device error in
// wgpuDevicePoll through a fatal path (src/lib.rs:4454), so a loss that only
// the poll would discover can abort the process; delivering first keeps an
// already-reported loss from being lost to that abort.
func (d *Device) Poll(wait bool) bool {
	mustInit()
	if d == nil || d.handle == 0 {
		return true
	}
	d.deliverLost()
	if d.handle == 0 {
		// The lost callback released the device; answer as for a released
		// device and do not call into native with a zero handle (wgpu-native
		// expects a valid device and aborts otherwise).
		return true
	}
	var waitArg uintptr
	if wait {
		waitArg = 1
	}
	result, _, _ := procDevicePoll.Call(d.handle, waitArg, 0)
	return result != 0
}

// Release releases the device resources.
//
// Release is the device's last observation point: it reports
// DeviceLostReasonDestroyed through Device.LostInfo and invokes the
// registration once (a loss latched earlier is kept and not overwritten), then
// removes the device from the native device-lost callback registry.
func (d *Device) Release() {
	if d == nil {
		return
	}
	if d.handle != 0 {
		untrackResource(d.handle)
		procDeviceRelease.Call(d.handle) //nolint:errcheck
		d.handle = 0
		// The entry is removed once wgpuDeviceRelease has returned, when the
		// native callback can no longer reach the device. The loss is recorded
		// with every lock released; first-wins keeps a driver loss recorded
		// earlier.
		unbindDeviceLostCallback(d.lostCallbackID)
		d.lostCallbackID = 0
		d.markLost(DeviceLostReasonDestroyed, "device released")
		d.deliverLost()
	}
}

// Release releases the queue resources.
func (q *Queue) Release() {
	if q.handle != 0 {
		untrackResource(q.handle)
		procQueueRelease.Call(q.handle) //nolint:errcheck
		q.handle = 0
	}
}

// DeviceLostCallbackInfo configures the device-lost callback.
type DeviceLostCallbackInfo struct {
	_           structs.HostLayout
	NextInChain uintptr // *ChainedStruct
	Mode        CallbackMode
	Callback    uintptr // Function pointer
	Userdata1   uintptr
	Userdata2   uintptr
}

// UncapturedErrorCallbackInfo configures the uncaptured-error callback.
type UncapturedErrorCallbackInfo struct {
	_           structs.HostLayout
	NextInChain uintptr // *ChainedStruct
	Callback    uintptr // Function pointer
	Userdata1   uintptr
	Userdata2   uintptr
}

// DeviceDescriptor configures device creation.
// Matches the gogpu/wgpu API for cross-project compatibility.
type DeviceDescriptor struct {
	// Label is an optional debug label for the device.
	Label string
	// RequiredFeatures lists GPU features that the device must support.
	RequiredFeatures []FeatureName
	// RequiredLimits, if non-nil, specifies minimum resource limits the device must meet.
	// Pass nil to use the adapter's default limits.
	RequiredLimits *Limits
}

// limitsToWire converts public Limits to the FFI-compatible limitsWire struct.
// Used when passing required limits to wgpuAdapterRequestDevice.
func limitsToWire(l *Limits) limitsWire {
	if l == nil {
		return limitsWire{}
	}
	return limitsWire{
		MaxTextureDimension1D:                     l.MaxTextureDimension1D,
		MaxTextureDimension2D:                     l.MaxTextureDimension2D,
		MaxTextureDimension3D:                     l.MaxTextureDimension3D,
		MaxTextureArrayLayers:                     l.MaxTextureArrayLayers,
		MaxBindGroups:                             l.MaxBindGroups,
		MaxBindGroupsPlusVertexBuffers:            l.MaxBindGroupsPlusVertexBuffers,
		MaxBindingsPerBindGroup:                   l.MaxBindingsPerBindGroup,
		MaxDynamicUniformBuffersPerPipelineLayout: l.MaxDynamicUniformBuffersPerPipelineLayout,
		MaxDynamicStorageBuffersPerPipelineLayout: l.MaxDynamicStorageBuffersPerPipelineLayout,
		MaxSampledTexturesPerShaderStage:          l.MaxSampledTexturesPerShaderStage,
		MaxSamplersPerShaderStage:                 l.MaxSamplersPerShaderStage,
		MaxStorageBuffersPerShaderStage:           l.MaxStorageBuffersPerShaderStage,
		MaxStorageTexturesPerShaderStage:          l.MaxStorageTexturesPerShaderStage,
		MaxUniformBuffersPerShaderStage:           l.MaxUniformBuffersPerShaderStage,
		MaxUniformBufferBindingSize:               l.MaxUniformBufferBindingSize,
		MaxStorageBufferBindingSize:               l.MaxStorageBufferBindingSize,
		MinUniformBufferOffsetAlignment:           l.MinUniformBufferOffsetAlignment,
		MinStorageBufferOffsetAlignment:           l.MinStorageBufferOffsetAlignment,
		MaxVertexBuffers:                          l.MaxVertexBuffers,
		MaxBufferSize:                             l.MaxBufferSize,
		MaxVertexAttributes:                       l.MaxVertexAttributes,
		MaxVertexBufferArrayStride:                l.MaxVertexBufferArrayStride,
		MaxInterStageShaderVariables:              l.MaxInterStageShaderVariables,
		MaxColorAttachments:                       l.MaxColorAttachments,
		MaxColorAttachmentBytesPerSample:          l.MaxColorAttachmentBytesPerSample,
		MaxComputeWorkgroupStorageSize:            l.MaxComputeWorkgroupStorageSize,
		MaxComputeInvocationsPerWorkgroup:         l.MaxComputeInvocationsPerWorkgroup,
		MaxComputeWorkgroupSizeX:                  l.MaxComputeWorkgroupSizeX,
		MaxComputeWorkgroupSizeY:                  l.MaxComputeWorkgroupSizeY,
		MaxComputeWorkgroupSizeZ:                  l.MaxComputeWorkgroupSizeZ,
		MaxComputeWorkgroupsPerDimension:          l.MaxComputeWorkgroupsPerDimension,
	}
}

// deviceDescriptorWire is the FFI-compatible C-layout struct for wgpuAdapterRequestDevice.
// v29: Added Label, RequiredFeatureCount, RequiredFeatures, RequiredLimits,
// DefaultQueue, DeviceLostCallbackInfo, UncapturedErrorCallbackInfo fields.
type deviceDescriptorWire struct {
	_                           structs.HostLayout
	NextInChain                 uintptr // *ChainedStruct
	Label                       StringView
	RequiredFeatureCount        uintptr // size_t
	RequiredFeatures            uintptr // *FeatureName (const)
	RequiredLimits              uintptr // *Limits (const, nullable)
	DefaultQueue                QueueDescriptor
	DeviceLostCallbackInfo      DeviceLostCallbackInfo
	UncapturedErrorCallbackInfo UncapturedErrorCallbackInfo
}

// QueueDescriptor configures queue creation.
type QueueDescriptor struct {
	_           structs.HostLayout
	NextInChain uintptr // *ChainedStruct
	Label       StringView
}

// CreateDepthTexture creates a depth texture with the specified dimensions and format.
// This is a convenience function for creating depth buffers for render passes.
// Returns nil on error (use CreateTexture directly for full error handling).
func (d *Device) CreateDepthTexture(width, height uint32, format gputypes.TextureFormat) *Texture {
	desc := TextureDescriptor{
		Usage:         gputypes.TextureUsageRenderAttachment,
		Dimension:     gputypes.TextureDimension2D,
		Size:          gputypes.Extent3D{Width: width, Height: height, DepthOrArrayLayers: 1},
		Format:        format,
		MipLevelCount: 1,
		SampleCount:   1,
	}

	t, _ := d.CreateTexture(&desc)
	return t
}

// Limits returns the resource limits of this device.
//
// Limits are cached at device creation time and returned by value.
// No FFI call is made. Returns zero-value Limits if the device is nil.
// This matches the gogpu/wgpu API signature for cross-project compatibility.
func (d *Device) Limits() Limits {
	if d == nil || d.handle == 0 {
		return Limits{}
	}
	return d.limits
}

// Features retrieves all features enabled on this device.
// Returns a slice of FeatureName values.
func (d *Device) Features() []FeatureName {
	mustInit()
	if d == nil || d.handle == 0 {
		return nil
	}

	// Call wgpuDeviceGetFeatures to populate SupportedFeatures struct
	var supported SupportedFeatures
	var pins ffiPins
	defer pins.unpin()
	supportedPtr := pins.ptr(unsafe.Pointer(&supported))
	procDeviceGetFeatures.Call(d.handle, supportedPtr) //nolint:errcheck

	if supported.FeatureCount == 0 || supported.Features == 0 {
		return nil
	}

	// Convert C array to Go slice
	featuresPtr := (*FeatureName)(ptrFromUintptr(supported.Features))
	features := unsafe.Slice(featuresPtr, supported.FeatureCount)

	// Copy to new slice (don't keep pointer to C memory)
	result := make([]FeatureName, supported.FeatureCount)
	copy(result, features)

	// Free C-allocated memory (pass pointer to struct, not individual fields)
	procSupportedFeaturesFreeMembers.Call(supportedPtr) //nolint:errcheck

	return result
}

// HasFeature checks if the device has a specific feature enabled.
func (d *Device) HasFeature(feature FeatureName) bool {
	mustInit()
	if d == nil || d.handle == 0 {
		return false
	}

	result, _, _ := procDeviceHasFeature.Call(
		d.handle,
		uintptr(feature),
	)

	return Bool(result) == True
}

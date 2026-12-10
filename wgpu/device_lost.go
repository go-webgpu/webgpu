package wgpu

// Device-lost reporting: the creation-time callback, its device registry, and
// the per-device one-way loss latch.
//
// wgpu-native v29 does not consult the callback mode for the device-lost
// callback: its only dispatch, ErrorSinkRaw::handle_error (src/lib.rs:513-524),
// invokes the registered callback synchronously from whichever API call first
// observes the loss through the non-fatal error path (a resource creation, for
// example). The binding therefore only latches the loss in that callback; the
// application's function runs at the device's next observation point — Submit,
// Poll, Present or Release — on that call's goroutine, or at the setter's
// return when the device is already lost.

import (
	"sync"

	"github.com/go-webgpu/goffi/ffi"
)

// DeviceLostInfo is one device-lost event's payload.
type DeviceLostInfo struct {
	// Reason is why the device was lost.
	Reason DeviceLostReason
	// Message is the human-readable message from wgpu-native.
	Message string
}

// LostInfo reports the device's current lost state: ok is false while the
// device is alive, and after a loss it returns the stored DeviceLostInfo. The
// first observation wins: a Release after a driver-initiated loss keeps the
// driver's reason and does not overwrite it.
//
// wgpu-native v29 reports a loss synchronously from the API call that observes
// it through the non-fatal error path (src/lib.rs:513-524), and the binding
// latches it there. A driver-initiated loss, which v29 delivers through that
// same callback, is recorded as DeviceLostReasonUnknown; Release records
// DeviceLostReasonDestroyed itself. Until a non-fatal call has reported the
// loss, LostInfo reports the device as alive.
func (d *Device) LostInfo() (DeviceLostInfo, bool) {
	if d == nil {
		return DeviceLostInfo{}, false
	}
	return d.lostState()
}

// SetLostCallback registers fn to be invoked when the device is lost. Each
// registration is delivered at most once: setting a callback on an already-lost
// device invokes it once with the stored DeviceLostInfo at the setter's return,
// and replacing it afterwards does not replay the event to the replaced
// registration. Passing nil clears the registration without delivering
// anything.
//
// Delivery timing follows wgpu-native v29: the native callback fires
// synchronously inside whichever API call first observes the loss through the
// non-fatal error path, and the binding only latches it there. fn runs at the
// device's next observation point — Queue.Submit, Device.Poll, Surface.Present
// or Device.Release — on that call's goroutine, with no internal lock held; it
// may call LostInfo and other read-only accessors. Because the observing call
// has not reached its native operation yet, fn must not enqueue GPU work, must
// not release the device, its queue or its surfaces, and must not call
// Surface.Configure; the observation points re-check their handles and skip the
// native call if fn released them.
// CallbackModeAllowProcessEvents is the only mode this binding passes; v29
// ignores the mode for this callback, so Instance.ProcessEvents is not the
// delivery point.
//
// Release reports DeviceLostReasonDestroyed itself. Note that v29 routes any
// device error in Queue.Submit and Device.Poll through a fatal path
// (src/lib.rs:3034 and :4454), so a loss that those calls are the first to
// discover can abort the process; a loss already reported by a non-fatal call
// is latched and delivered before their native call.
func (d *Device) SetLostCallback(fn func(DeviceLostInfo)) {
	if d == nil {
		return
	}
	d.lostMu.Lock()
	d.lostCallback = fn
	// A registration replaced after the latch but before its delivery does not
	// receive the event — the card's rule is that a replaced registration never
	// receives a past event. gogpu/wgpu's loststate decides this race the other
	// way (it delivers to the registration current at record time), so the two
	// builds may differ here in which goroutine sees the event; the observable
	// end state is the same: at most one delivery per registration.
	d.lostPending = false
	info, lost := d.lostInfo, d.lost
	d.lostMu.Unlock()

	if fn == nil || !lost {
		return
	}
	// The late-subscriber delivery runs outside the lock, at the setter's
	// return: fn may call LostInfo.
	fn(info)
}

// lostState returns the stored loss and whether it happened.
func (d *Device) lostState() (DeviceLostInfo, bool) {
	d.lostMu.Lock()
	defer d.lostMu.Unlock()
	return d.lostInfo, d.lost
}

// markLost latches a loss. The first observation wins: a later call keeps the
// stored reason and does not schedule another delivery. The current
// registration, if any, is owed one delivery, which the next observation point
// makes through deliverLost.
func (d *Device) markLost(reason DeviceLostReason, message string) {
	if d == nil {
		return
	}
	d.lostMu.Lock()
	if d.lost {
		d.lostMu.Unlock()
		return
	}
	d.lost = true
	d.lostInfo = DeviceLostInfo{Reason: reason, Message: message}
	if d.lostCallback != nil {
		d.lostPending = true
	}
	d.lostMu.Unlock()
}

// deliverLost invokes the current registration for a latched, not yet delivered
// loss. It runs on the goroutine of the observing call, outside the lock: fn
// may call LostInfo, and a callback that pushes or pops an error scope cannot
// deadlock on the device state.
func (d *Device) deliverLost() {
	if d == nil {
		return
	}
	d.lostMu.Lock()
	if !d.lost || !d.lostPending || d.lostCallback == nil {
		d.lostMu.Unlock()
		return
	}
	d.lostPending = false
	fn := d.lostCallback
	info := d.lostInfo
	d.lostMu.Unlock()
	fn(info)
}

// deviceLostCallbacks maps the WGPUDeviceLostCallbackInfo userdata1 value of a
// live device onto its Go Device. The entry is bound once the Device object
// exists and removed by Release, after wgpuDeviceRelease has returned, when the
// native callback can no longer reach it.
var (
	deviceLostCallbacks   = make(map[uintptr]*Device)
	deviceLostCallbacksMu sync.Mutex
	deviceLostCallbackID  uintptr

	// deviceLostCallbackPtr is the callback function pointer (created once).
	deviceLostCallbackPtr  uintptr
	deviceLostCallbackOnce sync.Once
)

// nextDeviceLostCallbackID reserves the registry key for a device request.
func nextDeviceLostCallbackID() uintptr {
	deviceLostCallbacksMu.Lock()
	deviceLostCallbackID++
	id := deviceLostCallbackID
	deviceLostCallbacksMu.Unlock()
	return id
}

// bindDeviceLostCallback binds the registry key to the device that was just
// created.
func bindDeviceLostCallback(id uintptr, d *Device) {
	if id == 0 {
		return
	}
	deviceLostCallbacksMu.Lock()
	deviceLostCallbacks[id] = d
	deviceLostCallbacksMu.Unlock()
}

// unbindDeviceLostCallback removes the registry key.
func unbindDeviceLostCallback(id uintptr) {
	if id == 0 {
		return
	}
	deviceLostCallbacksMu.Lock()
	delete(deviceLostCallbacks, id)
	deviceLostCallbacksMu.Unlock()
}

// initDeviceLostCallback creates the platform-correct C callback function
// pointer.
func initDeviceLostCallback() {
	deviceLostCallbackPtr = ffi.NewCallback(deviceLostCallbackEntry)
}

// handleDeviceLostCallback latches the loss on the device the userdata1 key
// belongs to. The device argument (a WGPUDevice const*) is not needed: the
// registry already names the Go Device. userdata2 is reserved by WebGPU and
// discarded by the platform entry.
//
// v29's only device-lost dispatch is ErrorSinkRaw::handle_error
// (src/lib.rs:513-524), which calls every callback with
// WGPUDeviceLostReason_Destroyed; it is also how a driver-initiated loss
// reaches this callback. The wire reason therefore cannot distinguish a driver
// loss from a destroy, so a callback-delivered loss is recorded as the
// driver-initiated class, DeviceLostReasonUnknown. Release unregisters this
// callback and records DeviceLostReasonDestroyed itself, so the two public
// reasons stay apart.
func handleDeviceLostCallback(_ uintptr, reason uintptr, message StringView, userdata1 uintptr) uintptr {
	deviceLostCallbacksMu.Lock()
	d, ok := deviceLostCallbacks[userdata1]
	deviceLostCallbacksMu.Unlock()

	if ok && d != nil {
		// Convert the wire value for the record, then classify by source: the
		// wire says Destroyed for every callback-delivered loss in v29.
		reason := deviceLostReasonFromWire(reason)
		if reason == DeviceLostReasonDestroyed {
			reason = DeviceLostReasonUnknown
		}
		d.markLost(reason, stringViewToString(message))
	}
	return 0 // void return
}

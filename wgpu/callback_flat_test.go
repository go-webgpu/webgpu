//go:build ((linux || darwin || freebsd) && (amd64 || arm64)) || (windows && arm64)

package wgpu

import (
	"testing"
	"unsafe"
)

func TestABICallbackEntriesPreserveStringViewAndUserdata(t *testing.T) {
	message := []byte("callback message")
	messageData := uintptr(unsafe.Pointer(&message[0]))
	messageLength := uintptr(len(message))

	t.Run("adapter", func(t *testing.T) {
		const requestID = uintptr(101)
		req := &adapterRequest{done: make(chan struct{})}
		adapterRequestsMu.Lock()
		adapterRequests[requestID] = req
		adapterRequestsMu.Unlock()
		t.Cleanup(func() {
			adapterRequestsMu.Lock()
			delete(adapterRequests, requestID)
			adapterRequestsMu.Unlock()
		})

		adapterCallbackEntry(7, 0, messageData, messageLength, requestID, 0)

		assertCallbackCompleted(t, req.done, req.message)
		if req.status != RequestAdapterStatus(7) {
			t.Fatalf("status = %d, want 7", req.status)
		}
	})

	t.Run("device", func(t *testing.T) {
		const requestID = uintptr(102)
		req := &deviceRequest{done: make(chan struct{})}
		deviceRequestsMu.Lock()
		deviceRequests[requestID] = req
		deviceRequestsMu.Unlock()
		t.Cleanup(func() {
			deviceRequestsMu.Lock()
			delete(deviceRequests, requestID)
			deviceRequestsMu.Unlock()
		})

		deviceCallbackEntry(8, 0, messageData, messageLength, requestID, 0)

		assertCallbackCompleted(t, req.done, req.message)
		if req.status != RequestDeviceStatus(8) {
			t.Fatalf("status = %d, want 8", req.status)
		}
	})

	t.Run("buffer map", func(t *testing.T) {
		const requestID = uintptr(103)
		req := &mapRequest{done: make(chan struct{})}
		mapRequestsMu.Lock()
		mapRequests[requestID] = req
		mapRequestsMu.Unlock()
		t.Cleanup(func() {
			mapRequestsMu.Lock()
			delete(mapRequests, requestID)
			mapRequestsMu.Unlock()
		})

		mapCallbackEntry(9, messageData, messageLength, requestID, 0)

		assertCallbackCompleted(t, req.done, req.message)
		if req.status != MapAsyncStatus(9) {
			t.Fatalf("status = %d, want 9", req.status)
		}
	})

	t.Run("device lost", func(t *testing.T) {
		const requestID = uintptr(107)
		dev := &Device{}
		bindDeviceLostCallback(requestID, dev)
		t.Cleanup(func() { unbindDeviceLostCallback(requestID) })

		var fired []DeviceLostInfo
		dev.SetLostCallback(func(info DeviceLostInfo) { fired = append(fired, info) })

		// v29 hardcodes Destroyed in its only dispatch, even for a driver
		// loss; the callback latches it as the driver-initiated Unknown and
		// does not deliver until an observation point.
		deviceLostCallbackEntry(0, wgpuDeviceLostReasonDestroyed, messageData, messageLength, requestID, 0)

		if len(fired) != 0 {
			t.Fatalf("the native callback fired the registration %d times, want 0 before an observation point", len(fired))
		}
		if info, ok := dev.LostInfo(); !ok || info.Reason != DeviceLostReasonUnknown {
			t.Fatalf("LostInfo = (%+v, %v), want a latched Unknown loss", info, ok)
		}

		dev.deliverLost()

		if len(fired) != 1 {
			t.Fatalf("device-lost callback fired %d times, want 1", len(fired))
		}
		if fired[0].Reason != DeviceLostReasonUnknown {
			t.Errorf("reason = %v, want DeviceLostReasonUnknown", fired[0].Reason)
		}
		if fired[0].Message != "callback message" {
			t.Errorf("message = %q, want %q", fired[0].Message, "callback message")
		}
	})

	t.Run("error scope", func(t *testing.T) {
		const requestID = uintptr(104)
		result := &errorScopeResult{done: make(chan struct{})}
		errorScopeResultsMu.Lock()
		errorScopeResults[requestID] = result
		errorScopeResultsMu.Unlock()
		t.Cleanup(func() {
			errorScopeResultsMu.Lock()
			delete(errorScopeResults, requestID)
			errorScopeResultsMu.Unlock()
		})

		errorScopeCallbackEntry(10, 11, messageData, messageLength, requestID, 0)

		assertCallbackCompleted(t, result.done, result.message)
		if result.status != PopErrorScopeStatus(10) {
			t.Fatalf("status = %d, want 10", result.status)
		}
		if result.errType != ErrorType(11) {
			t.Fatalf("error type = %d, want 11", result.errType)
		}
	})
}

func TestABICallbackEntriesHandleMessageEdges(t *testing.T) {
	t.Run("null and empty", func(t *testing.T) {
		const requestID = uintptr(105)
		req := registerTestAdapterRequest(t, requestID)

		adapterCallbackEntry(0, 0, 0, 0, requestID, 0)

		assertCallbackMessage(t, req.done, req.message, "")
	})

	t.Run("zero length with non-null data", func(t *testing.T) {
		const requestID = uintptr(106)
		req := registerTestAdapterRequest(t, requestID)
		message := []byte("ignored")

		adapterCallbackEntry(0, 0, uintptr(unsafe.Pointer(&message[0])), 0, requestID, 0)

		assertCallbackMessage(t, req.done, req.message, "")
	})

	t.Run("unknown userdata", func(t *testing.T) {
		adapterCallbackEntry(0, 0, 0, 0, ^uintptr(0), 0)
		deviceLostCallbackEntry(0, wgpuDeviceLostReasonUnknown, 0, 0, ^uintptr(0), 0)
	})
}

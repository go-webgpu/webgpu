//go:build windows && amd64

package wgpu

import (
	"testing"
	"unsafe"
)

func TestABICallbackStringViewWindowsAMD64(t *testing.T) {
	if got := callbackStringView(0); got != (StringView{}) {
		t.Fatalf("callbackStringView(0) = %#v, want empty", got)
	}

	message := []byte("callback message")
	want := StringView{
		Data:   uintptr(unsafe.Pointer(&message[0])),
		Length: uintptr(len(message)),
	}
	if got := callbackStringView(uintptr(unsafe.Pointer(&want))); got != want {
		t.Fatalf("callbackStringView(valid) = %#v, want %#v", got, want)
	}
}

func TestABIDeviceLostCallbackEntryWindowsAMD64(t *testing.T) {
	const requestID = uintptr(202)
	dev := &Device{}
	bindDeviceLostCallback(requestID, dev)
	t.Cleanup(func() { unbindDeviceLostCallback(requestID) })

	var fired []DeviceLostInfo
	dev.SetLostCallback(func(info DeviceLostInfo) { fired = append(fired, info) })

	message := []byte("device lost message")
	view := StringView{
		Data:   uintptr(unsafe.Pointer(&message[0])),
		Length: uintptr(len(message)),
	}

	// v29 hardcodes Destroyed in its only dispatch; the callback latches it as
	// the driver-initiated Unknown and delivers at the observation point.
	deviceLostCallbackEntry(0, wgpuDeviceLostReasonDestroyed, uintptr(unsafe.Pointer(&view)), requestID, 0)

	if len(fired) != 0 {
		t.Fatalf("the native callback fired the registration %d times, want 0 before an observation point", len(fired))
	}
	dev.deliverLost()

	if len(fired) != 1 {
		t.Fatalf("device-lost callback fired %d times, want 1", len(fired))
	}
	if fired[0].Reason != DeviceLostReasonUnknown {
		t.Errorf("reason = %v, want DeviceLostReasonUnknown", fired[0].Reason)
	}
	if fired[0].Message != "device lost message" {
		t.Errorf("message = %q, want %q", fired[0].Message, "device lost message")
	}
}

func TestABIAdapterCallbackEntryWindowsAMD64(t *testing.T) {
	const requestID = uintptr(201)
	req := registerTestAdapterRequest(t, requestID)
	message := []byte("callback message")
	view := StringView{
		Data:   uintptr(unsafe.Pointer(&message[0])),
		Length: uintptr(len(message)),
	}

	adapterCallbackEntry(7, 0, uintptr(unsafe.Pointer(&view)), requestID, 0)

	assertCallbackCompleted(t, req.done, req.message)
	if req.status != RequestAdapterStatus(7) {
		t.Fatalf("status = %d, want 7", req.status)
	}
}

package wgpu

// Device-lost tests. The state-machine and conversion tests are pure (they run
// in CI under the TestABI filter); the delivery tests need a real device, are
// local-only, and skip when the wgpu-native library is not available.

import (
	"errors"
	"strings"
	"testing"
)

// TestABIDeviceLostStateMachine covers the registration contract without a GPU:
// the native callback only latches, the delivery happens at an observation
// point, first observation wins, nil clears without delivering, and a late
// subscriber receives the stored info exactly once.
func TestABIDeviceLostStateMachine(t *testing.T) {
	t.Run("alive", func(t *testing.T) {
		d := &Device{}
		if info, ok := d.LostInfo(); ok || info != (DeviceLostInfo{}) {
			t.Fatalf("LostInfo on a live device = (%+v, %v), want zero, false", info, ok)
		}
	})

	t.Run("nil device", func(t *testing.T) {
		var d *Device
		if _, ok := d.LostInfo(); ok {
			t.Fatal("LostInfo on a nil device reported a loss")
		}
		d.SetLostCallback(func(DeviceLostInfo) { t.Fatal("nil device delivered a loss") })
		d.deliverLost() // must not panic
	})

	t.Run("delivery waits for an observation point", func(t *testing.T) {
		d := &Device{}
		fired := 0
		d.SetLostCallback(func(DeviceLostInfo) {
			fired++
			// The callback may re-enter LostInfo: no internal lock is held.
			if _, ok := d.LostInfo(); !ok {
				t.Error("LostInfo from inside the callback reported no loss")
			}
		})

		d.markLost(DeviceLostReasonUnknown, "driver reset")
		if fired != 0 {
			t.Fatalf("the latch alone fired the callback %d times, want 0", fired)
		}
		if info, ok := d.LostInfo(); !ok || info.Reason != DeviceLostReasonUnknown || info.Message != "driver reset" {
			t.Fatalf("LostInfo after the latch = (%+v, %v), want the stored loss", info, ok)
		}

		d.deliverLost()
		if fired != 1 {
			t.Fatalf("callback fired %d times at the observation point, want 1", fired)
		}
		d.deliverLost() // a second observation point does not replay
		if fired != 1 {
			t.Fatalf("callback fired %d times after a second delivery, want 1", fired)
		}
	})

	t.Run("first observation wins", func(t *testing.T) {
		d := &Device{}
		var fired []DeviceLostInfo
		d.SetLostCallback(func(info DeviceLostInfo) { fired = append(fired, info) })

		d.markLost(DeviceLostReasonUnknown, "driver reset")
		d.markLost(DeviceLostReasonDestroyed, "device released")
		d.deliverLost()

		if len(fired) != 1 {
			t.Fatalf("callback fired %d times, want exactly 1", len(fired))
		}
		if fired[0].Reason != DeviceLostReasonUnknown || fired[0].Message != "driver reset" {
			t.Fatalf("delivered %+v, want the first observation (Unknown, driver reset)", fired[0])
		}
		info, ok := d.LostInfo()
		if !ok || info.Reason != DeviceLostReasonUnknown {
			t.Fatalf("LostInfo = (%+v, %v), want the first observation kept", info, ok)
		}
	})

	t.Run("nil clears without delivering", func(t *testing.T) {
		d := &Device{}
		fired := 0
		d.SetLostCallback(func(DeviceLostInfo) { fired++ })
		d.SetLostCallback(nil)
		d.markLost(DeviceLostReasonUnknown, "boom")
		d.deliverLost()
		if fired != 0 {
			t.Fatalf("a cleared registration fired %d times", fired)
		}

		// A registration made after the loss gets the stored info once, at the
		// setter's return.
		var late DeviceLostInfo
		lateFired := 0
		d.SetLostCallback(func(info DeviceLostInfo) { lateFired++; late = info })
		if lateFired != 1 || late.Reason != DeviceLostReasonUnknown {
			t.Fatalf("late registration: %d fires, info %+v; want 1 fire with the stored info", lateFired, late)
		}
	})

	t.Run("replaced registration does not get a past event", func(t *testing.T) {
		d := &Device{}
		firstFired, secondFired := 0, 0
		d.SetLostCallback(func(DeviceLostInfo) { firstFired++ })
		d.SetLostCallback(func(DeviceLostInfo) { secondFired++ })

		d.markLost(DeviceLostReasonDestroyed, "device released")
		d.deliverLost()

		if firstFired != 0 {
			t.Errorf("the replaced registration fired %d times, want 0", firstFired)
		}
		if secondFired != 1 {
			t.Errorf("the current registration fired %d times, want 1", secondFired)
		}
	})

	t.Run("replacement before delivery drops the owed delivery", func(t *testing.T) {
		d := &Device{}
		firstFired, secondFired := 0, 0
		d.SetLostCallback(func(DeviceLostInfo) { firstFired++ })
		d.markLost(DeviceLostReasonUnknown, "driver reset")

		d.SetLostCallback(func(DeviceLostInfo) { secondFired++ })
		d.deliverLost()

		if firstFired != 0 {
			t.Errorf("the replaced registration fired %d times, want 0", firstFired)
		}
		if secondFired != 1 {
			t.Errorf("the new registration fired %d times, want 1 (at the setter's return)", secondFired)
		}
	})

	t.Run("each replaced registration gets the stored info once", func(t *testing.T) {
		d := &Device{}
		d.markLost(DeviceLostReasonDestroyed, "device released")

		fired := 0
		for range 3 {
			d.SetLostCallback(func(DeviceLostInfo) { fired++ })
		}
		if fired != 3 {
			t.Fatalf("%d fires for 3 registrations, want one each", fired)
		}
	})

	t.Run("release of a never-created device reports nothing", func(t *testing.T) {
		d := &Device{}
		d.Release()
		if _, ok := d.LostInfo(); ok {
			t.Fatal("a zero-value device reported a loss on Release")
		}
	})
}

// TestABIPushErrorScopeInternalRejected pins the v29 filter limitation without
// a GPU: PushErrorScope rejects ErrorFilterInternal before any native call (the
// native function panics on it, src/lib.rs:2709-2713) and rejects an
// out-of-enum value too.
func TestABIPushErrorScopeInternalRejected(t *testing.T) {
	d := &Device{handle: 1} // never reaches the native call

	err := d.PushErrorScope(ErrorFilterInternal)
	if err == nil {
		t.Fatal("PushErrorScope(ErrorFilterInternal) = nil, want an error")
	}
	if !strings.Contains(err.Error(), "not supported by wgpu-native v29") {
		t.Errorf("PushErrorScope(ErrorFilterInternal) err = %v, want the v29 limitation named", err)
	}

	err = d.PushErrorScope(ErrorFilter(42))
	if err == nil || !strings.Contains(err.Error(), "invalid error filter") {
		t.Errorf("PushErrorScope(42) err = %v, want invalid error filter", err)
	}
}

// TestABIErrorFilterValues pins the public numbering to wgpu's: the zero value
// is the first usable filter.
func TestABIErrorFilterValues(t *testing.T) {
	cases := []struct {
		filter ErrorFilter
		want   uint32
	}{
		{ErrorFilterValidation, 0},
		{ErrorFilterOutOfMemory, 1},
		{ErrorFilterInternal, 2},
	}
	for _, c := range cases {
		if uint32(c.filter) != c.want {
			t.Errorf("%v = %d, want %d", c.filter, uint32(c.filter), c.want)
		}
	}
}

// TestABIErrorFilterWireConversion pins the one public-to-C conversion: the C
// enum counts from 1, and only the filters wgpu-native v29 implements can reach
// the wire.
func TestABIErrorFilterWireConversion(t *testing.T) {
	cases := []struct {
		filter ErrorFilter
		want   uint32
		ok     bool
	}{
		{ErrorFilterValidation, wgpuErrorFilterValidation, true},
		{ErrorFilterOutOfMemory, wgpuErrorFilterOutOfMemory, true},
		{ErrorFilterInternal, 0, false}, // v29 panics on WGPUErrorFilter_Internal
		{ErrorFilter(3), 0, false},
		{ErrorFilter(0xFFFFFFFF), 0, false},
	}
	// The header values are the C numbering (webgpu.h).
	if wgpuErrorFilterValidation != 1 || wgpuErrorFilterOutOfMemory != 2 || wgpuErrorFilterInternal != 3 {
		t.Fatalf("wire constants = %d/%d/%d, want 1/2/3",
			wgpuErrorFilterValidation, wgpuErrorFilterOutOfMemory, wgpuErrorFilterInternal)
	}
	for _, c := range cases {
		got, ok := toWGPUErrorFilter(c.filter)
		if ok != c.ok || got != c.want {
			t.Errorf("toWGPUErrorFilter(%v) = (%d, %v), want (%d, %v)", c.filter, got, ok, c.want, c.ok)
		}
	}
}

// TestABIDeviceLostReasonWireConversion pins the C-to-public reason mapping:
// C counts from 1 (Unknown=1, Destroyed=2), and any other value — including the
// two wgpu-native extension reasons — reports as Unknown. The callback then
// reclassifies a delivered Destroyed as Unknown (v29 hardcodes it), which the
// callback-entry tests pin.
func TestABIDeviceLostReasonWireConversion(t *testing.T) {
	cases := []struct {
		wire uintptr
		want DeviceLostReason
	}{
		{0, DeviceLostReasonUnknown},
		{wgpuDeviceLostReasonUnknown, DeviceLostReasonUnknown},
		{wgpuDeviceLostReasonDestroyed, DeviceLostReasonDestroyed},
		{3, DeviceLostReasonUnknown}, // wgpu-native CallbackCancelled
		{4, DeviceLostReasonUnknown}, // wgpu-native FailedCreation
		{99, DeviceLostReasonUnknown},
	}
	// The header values are the C numbering (webgpu.h).
	if wgpuDeviceLostReasonUnknown != 1 || wgpuDeviceLostReasonDestroyed != 2 {
		t.Fatalf("wire constants = %d/%d, want 1/2", wgpuDeviceLostReasonUnknown, wgpuDeviceLostReasonDestroyed)
	}
	if DeviceLostReasonUnknown != 0 || DeviceLostReasonDestroyed != 1 {
		t.Fatalf("public reasons = %d/%d, want 0/1", DeviceLostReasonUnknown, DeviceLostReasonDestroyed)
	}
	for _, c := range cases {
		if got := deviceLostReasonFromWire(c.wire); got != c.want {
			t.Errorf("deviceLostReasonFromWire(%d) = %d, want %d", c.wire, got, c.want)
		}
	}
}

// TestABIErrDeviceLostIdentity pins ErrDeviceLost as a plain sentinel: an
// unknown-type WGPUError is not a device loss, and the sentinel matches itself.
func TestABIErrDeviceLostIdentity(t *testing.T) {
	if !errors.Is(ErrDeviceLost, ErrDeviceLost) {
		t.Fatal("ErrDeviceLost does not match itself")
	}
	unknown := &WGPUError{Type: ErrorTypeUnknown}
	if errors.Is(unknown, ErrDeviceLost) {
		t.Error("errors.Is(unknown WGPUError, ErrDeviceLost) = true, want false")
	}
	withMessage := &WGPUError{Type: ErrorTypeUnknown, Message: "device lost"}
	if errors.Is(withMessage, ErrDeviceLost) {
		t.Error("an unknown-type WGPUError with the sentinel's text matches ErrDeviceLost")
	}
	if !errors.Is(&WGPUError{Type: ErrorTypeValidation}, ErrValidation) {
		t.Error("WGPUError type matching for ErrValidation no longer works")
	}
}

// TestABIGPUErrorUnwrap pins the category identity of a captured GPUError.
func TestABIGPUErrorUnwrap(t *testing.T) {
	cases := []struct {
		gpuErr   *GPUError
		match    error
		noMatch  []error
		wantName string
	}{
		{&GPUError{Type: ErrorFilterValidation, Message: "invalid usage"}, ErrValidation, []error{ErrOutOfMemory, ErrInternal, ErrDeviceLost}, "Validation"},
		{&GPUError{Type: ErrorFilterOutOfMemory}, ErrOutOfMemory, []error{ErrValidation, ErrInternal, ErrDeviceLost}, "OutOfMemory"},
		{&GPUError{Type: ErrorFilterInternal}, ErrInternal, []error{ErrValidation, ErrOutOfMemory, ErrDeviceLost}, "Internal"},
	}
	for _, c := range cases {
		if !errors.Is(c.gpuErr, c.match) {
			t.Errorf("errors.Is(%v, %v) = false", c.gpuErr, c.match)
		}
		for _, other := range c.noMatch {
			if errors.Is(c.gpuErr, other) {
				t.Errorf("errors.Is(%v, %v) = true, want false", c.gpuErr, other)
			}
		}
		if got := c.gpuErr.Type.String(); got != c.wantName {
			t.Errorf("ErrorFilter(%d).String() = %q, want %q", uint32(c.gpuErr.Type), got, c.wantName)
		}
	}
	if got := (&GPUError{Type: ErrorFilter(9)}).Unwrap(); got != nil {
		t.Errorf("Unwrap of an out-of-enum filter = %v, want nil", got)
	}
}

// TestABIPopErrorScopeNilDevice tests the nil receiver guard without a GPU.
func TestABIPopErrorScopeNilDevice(t *testing.T) {
	var d *Device
	gpuErr, err := d.PopErrorScope()
	if gpuErr != nil || err == nil {
		t.Fatalf("nil device PopErrorScope = (%v, %v), want nil and an error", gpuErr, err)
	}
}

// TestDeviceLostRelease is the local-only end-to-end proof: a live device
// reports no loss, Release reports Destroyed exactly once through the
// registered callback and LostInfo, a second Release does not fire again, and a
// late registration receives the stored info once.
func TestDeviceLostRelease(t *testing.T) {
	device := newErrorScopeTestDevice(t)

	if info, ok := device.LostInfo(); ok {
		t.Fatalf("a live device reports a loss: %+v", info)
	}

	var fired []DeviceLostInfo
	device.SetLostCallback(func(info DeviceLostInfo) { fired = append(fired, info) })

	device.Release()

	if len(fired) != 1 {
		t.Fatalf("lost callback fired %d times on Release, want exactly 1", len(fired))
	}
	if fired[0].Reason != DeviceLostReasonDestroyed {
		t.Fatalf("lost reason = %v, want DeviceLostReasonDestroyed", fired[0].Reason)
	}
	info, ok := device.LostInfo()
	if !ok || info.Reason != DeviceLostReasonDestroyed {
		t.Fatalf("LostInfo after Release = (%+v, %v), want Destroyed", info, ok)
	}

	device.Release() // idempotent: no second delivery
	if len(fired) != 1 {
		t.Fatalf("lost callback fired %d times after a second Release, want 1", len(fired))
	}

	// A subscriber that registers after the loss is handed the stored info once.
	late := 0
	var lateInfo DeviceLostInfo
	device.SetLostCallback(func(i DeviceLostInfo) { late++; lateInfo = i })
	if late != 1 {
		t.Fatalf("late registration fired %d times, want exactly 1", late)
	}
	if lateInfo.Reason != DeviceLostReasonDestroyed {
		t.Fatalf("late registration info = %+v, want Destroyed", lateInfo)
	}

	// Replacing it does not replay: one delivery per registration.
	total := late
	for range 3 {
		device.SetLostCallback(nil)
		device.SetLostCallback(func(DeviceLostInfo) { total++ })
	}
	if total != late+3 {
		t.Fatalf("late registration count = %d, want %d: one delivery per registration", total, late+3)
	}
}

// TestDeviceLostDriverLossKeptOnRelease is the local-only proof for the split
// the card settles: a loss latched by the native callback (recorded as Unknown,
// because v29's only dispatch hardcodes Destroyed) is kept by a later Release
// and delivered once, without being overwritten by Destroyed.
func TestDeviceLostDriverLossKeptOnRelease(t *testing.T) {
	device := newErrorScopeTestDevice(t)

	var fired []DeviceLostInfo
	device.SetLostCallback(func(info DeviceLostInfo) { fired = append(fired, info) })

	// The native callback's latch, as a failing non-fatal call would record it.
	device.markLost(DeviceLostReasonUnknown, "driver reset")
	if len(fired) != 0 {
		t.Fatalf("the latch alone fired the callback %d times, want 0", len(fired))
	}

	device.Release()

	if len(fired) != 1 {
		t.Fatalf("the callback fired %d times on Release, want 1", len(fired))
	}
	if fired[0].Reason != DeviceLostReasonUnknown {
		t.Fatalf("delivered reason = %v, want the driver loss (Unknown) kept", fired[0].Reason)
	}
	info, ok := device.LostInfo()
	if !ok || info.Reason != DeviceLostReasonUnknown || info.Message != "driver reset" {
		t.Fatalf("LostInfo after Release = (%+v, %v), want the driver loss kept", info, ok)
	}
}

// TestDeviceLostCallbackReleasesDevice is the local-only proof that an
// observation point survives a lost callback that releases the device: Poll
// must not call into native with a zero handle, and answers as for a released
// device.
func TestDeviceLostCallbackReleasesDevice(t *testing.T) {
	device := newErrorScopeTestDevice(t)

	device.SetLostCallback(func(DeviceLostInfo) { device.Release() })
	device.markLost(DeviceLostReasonUnknown, "driver reset")

	if !device.Poll(false) {
		t.Error("Poll after the callback released the device = false, want the released-device answer true")
	}
	if info, ok := device.LostInfo(); !ok || info.Reason != DeviceLostReasonUnknown {
		t.Fatalf("LostInfo = (%+v, %v), want the driver loss kept", info, ok)
	}
}

// TestDeviceLostReplacedRegistration is the local-only proof that only the
// registration current at the loss receives the event.
func TestDeviceLostReplacedRegistration(t *testing.T) {
	device := newErrorScopeTestDevice(t)

	first, second := 0, 0
	device.SetLostCallback(func(DeviceLostInfo) { first++ })
	device.SetLostCallback(func(DeviceLostInfo) { second++ })

	device.Release()

	if first != 0 {
		t.Errorf("the replaced registration fired %d times, want 0", first)
	}
	if second != 1 {
		t.Errorf("the current registration fired %d times, want 1", second)
	}
}

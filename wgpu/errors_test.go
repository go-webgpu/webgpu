package wgpu

// Error scope tests. The pure contract tests live in device_lost_test.go and
// wgpu_errors_test.go; the tests here need a real device, are local-only, and
// skip when the wgpu-native library is not available (CI's -run filter does not
// select them).

import (
	"errors"
	"strings"
	"testing"
)

// newErrorScopeTestDevice returns a device for the local-only tests and skips
// when the wgpu-native library is not available.
func newErrorScopeTestDevice(t *testing.T) *Device {
	t.Helper()
	if err := Init(); err != nil {
		t.Skipf("needs the wgpu-native library (set WGPU_NATIVE_PATH): %v", err)
	}
	instance, err := CreateInstance(nil)
	if err != nil {
		t.Fatalf("CreateInstance failed: %v", err)
	}
	t.Cleanup(instance.Release)

	adapter, err := instance.RequestAdapter(nil)
	if err != nil {
		t.Fatalf("RequestAdapter failed: %v", err)
	}
	t.Cleanup(adapter.Release)

	device, err := adapter.RequestDevice(nil)
	if err != nil {
		t.Fatalf("RequestDevice failed: %v", err)
	}
	t.Cleanup(device.Release)
	return device
}

// TestErrorScopeEmptyStack tests popping with no scope pushed: a live device
// answers (nil, ErrErrorScopeEmpty), never a panic.
func TestErrorScopeEmptyStack(t *testing.T) {
	device := newErrorScopeTestDevice(t)

	gpuErr, err := device.PopErrorScope()
	if gpuErr != nil {
		t.Errorf("PopErrorScope on an empty stack = %v, want nil error payload", gpuErr)
	}
	if !errors.Is(err, ErrErrorScopeEmpty) {
		t.Errorf("PopErrorScope on an empty stack err = %v, want ErrErrorScopeEmpty", err)
	}
}

// TestErrorScopeNoError tests a scope that caught nothing: (nil, nil).
func TestErrorScopeNoError(t *testing.T) {
	device := newErrorScopeTestDevice(t)

	if err := device.PushErrorScope(ErrorFilterValidation); err != nil {
		t.Fatalf("PushErrorScope failed: %v", err)
	}
	queue := device.Queue()
	if queue == nil {
		t.Fatal("Queue returned nil")
	}
	defer queue.Release()

	gpuErr, err := device.PopErrorScope()
	if err != nil {
		t.Fatalf("PopErrorScope failed: %v", err)
	}
	if gpuErr != nil {
		t.Errorf("PopErrorScope = %v, want nil: the scope caught nothing", gpuErr)
	}
}

// TestErrorScopeValidation tests capturing a validation error and classifying
// it with errors.Is.
func TestErrorScopeValidation(t *testing.T) {
	device := newErrorScopeTestDevice(t)

	if err := device.PushErrorScope(ErrorFilterValidation); err != nil {
		t.Fatalf("PushErrorScope failed: %v", err)
	}

	// An empty buffer usage is invalid; wgpu-native reports the validation
	// error to the enclosing scope and returns a null buffer.
	buffer, createErr := device.CreateBuffer(&BufferDescriptor{Size: 4})
	if buffer != nil {
		buffer.Release()
	}
	if createErr == nil {
		t.Log("CreateBuffer with an empty usage did not fail at the handle level")
	}

	gpuErr, err := device.PopErrorScope()
	if err != nil {
		t.Fatalf("PopErrorScope failed: %v", err)
	}
	if gpuErr == nil {
		t.Fatal("PopErrorScope = nil, want the captured validation error")
	}
	if gpuErr.Type != ErrorFilterValidation {
		t.Errorf("captured error type = %v, want ErrorFilterValidation", gpuErr.Type)
	}
	if gpuErr.Message == "" {
		t.Error("captured error has an empty message")
	}
	if !errors.Is(gpuErr, ErrValidation) {
		t.Errorf("errors.Is(gpuErr, ErrValidation) = false for %v", gpuErr)
	}
	if errors.Is(gpuErr, ErrOutOfMemory) || errors.Is(gpuErr, ErrInternal) {
		t.Errorf("captured validation error matched another category: %v", gpuErr)
	}

	// The stack is empty again.
	if _, err := device.PopErrorScope(); !errors.Is(err, ErrErrorScopeEmpty) {
		t.Errorf("second PopErrorScope err = %v, want ErrErrorScopeEmpty", err)
	}
}

// TestErrorScopeNested tests nested error scopes (LIFO).
func TestErrorScopeNested(t *testing.T) {
	device := newErrorScopeTestDevice(t)

	if err := device.PushErrorScope(ErrorFilterValidation); err != nil {
		t.Fatalf("PushErrorScope 1 failed: %v", err)
	}
	if err := device.PushErrorScope(ErrorFilterValidation); err != nil {
		t.Fatalf("PushErrorScope 2 failed: %v", err)
	}
	if err := device.PushErrorScope(ErrorFilterValidation); err != nil {
		t.Fatalf("PushErrorScope 3 failed: %v", err)
	}

	// Pop them in reverse order (LIFO); the inner scopes caught nothing.
	for i := 1; i <= 3; i++ {
		gpuErr, err := device.PopErrorScope()
		if err != nil {
			t.Fatalf("PopErrorScope %d failed: %v", i, err)
		}
		if gpuErr != nil {
			t.Errorf("PopErrorScope %d = %v, want nil", i, gpuErr)
		}
	}

	// The stack is now empty: the fourth pop answers ErrErrorScopeEmpty.
	if _, err := device.PopErrorScope(); !errors.Is(err, ErrErrorScopeEmpty) {
		t.Errorf("PopErrorScope on the empty stack err = %v, want ErrErrorScopeEmpty", err)
	}
}

// TestErrorScopeLostFirst tests the lost-first rule: a device lost with a scope
// on its stack answers (nil, nil), not the captured error and not
// ErrErrorScopeEmpty.
func TestErrorScopeLostFirst(t *testing.T) {
	device := newErrorScopeTestDevice(t)

	if err := device.PushErrorScope(ErrorFilterValidation); err != nil {
		t.Fatalf("PushErrorScope failed: %v", err)
	}
	device.Release()

	gpuErr, err := device.PopErrorScope()
	if gpuErr != nil || err != nil {
		t.Errorf("PopErrorScope on a lost device = (%v, %v), want (nil, nil)", gpuErr, err)
	}
}

// TestPushErrorScopeInvalidFilter tests that a filter wgpu-native v29 cannot
// take is rejected and pushes nothing. ErrorFilterInternal is the one that
// would abort the process if it reached the native call (v29 panics on it).
func TestPushErrorScopeInvalidFilter(t *testing.T) {
	device := newErrorScopeTestDevice(t)

	err := device.PushErrorScope(ErrorFilterInternal)
	if err == nil {
		t.Fatal("PushErrorScope(ErrorFilterInternal) = nil, want an error")
	}
	if !strings.Contains(err.Error(), "not supported by wgpu-native v29") {
		t.Errorf("PushErrorScope(ErrorFilterInternal) err = %v, want the v29 limitation named", err)
	}

	if err := device.PushErrorScope(ErrorFilter(42)); err == nil {
		t.Fatal("PushErrorScope(42) = nil, want an error")
	}
	// Nothing was pushed, so the stack is still empty.
	if _, err := device.PopErrorScope(); !errors.Is(err, ErrErrorScopeEmpty) {
		t.Errorf("PopErrorScope after a rejected push err = %v, want ErrErrorScopeEmpty", err)
	}
}

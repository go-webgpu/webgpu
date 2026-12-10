package wgpu

import (
	"errors"
	"fmt"
)

// Sentinel errors for programmatic error handling via errors.Is().
//
// Usage:
//
//	if errors.Is(err, wgpu.ErrValidation) {
//	    // handle validation error
//	}
var (
	// ErrValidation matches any WebGPU validation error.
	ErrValidation = &WGPUError{Type: ErrorTypeValidation}
	// ErrOutOfMemory matches any WebGPU out-of-memory error.
	ErrOutOfMemory = &WGPUError{Type: ErrorTypeOutOfMemory}
	// ErrInternal matches any WebGPU internal error.
	ErrInternal = &WGPUError{Type: ErrorTypeInternal}
	// ErrDeviceLost matches device lost errors. It is a plain sentinel, not a
	// WGPUError: an operation error of type ErrorTypeUnknown is not a loss, and
	// a loss is reported through Device.LostInfo / Device.SetLostCallback, not
	// through the error type. A lost device makes PopErrorScope answer
	// (nil, nil), so no error value carries the loss.
	ErrDeviceLost = errors.New("wgpu: device lost")
	// ErrErrorScopeEmpty is the PopErrorScope answer when the device is alive
	// and no scope is on its error scope stack — a pop without a matching push.
	ErrErrorScopeEmpty = errors.New("wgpu: error scope stack is empty")
	// ErrInvalidDisplayHandle is returned for a display-handle pointer that is
	// nil: by CreateInstance (wgpu-native panics on a NULL display and the panic
	// aborts across the FFI boundary) and by the surface constructors
	// (wgpu-native wraps the surface display in NonNull::new_unchecked, so a
	// NULL is undefined behaviour rather than a validation error).
	ErrInvalidDisplayHandle = &WGPUError{Message: "display handle has a nil display pointer"}
	// ErrMismatchingDisplayHandle is returned by CreateSurfaceFromXlibWindow and
	// CreateSurfaceFromWaylandSurface for a surface whose display connection
	// differs from the instance's DisplayHandle: wgpu-native requires every
	// surface of an instance to use the same connection.
	ErrMismatchingDisplayHandle = &WGPUError{Op: "CreateSurface", Message: "surface display does not match the instance display handle"}
)

// GPUError is an error captured by a device error scope.
//
// Type is the category the scope captured: ErrorFilterValidation,
// ErrorFilterOutOfMemory or ErrorFilterInternal. Unwrap returns the matching
// sentinel, so errors.Is(gpuErr, ErrValidation), ErrOutOfMemory and ErrInternal
// classify it:
//
//	if err := device.PopErrorScope(); err != nil {
//	    switch {
//	    case errors.Is(err, wgpu.ErrValidation):
//	        // handle validation error
//	    case errors.Is(err, wgpu.ErrOutOfMemory):
//	        // handle out-of-memory error
//	    }
//	}
type GPUError struct {
	// Type is the error category that was captured.
	Type ErrorFilter
	// Message is the error message from wgpu-native.
	Message string
}

// Error returns the category and the message from wgpu-native.
func (e *GPUError) Error() string {
	return fmt.Sprintf("wgpu: %s error: %s", e.Type, e.Message)
}

// Unwrap returns the sentinel that identifies the error's category, so
// errors.Is classifies a captured error against ErrValidation, ErrOutOfMemory
// or ErrInternal.
func (e *GPUError) Unwrap() error {
	switch e.Type {
	case ErrorFilterValidation:
		return ErrValidation
	case ErrorFilterOutOfMemory:
		return ErrOutOfMemory
	case ErrorFilterInternal:
		return ErrInternal
	default:
		return nil
	}
}

// WGPUError represents a WebGPU operation error with context.
// Supports errors.Is() and errors.As() for programmatic handling.
type WGPUError struct {
	// Op is the operation that failed (e.g., "CreateBuffer", "RequestAdapter").
	Op string
	// Type is the WebGPU error type (Validation, OutOfMemory, Internal).
	Type ErrorType
	// Message is the error message from wgpu-native.
	Message string
}

// Error returns a formatted error string including the operation name and message.
func (e *WGPUError) Error() string {
	if e.Op != "" && e.Message != "" {
		return fmt.Sprintf("wgpu: %s: %s", e.Op, e.Message)
	}
	if e.Op != "" {
		return fmt.Sprintf("wgpu: %s failed", e.Op)
	}
	if e.Message != "" {
		return "wgpu: " + e.Message
	}
	return "wgpu: unknown error"
}

// Is supports errors.Is() matching by error Type.
// This allows: errors.Is(err, wgpu.ErrValidation)
func (e *WGPUError) Is(target error) bool {
	t, ok := target.(*WGPUError)
	if !ok {
		return false
	}
	// Match by Type if target has no specific Op/Message
	if t.Op == "" && t.Message == "" {
		return e.Type == t.Type
	}
	return e.Op == t.Op && e.Type == t.Type && e.Message == t.Message
}

package wgpu

import (
	"fmt"
	"structs"
	"sync"
	"unsafe"

	"github.com/go-webgpu/goffi/ffi"
)

// PushErrorScope pushes an error scope for catching GPU errors of the given
// filter. The scope stays open until the matching PopErrorScope. Error scopes
// are LIFO (stack-based): the last pushed scope is popped first.
//
// The filter must be ErrorFilterValidation or ErrorFilterOutOfMemory;
// ErrorFilterInternal and any other value are an error and push nothing.
// wgpu-native v29 implements only the first two filters: it panics on any
// other value (src/lib.rs:2709-2713), and a Rust panic crossing extern "C"
// aborts the process.
//
// Example usage:
//
//	if err := device.PushErrorScope(wgpu.ErrorFilterValidation); err != nil {
//	    log.Fatal(err)
//	}
//	// ... GPU operations that might produce validation errors
//	gpuErr, err := device.PopErrorScope()
//	if err != nil {
//	    log.Fatal(err)
//	}
//	if gpuErr != nil {
//	    log.Printf("Validation error: %s", gpuErr.Message)
//	}
func (d *Device) PushErrorScope(filter ErrorFilter) error {
	wireFilter, ok := toWGPUErrorFilter(filter)
	if !ok {
		if filter == ErrorFilterInternal {
			return &WGPUError{Op: "PushErrorScope", Message: "ErrorFilterInternal is not supported by wgpu-native v29"}
		}
		return &WGPUError{Op: "PushErrorScope", Message: fmt.Sprintf("invalid error filter %d", uint32(filter))}
	}
	if err := checkInit(); err != nil {
		return err
	}
	if d == nil || d.handle == 0 {
		return &WGPUError{Op: "PushErrorScope", Message: "device is nil or released"}
	}
	d.scopeMu.Lock()
	procDevicePushErrorScope.Call(d.handle, uintptr(wireFilter)) //nolint:errcheck // void return
	d.scopeDepth++
	d.scopeMu.Unlock()
	return nil
}

// PopErrorScope pops the device's current error scope and returns the error
// caught inside it. It blocks until wgpu-native reports the result;
// wgpu-native v29 reports it synchronously, and the device's owning Instance is
// used only if a binding defers the callback.
//
// The contract has four cases, lost-first, at most one side non-nil:
//   - (nil, nil): the device is lost. The scope stack is not inspected, and no
//     error is reported — the WebGPU spec resolves popErrorScope with null on a
//     lost device. Release sets the loss, so a Pop after Release answers
//     (nil, nil) even though the device was never pushed to.
//   - (*GPUError, nil): the scope caught an error; errors.Is classifies it
//     against ErrValidation, ErrOutOfMemory and ErrInternal.
//   - (nil, nil): the scope was on the stack and caught nothing — the common
//     path.
//   - (nil, ErrErrorScopeEmpty): the live device's scope stack was empty, a
//     pop without a matching push. wgpu-native aborts on a pop of an empty
//     stack (src/lib.rs:2656-2660 unwraps the popped scope), so the binding
//     mirrors the stack depth in Go and answers this case without the native
//     call.
//
// wgpu-native v29 reports the pop synchronously from the native call and
// returns a null future; the wait below only exists so a future binding that
// defers the callback cannot hang. No device lock is held while waiting.
//
// Note: error scopes are LIFO — the last pushed scope is popped first.
func (d *Device) PopErrorScope() (*GPUError, error) {
	if d == nil {
		return nil, &WGPUError{Op: "PopErrorScope", Message: "device is nil"}
	}
	// Lost-first: a lost device answers (nil, nil) whatever the stack holds,
	// and the stack is not touched.
	if _, lost := d.LostInfo(); lost {
		return nil, nil //nolint:nilnil // the contract's answer for a lost device, not a missing error
	}
	if err := checkInit(); err != nil {
		return nil, err
	}
	if d.handle == 0 {
		return nil, &WGPUError{Op: "PopErrorScope", Message: "device is released"}
	}
	if d.instance == nil {
		return nil, &WGPUError{Op: "PopErrorScope", Message: "device has no owning instance"}
	}

	// Reserve the top scope under the lock. scopeDepth mirrors the single
	// native stack, and wgpu-native aborts on a pop of an empty stack, so the
	// empty case is answered here and never reaches the native call. The
	// reservation is not rolled back on a failed pop: a missing callback can
	// then only make the mirror conservative (a later pop answers
	// ErrErrorScopeEmpty while a native scope is still there), never issue a
	// pop against an empty native stack. Push holds the same lock across its
	// native push, so a pop that observes the reserved depth is guaranteed that
	// the native push completed. The lock is released before the native pop and
	// its callback, so no callback can run under it.
	d.scopeMu.Lock()
	if _, lost := d.LostInfo(); lost {
		d.scopeMu.Unlock()
		return nil, nil //nolint:nilnil // lost-first: whatever the stack holds
	}
	if d.scopeDepth == 0 {
		d.scopeMu.Unlock()
		return nil, ErrErrorScopeEmpty
	}
	d.scopeDepth--
	d.scopeMu.Unlock()

	errorScopeCallbackOnce.Do(initErrorScopeCallback)

	result := &errorScopeResult{
		done: make(chan struct{}),
	}

	errorScopeResultsMu.Lock()
	errorScopeResultID++
	resultID := errorScopeResultID
	errorScopeResults[resultID] = result
	errorScopeResultsMu.Unlock()

	// The callback removes the entry when it fires; this removal covers the
	// paths that return before it does.
	defer func() {
		errorScopeResultsMu.Lock()
		delete(errorScopeResults, resultID)
		errorScopeResultsMu.Unlock()
	}()

	callbackInfo := popErrorScopeCallbackInfo{
		nextInChain: 0,
		mode:        CallbackModeAllowProcessEvents,
		callback:    errorScopeCallbackPtr,
		userdata1:   resultID,
		userdata2:   0,
	}

	var pins ffiPins
	defer pins.unpin()

	procDevicePopErrorScope.Call( //nolint:errcheck // the result arrives through the callback
		d.handle,
		pins.ptr(unsafe.Pointer(&callbackInfo)),
	)

	// Wait for the callback. v29 invokes it synchronously inside the native
	// call and returns a null future, so the first iteration takes the done
	// branch; the fallback processes events for a binding that defers it. A
	// device lost meanwhile makes the pop answer (nil, nil) even if the
	// callback never fires. No device lock is held here.
	for {
		select {
		case <-result.done:
			switch result.status {
			case PopErrorScopeStatusSuccess:
				if result.errType == ErrorTypeNoError {
					return nil, nil //nolint:nilnil // the scope caught nothing, the common path
				}
				return &GPUError{
					Type:    errorFilterFromErrorType(result.errType),
					Message: result.message,
				}, nil
			case PopErrorScopeStatusError:
				return nil, ErrErrorScopeEmpty
			default:
				return nil, &WGPUError{Op: "PopErrorScope", Message: fmt.Sprintf("error scope callback cancelled (status %d)", result.status)}
			}
		default:
			if _, lost := d.LostInfo(); lost {
				return nil, nil //nolint:nilnil // lost-first: whatever the stack holds
			}
			d.instance.ProcessEvents()
		}
	}
}

// popErrorScopeCallbackInfo matches WGPUPopErrorScopeCallbackInfo C struct.
type popErrorScopeCallbackInfo struct {
	_           structs.HostLayout
	nextInChain uintptr // *ChainedStruct
	mode        CallbackMode
	callback    uintptr // function pointer
	userdata1   uintptr
	userdata2   uintptr
}

// errorScopeResult holds the result of a PopErrorScope operation.
type errorScopeResult struct {
	done    chan struct{}
	status  PopErrorScopeStatus
	errType ErrorType
	message string
}

var (
	// errorScopeResults is the global registry for pending error scope operations.
	// Protected by errorScopeResultsMu for concurrent access.
	errorScopeResults   = make(map[uintptr]*errorScopeResult)
	errorScopeResultsMu sync.Mutex
	errorScopeResultID  uintptr

	// errorScopeCallbackPtr is the callback function pointer (created once).
	// Protected by errorScopeCallbackOnce for concurrent initialization.
	errorScopeCallbackPtr  uintptr
	errorScopeCallbackOnce sync.Once
)

// handleErrorScopeCallback completes a request after the platform callback
// entry normalizes the ABI-specific WGPUStringView representation.
func handleErrorScopeCallback(status uintptr, errType uintptr, message StringView, userdata1 uintptr) uintptr {
	// Find and complete the operation
	errorScopeResultsMu.Lock()
	result, ok := errorScopeResults[userdata1]
	if ok {
		delete(errorScopeResults, userdata1)
	}
	errorScopeResultsMu.Unlock()

	if ok && result != nil {
		result.status = PopErrorScopeStatus(status)
		result.errType = ErrorType(errType)
		result.message = stringViewToString(message)
		close(result.done)
	}

	return 0 // void return
}

// initErrorScopeCallback creates the platform-correct C callback function pointer.
func initErrorScopeCallback() {
	errorScopeCallbackPtr = ffi.NewCallback(errorScopeCallbackEntry)
}

//go:build windows

package wgpu

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/go-webgpu/goffi/ffi"
	"github.com/go-webgpu/goffi/types"
)

// windowsLibrary wraps syscall.LazyDLL to implement the Library interface.
type windowsLibrary struct {
	dll *syscall.LazyDLL
}

// windowsProc wraps syscall.LazyProc to implement the Proc interface.
type windowsProc struct {
	proc    *syscall.LazyProc
	byValue map[int]*types.TypeDescriptor // set once by declareByValue, before any call
	viaFFI  bool                          // winNeedsFFI for byValue on this GOARCH

	// The goffi call interface for viaFFI procs, prepared on the first call. A proc
	// is always called with the same argument count; goffi rejects any other.
	cifOnce sync.Once
	cif     types.CallInterface
	cifErr  error
}

func (w *windowsProc) setByValue(args map[int]*types.TypeDescriptor) {
	w.byValue = args
	w.viaFFI = winNeedsFFI(runtime.GOARCH, args)
}

// loadLibrary loads a DLL using Windows syscall.NewLazyDLL.
// Returns a Library interface that can be used to get procedures.
// The DLL is eagerly loaded to report errors immediately.
func loadLibrary(name string) (Library, error) {
	dll := syscall.NewLazyDLL(name)
	// Force eager load to detect missing DLL immediately.
	if err := dll.Load(); err != nil {
		return nil, err
	}
	return &windowsLibrary{dll: dll}, nil
}

// NewProc retrieves a procedure from the Windows DLL.
func (w *windowsLibrary) NewProc(name string) Proc {
	return &windowsProc{
		proc: w.dll.NewProc(name),
	}
}

// Call invokes the Windows procedure with the given arguments.
// This directly delegates to syscall.LazyProc.Call().
func (w *windowsProc) Call(args ...uintptr) (uintptr, uintptr, error) {
	if w.viaFFI {
		return w.callFFI(args)
	}
	if w.byValue != nil {
		args = winByValueArgs(runtime.GOARCH, w.byValue, args)
	}
	return w.proc.Call(args...)
}

// callFFI calls through goffi, which puts float arguments in the FP registers the
// Windows arm64 convention reads them from.
func (w *windowsProc) callFFI(args []uintptr) (uintptr, uintptr, error) {
	w.cifOnce.Do(func() {
		if w.cifErr = w.proc.Find(); w.cifErr != nil {
			return
		}
		err := ffi.PrepareCallInterface(&w.cif, types.WindowsCallingConvention, types.PointerTypeDescriptor,
			ffiArgTypes(w.byValue, len(args)))
		if err != nil {
			w.cifErr = fmt.Errorf("wgpu: failed to prepare CIF for %s: %w", w.proc.Name, err)
		}
	})
	if w.cifErr != nil {
		return 0, 0, w.cifErr
	}
	var result uintptr
	_, err := ffi.CallFunction(&w.cif, ptrFromUintptr(w.proc.Addr()), unsafe.Pointer(&result), ffiArgValues(w.byValue, args))
	if err != nil {
		return 0, 0, fmt.Errorf("wgpu: call to %s failed: %w", w.proc.Name, err)
	}
	return result, 0, nil
}

// CallFloat32 invokes a float32-returning procedure through goffi so the
// Windows x64 ABI reads XMM0. syscall.LazyProc.Call only exposes integer
// return registers and therefore cannot safely call this signature.
func (w *windowsProc) CallFloat32(args ...uintptr) (float32, error) {
	if err := w.proc.Find(); err != nil {
		return 0, err
	}
	return callFloat32(
		nativeFloat32CallOps,
		w.proc.Name,
		types.WindowsCallingConvention,
		ptrFromUintptr(w.proc.Addr()),
		args...,
	)
}

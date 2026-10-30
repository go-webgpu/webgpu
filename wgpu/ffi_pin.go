package wgpu

import (
	"runtime"
	"unsafe"
)

// ffiPins hands Go memory to native code.
//
// Proc.Call is an interface method: Go frames run between a uintptr conversion at a
// call site and the syscall, so the compiler's rule for pointers converted in the
// argument list of an assembly function (GOROOT src/unsafe/unsafe.go, rule 4) does
// not apply, even where the platform loader ends in syscall.LazyProc.Call. A stack
// object passed as uintptr moves when the stack grows during those frames, and a heap
// object referenced only by a uintptr may be freed. Pinning moves the object to the
// heap (Pin takes an interface), keeps it in place and alive until unpin, including
// objects referenced from uintptr fields of wire structs that native code reads
// during the call.
//
// Every Go address passed to native code goes through ffiPins;
// TestABIFFIAddressesPinned fails on a uintptr(unsafe.Pointer(...)) anywhere else.
type ffiPins struct {
	p runtime.Pinner
}

// ptr pins the object p points to and returns its address; nil gives 0.
func (f *ffiPins) ptr(p unsafe.Pointer) uintptr {
	if p == nil {
		return 0
	}
	f.p.Pin(p)
	return uintptr(p)
}

// stringView pins the bytes of s and returns a StringView of them. An empty
// string gives the null view, which webgpu.h reads as "no label".
func (f *ffiPins) stringView(s string) StringView {
	if len(s) == 0 {
		return EmptyStringView()
	}
	return StringView{
		Data:   f.ptr(unsafe.Pointer(unsafe.StringData(s))),
		Length: uintptr(len(s)),
	}
}

// unpin releases every object pinned by f. Defer it right after declaring f: an
// unreachable Pinner that still holds pins makes the runtime throw.
func (f *ffiPins) unpin() {
	f.p.Unpin()
}

// pinSlice pins the backing array of s and returns the address of its first
// element; an empty slice gives 0.
func pinSlice[T any](f *ffiPins, s []T) uintptr {
	if len(s) == 0 {
		return 0
	}
	return f.ptr(unsafe.Pointer(&s[0]))
}

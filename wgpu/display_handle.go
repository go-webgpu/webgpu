package wgpu

import "unsafe"

// displayHandleKind tags the platform variant of a DisplayHandle. It is
// unexported so that future variants (for example XCB, which gogpu/wgpu adds
// with its XCB surface target) stay additive.
type displayHandleKind uint32

const (
	displayHandleNone displayHandleKind = iota
	displayHandleXlib
	displayHandleWayland
)

// DisplayHandle is a platform display connection (an X11 Display* or a Wayland
// wl_display*) passed to CreateInstance through InstanceDescriptor.Display so
// that wgpu-native's GLES backend can present on Wayland (wgpu-native
// WGPUInstanceExtras.displayHandle). The other backends ignore it. The zero
// value means none and is the right value where no display connection is
// needed.
//
// Every surface created from an instance that carries a display handle must
// use the same connection; CreateSurfaceFromXlibWindow and
// CreateSurfaceFromWaylandSurface reject a nil pointer or a different
// connection with ErrInvalidDisplayHandle / ErrMismatchingDisplayHandle before
// reaching wgpu-native.
//
// The handle is the caller's C memory: the binding neither owns nor pins it,
// so it must outlive the instance and every surface created from it.
//
// Matches the gogpu/wgpu API for cross-project compatibility.
type DisplayHandle struct {
	kind displayHandleKind
	ptr  uintptr
}

// DisplayHandleFromXlib returns a DisplayHandle for an X11 connection via
// Xlib. display is the Xlib Display*; CreateInstance rejects a nil pointer with
// ErrInvalidDisplayHandle, because wgpu-native panics (and the panic aborts the
// process across the FFI boundary) on a NULL display. The X11 screen is 0.
func DisplayHandleFromXlib(display uintptr) DisplayHandle {
	return DisplayHandle{kind: displayHandleXlib, ptr: display}
}

// DisplayHandleFromWayland returns a DisplayHandle for a Wayland connection.
// display is the wl_display*; CreateInstance rejects a nil pointer with
// ErrInvalidDisplayHandle, because wgpu-native panics on a NULL display.
func DisplayHandleFromWayland(display uintptr) DisplayHandle {
	return DisplayHandle{kind: displayHandleWayland, ptr: display}
}

// IsZero reports whether h carries no display connection.
func (h DisplayHandle) IsZero() bool { return h.kind == displayHandleNone }

// wire converts the handle to WGPUNativeDisplayHandle (wgpu.h): a type tag and
// a tagged union whose active variant starts at offset 8. The Xlib variant is
// a display pointer followed by the screen number, which stays 0, as in
// gogpu/wgpu; the Wayland variant is the display pointer alone.
func (h DisplayHandle) wire() (nativeDisplayHandleWire, error) {
	var w nativeDisplayHandleWire
	switch h.kind {
	case displayHandleNone:
		return w, nil
	case displayHandleXlib:
		w.Type = uint32(NativeDisplayHandleTypeXlib)
	case displayHandleWayland:
		w.Type = uint32(NativeDisplayHandleTypeWayland)
	default:
		// Unreachable through the public API (the kind is unexported). A bad
		// kind must not fall through to a NULL wgpu-native would abort on.
		return nativeDisplayHandleWire{}, ErrInvalidDisplayHandle
	}
	if h.ptr == 0 {
		return nativeDisplayHandleWire{}, ErrInvalidDisplayHandle
	}
	*(*uintptr)(unsafe.Pointer(&w.Data[0])) = h.ptr
	return w, nil
}

// checkSurfaceDisplay verifies that a surface's display connection matches the
// instance's, as wgpu-native requires: all surfaces of an instance created with
// a display handle must use the same connection. A nil display is rejected
// first: wgpu-native wraps the surface display in NonNull::new_unchecked, so a
// NULL is undefined behaviour, not a validation error. An instance without a
// display handle imposes no constraint on the connection besides that.
func (h DisplayHandle) checkSurfaceDisplay(kind displayHandleKind, display uintptr) error {
	if display == 0 {
		return ErrInvalidDisplayHandle
	}
	if h.IsZero() {
		return nil
	}
	if h.kind != kind || h.ptr != display {
		return ErrMismatchingDisplayHandle
	}
	return nil
}

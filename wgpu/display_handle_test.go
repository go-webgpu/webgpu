package wgpu

// DisplayHandle (card 0080): the wire mapping of WGPUNativeDisplayHandle, the
// Go-side input validation and the surface/instance connection check. Pure
// functions, no GPU; names start with TestABI so CI's no-GPU filter runs them.

import (
	"errors"
	"os"
	"regexp"
	"strconv"
	"testing"
	"unsafe"

	"github.com/gogpu/gputypes"
)

// dataPtr reads the union's pointer field back from the wire struct.
func dataPtr(data [16]byte) uintptr {
	return *(*uintptr)(unsafe.Pointer(&data[0]))
}

func TestABIDisplayHandleWireMapping(t *testing.T) {
	cases := []struct {
		name     string
		handle   DisplayHandle
		wantType NativeDisplayHandleType
		wantPtr  uintptr
	}{
		{"zero is none", DisplayHandle{}, NativeDisplayHandleTypeNone, 0},
		{"xlib", DisplayHandleFromXlib(0x1234), NativeDisplayHandleTypeXlib, 0x1234},
		{"wayland", DisplayHandleFromWayland(0x5678), NativeDisplayHandleTypeWayland, 0x5678},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, err := tc.handle.wire()
			if err != nil {
				t.Fatalf("wire: %v", err)
			}
			if NativeDisplayHandleType(w.Type) != tc.wantType {
				t.Errorf("type = %#x, want %#x", w.Type, tc.wantType)
			}
			if got := dataPtr(w.Data); got != tc.wantPtr {
				t.Errorf("display pointer = %#x, want %#x", got, tc.wantPtr)
			}
			// The Xlib screen stays 0 (wgpu uses 0; the public type has no screen field).
			if w.Data[8] != 0 || w.Data[9] != 0 || w.Data[10] != 0 || w.Data[11] != 0 {
				t.Errorf("screen bytes = %x, want zero", w.Data[8:12])
			}
		})
	}

	for _, nilHandle := range []DisplayHandle{DisplayHandleFromXlib(0), DisplayHandleFromWayland(0)} {
		w, err := nilHandle.wire()
		if !errors.Is(err, ErrInvalidDisplayHandle) {
			t.Errorf("nil pointer: err = %v, want ErrInvalidDisplayHandle", err)
		}
		if w.Type != 0 || dataPtr(w.Data) != 0 {
			t.Errorf("nil pointer: wire = %+v, want zero", w)
		}
	}
}

func TestABIDisplayHandleSurfaceCheck(t *testing.T) {
	const conn = 0x1000
	xlib := DisplayHandleFromXlib(conn)
	wayland := DisplayHandleFromWayland(conn)
	cases := []struct {
		name    string
		inst    DisplayHandle
		kind    displayHandleKind
		display uintptr
		wantErr error // nil, ErrInvalidDisplayHandle or ErrMismatchingDisplayHandle
	}{
		{"no instance display, xlib surface", DisplayHandle{}, displayHandleXlib, conn, nil},
		{"no instance display, wayland surface", DisplayHandle{}, displayHandleWayland, conn, nil},
		{"same xlib connection", xlib, displayHandleXlib, conn, nil},
		{"different xlib connection", xlib, displayHandleXlib, 0x2000, ErrMismatchingDisplayHandle},
		{"wayland surface on an xlib instance", xlib, displayHandleWayland, conn, ErrMismatchingDisplayHandle},
		{"same wayland connection", wayland, displayHandleWayland, conn, nil},
		{"xlib surface on a wayland instance", wayland, displayHandleXlib, conn, ErrMismatchingDisplayHandle},
		{"different wayland connection", wayland, displayHandleWayland, 0x2000, ErrMismatchingDisplayHandle},
		// A nil display is undefined behaviour in wgpu-native (NonNull::new_unchecked),
		// so it is rejected whether or not the instance carries a handle.
		{"nil xlib display, bare instance", DisplayHandle{}, displayHandleXlib, 0, ErrInvalidDisplayHandle},
		{"nil wayland display, bare instance", DisplayHandle{}, displayHandleWayland, 0, ErrInvalidDisplayHandle},
		{"nil display, instance with a handle", xlib, displayHandleXlib, 0, ErrInvalidDisplayHandle},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.inst.checkSurfaceDisplay(tc.kind, tc.display)
			if tc.wantErr == nil {
				if err != nil {
					t.Errorf("err = %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestABIDisplayHandleIsZero(t *testing.T) {
	if !(DisplayHandle{}).IsZero() {
		t.Error("zero value: IsZero() = false, want true")
	}
	// A nil pointer is invalid, but it is not "no handle": CreateInstance must
	// reject it rather than silently drop it.
	if DisplayHandleFromXlib(0).IsZero() || DisplayHandleFromWayland(0).IsZero() {
		t.Error("constructor handle with a nil pointer: IsZero() = true, want false")
	}
}

func TestABIInstanceExtrasChainedForDisplay(t *testing.T) {
	// An empty descriptor chains nothing: wgpu-native defaults, like CreateInstance(nil).
	if _, chained, err := buildInstanceExtras(&InstanceDescriptor{}); err != nil || chained {
		t.Fatalf("empty descriptor: chained=%v err=%v, want false, nil", chained, err)
	}

	// The display handle alone must chain WGPUInstanceExtras and carry the handle.
	const display = 0x9abc
	extras, chained, err := buildInstanceExtras(&InstanceDescriptor{Display: DisplayHandleFromXlib(display)})
	if err != nil || !chained {
		t.Fatalf("display only: chained=%v err=%v, want true, nil", chained, err)
	}
	if extras.Chain.SType != uint32(STypeInstanceExtras) || extras.Chain.Next != 0 {
		t.Errorf("chain = %+v, want sType %#x and no next", extras.Chain, STypeInstanceExtras)
	}
	if extras.Backends != 0 {
		t.Errorf("backends = %#x, want 0 (wgpu-native default, all backends)", extras.Backends)
	}
	if extras.Flags != wgpuInstanceFlagDefault {
		t.Errorf("flags = %#x, want the wgpu-native default %#x", extras.Flags, wgpuInstanceFlagDefault)
	}
	if NativeDisplayHandleType(extras.DisplayHandle.Type) != NativeDisplayHandleTypeXlib {
		t.Errorf("display type = %#x, want xlib", extras.DisplayHandle.Type)
	}
	if got := dataPtr(extras.DisplayHandle.Data); got != display {
		t.Errorf("display pointer = %#x, want %#x", got, display)
	}

	// A nil display pointer is rejected before the native call.
	if _, _, buildErr := buildInstanceExtras(&InstanceDescriptor{Display: DisplayHandleFromWayland(0)}); !errors.Is(buildErr, ErrInvalidDisplayHandle) {
		t.Errorf("nil display: err = %v, want ErrInvalidDisplayHandle", buildErr)
	}

	// Unknown bits in backends and flags are still rejected.
	if _, _, buildErr := buildInstanceExtras(&InstanceDescriptor{Backends: gputypes.Backends(1 << 7)}); buildErr == nil {
		t.Error("invalid backends accepted")
	}
	if _, _, buildErr := buildInstanceExtras(&InstanceDescriptor{Flags: gputypes.InstanceFlags(1 << 7)}); buildErr == nil {
		t.Error("invalid instance flags accepted")
	}

	// Flags combination with the display: the display does not disturb the mapping.
	extras, _, err = buildInstanceExtras(&InstanceDescriptor{
		Backends: gputypes.BackendsVulkan,
		Display:  DisplayHandleFromWayland(display),
	})
	if err != nil {
		t.Fatalf("backends+display: %v", err)
	}
	if NativeDisplayHandleType(extras.DisplayHandle.Type) != NativeDisplayHandleTypeWayland {
		t.Errorf("display type = %#x, want wayland", extras.DisplayHandle.Type)
	}
}

// TestABIDisplayHandleTypeHeaderValues pins NativeDisplayHandleType to the
// vendored wgpu.h. The constants pre-date this card, but the display-handle
// wire mapping is their first consumer, so a mismatch must fail here rather
// than reach wgpu-native, which matches on the same tags.
func TestABIDisplayHandleTypeHeaderValues(t *testing.T) {
	data, err := os.ReadFile(wgpuNativeHeaderPath)
	if err != nil {
		t.Fatalf("read vendored wgpu.h: %v", err)
	}
	re := regexp.MustCompile(`WGPUNativeDisplayHandleType_([A-Za-z0-9]+)\s*=\s*0x([0-9A-Fa-f]+)`)
	header := make(map[string]uint64)
	for _, m := range re.FindAllStringSubmatch(string(data), -1) {
		v, err := strconv.ParseUint(m[2], 16, 64)
		if err != nil {
			t.Fatalf("parse %q: %v", m[0], err)
		}
		header[m[1]] = v
	}
	if len(header) == 0 {
		t.Fatal("WGPUNativeDisplayHandleType not found in the vendored wgpu.h")
	}
	ours := map[string]NativeDisplayHandleType{
		"None":    NativeDisplayHandleTypeNone,
		"Xlib":    NativeDisplayHandleTypeXlib,
		"Xcb":     NativeDisplayHandleTypeXcb,
		"Wayland": NativeDisplayHandleTypeWayland,
	}
	for name, got := range ours {
		want, ok := header[name]
		if !ok {
			t.Errorf("WGPUNativeDisplayHandleType_%s not found in wgpu.h", name)
			continue
		}
		if uint64(got) != want {
			t.Errorf("NativeDisplayHandleType%s = %#x, wgpu.h value is %#x", name, uint64(got), want)
		}
	}
	for name := range header {
		if _, ok := ours[name]; !ok && name != "Force32" {
			t.Errorf("wgpu.h member %s has no constant here and is not declared header-only", name)
		}
	}
}

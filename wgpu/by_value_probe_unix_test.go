//go:build linux || darwin

package wgpu

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/go-webgpu/goffi/types"
)

// byValueProbeC mirrors the by-value shapes of webgpu.h: a callback info (40 bytes,
// MEMORY class on SysV amd64), a StringView (16 bytes, two registers on SysV and
// AArch64), AdapterInfo (96 bytes) and SetViewport's six floats (FP registers). Each
// function returns what the callee received.
const byValueProbeC = `#include <stdint.h>
#include <stddef.h>
typedef struct { void *nextInChain; uint32_t mode; void *callback; void *userdata1; void *userdata2; } CallbackInfo;
typedef struct { const char *data; size_t length; } StringView;
uint64_t probe_callback_info(void *instance, void *options, CallbackInfo info) {
	(void)instance; (void)options;
	return (uint64_t)(uintptr_t)info.userdata1 + (uint64_t)info.mode * 0x10000;
}
uint64_t probe_string_view(void *encoder, StringView label) {
	(void)encoder;
	return label.length == 6 && label.data[0] == 'm' && label.data[5] == 'r';
}
typedef struct {
	void *nextInChain; StringView vendor, architecture, device, description;
	uint32_t backendType, adapterType, vendorID, deviceID, subgroupMinSize, subgroupMaxSize;
} AdapterInfo;
uint64_t probe_adapter_info(AdapterInfo info) {
	return (uint64_t)info.vendorID + info.description.length * 0x100000000ull + info.subgroupMaxSize * 0x1000000000000ull;
}
uint64_t probe_viewport(void *pass, float x, float y, float width, float height, float minDepth, float maxDepth) {
	(void)pass;
	return x == 1.5f && y == 2.0f && width == 640.0f && height == 480.0f && minDepth == 0.25f && maxDepth == 0.75f;
}
`

// requireEnabled reports whether WEBGPU_REQUIRE (comma-separated) names what.
func requireEnabled(what string) bool {
	return slices.Contains(strings.Split(os.Getenv("WEBGPU_REQUIRE"), ","), what)
}

// buildProbeLibrary compiles byValueProbeC into a shared library in a temp dir.
// Without a C compiler it skips, unless WEBGPU_REQUIRE contains "cc" (set in CI).
func buildProbeLibrary(t *testing.T) string {
	t.Helper()
	cc := os.Getenv("CC")
	if cc == "" {
		cc = "cc"
	}
	if _, err := exec.LookPath(cc); err != nil {
		if requireEnabled("cc") {
			t.Fatalf("WEBGPU_REQUIRE=cc but no C compiler: %v", err)
		}
		t.Skipf("no C compiler (%v); set WEBGPU_REQUIRE=cc to make this a failure", err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "probe.c")
	if err := os.WriteFile(src, []byte(byValueProbeC), 0o600); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(dir, "libprobe.so")
	if out, err := exec.Command(cc, "-shared", "-fPIC", "-O2", "-o", lib, src).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", cc, err, out)
	}
	return lib
}

// TestABIByValueStructProbe calls a C library through the package's own unix loader
// with the by-value declarations the binding uses for webgpu.h.
func TestABIByValueStructProbe(t *testing.T) {
	lib, err := loadLibrary(buildProbeLibrary(t))
	if err != nil {
		t.Fatal(err)
	}

	info := lib.NewProc("probe_callback_info")
	info.(byValueProc).setByValue(map[int]*types.TypeDescriptor{2: callbackInfoArgType})
	cb := RequestAdapterCallbackInfo{Mode: CallbackModeAllowProcessEvents, Callback: 0xc0de, Userdata1: 0x1234}
	var pins ffiPins
	defer pins.unpin()
	got, _, err := info.Call(0x1000, 0, pins.ptr(unsafe.Pointer(&cb)))
	if err != nil {
		t.Fatal(err)
	}
	if want := uintptr(0x1234) + uintptr(cb.Mode)*0x10000; got != want {
		t.Errorf("callback info by value: callee read %#x, want %#x", got, want)
	}

	sv := lib.NewProc("probe_string_view")
	sv.(byValueProc).setByValue(map[int]*types.TypeDescriptor{1: stringViewArgType})
	label := pins.stringView("marker")
	got, _, err = sv.Call(0x1000, pins.ptr(unsafe.Pointer(&label)))
	if err != nil {
		t.Fatal(err)
	}
	if got != 1 {
		t.Errorf("StringView by value: callee did not see the label %q", "marker")
	}

	// 96 bytes, as wgpuAdapterInfoFreeMembers takes it: 12 stack slots on SysV amd64.
	ai := lib.NewProc("probe_adapter_info")
	ai.(byValueProc).setByValue(map[int]*types.TypeDescriptor{0: adapterInfoArgType})
	adapter := AdapterInfo{VendorID: 0x10de, Description: pins.stringView("probe"), SubgroupMaxSize: 64}
	got, _, err = callRecovered(ai, pins.ptr(unsafe.Pointer(&adapter)))
	if err != nil {
		t.Fatalf("AdapterInfo by value: %v", err)
	}
	if want := uintptr(0x10de) + 5<<32 + 64<<48; got != want {
		t.Errorf("AdapterInfo by value: callee read %#x, want %#x", got, want)
	}

	// Six floats, declared and passed exactly as RenderPassEncoder.SetViewport does.
	vp := lib.NewProc("probe_viewport")
	for _, d := range byValueDecls() {
		if d.name == "wgpuRenderPassEncoderSetViewport" {
			vp.(byValueProc).setByValue(d.args)
		}
	}
	f := func(v float32) uintptr { return uintptr(math.Float32bits(v)) }
	got, _, err = vp.Call(0x1000, f(1.5), f(2), f(640), f(480), f(0.25), f(0.75))
	if err != nil {
		t.Fatal(err)
	}
	if got != 1 {
		t.Errorf("float args: callee did not read (1.5, 2, 640, 480, 0.25, 0.75)")
	}
}

// callRecovered turns a panic inside the loader into an error, so one failing shape
// does not hide the others.
func callRecovered(p Proc, args ...uintptr) (r uintptr, r2 uintptr, err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("loader panicked: %v", v)
		}
	}()
	return p.Call(args...)
}

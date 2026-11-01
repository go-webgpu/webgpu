package wgpu

import (
	"testing"

	"github.com/gogpu/gputypes"
)

func TestRequestAdapter(t *testing.T) {
	inst, err := CreateInstance(nil)
	if err != nil {
		t.Fatalf("CreateInstance failed: %v", err)
	}
	defer inst.Release()

	t.Log("Requesting adapter...")
	adapter, err := inst.RequestAdapter(nil)
	if err != nil {
		t.Fatalf("RequestAdapter failed: %v", err)
	}
	defer adapter.Release()

	if adapter.Handle() == 0 {
		t.Fatal("Adapter handle is zero")
	}

	t.Logf("Adapter obtained: handle=%#x", adapter.Handle())
}

// TestAdapterInfoAndFeatures calls the APIs that free native memory through a struct
// passed by value (wgpuAdapterInfoFreeMembers, 96 bytes; wgpuSupportedFeaturesFreeMembers,
// 16 bytes). On Linux amd64 with goffi v0.6.3 the 96-byte one panics in goffi (card 0073).
func TestAdapterInfoAndFeatures(t *testing.T) {
	inst, err := CreateInstance(nil)
	if err != nil {
		t.Fatalf("CreateInstance failed: %v", err)
	}
	defer inst.Release()
	adapter, err := inst.RequestAdapter(nil)
	if err != nil {
		t.Fatalf("RequestAdapter failed: %v", err)
	}
	defer adapter.Release()

	info, err := adapter.Info()
	if err != nil {
		t.Fatalf("Info failed: %v", err)
	}
	if info.BackendType == 0 {
		t.Errorf("Info().BackendType = 0, want a backend")
	}
	if info.Vendor == "" && info.Device == "" && info.Description == "" {
		t.Errorf("Info() returned no vendor, device or description: %+v", info)
	}
	t.Logf("adapter: %+v", info)
	_ = adapter.Features() // must not crash; an adapter may report none
}

// TestABIStringViewToStringCopies guards Adapter.Info and the callback messages: the
// native bytes are freed (wgpuAdapterInfoFreeMembers) or reused (after the callback)
// while the Go string lives on, so the string must not alias them.
func TestABIStringViewToStringCopies(t *testing.T) {
	native := []byte("llvmpipe (LLVM 17.0.6, 256 bits)")
	var pins ffiPins
	defer pins.unpin()
	sv := StringView{Data: pinSlice(&pins, native), Length: uintptr(len(native))}

	got := stringViewToString(sv)
	for i := range native {
		native[i] = 0xAA // what a freed and reused allocation may hold
	}
	if want := "llvmpipe (LLVM 17.0.6, 256 bits)"; got != want {
		t.Errorf("string changed when the native bytes did: got %q, want %q", got, want)
	}
}

func TestRequestAdapterWithOptions(t *testing.T) {
	inst, err := CreateInstance(nil)
	if err != nil {
		t.Fatalf("CreateInstance failed: %v", err)
	}
	defer inst.Release()

	options := &RequestAdapterOptions{
		PowerPreference: gputypes.PowerPreferenceHighPerformance,
	}

	t.Log("Requesting high-performance adapter...")
	adapter, err := inst.RequestAdapter(options)
	if err != nil {
		t.Fatalf("RequestAdapter failed: %v", err)
	}
	defer adapter.Release()

	t.Logf("Adapter obtained: handle=%#x", adapter.Handle())
}

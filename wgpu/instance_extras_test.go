package wgpu

import (
	"bufio"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/gogpu/gputypes"
)

// wgpuHeaderFlags returns the "static const <typ> <typ>_<Name> = <expr>;" constants of
// the vendored wgpu.h by name. The expressions are the forms wgpu.h uses: a hex or
// decimal literal, "1 << n", and "|" of those in parentheses.
func wgpuHeaderFlags(t *testing.T, typ string) map[string]uint64 {
	t.Helper()
	f, err := os.Open(wgpuNativeHeaderPath)
	if err != nil {
		t.Fatalf("open vendored header: %v", err)
	}
	defer f.Close()
	re := regexp.MustCompile(`^static const ` + typ + ` ` + typ + `_(\w+) = (.+);`)
	out := map[string]uint64{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		m := re.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		var v uint64
		for _, term := range strings.Split(m[2], "|") {
			term = strings.Trim(strings.TrimSpace(term), "()")
			if a, b, ok := strings.Cut(term, "<<"); ok {
				base, err1 := strconv.ParseUint(strings.TrimSpace(a), 0, 64)
				shift, err2 := strconv.ParseUint(strings.TrimSpace(b), 0, 64)
				if err1 != nil || err2 != nil {
					t.Fatalf("%s_%s: cannot evaluate %q", typ, m[1], m[2])
				}
				v |= base << shift
				continue
			}
			n, err := strconv.ParseUint(term, 0, 64)
			if err != nil {
				t.Fatalf("%s_%s: cannot evaluate %q", typ, m[1], m[2])
			}
			v |= n
		}
		out[m[1]] = v
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatalf("no %s constants in %s", typ, wgpuNativeHeaderPath)
	}
	return out
}

// TestABIInstanceBackendsAgainstHeader checks the backend conversion against wgpu.h:
// each gputypes backend, the composite sets, and every bit outside the gputypes
// constants (rejected).
func TestABIInstanceBackendsAgainstHeader(t *testing.T) {
	h := wgpuHeaderFlags(t, "WGPUInstanceBackend")
	single := map[gputypes.Backends]string{
		gputypes.BackendsVulkan:        "Vulkan",
		gputypes.BackendsGL:            "GL",
		gputypes.BackendsMetal:         "Metal",
		gputypes.BackendsDX12:          "DX12",
		gputypes.BackendsBrowserWebGPU: "BrowserWebGPU",
	}
	for gp, name := range single {
		want, ok := h[name]
		if !ok {
			t.Fatalf("wgpu.h has no WGPUInstanceBackend_%s", name)
		}
		if got, ok := toWGPUInstanceBackends(gp); !ok || got != want {
			t.Errorf("Backends %s (%#x): got %#x ok=%v, want WGPUInstanceBackend_%s = %#x", name, uint8(gp), got, ok, name, want)
		}
	}
	for _, c := range []struct {
		gp   gputypes.Backends
		want uint64
	}{
		{gputypes.BackendsNone, h["All"]},
		{gputypes.BackendsPrimary, h["Primary"]},
		{gputypes.BackendsSecondary, h["Secondary"]},
		{gputypes.BackendsAll, h["Primary"] | h["Secondary"]},
	} {
		if got, ok := toWGPUInstanceBackends(c.gp); !ok || got != c.want {
			t.Errorf("Backends %#x: got %#x ok=%v, want %#x", uint8(c.gp), got, ok, c.want)
		}
	}
	for bit := 0; bit < 8; bit++ {
		b := gputypes.Backends(1 << bit)
		if _, known := single[b]; known {
			continue
		}
		if got, ok := toWGPUInstanceBackends(b); ok {
			t.Errorf("Backends bit %#x is no gputypes backend but converted to %#x", uint8(b), got)
		}
	}
}

// TestABIInstanceFlagsAgainstHeader does the same for instance flags. InstanceFlagsNone
// maps to WGPUInstanceFlag_Default, so that chaining the extras struct for backends
// alone keeps the flags a nil descriptor gets.
func TestABIInstanceFlagsAgainstHeader(t *testing.T) {
	h := wgpuHeaderFlags(t, "WGPUInstanceFlag")
	single := map[gputypes.InstanceFlags]string{
		gputypes.InstanceFlagsDebug:              "Debug",
		gputypes.InstanceFlagsValidation:         "Validation",
		gputypes.InstanceFlagsDiscardHalLabels:   "DiscardHalLabels",
		gputypes.InstanceFlagsGPUBasedValidation: "GPUBasedValidation",
	}
	for gp, name := range single {
		want, ok := h[name]
		if !ok {
			t.Fatalf("wgpu.h has no WGPUInstanceFlag_%s", name)
		}
		if got, ok := toWGPUInstanceFlags(gp); !ok || got != want {
			t.Errorf("InstanceFlags %s (%#x): got %#x ok=%v, want WGPUInstanceFlag_%s = %#x", name, uint8(gp), got, ok, name, want)
		}
	}
	if got, ok := toWGPUInstanceFlags(gputypes.InstanceFlagsNone); !ok || got != h["Default"] {
		t.Errorf("InstanceFlagsNone: got %#x ok=%v, want WGPUInstanceFlag_Default = %#x", got, ok, h["Default"])
	}
	both := gputypes.InstanceFlagsDebug | gputypes.InstanceFlagsValidation
	if got, ok := toWGPUInstanceFlags(both); !ok || got != h["Debug"]|h["Validation"] {
		t.Errorf("Debug|Validation: got %#x ok=%v, want %#x", got, ok, h["Debug"]|h["Validation"])
	}
	for bit := 0; bit < 8; bit++ {
		f := gputypes.InstanceFlags(1 << bit)
		if _, known := single[f]; known {
			continue
		}
		if got, ok := toWGPUInstanceFlags(f); ok {
			t.Errorf("InstanceFlags bit %#x is no gputypes flag but converted to %#x", uint8(f), got)
		}
	}
}

// TestABICreateInstanceRejectsUnknownBits checks the error path before any native
// call is made with the bad value.
func TestABICreateInstanceRejectsUnknownBits(t *testing.T) {
	requireProcTable(t)
	for _, desc := range []*InstanceDescriptor{
		{Backends: gputypes.Backends(1 << 7)},
		{Flags: gputypes.InstanceFlags(1 << 7)},
	} {
		inst, err := CreateInstance(desc)
		if err == nil {
			inst.Release()
			t.Errorf("CreateInstance(%+v) succeeded, want an error for the unknown bit", *desc)
		}
	}
}

package wgpu

// instance_backend_gpu_test.go checks that InstanceDescriptor.Backends reaches
// wgpu-native. Up to v0.5.5 CreateInstance dropped Backends and Flags, so every
// selection got the default adapter.
//
// LOCAL-ONLY: needs the wgpu-native library and an adapter; CI's -run filter does
// not select it.

import (
	"runtime"
	"testing"

	"github.com/gogpu/gputypes"
)

func TestInstanceBackendSelection(t *testing.T) {
	type choice struct {
		name     string
		backends gputypes.Backends
		want     []BackendType // what the adapter may report for that backend
	}
	gl := []BackendType{BackendTypeOpenGL, BackendTypeOpenGLES}
	var choices []choice
	switch runtime.GOOS {
	case "windows":
		choices = []choice{
			{"Vulkan", gputypes.BackendsVulkan, []BackendType{BackendTypeVulkan}},
			{"DX12", gputypes.BackendsDX12, []BackendType{BackendTypeD3D12}},
			{"GL", gputypes.BackendsGL, gl},
		}
	case "darwin", "ios":
		choices = []choice{{"Metal", gputypes.BackendsMetal, []BackendType{BackendTypeMetal}}}
	default:
		choices = []choice{
			{"Vulkan", gputypes.BackendsVulkan, []BackendType{BackendTypeVulkan}},
			{"GL", gputypes.BackendsGL, gl},
		}
	}

	available := 0
	for _, c := range choices {
		t.Run(c.name, func(t *testing.T) {
			inst, err := CreateInstance(&InstanceDescriptor{Backends: c.backends})
			if err != nil {
				t.Fatalf("CreateInstance: %v", err)
			}
			defer inst.Release()
			adapter, err := inst.RequestAdapter(nil)
			if err != nil {
				t.Skipf("no %s adapter on this machine: %v", c.name, err)
			}
			defer adapter.Release()
			info, err := adapter.Info()
			if err != nil {
				t.Fatalf("Info: %v", err)
			}
			for _, w := range c.want {
				if info.BackendType == w {
					available++
					t.Logf("%s adapter: %s", c.name, info.Description)
					return
				}
			}
			t.Errorf("instance limited to %s returned an adapter with backend type %d, want one of %v", c.name, info.BackendType, c.want)
		})
	}
	if available == 0 {
		t.Fatal("no backend in the list produced an adapter")
	}
}

package wgpu

// constants_gpu_test.go proves at runtime that a pipeline-overridable constant
// reaches the shader: the same compute pipeline is created twice with
// factor = 7 and factor = 9, and the storage buffer ends up holding each value.
//
// LOCAL-ONLY: needs a real adapter and the wgpu-native library, which CI
// runners do not have; CI's -run filter does not select it. Run it before every
// release with the pinned v29 DLL:
//
//	WGPU_NATIVE_PATH=tmp/dll/lib/wgpu_native.dll go test ./wgpu -run TestComputePipelineOverrideConstants -count=1

import (
	"encoding/binary"
	"testing"

	"github.com/gogpu/gputypes"
)

const overrideConstantShader = `
override factor: u32 = 1u;

@group(0) @binding(0) var<storage, read_write> data: array<u32>;

@compute @workgroup_size(1)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
    data[id.x] = factor;
}
`

func TestComputePipelineOverrideConstants(t *testing.T) {
	device := newGPUTestDevice(t)

	shader, err := device.CreateShaderModuleWGSL(overrideConstantShader)
	if err != nil {
		t.Fatalf("CreateShaderModuleWGSL failed: %v", err)
	}
	defer shader.Release()

	for _, factor := range []uint32{7, 9} {
		pipeline, err := device.CreateComputePipeline(&ComputePipelineDescriptor{
			Module:     shader,
			EntryPoint: "main",
			Constants:  map[string]float64{"factor": float64(factor)},
		})
		if err != nil {
			t.Fatalf("CreateComputePipeline(factor=%d) failed: %v", factor, err)
		}
		got := dispatchOverrideConstant(t, device, pipeline)
		pipeline.Release()
		if got != factor {
			t.Errorf("override factor=%d wrote %d into the buffer", factor, got)
		}
	}
}

// dispatchOverrideConstant runs one invocation of the override shader and
// returns the u32 it wrote into its storage buffer.
func dispatchOverrideConstant(t *testing.T, device *Device, pipeline *ComputePipeline) uint32 {
	t.Helper()
	const size = 4 // one u32

	storage, err := device.CreateBuffer(&BufferDescriptor{
		Usage: gputypes.BufferUsageStorage | gputypes.BufferUsageCopySrc,
		Size:  size,
	})
	if err != nil {
		t.Fatalf("CreateBuffer(storage) failed: %v", err)
	}
	t.Cleanup(storage.Release)

	layout := pipeline.GetBindGroupLayout(0)
	if layout == nil {
		t.Fatal("GetBindGroupLayout returned nil")
	}
	t.Cleanup(layout.Release)

	bindGroup, err := device.CreateBindGroupSimple(layout, []BindGroupEntry{
		BufferBindingEntry(0, storage, 0, size),
	})
	if err != nil {
		t.Fatalf("CreateBindGroupSimple failed: %v", err)
	}
	t.Cleanup(bindGroup.Release)

	encoder, err := device.CreateCommandEncoder(nil)
	if err != nil {
		t.Fatalf("CreateCommandEncoder failed: %v", err)
	}
	t.Cleanup(encoder.Release)

	pass, err := encoder.BeginComputePass(nil)
	if err != nil {
		t.Fatalf("BeginComputePass failed: %v", err)
	}
	pass.SetPipeline(pipeline)
	pass.SetBindGroup(0, bindGroup, nil)
	pass.DispatchWorkgroups(1, 1, 1)
	pass.End()
	pass.Release()

	return binary.LittleEndian.Uint32(finishAndReadBuffer(t, device, encoder, storage, size))
}

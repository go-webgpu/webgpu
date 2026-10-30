package wgpu

// wire_layout_gpu_test.go exercises the wire structs that v0.5.0-v0.5.5 laid out
// differently from webgpu.h v29 (see abi_header_layout_test.go for the static check):
// vertex attributes (missing nextInChain), the render pass depth attachment (missing
// nextInChain) and explicit bind group layouts (missing bindingArraySize; wgpu-native
// aborted the process).
//
// LOCAL-ONLY: needs a real adapter and the wgpu-native library; CI's -run filter does
// not select it. Run it before every release (see primitive_state_gpu_test.go).

import (
	"encoding/binary"
	"math"
	"testing"
	"unsafe"

	"github.com/gogpu/gputypes"
)

const wireLayoutRenderShader = `
struct VOut {
    @builtin(position) pos: vec4<f32>,
    @location(0) color: vec4<f32>,
}

// Two vertex attributes, so the attribute array stride and every attribute field
// must be right for the color to arrive.
@vertex
fn vs_buffer(@location(0) pos: vec2<f32>, @location(1) color: vec4<f32>) -> VOut {
    return VOut(vec4<f32>(pos, 0.0, 1.0), color);
}

// Two overlapping triangles: a near red one drawn first, a far green one second.
@vertex
fn vs_depth(@builtin(vertex_index) idx: u32) -> VOut {
    var pos = array<vec2<f32>, 3>(vec2<f32>(-0.8, -0.8), vec2<f32>(0.8, -0.8), vec2<f32>(0.0, 0.8));
    if (idx < 3u) {
        return VOut(vec4<f32>(pos[idx], 0.2, 1.0), vec4<f32>(1.0, 0.0, 0.0, 1.0));
    }
    return VOut(vec4<f32>(pos[idx - 3u], 0.8, 1.0), vec4<f32>(0.0, 1.0, 0.0, 1.0));
}

@fragment
fn fs_color(in: VOut) -> @location(0) vec4<f32> {
    return in.color;
}
`

const wireLayoutComputeShader = `
@group(0) @binding(0) var<storage, read_write> data: array<u32>;

@compute @workgroup_size(64)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
    data[id.x] = id.x * 3u + 1u;
}
`

func TestWireLayoutReadback(t *testing.T) {
	device := newGPUTestDevice(t)

	t.Run("VertexAttributes", func(t *testing.T) {
		shader := mustShader(t, device, wireLayoutRenderShader)
		// pos.xy, color.rgba per vertex: 24-byte stride.
		vertices := []float32{
			-0.5, -0.5, 0, 1, 0, 1,
			0.5, -0.5, 0, 1, 0, 1,
			0.0, 0.5, 0, 1, 0, 1,
		}
		vb := newVertexBuffer(t, device, vertices)
		attrs := []VertexAttribute{
			{Format: gputypes.VertexFormatFloat32x2, Offset: 0, ShaderLocation: 0},
			{Format: gputypes.VertexFormatFloat32x4, Offset: 8, ShaderLocation: 1},
		}
		pipeline, err := device.CreateRenderPipeline(&RenderPipelineDescriptor{
			Vertex: VertexState{
				Module:     shader,
				EntryPoint: "vs_buffer",
				Buffers: []VertexBufferLayout{{
					ArrayStride:    24,
					StepMode:       gputypes.VertexStepModeVertex,
					AttributeCount: uintptr(len(attrs)),
					Attributes:     &attrs[0],
				}},
			},
			Primitive:   PrimitiveState{Topology: gputypes.PrimitiveTopologyTriangleList},
			Multisample: MultisampleState{Count: 1, Mask: 0xFFFFFFFF},
			Fragment:    colorFragment(shader),
		})
		if err != nil {
			t.Fatalf("CreateRenderPipeline failed: %v", err)
		}
		defer pipeline.Release()

		target, view := newReadbackTarget(t, device)
		encoder := mustEncoder(t, device)
		pass := clearPass(t, encoder, view, nil)
		pass.SetPipeline(pipeline)
		pass.SetVertexBuffer(0, vb, 0, uint64(len(vertices)*4))
		pass.Draw(3, 1, 0, 0)
		pass.End()
		pass.Release()
		pixels := finishAndReadTexture(t, device, encoder, target)

		if r, g, b := pixelAt(pixels, 32, 36); r > 50 || g < 200 || b > 50 {
			t.Errorf("triangle center: rgb(%d,%d,%d), want green from the color attribute", r, g, b)
		}
	})

	t.Run("DepthAttachment", func(t *testing.T) {
		shader := mustShader(t, device, wireLayoutRenderShader)
		keep := StencilFaceState{
			Compare:     gputypes.CompareFunctionAlways,
			FailOp:      gputypes.StencilOperationKeep,
			DepthFailOp: gputypes.StencilOperationKeep,
			PassOp:      gputypes.StencilOperationKeep,
		}
		pipeline, err := device.CreateRenderPipeline(&RenderPipelineDescriptor{
			Vertex:    VertexState{Module: shader, EntryPoint: "vs_depth"},
			Primitive: PrimitiveState{Topology: gputypes.PrimitiveTopologyTriangleList},
			DepthStencil: &DepthStencilState{
				Format:            gputypes.TextureFormatDepth32Float,
				DepthWriteEnabled: true,
				DepthCompare:      gputypes.CompareFunctionLess,
				StencilFront:      keep,
				StencilBack:       keep,
			},
			Multisample: MultisampleState{Count: 1, Mask: 0xFFFFFFFF},
			Fragment:    colorFragment(shader),
		})
		if err != nil {
			t.Fatalf("CreateRenderPipeline failed: %v", err)
		}
		defer pipeline.Release()

		depthTex, err := device.CreateTexture(&TextureDescriptor{
			Usage:         gputypes.TextureUsageRenderAttachment,
			Dimension:     gputypes.TextureDimension2D,
			Size:          gputypes.Extent3D{Width: readbackTargetSize, Height: readbackTargetSize, DepthOrArrayLayers: 1},
			Format:        gputypes.TextureFormatDepth32Float,
			MipLevelCount: 1,
			SampleCount:   1,
		})
		if err != nil {
			t.Fatalf("CreateTexture(depth) failed: %v", err)
		}
		defer depthTex.Release()
		depthView, err := depthTex.CreateView(nil)
		if err != nil {
			t.Fatalf("CreateView(depth) failed: %v", err)
		}
		defer depthView.Release()

		target, view := newReadbackTarget(t, device)
		encoder := mustEncoder(t, device)
		pass := clearPass(t, encoder, view, &RenderPassDepthStencilAttachment{
			View:            depthView,
			DepthLoadOp:     gputypes.LoadOpClear,
			DepthStoreOp:    gputypes.StoreOpStore,
			DepthClearValue: 1.0,
		})
		pass.SetPipeline(pipeline)
		pass.Draw(6, 1, 0, 0)
		pass.End()
		pass.Release()
		pixels := finishAndReadTexture(t, device, encoder, target)

		// The far green triangle is drawn last; the depth test must keep the red one.
		if r, g, b := pixelAt(pixels, 32, 36); r < 200 || g > 50 || b > 50 {
			t.Errorf("overlap center: rgb(%d,%d,%d), want red (far green triangle depth-rejected)", r, g, b)
		}
	})

	t.Run("ExplicitBindGroupLayout", func(t *testing.T) {
		const n = 64
		const size = n * 4
		shader := mustShader(t, device, wireLayoutComputeShader)

		bgl, err := device.CreateBindGroupLayoutSimple([]BindGroupLayoutEntry{{
			Binding:    0,
			Visibility: gputypes.ShaderStageCompute,
			Buffer:     &BufferBindingLayout{Type: gputypes.BufferBindingTypeStorage},
		}})
		if err != nil {
			t.Fatalf("CreateBindGroupLayoutSimple failed: %v", err)
		}
		defer bgl.Release()

		layout, err := device.CreatePipelineLayoutSimple([]*BindGroupLayout{bgl})
		if err != nil {
			t.Fatalf("CreatePipelineLayoutSimple failed: %v", err)
		}
		defer layout.Release()

		pipeline, err := device.CreateComputePipeline(&ComputePipelineDescriptor{
			Layout:     layout,
			Module:     shader,
			EntryPoint: "main",
		})
		if err != nil {
			t.Fatalf("CreateComputePipeline failed: %v", err)
		}
		defer pipeline.Release()

		storage, err := device.CreateBuffer(&BufferDescriptor{
			Usage: gputypes.BufferUsageStorage | gputypes.BufferUsageCopySrc,
			Size:  size,
		})
		if err != nil {
			t.Fatalf("CreateBuffer failed: %v", err)
		}
		defer storage.Release()

		group, err := device.CreateBindGroupSimple(bgl, []BindGroupEntry{{Binding: 0, Buffer: storage, Size: size}})
		if err != nil {
			t.Fatalf("CreateBindGroupSimple failed: %v", err)
		}
		defer group.Release()

		encoder := mustEncoder(t, device)
		pass, err := encoder.BeginComputePass(nil)
		if err != nil {
			t.Fatalf("BeginComputePass failed: %v", err)
		}
		pass.SetPipeline(pipeline)
		pass.SetBindGroup(0, group, nil)
		pass.DispatchWorkgroups(1, 1, 1)
		pass.End()
		pass.Release()
		data := finishAndReadBuffer(t, device, encoder, storage, size)

		for i := uint32(0); i < n; i++ {
			if got, want := binary.LittleEndian.Uint32(data[i*4:]), i*3+1; got != want {
				t.Fatalf("data[%d] = %d, want %d", i, got, want)
			}
		}
	})
}

// TestBufferMapStateReadback checks the Go-tracked map state against real mapping:
// MappedAtCreation, MapAsync until resolved, Unmap, and MappedRange.Bytes() in each.
func TestBufferMapStateReadback(t *testing.T) {
	device := newGPUTestDevice(t)
	const size = 256

	created, err := device.CreateBuffer(&BufferDescriptor{
		Usage: gputypes.BufferUsageCopySrc, Size: size, MappedAtCreation: true,
	})
	if err != nil {
		t.Fatalf("CreateBuffer failed: %v", err)
	}
	defer created.Release()
	if s := created.MapState(); s != BufferMapStateMapped {
		t.Errorf("MappedAtCreation: MapState = %d, want Mapped", s)
	}
	if err = created.Unmap(); err != nil {
		t.Fatalf("Unmap failed: %v", err)
	}
	if s := created.MapState(); s != BufferMapStateUnmapped {
		t.Errorf("after Unmap: MapState = %d, want Unmapped", s)
	}

	readable := newReadbackBuffer(t, device, size)
	pending, err := readable.MapAsync(MapModeRead, 0, size)
	if err != nil {
		t.Fatalf("MapAsync failed: %v", err)
	}
	if s := readable.MapState(); s == BufferMapStateUnmapped {
		t.Error("after MapAsync: MapState = Unmapped, want Pending or Mapped")
	}
	for ready := false; !ready; {
		device.Poll(true)
		ready, err = pending.Status()
	}
	if err != nil {
		t.Fatalf("MapAsync resolved with error: %v", err)
	}
	if s := readable.MapState(); s != BufferMapStateMapped {
		t.Errorf("after MapAsync resolved: MapState = %d, want Mapped", s)
	}
	rng, err := readable.MappedRange(0, size)
	if err != nil {
		t.Fatalf("MappedRange failed: %v", err)
	}
	if got := len(rng.Bytes()); got != size {
		t.Errorf("Bytes() len = %d, want %d", got, size)
	}
	if err := readable.Unmap(); err != nil {
		t.Fatalf("Unmap failed: %v", err)
	}
	if rng.Bytes() != nil {
		t.Error("Bytes() after Unmap is non-nil")
	}
}

func mustShader(t *testing.T, device *Device, code string) *ShaderModule {
	t.Helper()
	shader, err := device.CreateShaderModuleWGSL(code)
	if err != nil {
		t.Fatalf("CreateShaderModuleWGSL failed: %v", err)
	}
	t.Cleanup(shader.Release)
	return shader
}

func mustEncoder(t *testing.T, device *Device) *CommandEncoder {
	t.Helper()
	encoder, err := device.CreateCommandEncoder(nil)
	if err != nil {
		t.Fatalf("CreateCommandEncoder failed: %v", err)
	}
	t.Cleanup(encoder.Release)
	return encoder
}

func colorFragment(shader *ShaderModule) *FragmentState {
	return &FragmentState{
		Module:     shader,
		EntryPoint: "fs_color",
		Targets:    []ColorTargetState{{Format: gputypes.TextureFormatRGBA8Unorm, WriteMask: gputypes.ColorWriteMaskAll}},
	}
}

func newVertexBuffer(t *testing.T, device *Device, data []float32) *Buffer {
	t.Helper()
	size := uint64(len(data) * 4)
	buf, err := device.CreateBuffer(&BufferDescriptor{
		Usage:            gputypes.BufferUsageVertex,
		Size:             size,
		MappedAtCreation: true,
	})
	if err != nil {
		t.Fatalf("CreateBuffer(vertex) failed: %v", err)
	}
	t.Cleanup(buf.Release)
	ptr := buf.GetMappedRange(0, size)
	if ptr == nil {
		t.Fatal("GetMappedRange(vertex) returned nil")
	}
	dst := unsafe.Slice((*byte)(ptr), size)
	for i, f := range data {
		binary.LittleEndian.PutUint32(dst[i*4:], math.Float32bits(f))
	}
	if err := buf.Unmap(); err != nil {
		t.Fatalf("Unmap(vertex) failed: %v", err)
	}
	return buf
}

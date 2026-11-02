package wgpu

// primitive_state_gpu_test.go renders with each cull mode, front face and strip
// topology and reads the pixels back, so a wrong enum value at the FFI boundary
// shows up as wrong pixels (v0.5.1-v0.5.5: CullModeBack culled front faces, FrontFaceCW
// was CCW and TriangleStrip drew a TriangleList).
//
// LOCAL-ONLY: needs a real adapter and the wgpu-native library, which CI runners do
// not have; CI's -run filter does not select it. Run it before every release:
//
//	go test ./wgpu -run 'TestPrimitiveStateReadback|TestViewportReadback|TestWireLayoutReadback' -count=1

import (
	"testing"

	"github.com/gogpu/gputypes"
)

const primitiveStateShader = `
// Two triangles side by side: the left one counter-clockwise, the right one
// clockwise (in NDC, y up).
@vertex
fn vs_tris(@builtin(vertex_index) idx: u32) -> @builtin(position) vec4<f32> {
    var pos = array<vec2<f32>, 6>(
        vec2<f32>(-0.9, -0.5), vec2<f32>(-0.1, -0.5), vec2<f32>(-0.5, 0.5),
        vec2<f32>( 0.1, -0.5), vec2<f32>( 0.5,  0.5), vec2<f32>( 0.9, -0.5)
    );
    return vec4<f32>(pos[idx], 0.0, 1.0);
}

// A full-target quad as a 4-vertex strip. As a list it is one triangle covering
// only the lower-left half.
@vertex
fn vs_strip(@builtin(vertex_index) idx: u32) -> @builtin(position) vec4<f32> {
    var pos = array<vec2<f32>, 4>(
        vec2<f32>(-1.0, -1.0), vec2<f32>(1.0, -1.0),
        vec2<f32>(-1.0,  1.0), vec2<f32>(1.0,  1.0)
    );
    return vec4<f32>(pos[idx], 0.0, 1.0);
}

@fragment
fn fs_main() -> @location(0) vec4<f32> {
    return vec4<f32>(1.0, 0.0, 0.0, 1.0);
}
`

type pixelProbe struct {
	name   string
	x, y   uint32
	filled bool
}

func TestPrimitiveStateReadback(t *testing.T) {
	device := newGPUTestDevice(t)

	shader, err := device.CreateShaderModuleWGSL(primitiveStateShader)
	if err != nil {
		t.Fatalf("CreateShaderModuleWGSL failed: %v", err)
	}
	defer shader.Release()

	// Probe points at the centroids of the two triangles and in the upper-right
	// corner, which only the second triangle of the strip covers.
	left := func(filled bool) pixelProbe { return pixelProbe{"left CCW triangle", 16, 37, filled} }
	right := func(filled bool) pixelProbe { return pixelProbe{"right CW triangle", 48, 37, filled} }

	tests := []struct {
		name      string
		entry     string
		vertices  uint32
		primitive PrimitiveState
		probes    []pixelProbe
	}{
		{
			name: "CullBack_FrontCCW", entry: "vs_tris", vertices: 6,
			primitive: PrimitiveState{Topology: gputypes.PrimitiveTopologyTriangleList, FrontFace: gputypes.FrontFaceCCW, CullMode: gputypes.CullModeBack},
			probes:    []pixelProbe{left(true), right(false)},
		},
		{
			name: "CullFront_FrontCCW", entry: "vs_tris", vertices: 6,
			primitive: PrimitiveState{Topology: gputypes.PrimitiveTopologyTriangleList, FrontFace: gputypes.FrontFaceCCW, CullMode: gputypes.CullModeFront},
			probes:    []pixelProbe{left(false), right(true)},
		},
		{
			name: "CullBack_FrontCW", entry: "vs_tris", vertices: 6,
			primitive: PrimitiveState{Topology: gputypes.PrimitiveTopologyTriangleList, FrontFace: gputypes.FrontFaceCW, CullMode: gputypes.CullModeBack},
			probes:    []pixelProbe{left(false), right(true)},
		},
		{
			name: "CullNone", entry: "vs_tris", vertices: 6,
			primitive: PrimitiveState{Topology: gputypes.PrimitiveTopologyTriangleList, FrontFace: gputypes.FrontFaceCCW, CullMode: gputypes.CullModeNone},
			probes:    []pixelProbe{left(true), right(true)},
		},
		{
			name: "TriangleStrip", entry: "vs_strip", vertices: 4,
			primitive: PrimitiveState{Topology: gputypes.PrimitiveTopologyTriangleStrip, FrontFace: gputypes.FrontFaceCCW, CullMode: gputypes.CullModeNone},
			probes: []pixelProbe{
				{"lower-left (first strip triangle)", 8, 56, true},
				{"upper-right (second strip triangle)", 56, 8, true},
			},
		},
		{
			name: "TriangleList_4vertices", entry: "vs_strip", vertices: 4,
			primitive: PrimitiveState{Topology: gputypes.PrimitiveTopologyTriangleList, FrontFace: gputypes.FrontFaceCCW, CullMode: gputypes.CullModeNone},
			probes: []pixelProbe{
				{"lower-left (the one list triangle)", 8, 56, true},
				{"upper-right (not drawn by a list)", 56, 8, false},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pixels := renderPrimitiveState(t, device, shader, tt.entry, tt.vertices, tt.primitive, nil)
			checkProbes(t, pixels, tt.probes)
		})
	}
}

// TestViewportReadback draws the full-target quad into a viewport covering the
// upper-right quadrant. SetViewport takes six floats, which SysV and AArch64 pass in
// FP registers; passed as integers, wgpu-native reads garbage (it was never declared
// before v0.5.6).
func TestViewportReadback(t *testing.T) {
	device := newGPUTestDevice(t)
	shader, err := device.CreateShaderModuleWGSL(primitiveStateShader)
	if err != nil {
		t.Fatalf("CreateShaderModuleWGSL failed: %v", err)
	}
	defer shader.Release()

	strip := PrimitiveState{Topology: gputypes.PrimitiveTopologyTriangleStrip, FrontFace: gputypes.FrontFaceCCW, CullMode: gputypes.CullModeNone}
	pixels := renderPrimitiveState(t, device, shader, "vs_strip", 4, strip, func(pass *RenderPassEncoder) {
		pass.SetViewport(32, 0, 32, 32, 0, 1)
	})
	checkProbes(t, pixels, []pixelProbe{
		{"inside the viewport (upper-right)", 48, 16, true},
		{"upper-left", 16, 16, false},
		{"lower-left", 16, 48, false},
		{"lower-right", 48, 48, false},
	})
}

func checkProbes(t *testing.T, pixels []byte, probes []pixelProbe) {
	t.Helper()
	for _, p := range probes {
		r, g, b := pixelAt(pixels, p.x, p.y)
		filled := r > 200 && g < 50 && b < 50
		black := r < 50 && g < 50 && b < 50
		switch {
		case p.filled && !filled:
			t.Errorf("%s at (%d,%d): rgb(%d,%d,%d), want red (drawn)", p.name, p.x, p.y, r, g, b)
		case !p.filled && !black:
			t.Errorf("%s at (%d,%d): rgb(%d,%d,%d), want black (not drawn)", p.name, p.x, p.y, r, g, b)
		}
	}
}

// renderPrimitiveState draws vertices with the given primitive state into a cleared
// 64x64 RGBA8 target and returns its pixels. setup, if not nil, runs on the pass
// before the draw.
func renderPrimitiveState(t *testing.T, device *Device, shader *ShaderModule, entry string, vertices uint32, primitive PrimitiveState, setup func(*RenderPassEncoder)) []byte {
	t.Helper()
	pipeline, err := device.CreateRenderPipeline(&RenderPipelineDescriptor{
		Vertex:      VertexState{Module: shader, EntryPoint: entry},
		Primitive:   primitive,
		Multisample: MultisampleState{Count: 1, Mask: 0xFFFFFFFF},
		Fragment: &FragmentState{
			Module:     shader,
			EntryPoint: "fs_main",
			Targets:    []ColorTargetState{{Format: gputypes.TextureFormatRGBA8Unorm, WriteMask: gputypes.ColorWriteMaskAll}},
		},
	})
	if err != nil {
		t.Fatalf("CreateRenderPipeline failed: %v", err)
	}
	defer pipeline.Release()

	target, view := newReadbackTarget(t, device)
	encoder, err := device.CreateCommandEncoder(nil)
	if err != nil {
		t.Fatalf("CreateCommandEncoder failed: %v", err)
	}
	defer encoder.Release()

	pass := clearPass(t, encoder, view, nil)
	pass.SetPipeline(pipeline)
	if setup != nil {
		setup(pass)
	}
	pass.Draw(vertices, 1, 0, 0)
	pass.End()
	pass.Release()
	return finishAndReadTexture(t, device, encoder, target)
}

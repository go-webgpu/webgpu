package wgpu

import (
	"fmt"
	"structs"
	"unsafe"

	"github.com/gogpu/gputypes"
)

// VertexAttribute describes a vertex attribute.
type VertexAttribute struct {
	Format         gputypes.VertexFormat
	Offset         uint64
	ShaderLocation uint32
	_pad           [4]byte
}

// vertexAttributeWire is the FFI-compatible structure with converted Format.
// Field order matches webgpu.h v29: nextInChain, format, offset, shaderLocation
type vertexAttributeWire struct {
	_              structs.HostLayout
	NextInChain    uintptr
	Format         uint32 // converted from gputypes.VertexFormat
	_pad1          [4]byte
	Offset         uint64
	ShaderLocation uint32
	_pad2          [4]byte
}

// VertexBufferLayout describes how vertex data is laid out in a buffer.
type VertexBufferLayout struct {
	ArrayStride    uint64
	StepMode       gputypes.VertexStepMode
	_pad           [4]byte
	AttributeCount uintptr
	Attributes     *VertexAttribute
}

// vertexBufferLayoutWire is the FFI-compatible structure with converted StepMode.
// v29 BREAKING: nextInChain added as FIRST field in WGPUVertexBufferLayout.
// Field order matches webgpu.h v29: nextInChain, stepMode, arrayStride, attributeCount, attributes.
type vertexBufferLayoutWire struct {
	_              structs.HostLayout
	NextInChain    uintptr // NEW in v29 (must be 0 unless chaining)
	StepMode       uint32  // converted from gputypes.VertexStepMode
	_pad           [4]byte // padding to align arrayStride to 8 bytes
	ArrayStride    uint64
	AttributeCount uintptr
	Attributes     uintptr // pointer to VertexAttribute array
}

// vertexState is the native structure for vertex stage.
type vertexState struct {
	_             structs.HostLayout
	nextInChain   uintptr    // 8 bytes
	module        uintptr    // 8 bytes (WGPUShaderModule)
	entryPoint    StringView // 16 bytes
	constantCount uintptr    // 8 bytes
	constants     uintptr    // 8 bytes
	bufferCount   uintptr    // 8 bytes
	buffers       uintptr    // 8 bytes (pointer to VertexBufferLayout array)
}

// primitiveState is the native structure for primitive assembly.
// topology, frontFace and cullMode hold webgpu.h values (see convert.go): they are
// uint32 so a raw gputypes value cannot be assigned without a converter.
type primitiveState struct {
	_                structs.HostLayout
	nextInChain      uintptr              // 8 bytes
	topology         uint32               // 4 bytes (WGPUPrimitiveTopology)
	stripIndexFormat gputypes.IndexFormat // 4 bytes
	frontFace        uint32               // 4 bytes (WGPUFrontFace)
	cullMode         uint32               // 4 bytes (WGPUCullMode)
	unclippedDepth   Bool                 // 4 bytes
	_pad             [4]byte              // 4 bytes padding
}

// multisampleState is the native structure for multisample state.
type multisampleState struct {
	_                      structs.HostLayout
	nextInChain            uintptr // 8 bytes
	count                  uint32  // 4 bytes
	mask                   uint32  // 4 bytes
	alphaToCoverageEnabled Bool    // 4 bytes
	_pad                   [4]byte // 4 bytes padding
}

// BlendComponent describes blend state for a color component.
type BlendComponent struct {
	_         structs.HostLayout
	Operation gputypes.BlendOperation
	SrcFactor gputypes.BlendFactor
	DstFactor gputypes.BlendFactor
}

// BlendState describes how colors are blended.
type BlendState struct {
	_     structs.HostLayout
	Color BlendComponent
	Alpha BlendComponent
}

// colorTargetStateWire is the native FFI-compatible structure for a color target.
// CRITICAL: writeMask is uint64 because WGPUColorWriteMaskFlags = WGPUFlags = uint64 in webgpu-headers!
type colorTargetStateWire struct {
	_           structs.HostLayout
	nextInChain uintptr // 8 bytes
	format      uint32  // 4 bytes (WGPUTextureFormat, converted)
	_pad1       [4]byte // 4 bytes padding (to align blend to 8)
	blend       uintptr // 8 bytes (pointer to BlendState, nullable)
	writeMask   uint64  // 8 bytes (WGPUColorWriteMaskFlags = uint64!)
}

// fragmentState is the native structure for fragment stage.
type fragmentState struct {
	_             structs.HostLayout
	nextInChain   uintptr    // 8 bytes
	module        uintptr    // 8 bytes (WGPUShaderModule)
	entryPoint    StringView // 16 bytes
	constantCount uintptr    // 8 bytes
	constants     uintptr    // 8 bytes
	targetCount   uintptr    // 8 bytes
	targets       uintptr    // 8 bytes (pointer to colorTargetState array)
}

// renderPipelineDescriptor is the native structure for creating a render pipeline.
type renderPipelineDescriptor struct {
	_            structs.HostLayout
	nextInChain  uintptr          // 8 bytes
	label        StringView       // 16 bytes
	layout       uintptr          // 8 bytes (WGPUPipelineLayout, nullable)
	vertex       vertexState      // vertex stage
	primitive    primitiveState   // primitive assembly
	depthStencil uintptr          // 8 bytes (nullable)
	multisample  multisampleState // multisample state
	fragment     uintptr          // 8 bytes (nullable, pointer to fragmentState)
}

// ColorTargetState describes a render target in a render pipeline.
type ColorTargetState struct {
	Format    gputypes.TextureFormat
	Blend     *BlendState // nil for no blending
	WriteMask gputypes.ColorWriteMask
}

// VertexState describes the vertex stage of a render pipeline.
type VertexState struct {
	Module     *ShaderModule
	EntryPoint string
	Buffers    []VertexBufferLayout
	// Constants overrides the shader's pipeline-overridable constants (WGSL
	// `override`), keyed by identifier or @id number as a string. Nil or empty
	// keeps every default; values must be finite.
	Constants map[string]float64
}

// FragmentState describes the fragment stage of a render pipeline.
type FragmentState struct {
	Module     *ShaderModule
	EntryPoint string
	Targets    []ColorTargetState
	// Constants overrides the shader's pipeline-overridable constants (WGSL
	// `override`), keyed by identifier or @id number as a string. Nil or empty
	// keeps every default; values must be finite.
	Constants map[string]float64
}

// PrimitiveState describes how primitives are assembled.
type PrimitiveState struct {
	Topology         gputypes.PrimitiveTopology
	StripIndexFormat gputypes.IndexFormat
	FrontFace        gputypes.FrontFace
	CullMode         gputypes.CullMode
}

// MultisampleState describes multisampling.
type MultisampleState struct {
	Count                  uint32
	Mask                   uint32
	AlphaToCoverageEnabled bool
}

// StencilFaceState describes stencil operations for a face.
type StencilFaceState struct {
	_           structs.HostLayout
	Compare     gputypes.CompareFunction
	FailOp      gputypes.StencilOperation
	DepthFailOp gputypes.StencilOperation
	PassOp      gputypes.StencilOperation
}

// DepthStencilState describes depth and stencil test state (user API).
type DepthStencilState struct {
	Format              gputypes.TextureFormat
	DepthWriteEnabled   bool
	DepthCompare        gputypes.CompareFunction
	StencilFront        StencilFaceState
	StencilBack         StencilFaceState
	StencilReadMask     uint32
	StencilWriteMask    uint32
	DepthBias           int32
	DepthBiasSlopeScale float32
	DepthBiasClamp      float32
}

// depthStencilStateWire is the native FFI-compatible structure for depth/stencil state.
// Uses uint32 for format (converted from gputypes).
type depthStencilStateWire struct {
	_                   structs.HostLayout
	nextInChain         uintptr
	format              uint32 // converted from gputypes.TextureFormat
	depthWriteEnabled   OptionalBool
	depthCompare        gputypes.CompareFunction
	stencilFront        StencilFaceState
	stencilBack         StencilFaceState
	stencilReadMask     uint32
	stencilWriteMask    uint32
	depthBias           int32
	depthBiasSlopeScale float32
	depthBiasClamp      float32
}

// RenderPipelineDescriptor describes a render pipeline to create.
type RenderPipelineDescriptor struct {
	Label        string
	Layout       *PipelineLayout // nil for auto layout
	Vertex       VertexState
	Primitive    PrimitiveState
	DepthStencil *DepthStencilState // nil for no depth/stencil
	Multisample  MultisampleState
	Fragment     *FragmentState // nil for no fragment stage (depth-only)
}

// CreateRenderPipeline creates a render pipeline.
// Returns an error if the FFI call fails or the device/descriptor is nil.
func (d *Device) CreateRenderPipeline(desc *RenderPipelineDescriptor) (*RenderPipeline, error) {
	if err := checkInit(); err != nil {
		return nil, err
	}
	if d == nil || d.handle == 0 {
		return nil, &WGPUError{Op: "CreateRenderPipeline", Message: "device is nil or released"}
	}
	if desc == nil {
		return nil, &WGPUError{Op: "CreateRenderPipeline", Message: "descriptor is nil"}
	}

	topology, ok := toWGPUPrimitiveTopology(desc.Primitive.Topology)
	if !ok {
		return nil, &WGPUError{Op: "CreateRenderPipeline", Message: fmt.Sprintf("invalid primitive topology %d", desc.Primitive.Topology)}
	}
	frontFace, ok := toWGPUFrontFace(desc.Primitive.FrontFace)
	if !ok {
		return nil, &WGPUError{Op: "CreateRenderPipeline", Message: fmt.Sprintf("invalid front face %d", desc.Primitive.FrontFace)}
	}
	// wgpu-native maps the strip index format without panicking (conv.rs
	// map_index_format(...).ok()); wgpu-core validates it. Keep the value inside
	// the enum so the error names the field instead of surfacing as a pass error.
	switch desc.Primitive.StripIndexFormat {
	case gputypes.IndexFormatUndefined, gputypes.IndexFormatUint16, gputypes.IndexFormatUint32:
	default:
		return nil, &WGPUError{Op: "CreateRenderPipeline", Message: fmt.Sprintf("invalid strip index format %d", desc.Primitive.StripIndexFormat)}
	}
	cullMode, ok := toWGPUCullMode(desc.Primitive.CullMode)
	if !ok {
		return nil, &WGPUError{Op: "CreateRenderPipeline", Message: fmt.Sprintf("invalid cull mode %d", desc.Primitive.CullMode)}
	}

	var pins ffiPins
	defer pins.unpin()

	vertexConstantCount, vertexConstants, err := stageConstants(&pins, desc.Vertex.Constants)
	if err != nil {
		return nil, constantsError("CreateRenderPipeline", err)
	}
	var fragmentConstantCount, fragmentConstants uintptr
	if desc.Fragment != nil {
		fragmentConstantCount, fragmentConstants, err = stageConstants(&pins, desc.Fragment.Constants)
		if err != nil {
			return nil, constantsError("CreateRenderPipeline", err)
		}
	}

	// Build vertex state
	nativeVertex := vertexState{
		nextInChain:   0,
		module:        desc.Vertex.Module.handle,
		entryPoint:    pins.stringView(desc.Vertex.EntryPoint),
		constantCount: vertexConstantCount,
		constants:     vertexConstants,
		bufferCount:   uintptr(len(desc.Vertex.Buffers)),
	}

	// Convert vertex buffer layouts with StepMode and VertexFormat conversion
	nativeBuffers := make([]vertexBufferLayoutWire, len(desc.Vertex.Buffers))
	for i, buf := range desc.Vertex.Buffers {
		var nativeAttrs []vertexAttributeWire
		if buf.Attributes != nil && buf.AttributeCount > 0 {
			// Convert attributes with format conversion
			attrs := unsafe.Slice(buf.Attributes, buf.AttributeCount)
			nativeAttrs = make([]vertexAttributeWire, len(attrs))
			for j, attr := range attrs {
				nativeAttrs[j] = vertexAttributeWire{
					Format:         toWGPUVertexFormat(attr.Format),
					Offset:         attr.Offset,
					ShaderLocation: attr.ShaderLocation,
				}
			}
		}
		nativeBuffers[i] = vertexBufferLayoutWire{
			NextInChain:    0, // v29: required first field
			StepMode:       toWGPUVertexStepMode(buf.StepMode),
			ArrayStride:    buf.ArrayStride,
			AttributeCount: buf.AttributeCount,
			Attributes:     pinSlice(&pins, nativeAttrs),
		}
	}
	nativeVertex.buffers = pinSlice(&pins, nativeBuffers)

	// Build primitive state
	nativePrimitive := primitiveState{
		nextInChain:      0,
		topology:         topology,
		stripIndexFormat: desc.Primitive.StripIndexFormat,
		frontFace:        frontFace,
		cullMode:         cullMode,
		unclippedDepth:   False,
	}

	// Build multisample state
	count := desc.Multisample.Count
	if count == 0 {
		count = 1
	}
	mask := desc.Multisample.Mask
	if mask == 0 {
		mask = 0xFFFFFFFF
	}
	alphaToCov := False
	if desc.Multisample.AlphaToCoverageEnabled {
		alphaToCov = True
	}

	nativeMultisample := multisampleState{
		nextInChain:            0,
		count:                  count,
		mask:                   mask,
		alphaToCoverageEnabled: alphaToCov,
	}

	// Build depth/stencil state if present (with format conversion)
	var depthStencilPtr uintptr
	if desc.DepthStencil != nil {
		depthWriteOpt := OptionalBoolFalse
		if desc.DepthStencil.DepthWriteEnabled {
			depthWriteOpt = OptionalBoolTrue
		}

		nativeDepthStencil := depthStencilStateWire{
			nextInChain:         0,
			format:              uint32(desc.DepthStencil.Format),
			depthWriteEnabled:   depthWriteOpt,
			depthCompare:        desc.DepthStencil.DepthCompare,
			stencilFront:        desc.DepthStencil.StencilFront,
			stencilBack:         desc.DepthStencil.StencilBack,
			stencilReadMask:     desc.DepthStencil.StencilReadMask,
			stencilWriteMask:    desc.DepthStencil.StencilWriteMask,
			depthBias:           desc.DepthStencil.DepthBias,
			depthBiasSlopeScale: desc.DepthStencil.DepthBiasSlopeScale,
			depthBiasClamp:      desc.DepthStencil.DepthBiasClamp,
		}
		depthStencilPtr = pins.ptr(unsafe.Pointer(&nativeDepthStencil))
	}

	// Build fragment state if present
	var fragmentPtr uintptr
	if desc.Fragment != nil {
		// Build color targets with wire format (uint64 writeMask!)
		nativeTargets := make([]colorTargetStateWire, len(desc.Fragment.Targets))
		for i, target := range desc.Fragment.Targets {
			nativeTargets[i] = colorTargetStateWire{
				nextInChain: 0,
				format:      uint32(target.Format),
				blend:       pins.ptr(unsafe.Pointer(target.Blend)),
				writeMask:   uint64(target.WriteMask), // widen to uint64
			}
		}

		nativeFragment := fragmentState{
			nextInChain:   0,
			module:        desc.Fragment.Module.handle,
			entryPoint:    pins.stringView(desc.Fragment.EntryPoint),
			constantCount: fragmentConstantCount,
			constants:     fragmentConstants,
			targetCount:   uintptr(len(desc.Fragment.Targets)),
			targets:       pinSlice(&pins, nativeTargets),
		}
		fragmentPtr = pins.ptr(unsafe.Pointer(&nativeFragment))
	}

	// Build pipeline layout
	var layoutHandle uintptr
	if desc.Layout != nil {
		layoutHandle = desc.Layout.handle
	}

	// Build the full descriptor
	nativeDesc := renderPipelineDescriptor{
		nextInChain:  0,
		label:        EmptyStringView(),
		layout:       layoutHandle,
		vertex:       nativeVertex,
		primitive:    nativePrimitive,
		depthStencil: depthStencilPtr,
		multisample:  nativeMultisample,
		fragment:     fragmentPtr,
	}

	handle, _, _ := procDeviceCreateRenderPipeline.Call(
		d.handle,
		pins.ptr(unsafe.Pointer(&nativeDesc)),
	)
	if handle == 0 {
		return nil, &WGPUError{Op: "CreateRenderPipeline", Message: "wgpu returned null handle"}
	}

	trackResource(handle, "RenderPipeline")
	return &RenderPipeline{handle: handle}, nil
}

// CreateRenderPipelineSimple creates a simple render pipeline with common defaults.
// Returns an error if the FFI call fails or the device/shaders are nil.
func (d *Device) CreateRenderPipelineSimple(
	layout *PipelineLayout,
	vertexShader *ShaderModule,
	vertexEntryPoint string,
	fragmentShader *ShaderModule,
	fragmentEntryPoint string,
	targetFormat gputypes.TextureFormat,
) (*RenderPipeline, error) {
	return d.CreateRenderPipeline(&RenderPipelineDescriptor{
		Layout: layout,
		Vertex: VertexState{
			Module:     vertexShader,
			EntryPoint: vertexEntryPoint,
		},
		Primitive: PrimitiveState{
			Topology:  gputypes.PrimitiveTopologyTriangleList,
			FrontFace: gputypes.FrontFaceCCW,
			CullMode:  gputypes.CullModeNone,
		},
		Multisample: MultisampleState{
			Count: 1,
			Mask:  0xFFFFFFFF,
		},
		Fragment: &FragmentState{
			Module:     fragmentShader,
			EntryPoint: fragmentEntryPoint,
			Targets: []ColorTargetState{{
				Format:    targetFormat,
				WriteMask: gputypes.ColorWriteMaskAll,
			}},
		},
	})
}

// GetBindGroupLayout returns the bind group layout for the given index.
func (rp *RenderPipeline) GetBindGroupLayout(groupIndex uint32) *BindGroupLayout {
	mustInit()
	if rp == nil || rp.handle == 0 {
		return nil
	}
	handle, _, _ := procRenderPipelineGetBindGroupLayout.Call(
		rp.handle,
		uintptr(groupIndex),
	)
	if handle == 0 {
		return nil
	}
	trackResource(handle, "BindGroupLayout")
	return &BindGroupLayout{handle: handle}
}

// Release releases the render pipeline.
func (rp *RenderPipeline) Release() {
	if rp.handle != 0 {
		untrackResource(rp.handle)
		procRenderPipelineRelease.Call(rp.handle) //nolint:errcheck
		rp.handle = 0
	}
}

// Handle returns the underlying handle. For advanced use only.
func (rp *RenderPipeline) Handle() uintptr { return rp.handle }

package wgpu

// convert_header_test.go checks every gputypes enum that reaches wgpu-native against
// the webgpu.h that wgpu-native v29.0.0.0 was built from (vendored in
// testdata/upstream/github.com/webgpu-native/webgpu-headers, see its PROVENANCE).
//
// Each enum is either passed by direct cast (the gputypes value must equal the header
// value of the member with the same name) or through a converter in convert.go (the
// converter's result must equal it). A member the header has and gputypes lacks must be
// listed in headerOnly, so a new header member or a gputypes renumbering fails here
// instead of reaching the GPU (LEAD-014: CullModeBack was sent as WGPUCullMode_Front).
//
// The test names start with TestABI so CI's no-GPU filter runs them.

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"github.com/gogpu/gputypes"
)

const upstreamTestdata = "testdata/upstream"

var webgpuHeaderPath = filepath.Join(upstreamTestdata, "github.com", "webgpu-native", "webgpu-headers", "webgpu.h")

// wgpuNativeHeaderPath is wgpu-native's extension header; it includes webgpu.h.
var wgpuNativeHeaderPath = filepath.Join(upstreamTestdata, "github.com", "gfx-rs", "wgpu-native", "ffi", "wgpu.h")

// abiHeaderPaths are the C headers the binding's ABI is checked against, in include order.
var abiHeaderPaths = []string{webgpuHeaderPath, wgpuNativeHeaderPath}

// headerMemberRE matches both enum members ("    WGPUCullMode_Back = 0x00000003,") and
// bitflag constants ("static const WGPUBufferUsage WGPUBufferUsage_MapRead = 0x...;").
// Enum type names contain no underscore, so the first one splits type from member.
var headerMemberRE = regexp.MustCompile(`WGPU([A-Za-z0-9]+)_([A-Za-z0-9_]+)\s*=\s*0x([0-9A-Fa-f]+)\b`)

// parseWebGPUHeader returns enum name → member name → value.
func parseWebGPUHeader(t *testing.T) map[string]map[string]uint64 {
	t.Helper()
	f, err := os.Open(webgpuHeaderPath)
	if err != nil {
		t.Fatalf("open vendored header: %v", err)
	}
	defer f.Close()

	enums := make(map[string]map[string]uint64)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		m := headerMemberRE.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		v, err := strconv.ParseUint(m[3], 16, 64)
		if err != nil {
			t.Fatalf("parse %q: %v", m[0], err)
		}
		if enums[m[1]] == nil {
			enums[m[1]] = make(map[string]uint64)
		}
		if prev, dup := enums[m[1]][m[2]]; dup && prev != v {
			t.Fatalf("WGPU%s_%s defined twice: %#x and %#x", m[1], m[2], prev, v)
		}
		enums[m[1]][m[2]] = v
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read vendored header: %v", err)
	}
	return enums
}

type headerCase struct {
	member string // header member name, WGPU<Enum>_<member>
	got    uint64 // value this package sends for it
}

type headerEnumCheck struct {
	enum       string       // header enum name without the WGPU prefix
	cases      []headerCase // every gputypes member the package can send
	headerOnly []string     // header members gputypes has no constant for
}

// conv adapts the (value, ok) converters; ok=false fails the case with a value no
// header member has.
func conv(v uint32, ok bool) uint64 {
	if !ok {
		return 1 << 63
	}
	return uint64(v)
}

func directCastChecks() []headerEnumCheck {
	return []headerEnumCheck{
		{enum: "TextureFormat", cases: []headerCase{
			{"Undefined", uint64(gputypes.TextureFormatUndefined)},
			{"R8Unorm", uint64(gputypes.TextureFormatR8Unorm)},
			{"R8Snorm", uint64(gputypes.TextureFormatR8Snorm)},
			{"R8Uint", uint64(gputypes.TextureFormatR8Uint)},
			{"R8Sint", uint64(gputypes.TextureFormatR8Sint)},
			{"R16Unorm", uint64(gputypes.TextureFormatR16Unorm)},
			{"R16Snorm", uint64(gputypes.TextureFormatR16Snorm)},
			{"R16Uint", uint64(gputypes.TextureFormatR16Uint)},
			{"R16Sint", uint64(gputypes.TextureFormatR16Sint)},
			{"R16Float", uint64(gputypes.TextureFormatR16Float)},
			{"RG8Unorm", uint64(gputypes.TextureFormatRG8Unorm)},
			{"RG8Snorm", uint64(gputypes.TextureFormatRG8Snorm)},
			{"RG8Uint", uint64(gputypes.TextureFormatRG8Uint)},
			{"RG8Sint", uint64(gputypes.TextureFormatRG8Sint)},
			{"R32Float", uint64(gputypes.TextureFormatR32Float)},
			{"R32Uint", uint64(gputypes.TextureFormatR32Uint)},
			{"R32Sint", uint64(gputypes.TextureFormatR32Sint)},
			{"RG16Unorm", uint64(gputypes.TextureFormatRG16Unorm)},
			{"RG16Snorm", uint64(gputypes.TextureFormatRG16Snorm)},
			{"RG16Uint", uint64(gputypes.TextureFormatRG16Uint)},
			{"RG16Sint", uint64(gputypes.TextureFormatRG16Sint)},
			{"RG16Float", uint64(gputypes.TextureFormatRG16Float)},
			{"RGBA8Unorm", uint64(gputypes.TextureFormatRGBA8Unorm)},
			{"RGBA8UnormSrgb", uint64(gputypes.TextureFormatRGBA8UnormSrgb)},
			{"RGBA8Snorm", uint64(gputypes.TextureFormatRGBA8Snorm)},
			{"RGBA8Uint", uint64(gputypes.TextureFormatRGBA8Uint)},
			{"RGBA8Sint", uint64(gputypes.TextureFormatRGBA8Sint)},
			{"BGRA8Unorm", uint64(gputypes.TextureFormatBGRA8Unorm)},
			{"BGRA8UnormSrgb", uint64(gputypes.TextureFormatBGRA8UnormSrgb)},
			{"RGB10A2Uint", uint64(gputypes.TextureFormatRGB10A2Uint)},
			{"RGB10A2Unorm", uint64(gputypes.TextureFormatRGB10A2Unorm)},
			{"RG11B10Ufloat", uint64(gputypes.TextureFormatRG11B10Ufloat)},
			{"RGB9E5Ufloat", uint64(gputypes.TextureFormatRGB9E5Ufloat)},
			{"RG32Float", uint64(gputypes.TextureFormatRG32Float)},
			{"RG32Uint", uint64(gputypes.TextureFormatRG32Uint)},
			{"RG32Sint", uint64(gputypes.TextureFormatRG32Sint)},
			{"RGBA16Unorm", uint64(gputypes.TextureFormatRGBA16Unorm)},
			{"RGBA16Snorm", uint64(gputypes.TextureFormatRGBA16Snorm)},
			{"RGBA16Uint", uint64(gputypes.TextureFormatRGBA16Uint)},
			{"RGBA16Sint", uint64(gputypes.TextureFormatRGBA16Sint)},
			{"RGBA16Float", uint64(gputypes.TextureFormatRGBA16Float)},
			{"RGBA32Float", uint64(gputypes.TextureFormatRGBA32Float)},
			{"RGBA32Uint", uint64(gputypes.TextureFormatRGBA32Uint)},
			{"RGBA32Sint", uint64(gputypes.TextureFormatRGBA32Sint)},
			{"Stencil8", uint64(gputypes.TextureFormatStencil8)},
			{"Depth16Unorm", uint64(gputypes.TextureFormatDepth16Unorm)},
			{"Depth24Plus", uint64(gputypes.TextureFormatDepth24Plus)},
			{"Depth24PlusStencil8", uint64(gputypes.TextureFormatDepth24PlusStencil8)},
			{"Depth32Float", uint64(gputypes.TextureFormatDepth32Float)},
			{"Depth32FloatStencil8", uint64(gputypes.TextureFormatDepth32FloatStencil8)},
			{"BC1RGBAUnorm", uint64(gputypes.TextureFormatBC1RGBAUnorm)},
			{"BC1RGBAUnormSrgb", uint64(gputypes.TextureFormatBC1RGBAUnormSrgb)},
			{"BC2RGBAUnorm", uint64(gputypes.TextureFormatBC2RGBAUnorm)},
			{"BC2RGBAUnormSrgb", uint64(gputypes.TextureFormatBC2RGBAUnormSrgb)},
			{"BC3RGBAUnorm", uint64(gputypes.TextureFormatBC3RGBAUnorm)},
			{"BC3RGBAUnormSrgb", uint64(gputypes.TextureFormatBC3RGBAUnormSrgb)},
			{"BC4RUnorm", uint64(gputypes.TextureFormatBC4RUnorm)},
			{"BC4RSnorm", uint64(gputypes.TextureFormatBC4RSnorm)},
			{"BC5RGUnorm", uint64(gputypes.TextureFormatBC5RGUnorm)},
			{"BC5RGSnorm", uint64(gputypes.TextureFormatBC5RGSnorm)},
			{"BC6HRGBUfloat", uint64(gputypes.TextureFormatBC6HRGBUfloat)},
			{"BC6HRGBFloat", uint64(gputypes.TextureFormatBC6HRGBFloat)},
			{"BC7RGBAUnorm", uint64(gputypes.TextureFormatBC7RGBAUnorm)},
			{"BC7RGBAUnormSrgb", uint64(gputypes.TextureFormatBC7RGBAUnormSrgb)},
			{"ETC2RGB8Unorm", uint64(gputypes.TextureFormatETC2RGB8Unorm)},
			{"ETC2RGB8UnormSrgb", uint64(gputypes.TextureFormatETC2RGB8UnormSrgb)},
			{"ETC2RGB8A1Unorm", uint64(gputypes.TextureFormatETC2RGB8A1Unorm)},
			{"ETC2RGB8A1UnormSrgb", uint64(gputypes.TextureFormatETC2RGB8A1UnormSrgb)},
			{"ETC2RGBA8Unorm", uint64(gputypes.TextureFormatETC2RGBA8Unorm)},
			{"ETC2RGBA8UnormSrgb", uint64(gputypes.TextureFormatETC2RGBA8UnormSrgb)},
			{"EACR11Unorm", uint64(gputypes.TextureFormatEACR11Unorm)},
			{"EACR11Snorm", uint64(gputypes.TextureFormatEACR11Snorm)},
			{"EACRG11Unorm", uint64(gputypes.TextureFormatEACRG11Unorm)},
			{"EACRG11Snorm", uint64(gputypes.TextureFormatEACRG11Snorm)},
			{"ASTC4x4Unorm", uint64(gputypes.TextureFormatASTC4x4Unorm)},
			{"ASTC4x4UnormSrgb", uint64(gputypes.TextureFormatASTC4x4UnormSrgb)},
			{"ASTC5x4Unorm", uint64(gputypes.TextureFormatASTC5x4Unorm)},
			{"ASTC5x4UnormSrgb", uint64(gputypes.TextureFormatASTC5x4UnormSrgb)},
			{"ASTC5x5Unorm", uint64(gputypes.TextureFormatASTC5x5Unorm)},
			{"ASTC5x5UnormSrgb", uint64(gputypes.TextureFormatASTC5x5UnormSrgb)},
			{"ASTC6x5Unorm", uint64(gputypes.TextureFormatASTC6x5Unorm)},
			{"ASTC6x5UnormSrgb", uint64(gputypes.TextureFormatASTC6x5UnormSrgb)},
			{"ASTC6x6Unorm", uint64(gputypes.TextureFormatASTC6x6Unorm)},
			{"ASTC6x6UnormSrgb", uint64(gputypes.TextureFormatASTC6x6UnormSrgb)},
			{"ASTC8x5Unorm", uint64(gputypes.TextureFormatASTC8x5Unorm)},
			{"ASTC8x5UnormSrgb", uint64(gputypes.TextureFormatASTC8x5UnormSrgb)},
			{"ASTC8x6Unorm", uint64(gputypes.TextureFormatASTC8x6Unorm)},
			{"ASTC8x6UnormSrgb", uint64(gputypes.TextureFormatASTC8x6UnormSrgb)},
			{"ASTC8x8Unorm", uint64(gputypes.TextureFormatASTC8x8Unorm)},
			{"ASTC8x8UnormSrgb", uint64(gputypes.TextureFormatASTC8x8UnormSrgb)},
			{"ASTC10x5Unorm", uint64(gputypes.TextureFormatASTC10x5Unorm)},
			{"ASTC10x5UnormSrgb", uint64(gputypes.TextureFormatASTC10x5UnormSrgb)},
			{"ASTC10x6Unorm", uint64(gputypes.TextureFormatASTC10x6Unorm)},
			{"ASTC10x6UnormSrgb", uint64(gputypes.TextureFormatASTC10x6UnormSrgb)},
			{"ASTC10x8Unorm", uint64(gputypes.TextureFormatASTC10x8Unorm)},
			{"ASTC10x8UnormSrgb", uint64(gputypes.TextureFormatASTC10x8UnormSrgb)},
			{"ASTC10x10Unorm", uint64(gputypes.TextureFormatASTC10x10Unorm)},
			{"ASTC10x10UnormSrgb", uint64(gputypes.TextureFormatASTC10x10UnormSrgb)},
			{"ASTC12x10Unorm", uint64(gputypes.TextureFormatASTC12x10Unorm)},
			{"ASTC12x10UnormSrgb", uint64(gputypes.TextureFormatASTC12x10UnormSrgb)},
			{"ASTC12x12Unorm", uint64(gputypes.TextureFormatASTC12x12Unorm)},
			{"ASTC12x12UnormSrgb", uint64(gputypes.TextureFormatASTC12x12UnormSrgb)},
		}},
		{enum: "TextureDimension", cases: []headerCase{
			{"Undefined", uint64(gputypes.TextureDimensionUndefined)},
			{"1D", uint64(gputypes.TextureDimension1D)},
			{"2D", uint64(gputypes.TextureDimension2D)},
			{"3D", uint64(gputypes.TextureDimension3D)},
		}},
		{enum: "TextureViewDimension", cases: []headerCase{
			{"Undefined", uint64(gputypes.TextureViewDimensionUndefined)},
			{"1D", uint64(gputypes.TextureViewDimension1D)},
			{"2D", uint64(gputypes.TextureViewDimension2D)},
			{"2DArray", uint64(gputypes.TextureViewDimension2DArray)},
			{"Cube", uint64(gputypes.TextureViewDimensionCube)},
			{"CubeArray", uint64(gputypes.TextureViewDimensionCubeArray)},
			{"3D", uint64(gputypes.TextureViewDimension3D)},
		}},
		{enum: "LoadOp", cases: []headerCase{
			{"Undefined", uint64(gputypes.LoadOpUndefined)},
			{"Load", uint64(gputypes.LoadOpLoad)},
			{"Clear", uint64(gputypes.LoadOpClear)},
		}},
		{enum: "StoreOp", cases: []headerCase{
			{"Undefined", uint64(gputypes.StoreOpUndefined)},
			{"Store", uint64(gputypes.StoreOpStore)},
			{"Discard", uint64(gputypes.StoreOpDiscard)},
		}},
		{enum: "BlendFactor", cases: []headerCase{
			{"Undefined", uint64(gputypes.BlendFactorUndefined)},
			{"Zero", uint64(gputypes.BlendFactorZero)},
			{"One", uint64(gputypes.BlendFactorOne)},
			{"Src", uint64(gputypes.BlendFactorSrc)},
			{"OneMinusSrc", uint64(gputypes.BlendFactorOneMinusSrc)},
			{"SrcAlpha", uint64(gputypes.BlendFactorSrcAlpha)},
			{"OneMinusSrcAlpha", uint64(gputypes.BlendFactorOneMinusSrcAlpha)},
			{"Dst", uint64(gputypes.BlendFactorDst)},
			{"OneMinusDst", uint64(gputypes.BlendFactorOneMinusDst)},
			{"DstAlpha", uint64(gputypes.BlendFactorDstAlpha)},
			{"OneMinusDstAlpha", uint64(gputypes.BlendFactorOneMinusDstAlpha)},
			{"SrcAlphaSaturated", uint64(gputypes.BlendFactorSrcAlphaSaturated)},
			{"Constant", uint64(gputypes.BlendFactorConstant)},
			{"OneMinusConstant", uint64(gputypes.BlendFactorOneMinusConstant)},
		}, headerOnly: []string{"Src1", "OneMinusSrc1", "Src1Alpha", "OneMinusSrc1Alpha"}},
		{enum: "BlendOperation", cases: []headerCase{
			{"Undefined", uint64(gputypes.BlendOperationUndefined)},
			{"Add", uint64(gputypes.BlendOperationAdd)},
			{"Subtract", uint64(gputypes.BlendOperationSubtract)},
			{"ReverseSubtract", uint64(gputypes.BlendOperationReverseSubtract)},
			{"Min", uint64(gputypes.BlendOperationMin)},
			{"Max", uint64(gputypes.BlendOperationMax)},
		}},
		{enum: "CompareFunction", cases: []headerCase{
			{"Undefined", uint64(gputypes.CompareFunctionUndefined)},
			{"Never", uint64(gputypes.CompareFunctionNever)},
			{"Less", uint64(gputypes.CompareFunctionLess)},
			{"Equal", uint64(gputypes.CompareFunctionEqual)},
			{"LessEqual", uint64(gputypes.CompareFunctionLessEqual)},
			{"Greater", uint64(gputypes.CompareFunctionGreater)},
			{"NotEqual", uint64(gputypes.CompareFunctionNotEqual)},
			{"GreaterEqual", uint64(gputypes.CompareFunctionGreaterEqual)},
			{"Always", uint64(gputypes.CompareFunctionAlways)},
		}},
		{enum: "StencilOperation", cases: []headerCase{
			{"Undefined", uint64(gputypes.StencilOperationUndefined)},
			{"Keep", uint64(gputypes.StencilOperationKeep)},
			{"Zero", uint64(gputypes.StencilOperationZero)},
			{"Replace", uint64(gputypes.StencilOperationReplace)},
			{"Invert", uint64(gputypes.StencilOperationInvert)},
			{"IncrementClamp", uint64(gputypes.StencilOperationIncrementClamp)},
			{"DecrementClamp", uint64(gputypes.StencilOperationDecrementClamp)},
			{"IncrementWrap", uint64(gputypes.StencilOperationIncrementWrap)},
			{"DecrementWrap", uint64(gputypes.StencilOperationDecrementWrap)},
		}},
		{enum: "IndexFormat", cases: []headerCase{
			{"Undefined", uint64(gputypes.IndexFormatUndefined)},
			{"Uint16", uint64(gputypes.IndexFormatUint16)},
			{"Uint32", uint64(gputypes.IndexFormatUint32)},
		}},
		{enum: "FilterMode", cases: []headerCase{
			{"Undefined", uint64(gputypes.FilterModeUndefined)},
			{"Nearest", uint64(gputypes.FilterModeNearest)},
			{"Linear", uint64(gputypes.FilterModeLinear)},
		}},
		{enum: "MipmapFilterMode", cases: []headerCase{
			{"Undefined", uint64(gputypes.MipmapFilterModeUndefined)},
			{"Nearest", uint64(gputypes.MipmapFilterModeNearest)},
			{"Linear", uint64(gputypes.MipmapFilterModeLinear)},
		}},
		{enum: "AddressMode", cases: []headerCase{
			{"Undefined", uint64(gputypes.AddressModeUndefined)},
			{"ClampToEdge", uint64(gputypes.AddressModeClampToEdge)},
			{"Repeat", uint64(gputypes.AddressModeRepeat)},
			{"MirrorRepeat", uint64(gputypes.AddressModeMirrorRepeat)},
		}},
		{enum: "PresentMode", cases: []headerCase{
			{"Undefined", uint64(gputypes.PresentModeUndefined)},
			{"Fifo", uint64(gputypes.PresentModeFifo)},
			{"FifoRelaxed", uint64(gputypes.PresentModeFifoRelaxed)},
			{"Immediate", uint64(gputypes.PresentModeImmediate)},
			{"Mailbox", uint64(gputypes.PresentModeMailbox)},
		}},
		{enum: "CompositeAlphaMode", cases: []headerCase{
			{"Auto", uint64(gputypes.CompositeAlphaModeAuto)},
			{"Opaque", uint64(gputypes.CompositeAlphaModeOpaque)},
			{"Premultiplied", uint64(gputypes.CompositeAlphaModePremultiplied)},
			{"Unpremultiplied", uint64(gputypes.CompositeAlphaModeUnpremultiplied)},
			{"Inherit", uint64(gputypes.CompositeAlphaModeInherit)},
		}},
		{enum: "PowerPreference", cases: []headerCase{
			{"Undefined", uint64(gputypes.PowerPreferenceNone)}, // gputypes calls the zero value None
			{"LowPower", uint64(gputypes.PowerPreferenceLowPower)},
			{"HighPerformance", uint64(gputypes.PowerPreferenceHighPerformance)},
		}},
		{enum: "BufferUsage", cases: []headerCase{
			{"None", uint64(gputypes.BufferUsageNone)},
			{"MapRead", uint64(gputypes.BufferUsageMapRead)},
			{"MapWrite", uint64(gputypes.BufferUsageMapWrite)},
			{"CopySrc", uint64(gputypes.BufferUsageCopySrc)},
			{"CopyDst", uint64(gputypes.BufferUsageCopyDst)},
			{"Index", uint64(gputypes.BufferUsageIndex)},
			{"Vertex", uint64(gputypes.BufferUsageVertex)},
			{"Uniform", uint64(gputypes.BufferUsageUniform)},
			{"Storage", uint64(gputypes.BufferUsageStorage)},
			{"Indirect", uint64(gputypes.BufferUsageIndirect)},
			{"QueryResolve", uint64(gputypes.BufferUsageQueryResolve)},
		}},
		{enum: "TextureUsage", cases: []headerCase{
			{"None", uint64(gputypes.TextureUsageNone)},
			{"CopySrc", uint64(gputypes.TextureUsageCopySrc)},
			{"CopyDst", uint64(gputypes.TextureUsageCopyDst)},
			{"TextureBinding", uint64(gputypes.TextureUsageTextureBinding)},
			{"StorageBinding", uint64(gputypes.TextureUsageStorageBinding)},
			{"RenderAttachment", uint64(gputypes.TextureUsageRenderAttachment)},
		}, headerOnly: []string{"TransientAttachment"}},
		{enum: "ShaderStage", cases: []headerCase{
			{"None", uint64(gputypes.ShaderStageNone)},
			{"Vertex", uint64(gputypes.ShaderStageVertex)},
			{"Fragment", uint64(gputypes.ShaderStageFragment)},
			{"Compute", uint64(gputypes.ShaderStageCompute)},
		}},
		{enum: "ColorWriteMask", cases: []headerCase{
			{"None", uint64(gputypes.ColorWriteMaskNone)},
			{"Red", uint64(gputypes.ColorWriteMaskRed)},
			{"Green", uint64(gputypes.ColorWriteMaskGreen)},
			{"Blue", uint64(gputypes.ColorWriteMaskBlue)},
			{"Alpha", uint64(gputypes.ColorWriteMaskAlpha)},
			{"All", uint64(gputypes.ColorWriteMaskAll)},
		}},
		{enum: "TextureAspect", cases: []headerCase{
			{"Undefined", uint64(TextureAspectUndefined)},
			{"All", uint64(TextureAspectAll)},
			{"StencilOnly", uint64(TextureAspectStencilOnly)},
			{"DepthOnly", uint64(TextureAspectDepthOnly)},
		}},
		{enum: "MapMode", cases: []headerCase{
			{"None", uint64(MapModeNone)},
			{"Read", uint64(MapModeRead)},
			{"Write", uint64(MapModeWrite)},
		}},
	}
}

func converterChecks() []headerEnumCheck {
	return []headerEnumCheck{
		{enum: "PrimitiveTopology", cases: []headerCase{
			{"PointList", conv(toWGPUPrimitiveTopology(gputypes.PrimitiveTopologyPointList))},
			{"LineList", conv(toWGPUPrimitiveTopology(gputypes.PrimitiveTopologyLineList))},
			{"LineStrip", conv(toWGPUPrimitiveTopology(gputypes.PrimitiveTopologyLineStrip))},
			{"TriangleList", conv(toWGPUPrimitiveTopology(gputypes.PrimitiveTopologyTriangleList))},
			{"TriangleStrip", conv(toWGPUPrimitiveTopology(gputypes.PrimitiveTopologyTriangleStrip))},
		}, headerOnly: []string{"Undefined"}},
		{enum: "FrontFace", cases: []headerCase{
			{"CCW", conv(toWGPUFrontFace(gputypes.FrontFaceCCW))},
			{"CW", conv(toWGPUFrontFace(gputypes.FrontFaceCW))},
		}, headerOnly: []string{"Undefined"}},
		{enum: "CullMode", cases: []headerCase{
			{"None", conv(toWGPUCullMode(gputypes.CullModeNone))},
			{"Front", conv(toWGPUCullMode(gputypes.CullModeFront))},
			{"Back", conv(toWGPUCullMode(gputypes.CullModeBack))},
		}, headerOnly: []string{"Undefined"}},
		// The binding types send gputypes Undefined as BindingNotUsed: an unset layout
		// field means "this binding is not of this kind".
		{enum: "BufferBindingType", cases: []headerCase{
			{"BindingNotUsed", uint64(toWGPUBufferBindingType(gputypes.BufferBindingTypeUndefined))},
			{"Uniform", uint64(toWGPUBufferBindingType(gputypes.BufferBindingTypeUniform))},
			{"Storage", uint64(toWGPUBufferBindingType(gputypes.BufferBindingTypeStorage))},
			{"ReadOnlyStorage", uint64(toWGPUBufferBindingType(gputypes.BufferBindingTypeReadOnlyStorage))},
		}, headerOnly: []string{"Undefined"}},
		{enum: "SamplerBindingType", cases: []headerCase{
			{"BindingNotUsed", uint64(toWGPUSamplerBindingType(gputypes.SamplerBindingTypeUndefined))},
			{"Filtering", uint64(toWGPUSamplerBindingType(gputypes.SamplerBindingTypeFiltering))},
			{"NonFiltering", uint64(toWGPUSamplerBindingType(gputypes.SamplerBindingTypeNonFiltering))},
			{"Comparison", uint64(toWGPUSamplerBindingType(gputypes.SamplerBindingTypeComparison))},
		}, headerOnly: []string{"Undefined"}},
		{enum: "TextureSampleType", cases: []headerCase{
			{"BindingNotUsed", uint64(toWGPUTextureSampleType(gputypes.TextureSampleTypeUndefined))},
			{"Float", uint64(toWGPUTextureSampleType(gputypes.TextureSampleTypeFloat))},
			{"UnfilterableFloat", uint64(toWGPUTextureSampleType(gputypes.TextureSampleTypeUnfilterableFloat))},
			{"Depth", uint64(toWGPUTextureSampleType(gputypes.TextureSampleTypeDepth))},
			{"Sint", uint64(toWGPUTextureSampleType(gputypes.TextureSampleTypeSint))},
			{"Uint", uint64(toWGPUTextureSampleType(gputypes.TextureSampleTypeUint))},
		}, headerOnly: []string{"Undefined"}},
		{enum: "StorageTextureAccess", cases: []headerCase{
			{"BindingNotUsed", uint64(toWGPUStorageTextureAccess(gputypes.StorageTextureAccessUndefined))},
			{"WriteOnly", uint64(toWGPUStorageTextureAccess(gputypes.StorageTextureAccessWriteOnly))},
			{"ReadOnly", uint64(toWGPUStorageTextureAccess(gputypes.StorageTextureAccessReadOnly))},
			{"ReadWrite", uint64(toWGPUStorageTextureAccess(gputypes.StorageTextureAccessReadWrite))},
		}, headerOnly: []string{"Undefined"}},
		{enum: "VertexStepMode", cases: []headerCase{
			{"Undefined", uint64(toWGPUVertexStepMode(gputypes.VertexStepModeUndefined))},
			{"Undefined", uint64(toWGPUVertexStepMode(gputypes.VertexStepModeVertexBufferNotUsed))},
			{"Vertex", uint64(toWGPUVertexStepMode(gputypes.VertexStepModeVertex))},
			{"Instance", uint64(toWGPUVertexStepMode(gputypes.VertexStepModeInstance))},
		}},
		// webgpu.h v29 has no VertexFormat_Undefined; gputypes VertexFormatUndefined is
		// sent as 0 and wgpu-native rejects it, so it has no case here.
		{enum: "VertexFormat", cases: []headerCase{
			{"Uint8x2", uint64(toWGPUVertexFormat(gputypes.VertexFormatUint8x2))},
			{"Uint8x4", uint64(toWGPUVertexFormat(gputypes.VertexFormatUint8x4))},
			{"Sint8x2", uint64(toWGPUVertexFormat(gputypes.VertexFormatSint8x2))},
			{"Sint8x4", uint64(toWGPUVertexFormat(gputypes.VertexFormatSint8x4))},
			{"Unorm8x2", uint64(toWGPUVertexFormat(gputypes.VertexFormatUnorm8x2))},
			{"Unorm8x4", uint64(toWGPUVertexFormat(gputypes.VertexFormatUnorm8x4))},
			{"Snorm8x2", uint64(toWGPUVertexFormat(gputypes.VertexFormatSnorm8x2))},
			{"Snorm8x4", uint64(toWGPUVertexFormat(gputypes.VertexFormatSnorm8x4))},
			{"Uint16x2", uint64(toWGPUVertexFormat(gputypes.VertexFormatUint16x2))},
			{"Uint16x4", uint64(toWGPUVertexFormat(gputypes.VertexFormatUint16x4))},
			{"Sint16x2", uint64(toWGPUVertexFormat(gputypes.VertexFormatSint16x2))},
			{"Sint16x4", uint64(toWGPUVertexFormat(gputypes.VertexFormatSint16x4))},
			{"Unorm16x2", uint64(toWGPUVertexFormat(gputypes.VertexFormatUnorm16x2))},
			{"Unorm16x4", uint64(toWGPUVertexFormat(gputypes.VertexFormatUnorm16x4))},
			{"Snorm16x2", uint64(toWGPUVertexFormat(gputypes.VertexFormatSnorm16x2))},
			{"Snorm16x4", uint64(toWGPUVertexFormat(gputypes.VertexFormatSnorm16x4))},
			{"Float16x2", uint64(toWGPUVertexFormat(gputypes.VertexFormatFloat16x2))},
			{"Float16x4", uint64(toWGPUVertexFormat(gputypes.VertexFormatFloat16x4))},
			{"Float32", uint64(toWGPUVertexFormat(gputypes.VertexFormatFloat32))},
			{"Float32x2", uint64(toWGPUVertexFormat(gputypes.VertexFormatFloat32x2))},
			{"Float32x3", uint64(toWGPUVertexFormat(gputypes.VertexFormatFloat32x3))},
			{"Float32x4", uint64(toWGPUVertexFormat(gputypes.VertexFormatFloat32x4))},
			{"Uint32", uint64(toWGPUVertexFormat(gputypes.VertexFormatUint32))},
			{"Uint32x2", uint64(toWGPUVertexFormat(gputypes.VertexFormatUint32x2))},
			{"Uint32x3", uint64(toWGPUVertexFormat(gputypes.VertexFormatUint32x3))},
			{"Uint32x4", uint64(toWGPUVertexFormat(gputypes.VertexFormatUint32x4))},
			{"Sint32", uint64(toWGPUVertexFormat(gputypes.VertexFormatSint32))},
			{"Sint32x2", uint64(toWGPUVertexFormat(gputypes.VertexFormatSint32x2))},
			{"Sint32x3", uint64(toWGPUVertexFormat(gputypes.VertexFormatSint32x3))},
			{"Sint32x4", uint64(toWGPUVertexFormat(gputypes.VertexFormatSint32x4))},
			{"Unorm10_10_10_2", uint64(toWGPUVertexFormat(gputypes.VertexFormatUnorm1010102))},
		}, headerOnly: []string{
			"Uint8", "Sint8", "Unorm8", "Snorm8", "Uint16", "Sint16",
			"Unorm16", "Snorm16", "Float16", "Unorm8x4BGRA",
		}},
	}
}

func runHeaderChecks(t *testing.T, checks []headerEnumCheck) {
	t.Helper()
	header := parseWebGPUHeader(t)
	for _, c := range checks {
		t.Run(c.enum, func(t *testing.T) {
			members, ok := header[c.enum]
			if !ok {
				t.Fatalf("enum WGPU%s not found in %s", c.enum, webgpuHeaderPath)
			}
			covered := map[string]bool{"Force32": true}
			for _, name := range c.headerOnly {
				if _, ok := members[name]; !ok {
					t.Errorf("headerOnly lists WGPU%s_%s, which the header does not define", c.enum, name)
				}
				covered[name] = true
			}
			for _, tc := range c.cases {
				covered[tc.member] = true
				want, ok := members[tc.member]
				if !ok {
					t.Errorf("WGPU%s_%s not found in header", c.enum, tc.member)
					continue
				}
				if tc.got != want {
					t.Errorf("WGPU%s_%s: package sends %#x, header value is %#x", c.enum, tc.member, tc.got, want)
				}
			}
			for name := range members {
				if !covered[name] {
					t.Errorf("WGPU%s_%s has no case and is not in headerOnly", c.enum, name)
				}
			}
		})
	}
}

// TestABIHeaderDirectCastEnums checks the enums passed to wgpu-native by direct cast.
func TestABIHeaderDirectCastEnums(t *testing.T) {
	runHeaderChecks(t, directCastChecks())
}

// TestABIHeaderConvertedEnums checks the converters in convert.go.
func TestABIHeaderConvertedEnums(t *testing.T) {
	runHeaderChecks(t, converterChecks())
}

// TestABIHeaderConvertersRejectUnknown checks that values outside the gputypes enums
// are reported instead of reaching wgpu-native, which panics on unknown front face
// and cull mode values.
func TestABIHeaderConvertersRejectUnknown(t *testing.T) {
	if _, ok := toWGPUPrimitiveTopology(gputypes.PrimitiveTopology(99)); ok {
		t.Error("toWGPUPrimitiveTopology(99) reported ok")
	}
	if _, ok := toWGPUFrontFace(gputypes.FrontFace(99)); ok {
		t.Error("toWGPUFrontFace(99) reported ok")
	}
	if _, ok := toWGPUCullMode(gputypes.CullMode(99)); ok {
		t.Error("toWGPUCullMode(99) reported ok")
	}
}

// TestABIUpstreamTestdataProvenance checks that every vendored upstream repo carries
// its LICENSE and a PROVENANCE file (ecosystem test-data rule).
func TestABIUpstreamTestdataProvenance(t *testing.T) {
	repos, err := filepath.Glob(filepath.Join(upstreamTestdata, "*", "*", "*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) == 0 {
		t.Fatalf("no vendored repos under %s", upstreamTestdata)
	}
	for _, dir := range repos {
		// LICENSE, or LICENSE.<kind> files for dual-licensed repos (wgpu-native).
		licenses, err := filepath.Glob(filepath.Join(dir, "LICENSE*"))
		if err != nil {
			t.Fatal(err)
		}
		if len(licenses) == 0 {
			t.Errorf("%s: no LICENSE file", dir)
		}
		for _, path := range append(licenses, filepath.Join(dir, "PROVENANCE")) {
			fi, err := os.Stat(path)
			if err != nil {
				t.Errorf("%s: %v", dir, err)
				continue
			}
			if fi.Size() == 0 {
				t.Errorf("%s is empty", path)
			}
		}
	}
}

package wgpu

// LOCAL-ONLY GPU test (the name does not match CI's no-GPU filter): DepthSlice
// selects a slice of a 3D-view color attachment. Two passes clear slice 0 green
// and slice 1 red; the readback proves each landed in its own depth slice.

import (
	"testing"

	"github.com/gogpu/gputypes"
)

func TestDepthSlice3DRender(t *testing.T) {
	device := newGPUTestDevice(t)
	const w, h, depth = 4, 4, 2

	tex, err := device.CreateTexture(&TextureDescriptor{
		Usage:         gputypes.TextureUsageRenderAttachment | gputypes.TextureUsageCopySrc,
		Dimension:     gputypes.TextureDimension3D,
		Size:          gputypes.Extent3D{Width: w, Height: h, DepthOrArrayLayers: depth},
		Format:        gputypes.TextureFormatRGBA8Unorm,
		MipLevelCount: 1,
		SampleCount:   1,
	})
	if err != nil {
		t.Fatalf("CreateTexture: %v", err)
	}
	defer tex.Release()

	view, err := tex.CreateView(&TextureViewDescriptor{
		Dimension: gputypes.TextureViewDimension3D, Aspect: TextureAspectAll,
		MipLevelCount: 1, ArrayLayerCount: 1,
	})
	if err != nil {
		t.Fatalf("CreateView: %v", err)
	}
	defer view.Release()

	encoder, err := device.CreateCommandEncoder(nil)
	if err != nil {
		t.Fatalf("CreateCommandEncoder: %v", err)
	}
	clearSlice := func(slice uint32, c Color) {
		pass, err := encoder.BeginRenderPass(&RenderPassDescriptor{ColorAttachments: []RenderPassColorAttachment{{
			View: view, LoadOp: gputypes.LoadOpClear, StoreOp: gputypes.StoreOpStore,
			ClearValue: c, DepthSlice: &slice,
		}}})
		if err != nil {
			t.Fatalf("BeginRenderPass(slice %d): %v", slice, err)
		}
		pass.End()
	}
	clearSlice(0, Color{R: 0, G: 1, B: 0, A: 1})
	clearSlice(1, Color{R: 1, G: 0, B: 0, A: 1})

	// COPY_BYTES_PER_ROW_ALIGNMENT is 256; the 16-byte row of a 4-pixel texture
	// is padded up to it.
	const rowBytes = 256
	sliceSize := uint64(rowBytes) * h
	readback := newReadbackBuffer(t, device, sliceSize*depth)
	var regions []BufferTextureCopy
	for i := uint32(0); i < depth; i++ {
		regions = append(regions, BufferTextureCopy{
			BufferLayout: ImageDataLayout{BytesPerRow: rowBytes, RowsPerImage: h, Offset: sliceSize * uint64(i)},
			TextureBase:  ImageCopyTexture{Texture: tex, Aspect: TextureAspectAll, Origin: gputypes.Origin3D{Z: i}},
			Size:         gputypes.Extent3D{Width: w, Height: h, DepthOrArrayLayers: 1},
		})
	}
	encoder.CopyTextureToBuffer(tex, readback, regions)
	pixels := submitAndMap(t, device, encoder, readback, sliceSize*depth)

	check := func(slice uint32, want [4]byte) {
		got := pixels[sliceSize*uint64(slice) : sliceSize*uint64(slice)+4]
		if got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
			t.Errorf("slice %d first pixel = %v, want %v", slice, got, want)
		}
	}
	check(0, [4]byte{0, 255, 0, 255})
	check(1, [4]byte{255, 0, 0, 255})
}

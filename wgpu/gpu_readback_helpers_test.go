package wgpu

// Helpers for the local-only GPU readback tests (primitive_state_gpu_test.go,
// wire_layout_gpu_test.go). They need a real adapter and the wgpu-native library;
// CI's -run filter does not select those tests.

import (
	"context"
	"testing"
	"time"

	"github.com/gogpu/gputypes"
)

const readbackTargetSize = 64 // 64 px * 4 B = 256 B rows, the copy alignment

// newGPUTestDevice returns a device that is released when the test ends.
func newGPUTestDevice(t *testing.T) *Device {
	t.Helper()
	inst, err := CreateInstance(nil)
	if err != nil {
		t.Fatalf("CreateInstance failed: %v", err)
	}
	t.Cleanup(inst.Release)

	adapter, err := inst.RequestAdapter(nil)
	if err != nil {
		t.Fatalf("RequestAdapter failed: %v", err)
	}
	t.Cleanup(adapter.Release)

	device, err := adapter.RequestDevice(nil)
	if err != nil {
		t.Fatalf("RequestDevice failed: %v", err)
	}
	t.Cleanup(device.Release)
	return device
}

// newReadbackTarget creates a 64x64 RGBA8Unorm render target and its view.
func newReadbackTarget(t *testing.T, device *Device) (*Texture, *TextureView) {
	t.Helper()
	target, err := device.CreateTexture(&TextureDescriptor{
		Usage:         gputypes.TextureUsageRenderAttachment | gputypes.TextureUsageCopySrc,
		Dimension:     gputypes.TextureDimension2D,
		Size:          gputypes.Extent3D{Width: readbackTargetSize, Height: readbackTargetSize, DepthOrArrayLayers: 1},
		Format:        gputypes.TextureFormatRGBA8Unorm,
		MipLevelCount: 1,
		SampleCount:   1,
	})
	if err != nil {
		t.Fatalf("CreateTexture failed: %v", err)
	}
	t.Cleanup(target.Release)

	view, err := target.CreateView(nil)
	if err != nil {
		t.Fatalf("CreateView failed: %v", err)
	}
	t.Cleanup(view.Release)
	return target, view
}

// clearPass begins a render pass that clears view to opaque black.
func clearPass(t *testing.T, encoder *CommandEncoder, view *TextureView, depth *RenderPassDepthStencilAttachment) *RenderPassEncoder {
	t.Helper()
	pass, err := encoder.BeginRenderPass(&RenderPassDescriptor{
		ColorAttachments: []RenderPassColorAttachment{{
			View:       view,
			LoadOp:     gputypes.LoadOpClear,
			StoreOp:    gputypes.StoreOpStore,
			ClearValue: Color{R: 0, G: 0, B: 0, A: 1},
		}},
		DepthStencilAttachment: depth,
	})
	if err != nil {
		t.Fatalf("BeginRenderPass failed: %v", err)
	}
	return pass
}

// finishAndReadTexture copies target into a buffer, submits encoder and returns the
// target's RGBA8 pixels.
func finishAndReadTexture(t *testing.T, device *Device, encoder *CommandEncoder, target *Texture) []byte {
	t.Helper()
	const rowBytes = readbackTargetSize * 4
	const size = uint64(rowBytes * readbackTargetSize)
	readback := newReadbackBuffer(t, device, size)
	encoder.CopyTextureToBuffer(target, readback, []BufferTextureCopy{{
		BufferLayout: ImageDataLayout{BytesPerRow: rowBytes, RowsPerImage: readbackTargetSize},
		TextureBase:  ImageCopyTexture{Texture: target, Aspect: TextureAspectAll},
		Size:         gputypes.Extent3D{Width: readbackTargetSize, Height: readbackTargetSize, DepthOrArrayLayers: 1},
	}})
	return submitAndMap(t, device, encoder, readback, size)
}

// finishAndReadBuffer copies size bytes of src into a buffer, submits encoder and
// returns them.
func finishAndReadBuffer(t *testing.T, device *Device, encoder *CommandEncoder, src *Buffer, size uint64) []byte {
	t.Helper()
	readback := newReadbackBuffer(t, device, size)
	encoder.CopyBufferToBuffer(src, 0, readback, 0, size)
	return submitAndMap(t, device, encoder, readback, size)
}

func newReadbackBuffer(t *testing.T, device *Device, size uint64) *Buffer {
	t.Helper()
	buf, err := device.CreateBuffer(&BufferDescriptor{
		Usage: gputypes.BufferUsageCopyDst | gputypes.BufferUsageMapRead,
		Size:  size,
	})
	if err != nil {
		t.Fatalf("CreateBuffer failed: %v", err)
	}
	t.Cleanup(buf.Release)
	return buf
}

func submitAndMap(t *testing.T, device *Device, encoder *CommandEncoder, readback *Buffer, size uint64) []byte {
	t.Helper()
	cmd, err := encoder.Finish()
	if err != nil {
		t.Fatalf("Finish failed: %v", err)
	}
	defer cmd.Release()
	if _, err = device.Queue().Submit(cmd); err != nil {
		t.Fatalf("Submit failed: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err = readback.Map(ctx, MapModeRead, 0, size); err != nil {
		t.Fatalf("Map failed: %v", err)
	}
	defer func() {
		if unmapErr := readback.Unmap(); unmapErr != nil {
			t.Errorf("Unmap failed: %v", unmapErr)
		}
	}()
	if state := readback.MapState(); state != BufferMapStateMapped {
		t.Fatalf("MapState after Map = %d, want Mapped", state)
	}
	rng, err := readback.MappedRange(0, size)
	if err != nil {
		t.Fatalf("MappedRange failed: %v", err)
	}
	data := rng.Bytes()
	if uint64(len(data)) != size {
		t.Fatalf("MappedRange.Bytes() has len %d, want %d", len(data), size)
	}
	return append([]byte(nil), data...)
}

// pixelAt returns the RGB of pixel (x, y) in a 64x64 RGBA8 readback.
func pixelAt(pixels []byte, x, y uint32) (r, g, b byte) {
	off := (y*readbackTargetSize + x) * 4
	return pixels[off], pixels[off+1], pixels[off+2]
}

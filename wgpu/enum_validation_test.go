package wgpu

// On these paths an out-of-enum value reaches a Rust panic! / expect in
// wgpu-native and aborts the process across the C boundary (map mode,
// color-attachment ops, depth/stencil store ops), so it is rejected in Go
// before the call. The strip index format is the exception: wgpu-native maps it
// without panicking, and the guard exists for a clear field error. The
// attachment validators are pure functions (no library needed); the map-mode
// and strip-format tests load the library. TestABI* names run in CI's no-GPU
// filter.

import (
	"strings"
	"testing"

	"github.com/gogpu/gputypes"
)

func TestABIColorAttachmentValidation(t *testing.T) {
	view := &TextureView{handle: 1}
	cases := []struct {
		name    string
		att     RenderPassColorAttachment
		wantErr string
	}{
		{"hole with default ops", RenderPassColorAttachment{}, ""},
		{"hole with invalid ops", RenderPassColorAttachment{LoadOp: gputypes.LoadOp(9), StoreOp: gputypes.StoreOp(9)}, ""},
		{"load undefined", RenderPassColorAttachment{View: view, LoadOp: gputypes.LoadOpUndefined, StoreOp: gputypes.StoreOpStore}, "invalid load op"},
		{"load out of enum", RenderPassColorAttachment{View: view, LoadOp: gputypes.LoadOp(9), StoreOp: gputypes.StoreOpStore}, "invalid load op"},
		{"store undefined", RenderPassColorAttachment{View: view, LoadOp: gputypes.LoadOpLoad, StoreOp: gputypes.StoreOpUndefined}, "invalid store op"},
		{"store out of enum", RenderPassColorAttachment{View: view, LoadOp: gputypes.LoadOpLoad, StoreOp: gputypes.StoreOp(9)}, "invalid store op"},
		{"valid clear/store", RenderPassColorAttachment{View: view, LoadOp: gputypes.LoadOpClear, StoreOp: gputypes.StoreOpStore}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateColorAttachment(tc.att, 0)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("got %v, want no error", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestABIDepthStencilAttachmentValidation(t *testing.T) {
	valid := RenderPassDepthStencilAttachment{
		View:           &TextureView{handle: 1},
		DepthLoadOp:    gputypes.LoadOpClear,
		DepthStoreOp:   gputypes.StoreOpStore,
		StencilLoadOp:  gputypes.LoadOpLoad,
		StencilStoreOp: gputypes.StoreOpDiscard,
	}
	if err := validateDepthStencilAttachment(&valid); err != nil {
		t.Fatalf("valid attachment: %v", err)
	}
	// Undefined is legal on a depth/stencil attachment: a format without that
	// aspect (the wire maps it to "no load/store").
	if err := validateDepthStencilAttachment(&RenderPassDepthStencilAttachment{
		View: &TextureView{handle: 1}, DepthLoadOp: gputypes.LoadOpClear, DepthStoreOp: gputypes.StoreOpStore,
	}); err != nil {
		t.Fatalf("undefined stencil ops: %v", err)
	}
	cases := []struct {
		name    string
		mutate  func(*RenderPassDepthStencilAttachment)
		wantErr string
	}{
		{"missing view", func(d *RenderPassDepthStencilAttachment) { d.View = nil }, "view is nil"},
		{"depth load", func(d *RenderPassDepthStencilAttachment) { d.DepthLoadOp = gputypes.LoadOp(9) }, "depth attachment: invalid load op"},
		{"depth store", func(d *RenderPassDepthStencilAttachment) { d.DepthStoreOp = gputypes.StoreOp(9) }, "depth attachment: invalid store op"},
		{"stencil load", func(d *RenderPassDepthStencilAttachment) { d.StencilLoadOp = gputypes.LoadOp(9) }, "stencil attachment: invalid load op"},
		{"stencil store", func(d *RenderPassDepthStencilAttachment) { d.StencilStoreOp = gputypes.StoreOp(9) }, "stencil attachment: invalid store op"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ds := valid
			tc.mutate(&ds)
			if err := validateDepthStencilAttachment(&ds); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestABIInvalidMapModeRejected(t *testing.T) {
	if err := checkInit(); err != nil {
		t.Skip("wgpu-native library not available")
	}
	b := &Buffer{handle: 1}
	for _, mode := range []MapMode{0, 3, 0xFF} {
		if _, err := b.MapAsync(mode, 0, 4); err == nil || !strings.Contains(err.Error(), "invalid map mode") {
			t.Errorf("MapAsync(MapMode(%#x)) err = %v, want invalid map mode", uint64(mode), err)
		}
	}
}

func TestABIInvalidStripIndexFormatRejected(t *testing.T) {
	if err := checkInit(); err != nil {
		t.Skip("wgpu-native library not available")
	}
	d := &Device{handle: 1}
	desc := &RenderPipelineDescriptor{Primitive: PrimitiveState{StripIndexFormat: gputypes.IndexFormat(9)}}
	if _, err := d.CreateRenderPipeline(desc); err == nil || !strings.Contains(err.Error(), "invalid strip index format") {
		t.Errorf("CreateRenderPipeline err = %v, want invalid strip index format", err)
	}
}

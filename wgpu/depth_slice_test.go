package wgpu

// RenderPassColorAttachment.DepthSlice selects the slice for a 3D-view
// attachment; nil means undefined. The wire sentinel 0xFFFFFFFF is rejected
// when passed explicitly, and wgpu-core owns the view-shape rule
// (Missing/UnneededDepthSlice arrive as validation errors). Pure functions, no
// GPU; names start with TestABI so CI's no-GPU filter runs them.

import (
	"errors"
	"testing"

	"github.com/gogpu/gputypes"
)

func u32(v uint32) *uint32 { return &v }

func TestABIDepthSliceWireMapping(t *testing.T) {
	view := &TextureView{handle: 1}
	cases := []struct {
		name     string
		slice    *uint32
		wantWire uint32
	}{
		{"nil is undefined", nil, DepthSliceUndefined},
		{"zero", u32(0), 0},
		{"slice two", u32(2), 2},
		{"hole", nil, DepthSliceUndefined},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			att := RenderPassColorAttachment{LoadOp: gputypes.LoadOpClear, StoreOp: gputypes.StoreOpStore, DepthSlice: tc.slice}
			if tc.name != "hole" {
				att.View = view
			}
			native, err := buildColorAttachments([]RenderPassColorAttachment{att})
			if err != nil {
				t.Fatalf("buildColorAttachments: %v", err)
			}
			if native[0].depthSlice != tc.wantWire {
				t.Errorf("wire depthSlice = %#x, want %#x", native[0].depthSlice, tc.wantWire)
			}
		})
	}
}

func TestABIDepthSliceSentinelRejected(t *testing.T) {
	// The rule is uniform: an explicit sentinel is rejected on a real attachment
	// and on a hole alike.
	for _, hole := range []bool{false, true} {
		att := RenderPassColorAttachment{LoadOp: gputypes.LoadOpClear, StoreOp: gputypes.StoreOpStore, DepthSlice: u32(DepthSliceUndefined)}
		if !hole {
			att.View = &TextureView{handle: 1}
		}
		err := validateColorAttachment(att, 0)
		if err == nil {
			t.Fatalf("explicit 0xFFFFFFFF DepthSlice was accepted (hole=%v)", hole)
		}
		if !errors.Is(err, ErrValidation) {
			t.Errorf("hole=%v: err = %v, want it to match ErrValidation", hole, err)
		}
		if _, buildErr := buildColorAttachments([]RenderPassColorAttachment{att}); buildErr == nil {
			t.Errorf("hole=%v: buildColorAttachments accepted the sentinel", hole)
		}
	}
}

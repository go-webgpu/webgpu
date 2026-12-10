package wgpu

// The status mapping of Surface.GetCurrentTexture and Surface.Present. A surface
// texture returned on an error status must reach the caller (it owns the acquired
// swapchain image), and a failed present must be reported. Adapted from #32.
// These tests need no GPU; the names start with TestABI so CI's no-GPU filter runs them.

import (
	"errors"
	"testing"
)

func TestABISurfaceTextureResultOnErrorStatuses(t *testing.T) {
	const handle = 0x1234
	cases := []struct {
		name       string
		surfTex    surfaceTexture
		wantTex    bool
		wantSubopt bool
		wantErr    error // nil means no error
	}{
		{"success", surfaceTexture{status: SurfaceGetCurrentTextureStatusSuccessOptimal, texture: handle}, true, false, nil},
		{"suboptimal", surfaceTexture{status: SurfaceGetCurrentTextureStatusSuccessSuboptimal, texture: handle}, true, true, nil},
		{"outdated", surfaceTexture{status: SurfaceGetCurrentTextureStatusOutdated, texture: handle}, true, false, ErrSurfaceNeedsReconfigure},
		{"lost", surfaceTexture{status: SurfaceGetCurrentTextureStatusLost, texture: handle}, true, false, ErrSurfaceLost},
		{"lost without texture", surfaceTexture{status: SurfaceGetCurrentTextureStatusLost}, false, false, ErrSurfaceLost},
		{"timeout", surfaceTexture{status: SurfaceGetCurrentTextureStatusTimeout, texture: handle}, true, false, ErrSurfaceTimeout},
		{"occluded", surfaceTexture{status: NativeSurfaceGetCurrentTextureStatusOccluded}, false, false, ErrSurfaceOccluded},
		{"error", surfaceTexture{status: 0x06}, false, false, nil}, // SurfaceGetCurrentTextureStatusError
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, subopt, err := surfaceTextureResult(tc.surfTex)
			if got == nil {
				t.Fatal("result is nil on an error status; the caller cannot release the texture")
			}
			if got.Status != tc.surfTex.status {
				t.Errorf("Status = %#x, want %#x", got.Status, tc.surfTex.status)
			}
			if (got.Texture != nil) != tc.wantTex {
				t.Errorf("Texture present = %v, want %v", got.Texture != nil, tc.wantTex)
			}
			if tc.wantTex && got.Texture.handle != handle {
				t.Errorf("Texture handle = %#x, want %#x", got.Texture.handle, handle)
			}
			if subopt != tc.wantSubopt {
				t.Errorf("suboptimal = %v, want %v", subopt, tc.wantSubopt)
			}
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Errorf("err = %v, want %v", err, tc.wantErr)
				}
			} else if tc.name == "error" {
				var wgpuErr *WGPUError
				if !errors.As(err, &wgpuErr) {
					t.Errorf("err = %v, want *WGPUError", err)
				}
			} else if err != nil {
				t.Errorf("err = %v, want nil", err)
			}
		})
	}
}

func TestABISurfaceTextureRelease(t *testing.T) {
	stub := &recordingProc{}
	saved := procTextureRelease
	procTextureRelease = stub
	t.Cleanup(func() { procTextureRelease = saved })

	var nilST *SurfaceTexture
	nilST.Release() // must not panic

	empty := &SurfaceTexture{Status: SurfaceGetCurrentTextureStatusLost}
	empty.Release() // nil Texture: no native call
	if stub.calls != 0 {
		t.Errorf("released a nil texture %d times", stub.calls)
	}

	st := &SurfaceTexture{Texture: &Texture{handle: 0x77}}
	st.Release()
	if stub.calls != 1 || st.Texture != nil {
		t.Errorf("after Release: calls=%d Texture=%v, want 1 and nil", stub.calls, st.Texture)
	}
	st.Release() // idempotent
	if stub.calls != 1 {
		t.Errorf("second Release called the native release %d times, want 1 total", stub.calls)
	}
}

func TestABIPresentResult(t *testing.T) {
	if err := presentResult(uintptr(WGPUStatusSuccess)); err != nil {
		t.Errorf("presentResult(Success) = %v, want nil", err)
	}
	for _, status := range []uintptr{uintptr(WGPUStatusError), 0} {
		err := presentResult(status)
		var wgpuErr *WGPUError
		if !errors.As(err, &wgpuErr) || wgpuErr.Op != "Surface.Present" {
			t.Errorf("presentResult(%d) = %v, want a *WGPUError with Op Surface.Present", status, err)
		}
	}
}

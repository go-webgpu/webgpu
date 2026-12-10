//go:build windows

package wgpu

import "testing"

func TestCreateSurfaceFromSwapChainPanelRejectsNil(t *testing.T) {
	if err := Init(); err != nil {
		t.Skipf("wgpu-native not available: %v", err)
	}
	inst, err := CreateInstance(nil)
	if err != nil {
		t.Skipf("CreateInstance failed: %v", err)
	}
	defer inst.Release()
	if _, err := inst.CreateSurfaceFromSwapChainPanel(0); err == nil {
		t.Fatal("expected an error for a nil swap chain panel")
	}
}

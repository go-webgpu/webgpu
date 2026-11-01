//go:build windows

package wgpu

import "testing"

// TestViewportReadbackViaFFI runs TestViewportReadback with SetViewport sent through
// windowsProc.callFFI, the path Windows arm64 takes for float arguments. On Windows
// amd64 this checks the plumbing of that path against real wgpu-native: the cached
// call interface, the argument types and the value pointers.
//
// It cannot check that the floats reach the FP registers: goffi on Windows amd64 ends
// in syscall.SyscallN, which copies the first four arguments into XMM0-3 whatever
// their declared type, so undeclared floats pass here too. That part rests on goffi's
// own windows/arm64 tests; we have no windows/arm64 machine.
//
// LOCAL-ONLY, like TestViewportReadback.
func TestViewportReadbackViaFFI(t *testing.T) {
	requireProcTable(t)
	p, ok := procRenderPassEncoderSetViewport.(*windowsProc)
	if !ok {
		t.Fatalf("procRenderPassEncoderSetViewport is %T, want *windowsProc", procRenderPassEncoderSetViewport)
	}
	if p.byValue == nil {
		t.Fatal("SetViewport has no float declarations")
	}
	swapProc(t, &procRenderPassEncoderSetViewport, &windowsProc{proc: p.proc, byValue: p.byValue, viaFFI: true})
	TestViewportReadback(t)
}

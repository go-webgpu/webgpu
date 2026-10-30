package wgpu

// Buffer map state is tracked in Go because wgpu-native v29 leaves
// wgpuBufferGetMapState unimplemented (it aborts the process; v0.5.0-v0.5.5 called it
// from Buffer.MapState and MappedRange.Bytes). These tests need no GPU; the names start
// with TestABI so CI's no-GPU filter runs them.

import (
	"testing"
	"unsafe"
)

type recordingProc struct{ calls int }

func (p *recordingProc) Call(...uintptr) (uintptr, uintptr, error) {
	p.calls++
	return 0, 0, nil
}

func TestABIBufferMapStateNoNativeCall(t *testing.T) {
	stub := &recordingProc{}
	saved := procBufferGetMapState
	procBufferGetMapState = stub
	t.Cleanup(func() { procBufferGetMapState = saved })

	b := &Buffer{handle: 0x1000} // never passed to native code by MapState
	if got := b.MapState(); got != BufferMapStateUnmapped {
		t.Errorf("MapState() of a new buffer = %d, want Unmapped", got)
	}
	var backing [4]byte
	r := &MappedRange{data: unsafe.Pointer(&backing[0]), size: 4, buf: b}
	if r.Bytes() != nil {
		t.Error("Bytes() of an unmapped buffer is non-nil")
	}
	if stub.calls != 0 {
		t.Errorf("wgpuBufferGetMapState called %d times; v29 does not implement it", stub.calls)
	}
}

func TestABIBufferMapStateTransitions(t *testing.T) {
	b := &Buffer{handle: 0x1000}
	var backing [4]byte
	r := &MappedRange{data: unsafe.Pointer(&backing[0]), size: 4, buf: b}

	gen, ok := b.mapStateBegin()
	if !ok || b.MapState() != BufferMapStatePending {
		t.Fatalf("after mapStateBegin: ok=%v state=%d, want true/Pending", ok, b.MapState())
	}
	if _, again := b.mapStateBegin(); again {
		t.Error("second mapStateBegin while Pending reported ok")
	}
	b.mapStateResolve(gen, true)
	if b.MapState() != BufferMapStateMapped {
		t.Fatalf("after successful resolve: state=%d, want Mapped", b.MapState())
	}
	if got := r.Bytes(); len(got) != 4 {
		t.Errorf("Bytes() of a mapped buffer has len %d, want 4", len(got))
	}
	if _, again := b.mapStateBegin(); again || b.MapState() != BufferMapStateMapped {
		t.Errorf("mapStateBegin while Mapped: ok=%v state=%d, want false/Mapped", again, b.MapState())
	}

	// Unmap while a request is pending aborts it; its late callback must not
	// overwrite the next request's state.
	b.mapStateSet(BufferMapStateUnmapped)
	old, _ := b.mapStateBegin()
	b.mapStateSet(BufferMapStateUnmapped)
	current, ok := b.mapStateBegin()
	if !ok {
		t.Fatal("mapStateBegin after unmap failed")
	}
	b.mapStateResolve(old, false)
	if b.MapState() != BufferMapStatePending {
		t.Errorf("stale aborted callback changed state to %d, want Pending", b.MapState())
	}
	b.mapStateResolve(current, false)
	if b.MapState() != BufferMapStateUnmapped {
		t.Errorf("failed map: state=%d, want Unmapped", b.MapState())
	}
}

func TestABIBufferMapCallbackResolvesState(t *testing.T) {
	b := &Buffer{handle: 0x1000}
	req := &mapRequest{done: make(chan struct{}), buf: b}
	req.gen, req.tracked = b.mapStateBegin()

	mapRequestsMu.Lock()
	mapRequestID++
	id := mapRequestID
	mapRequests[id] = req
	mapRequestsMu.Unlock()

	handleMapCallback(uintptr(MapAsyncStatusSuccess), StringView{}, id)
	<-req.done
	if b.MapState() != BufferMapStateMapped {
		t.Errorf("after success callback: state=%d, want Mapped", b.MapState())
	}
}

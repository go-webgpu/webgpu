package wgpu

// wgpuBufferGetMappedRange turns every error into a fatal panic across the C
// boundary (wgpu-native v29 handle_error_fatal), so an unmapped buffer, a
// misaligned range or an out-of-bounds range must be rejected in Go first.
// These tests need the library loaded but no GPU; the names start with TestABI
// so CI's no-GPU filter runs them.

import (
	"testing"
)

type fixedProc struct {
	ret   uintptr
	calls int
}

func (p *fixedProc) Call(...uintptr) (uintptr, uintptr, error) {
	p.calls++
	return p.ret, 0, nil
}

func TestABIMappedRangeValidation(t *testing.T) {
	if err := checkInit(); err != nil {
		t.Skip("wgpu-native library not available")
	}
	sizeStub := &fixedProc{ret: 64}
	getStub := &fixedProc{ret: 0x1000}
	savedSize, savedGet := procBufferGetSize, procBufferGetMappedRange
	procBufferGetSize, procBufferGetMappedRange = sizeStub, getStub
	t.Cleanup(func() { procBufferGetSize, procBufferGetMappedRange = savedSize, savedGet })

	b := &Buffer{handle: 0x1000}

	if p := b.GetMappedRange(0, 8); p != nil {
		t.Error("GetMappedRange on an unmapped buffer is non-nil")
	}
	if _, err := b.MappedRange(0, 8); err == nil {
		t.Error("MappedRange on an unmapped buffer returned no error")
	}
	if getStub.calls != 0 {
		t.Fatalf("wgpuBufferGetMappedRange called %d times on an unmapped buffer; v29 aborts on that path", getStub.calls)
	}

	gen, ok := b.mapStateBegin()
	if !ok {
		t.Fatal("mapStateBegin failed")
	}
	b.mapStateResolve(gen, true)
	if b.MapState() != BufferMapStateMapped {
		t.Fatalf("state = %d, want Mapped", b.MapState())
	}

	cases := []struct {
		name     string
		offset   uint64
		size     uint64
		wantErr  bool
		wantCall bool
	}{
		{"misaligned offset", 4, 8, true, false},
		{"misaligned size", 0, 6, true, false},
		{"past the end", 0, 72, true, false},
		{"offset past the end", 64, 8, true, false},
		{"whole buffer", 0, 64, false, true},
		{"last slice", 56, 8, false, true},
	}
	calls := 0
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := b.MappedRange(tc.offset, tc.size)
			if (err != nil) != tc.wantErr {
				t.Fatalf("MappedRange(%d, %d) err = %v, want error %v", tc.offset, tc.size, err, tc.wantErr)
			}
			if getStub.calls != calls+boolToInt(tc.wantCall) {
				t.Fatalf("native calls = %d after %s, want %d", getStub.calls, tc.name, calls+boolToInt(tc.wantCall))
			}
			calls = getStub.calls
		})
	}

	if p := b.GetMappedRange(0, 8); p == nil {
		t.Error("GetMappedRange on a mapped buffer with a valid range is nil")
	}
	if getStub.calls != calls+1 {
		t.Errorf("native calls = %d after a valid GetMappedRange, want %d", getStub.calls, calls+1)
	}
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

package wgpu

// Local-only GPU test (the name does not match CI's no-GPU filter): an invalid
// mapped range must return an error instead of reaching wgpu-native, where
// wgpuBufferGetMappedRange aborts the process through handle_error_fatal.

import (
	"testing"

	"github.com/gogpu/gputypes"
)

func TestMappedRangeRejectsInvalidRanges(t *testing.T) {
	device := newGPUTestDevice(t)
	const size = 256

	buf, err := device.CreateBuffer(&BufferDescriptor{
		Usage: gputypes.BufferUsageCopySrc, Size: size, MappedAtCreation: true,
	})
	if err != nil {
		t.Fatalf("CreateBuffer: %v", err)
	}
	defer buf.Release()

	if _, err := buf.MappedRange(0, 8); err != nil {
		t.Errorf("valid range: %v", err)
	}
	invalid := []struct {
		name         string
		offset, size uint64
	}{
		{"misaligned offset", 4, 8},
		{"misaligned size", 0, 6},
		{"past the end", 0, size + 4},
		{"offset at the end", size, 8},
	}
	for _, tc := range invalid {
		if _, err := buf.MappedRange(tc.offset, tc.size); err == nil {
			t.Errorf("%s: MappedRange(%d, %d) returned no error", tc.name, tc.offset, tc.size)
		}
	}

	if err := buf.Unmap(); err != nil {
		t.Fatalf("Unmap: %v", err)
	}
	if _, err := buf.MappedRange(0, 8); err == nil {
		t.Error("unmapped buffer: MappedRange returned no error")
	}
}

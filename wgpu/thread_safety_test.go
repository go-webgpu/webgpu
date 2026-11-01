package wgpu

import (
	"sync"
	"testing"

	"github.com/gogpu/gputypes"
)

func TestConcurrentInit(t *testing.T) {
	// Verify Init() is safe for concurrent calls
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = Init()
		}()
	}
	wg.Wait()
}

// TestConcurrentAdapterRequests requests adapters from several goroutines at once.
//
// It uses the primary backends, not all of them. wgpu-native v29's GL backend (wgpu-hal
// gles/egl.rs) aborts with EGL BadAccess, or crashes, when RequestAdapter runs on one
// thread while an adapter is dropped on another: Instance::enumerate_adapters makes the
// shared EGL context current under its lock, while AdapterContext's Drop makes it
// current without that lock. On Linux with Mesa it failed in every run (10 of 10,
// lavapipe, 2026-11-01), and only with GL enabled. This is upstream, gfx-rs/wgpu#7973
// (closed unfixed); the workaround for applications is InstanceDescriptor.Backends =
// gputypes.BackendsPrimary.
func TestConcurrentAdapterRequests(t *testing.T) {
	inst, err := CreateInstance(&InstanceDescriptor{Backends: gputypes.BackendsPrimary})
	if err != nil {
		t.Fatal(err)
	}
	defer inst.Release()

	// Request multiple adapters concurrently
	var wg sync.WaitGroup
	errs := make([]error, 3)
	adapters := make([]*Adapter, 3)
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			a, e := inst.RequestAdapter(nil)
			adapters[idx] = a
			errs[idx] = e
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Errorf("adapter %d failed: %v", i, err)
		}
		if adapters[i] != nil {
			adapters[i].Release()
		}
	}
}

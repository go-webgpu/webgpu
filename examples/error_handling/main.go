// Package main demonstrates WebGPU error handling: device-scoped error scopes
// and device-lost reporting.
//
// Error scopes are device-scoped: PushErrorScope opens a scope and
// PopErrorScope returns what it caught, pumping the device's events through
// the instance the device came from. PopErrorScope has four outcomes, checked
// lost-first; the four are shown below.
package main

import (
	"errors"
	"fmt"
	"log"

	"github.com/go-webgpu/webgpu/wgpu"
)

func main() {
	instance, err := wgpu.CreateInstance(nil)
	if err != nil {
		log.Fatalf("Failed to create instance: %v", err)
	}

	adapter, err := instance.RequestAdapter(nil)
	if err != nil {
		instance.Release()
		log.Fatalf("Failed to request adapter: %v", err)
	}

	device, err := adapter.RequestDevice(nil)
	if err != nil {
		adapter.Release()
		instance.Release()
		log.Fatalf("Failed to request device: %v", err)
	}

	queue := device.Queue()
	if queue == nil {
		device.Release()
		adapter.Release()
		instance.Release()
		log.Fatal("Failed to get queue")
	}

	fmt.Println("WebGPU device created successfully")

	// Case 1: a scope that caught nothing answers (nil, nil).
	fmt.Println("\n=== Case 1: scope caught nothing ===")
	if pushErr := device.PushErrorScope(wgpu.ErrorFilterValidation); pushErr != nil {
		log.Fatalf("PushErrorScope failed: %v", pushErr)
	}
	gpuErr, err := device.PopErrorScope()
	fmt.Printf("PopErrorScope: gpuErr=%v err=%v\n", gpuErr, err)

	// PushErrorScope rejects ErrorFilterInternal (wgpu-native v29 implements
	// only Validation and OutOfMemory, and its native push panics on the rest)
	// and any out-of-enum value, and pushes nothing.
	fmt.Println("\n=== Rejected filters ===")
	for _, filter := range []wgpu.ErrorFilter{wgpu.ErrorFilterInternal, wgpu.ErrorFilter(99)} {
		if pushErr := device.PushErrorScope(filter); pushErr != nil {
			fmt.Printf("PushErrorScope(%d): %v\n", uint32(filter), pushErr)
		}
	}

	// Case 2: a captured validation error answers (*GPUError, nil). An empty
	// buffer usage is invalid, and the error goes to the enclosing scope.
	fmt.Println("\n=== Case 2: captured validation error ===")
	if pushErr := device.PushErrorScope(wgpu.ErrorFilterValidation); pushErr != nil {
		log.Fatalf("PushErrorScope failed: %v", pushErr)
	}
	_, _ = device.CreateBuffer(&wgpu.BufferDescriptor{Size: 4}) // usage 0 is invalid
	gpuErr, err = device.PopErrorScope()
	if err != nil {
		log.Fatalf("PopErrorScope failed: %v", err)
	}
	if gpuErr != nil {
		fmt.Printf("captured %s error: %s\n", gpuErr.Type, gpuErr.Message)
		switch {
		case errors.Is(gpuErr, wgpu.ErrValidation):
			fmt.Println("classified as a validation error")
		case errors.Is(gpuErr, wgpu.ErrOutOfMemory):
			fmt.Println("classified as an out-of-memory error")
		case errors.Is(gpuErr, wgpu.ErrInternal):
			fmt.Println("classified as an internal error")
		}
	} else {
		fmt.Println("no error captured")
	}

	// Case 3: popping a live device with nothing pushed answers
	// (nil, ErrErrorScopeEmpty) — never a panic.
	fmt.Println("\n=== Case 3: empty stack ===")
	gpuErr, err = device.PopErrorScope()
	fmt.Printf("PopErrorScope: gpuErr=%v err=%v\n", gpuErr, err)
	if errors.Is(err, wgpu.ErrErrorScopeEmpty) {
		fmt.Println("classified as ErrErrorScopeEmpty")
	}

	// Case 4: a lost device answers (nil, nil) whatever the stack holds. The
	// callback fires on the goroutine of the observing call (here Release),
	// with no internal lock held.
	fmt.Println("\n=== Case 4: lost device ===")
	device.SetLostCallback(func(info wgpu.DeviceLostInfo) {
		fmt.Printf("device lost callback: reason=%v message=%q\n", info.Reason, info.Message)
	})
	if pushErr := device.PushErrorScope(wgpu.ErrorFilterValidation); pushErr != nil {
		log.Fatalf("PushErrorScope failed: %v", pushErr)
	}

	queue.Release()
	device.Release()

	info, ok := device.LostInfo()
	fmt.Printf("LostInfo: %+v ok=%v\n", info, ok)
	if info.Reason != wgpu.DeviceLostReasonDestroyed {
		log.Fatalf("expected DeviceLostReasonDestroyed, got %v", info.Reason)
	}

	gpuErr, err = device.PopErrorScope()
	fmt.Printf("PopErrorScope on the lost device: gpuErr=%v err=%v\n", gpuErr, err)

	adapter.Release()
	instance.Release()

	fmt.Println("\n=== Error Handling Examples Completed ===")
}

// Package main demonstrates using the Buffer Introspection API.
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/go-webgpu/webgpu/wgpu"
)

func main() {
	// Create WebGPU instance
	instance, err := wgpu.CreateInstance(nil)
	if err != nil {
		log.Fatalf("Failed to create instance: %v", err)
	}
	defer instance.Release()

	// Request adapter
	adapter, err := instance.RequestAdapter(&wgpu.RequestAdapterOptions{
		PowerPreference: wgpu.PowerPreferenceHighPerformance,
	})
	if err != nil {
		log.Fatalf("Failed to request adapter: %v", err)
	}
	defer adapter.Release()

	// Request device
	device, err := adapter.RequestDevice(nil)
	if err != nil {
		log.Fatalf("Failed to request device: %v", err)
	}
	defer device.Release()

	// Create a storage buffer
	bufferSize := uint64(1024 * 1024) // 1MB
	buffer, err := device.CreateBuffer(&wgpu.BufferDescriptor{
		Label: "",
		Usage: wgpu.BufferUsageStorage | wgpu.BufferUsageCopySrc | wgpu.BufferUsageCopyDst,
		Size:  bufferSize,
	})
	if err != nil {
		log.Fatalf("create buffer: %v", err)
	}
	defer buffer.Release()

	// Demonstrate buffer introspection
	fmt.Println("=== Buffer Introspection ===")

	// Get buffer size
	size := buffer.Size()
	fmt.Printf("Buffer size: %d bytes (%.2f MB)\n", size, float64(size)/(1024*1024))

	// Get buffer usage
	usage := buffer.Usage()
	fmt.Printf("Buffer usage: %s\n", usageToString(usage))

	// Get buffer map state
	mapState := buffer.MapState()
	fmt.Printf("Buffer map state: %s\n", mapStateToString(mapState))

	// Create a mappable buffer
	fmt.Println("\n=== Mappable Buffer Example ===")
	mappableBuffer, err := device.CreateBuffer(&wgpu.BufferDescriptor{
		Label:            "",
		Usage:            wgpu.BufferUsageMapRead | wgpu.BufferUsageCopyDst,
		Size:             1024,
		MappedAtCreation: true,
	})
	if err != nil {
		log.Fatalf("create mappable buffer: %v", err)
	}
	defer mappableBuffer.Release()

	// Check state when mapped at creation
	mapState = mappableBuffer.MapState()
	fmt.Printf("Initial map state (MappedAtCreation): %s\n", mapStateToString(mapState))

	// Unmap the buffer
	if err := mappableBuffer.Unmap(); err != nil {
		log.Printf("unmap: %v", err)
	}

	// Check state after unmap
	mapState = mappableBuffer.MapState()
	fmt.Printf("Map state after Unmap(): %s\n", mapStateToString(mapState))

	// Map async
	fmt.Println("\nMapping buffer asynchronously...")
	mapPending, mapErr := mappableBuffer.MapAsync(wgpu.MapModeRead, 0, 1024)
	if mapErr != nil {
		log.Printf("MapAsync failed: %v", mapErr)
	} else {
		// Drive polling until resolved. The map callback is delivered while
		// the device processes events, so the loop polls the device; the short
		// sleep keeps it from spinning a core while it waits.
		for {
			if ready, _ := mapPending.Status(); ready {
				break
			}
			device.Poll(false)
			time.Sleep(time.Millisecond)
		}
		mapPending.Release()

		mapState = mappableBuffer.MapState()
		fmt.Printf("Map state after MapAsync(): %s\n", mapStateToString(mapState))

		// Unmap again
		mappableBuffer.Unmap() //nolint:errcheck
		mapState = mappableBuffer.MapState()
		fmt.Printf("Map state after final Unmap(): %s\n", mapStateToString(mapState))
	}

	fmt.Println("\n=== Buffer Lifecycle Demonstration ===")
	fmt.Println("Buffer introspection allows you to:")
	fmt.Println("- Query buffer size at runtime")
	fmt.Println("- Check which usage flags are set")
	fmt.Println("- Verify mapping state before operations")
	fmt.Println("- Debug buffer lifecycle issues")
}

func usageToString(usage wgpu.BufferUsage) string {
	var flags []string

	if usage&wgpu.BufferUsageMapRead != 0 {
		flags = append(flags, "MapRead")
	}
	if usage&wgpu.BufferUsageMapWrite != 0 {
		flags = append(flags, "MapWrite")
	}
	if usage&wgpu.BufferUsageCopySrc != 0 {
		flags = append(flags, "CopySrc")
	}
	if usage&wgpu.BufferUsageCopyDst != 0 {
		flags = append(flags, "CopyDst")
	}
	if usage&wgpu.BufferUsageIndex != 0 {
		flags = append(flags, "Index")
	}
	if usage&wgpu.BufferUsageVertex != 0 {
		flags = append(flags, "Vertex")
	}
	if usage&wgpu.BufferUsageUniform != 0 {
		flags = append(flags, "Uniform")
	}
	if usage&wgpu.BufferUsageStorage != 0 {
		flags = append(flags, "Storage")
	}
	if usage&wgpu.BufferUsageIndirect != 0 {
		flags = append(flags, "Indirect")
	}
	if usage&wgpu.BufferUsageQueryResolve != 0 {
		flags = append(flags, "QueryResolve")
	}

	if len(flags) == 0 {
		return "None"
	}

	result := flags[0]
	for i := 1; i < len(flags); i++ {
		result += " | " + flags[i]
	}
	return result
}

func mapStateToString(state wgpu.BufferMapState) string {
	switch state {
	case wgpu.BufferMapStateUnmapped:
		return "Unmapped"
	case wgpu.BufferMapStatePending:
		return "Pending"
	case wgpu.BufferMapStateMapped:
		return "Mapped"
	default:
		return fmt.Sprintf("Unknown (%d)", state)
	}
}

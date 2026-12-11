// Package main demonstrates GPU timestamp queries for profiling.
// NOTE: Timestamp queries require the TIMESTAMP_QUERY feature which may not
// be enabled by default. This example shows how the API works.
package main

import (
	"fmt"
	"log"
	"time"
	"unsafe"

	"github.com/go-webgpu/webgpu/wgpu"
)

func main() {
	fmt.Println("=== Timestamp Query Example ===")
	fmt.Println()
	fmt.Println("GPU Timestamp Queries enable precise GPU profiling.")
	fmt.Println("They measure execution time in nanoseconds.")
	fmt.Println()
	fmt.Println("NOTE: This example requires TIMESTAMP_QUERY feature.")
	fmt.Println("      If not available, it demonstrates CPU timing instead.")
	fmt.Println()

	if err := run(); err != nil {
		log.Fatalf("Error: %v", err)
	}
}

func run() error {
	// Initialize WebGPU
	if err := wgpu.Init(); err != nil {
		return fmt.Errorf("init wgpu: %w", err)
	}

	inst, err := wgpu.CreateInstance(nil)
	if err != nil {
		return fmt.Errorf("create instance: %w", err)
	}
	defer inst.Release()

	adapter, err := inst.RequestAdapter(nil)
	if err != nil {
		return fmt.Errorf("request adapter: %w", err)
	}
	defer adapter.Release()

	// The TIMESTAMP_QUERY feature must be enabled on the device before a
	// timestamp query set can be created, and writing timestamps from a
	// command encoder additionally needs wgpu-native's extension feature
	// TIMESTAMP_QUERY_INSIDE_ENCODERS. Creating either without its feature is
	// a validation error, and an uncaptured validation error aborts the
	// process in wgpu-native v29.
	timestamps := adapter.HasFeature(wgpu.FeatureNameTimestampQuery)
	insideEncoders := adapter.HasFeature(wgpu.FeatureName(wgpu.NativeFeatureTimestampQueryInsideEncoders))
	var requiredFeatures []wgpu.FeatureName
	if timestamps {
		requiredFeatures = append(requiredFeatures, wgpu.FeatureNameTimestampQuery)
	}
	if insideEncoders {
		requiredFeatures = append(requiredFeatures, wgpu.FeatureName(wgpu.NativeFeatureTimestampQueryInsideEncoders))
	}

	device, err := adapter.RequestDevice(&wgpu.DeviceDescriptor{RequiredFeatures: requiredFeatures})
	if err != nil {
		return fmt.Errorf("request device: %w", err)
	}
	defer device.Release()

	queue := device.Queue()
	defer queue.Release()

	if timestamps && insideEncoders {
		querySet, err := device.CreateQuerySet(&wgpu.QuerySetDescriptor{
			Type:  wgpu.QueryTypeTimestamp,
			Count: 2,
		})
		if err == nil && querySet != nil {
			defer querySet.Release()
			fmt.Println("TIMESTAMP_QUERY and TIMESTAMP_QUERY_INSIDE_ENCODERS features are available!")
			return runWithTimestamps(device, queue, querySet)
		}
		fmt.Printf("Timestamp query set could not be created: %v\n", err)
	}

	if timestamps && !insideEncoders {
		fmt.Println("TIMESTAMP_QUERY is available, but wgpu-native's")
		fmt.Println("TIMESTAMP_QUERY_INSIDE_ENCODERS extension is not.")
	} else if !timestamps {
		fmt.Println("TIMESTAMP_QUERY feature not available.")
	}
	fmt.Println("Demonstrating with CPU timing instead.")
	fmt.Println()
	return runWithCPUTiming(device, queue)
}

// runWithTimestamps demonstrates actual GPU timestamp queries
func runWithTimestamps(device *wgpu.Device, queue *wgpu.Queue, querySet *wgpu.QuerySet) error {
	fmt.Println()
	fmt.Println("Using GPU timestamp queries for accurate profiling...")
	fmt.Println()

	// Create buffer to resolve query results (2 timestamps * 8 bytes each)
	queryResultSize := uint64(16)
	queryResultBuffer, err := device.CreateBuffer(&wgpu.BufferDescriptor{
		Usage: wgpu.BufferUsageQueryResolve | wgpu.BufferUsageCopySrc,
		Size:  queryResultSize,
	})
	if err != nil {
		return fmt.Errorf("create query result buffer: %w", err)
	}
	defer queryResultBuffer.Release()

	// Create staging buffer for CPU read
	stagingBuffer, err := device.CreateBuffer(&wgpu.BufferDescriptor{
		Usage: wgpu.BufferUsageMapRead | wgpu.BufferUsageCopyDst,
		Size:  queryResultSize,
	})
	if err != nil {
		return fmt.Errorf("create staging buffer: %w", err)
	}
	defer stagingBuffer.Release()

	// Create compute pipeline for workload
	shaderCode := `
@group(0) @binding(0) var<storage, read_write> data: array<f32>;

@compute @workgroup_size(256)
fn main(@builtin(global_invocation_id) global_id: vec3<u32>) {
    let idx = global_id.x;
    if (idx < arrayLength(&data)) {
        var sum: f32 = data[idx];
        for (var i: u32 = 0u; i < 100u; i = i + 1u) {
            sum = sum * 1.01 + 0.01;
        }
        data[idx] = sum;
    }
}
`
	shader, err := device.CreateShaderModuleWGSL(shaderCode)
	if err != nil {
		return fmt.Errorf("create shader: %w", err)
	}
	defer shader.Release()

	pipeline, err := device.CreateComputePipelineSimple(nil, shader, "main")
	if err != nil {
		return fmt.Errorf("create pipeline: %w", err)
	}
	defer pipeline.Release()

	// Create data buffer
	const numElements = 1024 * 1024
	bufferSize := uint64(numElements * 4)

	dataBuffer, err := device.CreateBuffer(&wgpu.BufferDescriptor{
		Usage: wgpu.BufferUsageStorage,
		Size:  bufferSize,
	})
	if err != nil {
		return fmt.Errorf("create data buffer: %w", err)
	}
	defer dataBuffer.Release()

	// Create bind group
	bindGroupLayout := pipeline.GetBindGroupLayout(0)
	defer bindGroupLayout.Release()

	bindGroup, err := device.CreateBindGroupSimple(bindGroupLayout, []wgpu.BindGroupEntry{
		wgpu.BufferBindingEntry(0, dataBuffer, 0, bufferSize),
	})
	if err != nil {
		return fmt.Errorf("create bind group: %w", err)
	}
	defer bindGroup.Release()

	// Record commands with timestamps
	encoder, err := device.CreateCommandEncoder(nil)
	if err != nil {
		return fmt.Errorf("create command encoder: %w", err)
	}

	// Write start timestamp
	encoder.WriteTimestamp(querySet, 0)

	// Execute compute pass
	pass, err := encoder.BeginComputePass(nil)
	if err != nil {
		return fmt.Errorf("begin compute pass: %w", err)
	}
	pass.SetPipeline(pipeline)
	pass.SetBindGroup(0, bindGroup, nil)
	pass.DispatchWorkgroups(numElements/256, 1, 1)
	pass.End()
	pass.Release()

	// Write end timestamp
	encoder.WriteTimestamp(querySet, 1)

	// Resolve query results to buffer
	encoder.ResolveQuerySet(querySet, 0, 2, queryResultBuffer, 0)

	// Copy to staging buffer
	encoder.CopyBufferToBuffer(queryResultBuffer, 0, stagingBuffer, 0, queryResultSize)

	cmdBuffer, err := encoder.Finish()
	if err != nil {
		return fmt.Errorf("finish encoder: %w", err)
	}
	encoder.Release()

	if _, err = queue.Submit(cmdBuffer); err != nil {
		return fmt.Errorf("submit: %w", err)
	}
	cmdBuffer.Release()

	// Wait for GPU
	device.Poll(true)

	// Map staging buffer
	mapPending, err := stagingBuffer.MapAsync(wgpu.MapModeRead, 0, queryResultSize)
	if err != nil {
		return fmt.Errorf("map staging buffer: %w", err)
	}
	// Wait for the mapping while polling the device: the map callback is
	// delivered while the device processes events.
	for {
		ready, werr := mapPending.Status()
		if ready {
			mapPending.Release()
			if werr != nil {
				return fmt.Errorf("map staging buffer wait: %w", werr)
			}
			break
		}
		device.Poll(false)
		time.Sleep(time.Millisecond)
	}

	// Read timestamp values
	ptr := stagingBuffer.GetMappedRange(0, queryResultSize)
	if ptr == nil {
		return fmt.Errorf("failed to get mapped range")
	}

	data := (*[16]byte)(ptr)
	startTimestamp := *(*uint64)(unsafe.Pointer(&data[0]))
	endTimestamp := *(*uint64)(unsafe.Pointer(&data[8]))

	if err := stagingBuffer.Unmap(); err != nil {
		log.Printf("unmap staging buffer: %v", err)
	}

	// Calculate elapsed ticks and convert them with the period reported by
	// the queue. The period varies by GPU and backend.
	elapsedTicks := endTimestamp - startTimestamp
	period := queue.GetTimestampPeriod()
	if period <= 0 {
		const fallbackPeriod = float32(1)
		log.Printf("timestamp period unavailable; using %.1f ns/tick fallback", fallbackPeriod)
		period = fallbackPeriod
	}
	elapsedNs := float64(elapsedTicks) * float64(period)

	fmt.Printf("Timestamp Query Results:\n")
	fmt.Printf("  Start timestamp:   %d ticks\n", startTimestamp)
	fmt.Printf("  End timestamp:     %d ticks\n", endTimestamp)
	fmt.Printf("  Elapsed ticks:     %d\n", elapsedTicks)
	fmt.Printf("  Timestamp period:   %.6f ns/tick\n", period)
	fmt.Printf("  GPU execution time: ~%.3f ms\n", elapsedNs/1_000_000)
	fmt.Println()
	fmt.Println("GPU timestamp queries provide accurate profiling!")

	return nil
}

// runWithCPUTiming demonstrates timing with CPU (fallback)
func runWithCPUTiming(device *wgpu.Device, queue *wgpu.Queue) error {
	fmt.Println("Demonstrating compute workload with CPU timing...")
	fmt.Println()

	// Create compute pipeline
	shaderCode := `
@group(0) @binding(0) var<storage, read_write> data: array<f32>;

@compute @workgroup_size(256)
fn main(@builtin(global_invocation_id) global_id: vec3<u32>) {
    let idx = global_id.x;
    if (idx < arrayLength(&data)) {
        var sum: f32 = data[idx];
        for (var i: u32 = 0u; i < 100u; i = i + 1u) {
            sum = sum * 1.01 + 0.01;
        }
        data[idx] = sum;
    }
}
`
	shader, err := device.CreateShaderModuleWGSL(shaderCode)
	if err != nil {
		return fmt.Errorf("create shader: %w", err)
	}
	defer shader.Release()

	pipeline, err := device.CreateComputePipelineSimple(nil, shader, "main")
	if err != nil {
		return fmt.Errorf("create pipeline: %w", err)
	}
	defer pipeline.Release()

	// Create buffer
	const numElements = 1024 * 1024
	bufferSize := uint64(numElements * 4)

	buffer, err := device.CreateBuffer(&wgpu.BufferDescriptor{
		Usage: wgpu.BufferUsageStorage,
		Size:  bufferSize,
	})
	if err != nil {
		return fmt.Errorf("create buffer: %w", err)
	}
	defer buffer.Release()

	// Create bind group
	bindGroupLayout := pipeline.GetBindGroupLayout(0)
	defer bindGroupLayout.Release()

	bindGroup, err := device.CreateBindGroupSimple(bindGroupLayout, []wgpu.BindGroupEntry{
		wgpu.BufferBindingEntry(0, buffer, 0, bufferSize),
	})
	if err != nil {
		return fmt.Errorf("create bind group: %w", err)
	}
	defer bindGroup.Release()

	// Time the GPU work with CPU timer
	start := time.Now()

	encoder, err := device.CreateCommandEncoder(nil)
	if err != nil {
		return fmt.Errorf("create command encoder: %w", err)
	}

	pass, err := encoder.BeginComputePass(nil)
	if err != nil {
		return fmt.Errorf("begin compute pass: %w", err)
	}
	pass.SetPipeline(pipeline)
	pass.SetBindGroup(0, bindGroup, nil)
	pass.DispatchWorkgroups(numElements/256, 1, 1)
	pass.End()
	pass.Release()

	cmdBuffer, err := encoder.Finish()
	if err != nil {
		return fmt.Errorf("finish encoder: %w", err)
	}
	encoder.Release()

	if _, err = queue.Submit(cmdBuffer); err != nil {
		return fmt.Errorf("submit: %w", err)
	}
	cmdBuffer.Release()

	// Wait for GPU to complete
	device.Poll(true)

	elapsed := time.Since(start)

	fmt.Printf("Compute Workload Results (CPU timing):\n")
	fmt.Printf("  Elements processed: %d\n", numElements)
	fmt.Printf("  CPU-measured time:  %v\n", elapsed)
	fmt.Println()
	fmt.Println("NOTE: CPU timing includes submission overhead.")
	fmt.Println("      GPU timestamp queries provide more accurate GPU-only timing.")
	fmt.Println()
	fmt.Println("To enable GPU timestamps, request TIMESTAMP_QUERY feature")
	fmt.Println("when creating the device.")

	return nil
}

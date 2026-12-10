# WebGPU Error Handling API

The error handling API of go-webgpu: device error scopes that capture GPU errors,
and device-lost reporting.

## Overview

Error scopes catch specific types of GPU errors:
- **Validation errors**: API misuse, invalid parameters
- **Out-of-memory errors**: Insufficient GPU memory
- **Internal errors**: Internal implementation errors

Error scopes are device-scoped, as in the WebGPU API: `wgpuDevicePushErrorScope`
and `wgpuDevicePopErrorScope` take the device. The binding keeps the device's
owning instance internally, so no `*Instance` argument is needed on
`PopErrorScope`.

wgpu-native v29 implements two of the three filters: `ErrorFilterValidation` and
`ErrorFilterOutOfMemory`. `ErrorFilterInternal` exists in the API model but v29
does not implement it, and its native push panics on the value; the binding
rejects it with an error instead. A pop reports only validation and
out-of-memory errors on v29.

## API

### Types

```go
// ErrorFilter selects which errors an error scope catches.
// The values are wgpu's public numbering; the wire values (webgpu.h counts
// from 1) are converted by name inside the binding.
type ErrorFilter uint32
const (
    ErrorFilterValidation  ErrorFilter = 0
    ErrorFilterOutOfMemory ErrorFilter = 1
    // ErrorFilterInternal names internal errors; wgpu-native v29 does not
    // implement it as a push filter and PushErrorScope rejects it.
    ErrorFilterInternal    ErrorFilter = 2
)

// GPUError is an error captured by an error scope.
type GPUError struct {
    Type    ErrorFilter
    Message string
}

// DeviceLostInfo is one device-lost event's payload.
type DeviceLostInfo struct {
    Reason  DeviceLostReason
    Message string
}

// DeviceLostReason: wgpu's public numbering.
type DeviceLostReason int
const (
    // Unknown: a driver-initiated loss, or any loss reported through the
    // device-lost callback (wgpu-native v29 hardcodes Destroyed in its only
    // dispatch, so a callback-delivered loss is recorded as Unknown).
    DeviceLostReasonUnknown   DeviceLostReason = 0
    // Destroyed: reported by Device.Release.
    DeviceLostReasonDestroyed DeviceLostReason = 1
)
```

### Functions

#### PushErrorScope

```go
func (d *Device) PushErrorScope(filter ErrorFilter) error
```

Pushes an error scope that catches errors of the specified filter. The filter
must be `ErrorFilterValidation` or `ErrorFilterOutOfMemory`; any other value —
`ErrorFilterInternal` included, which wgpu-native v29 does not implement — is
an error and pushes nothing.

```go
if err := device.PushErrorScope(wgpu.ErrorFilterValidation); err != nil {
    log.Fatal(err)
}
```

#### PopErrorScope

```go
func (d *Device) PopErrorScope() (*GPUError, error)
```

Pops the device's current error scope and returns what it caught. The contract
has four outcomes, checked lost-first:

| Outcome | Meaning |
|---|---|
| `(nil, nil)` | the device is lost — the stack is not inspected |
| `(*GPUError, nil)` | the scope caught an error |
| `(nil, nil)` | the scope caught nothing (the common path) |
| `(nil, ErrErrorScopeEmpty)` | the live device's scope stack was empty |

An empty stack does not panic: wgpu-native aborts on a native pop of an empty
stack, so the binding mirrors the stack depth and answers that case itself.
wgpu-native v29 reports the pop synchronously from the native call; the method
blocks only long enough for that callback.

```go
gpuErr, err := device.PopErrorScope()
switch {
case err != nil:
    if errors.Is(err, wgpu.ErrErrorScopeEmpty) {
        // Pop without a matching Push.
    }
case gpuErr != nil:
    switch {
    case errors.Is(gpuErr, wgpu.ErrValidation):
        log.Printf("validation error: %s", gpuErr.Message)
    case errors.Is(gpuErr, wgpu.ErrOutOfMemory):
        log.Printf("out of memory: %s", gpuErr.Message)
    case errors.Is(gpuErr, wgpu.ErrInternal):
        log.Printf("internal error: %s", gpuErr.Message)
    }
}
// Otherwise the scope caught nothing.
```

#### SetLostCallback

```go
func (d *Device) SetLostCallback(fn func(DeviceLostInfo))
```

Registers a function to be invoked when the device is lost. Each registration
is delivered at most once; passing `nil` clears it without delivering anything.
Setting a callback on an already-lost device invokes it once with the stored
info, at the setter's return.

Delivery timing follows wgpu-native v29. Its device-lost callback fires
synchronously inside whichever API call first observes the loss through the
non-fatal error path (a resource creation, for example), and the binding only
records the loss there. The registered function runs at the device's next
observation point — `Queue.Submit`, `Device.Poll`, `Surface.Present` or
`Device.Release` — on that call's goroutine, with no internal lock held,
before the native operation itself. It may call `LostInfo`; because the
observing call has not reached its native operation yet, it must not enqueue
GPU work, must not release the device, its queue or its surfaces, and must not
call `Surface.Configure` (the observation points re-check their handles and
skip the native call if it did). `CallbackModeAllowProcessEvents` is the only
mode the binding passes; v29 ignores the mode for this callback, so
`Instance.ProcessEvents` is not a delivery point.

`Release` reports `DeviceLostReasonDestroyed` itself. Note that v29 handles any
device error in `Queue.Submit` and `Device.Poll` through a fatal path: a loss
those calls are the first to discover can abort the process. A loss already
recorded by a non-fatal call is delivered before their native call, so a
callback registered before the loss is informed first.

#### LostInfo

```go
func (d *Device) LostInfo() (DeviceLostInfo, bool)
```

Reports the stored loss. `ok` is false while the device is alive. The first
observation wins and is never overwritten: a `Release` after a driver loss keeps
the driver's reason and does not invoke the callback again. A loss is recorded
as soon as a non-fatal API call observes it; a driver-initiated loss, which
wgpu-native v29 reports through the same callback with a hardcoded `Destroyed`,
is recorded as `DeviceLostReasonUnknown`.

```go
if info, ok := device.LostInfo(); ok {
    log.Printf("device lost: reason=%v message=%q", info.Reason, info.Message)
}
```

## Usage

### Basic Error Scope

```go
if err := device.PushErrorScope(wgpu.ErrorFilterValidation); err != nil {
    log.Fatal(err)
}

// Perform GPU operations
buffer, err := device.CreateBuffer(&desc)
// ... more operations ...

gpuErr, err := device.PopErrorScope()
if err != nil {
    log.Fatal(err)
}
if gpuErr != nil {
    log.Printf("validation error: %s", gpuErr.Message)
}
```

### Nested Error Scopes

Error scopes are LIFO (stack-based):

```go
if err := device.PushErrorScope(wgpu.ErrorFilterValidation); err != nil { // Outer
    log.Fatal(err)
}
if err := device.PushErrorScope(wgpu.ErrorFilterValidation); err != nil { // Inner
    log.Fatal(err)
}

// GPU operations...

if _, err := device.PopErrorScope(); err != nil { // Inner first
    log.Fatal(err)
}
if _, err := device.PopErrorScope(); err != nil { // Then outer
    log.Fatal(err)
}
```

### Different Error Filters

```go
if err := device.PushErrorScope(wgpu.ErrorFilterOutOfMemory); err != nil {
    log.Fatal(err)
}
_, _ = device.CreateBuffer(&largeDesc)
gpuErr, err := device.PopErrorScope()
if err == nil && gpuErr != nil && errors.Is(gpuErr, wgpu.ErrOutOfMemory) {
    log.Printf("Out of memory: %s", gpuErr.Message)
}
```

### Device Loss

```go
device.SetLostCallback(func(info wgpu.DeviceLostInfo) {
    log.Printf("device lost: reason=%v message=%q", info.Reason, info.Message)
})

// A loss recorded by a non-fatal API call is delivered at the next
// observation point, before its native operation:
queue.Submit(commandBuffer) // or device.Poll(false), surface.Present()
```

## Important Notes

### Stack Management

Always pop every scope you push, so the device's stack depth stays balanced:

```go
// ✅ GOOD - balanced push/pop
if err := device.PushErrorScope(wgpu.ErrorFilterValidation); err != nil {
    log.Fatal(err)
}
defer func() {
    if _, err := device.PopErrorScope(); err != nil {
        log.Printf("PopErrorScope: %v", err)
    }
}()
```

An unbalanced pop is not a crash any more: `PopErrorScope` answers
`ErrErrorScopeEmpty` on a live device, and `(nil, nil)` on a lost one.

### Lost Device

A lost device answers `PopErrorScope` with `(nil, nil)` whatever the stack
holds — the WebGPU spec resolves `popErrorScope` with `null` on a lost device.
Error scopes on a lost device are dead scopes.

### Instance Requirement

The device keeps its owning instance unexported for the error scope's event
processing; there is no public accessor and no `*Instance` argument. Keep the
instance alive at least as long as the device.

## Error Types

| Category | Sentinel | Meaning |
|---|---|---|
| `ErrorFilterValidation` | `ErrValidation` | API misuse or invalid parameters |
| `ErrorFilterOutOfMemory` | `ErrOutOfMemory` | Insufficient GPU memory |
| `ErrorFilterInternal` | `ErrInternal` | Internal implementation error (not a usable push filter on wgpu-native v29) |

`ErrDeviceLost` is a plain sentinel for code that matches a loss with
`errors.Is`; a loss is reported through `LostInfo` and `SetLostCallback`, not
through an operation error. `ErrErrorScopeEmpty` is the empty-stack answer of
`PopErrorScope`.

## Example

See [examples/error_handling](../examples/error_handling/main.go) for a complete example.

## References

- [WebGPU Spec - Error Scopes](https://gpuweb.github.io/gpuweb/#error-scopes)
- [WebGPU Error Handling Best Practices](https://toji.dev/webgpu-best-practices/error-handling.html)

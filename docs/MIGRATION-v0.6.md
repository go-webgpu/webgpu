# Migration Guide: v0.5.x → v0.6.0

v0.6.0 reworks the error surface: device loss gets its own identity and error scopes become
device-scoped, mirroring gogpu/wgpu. It also adds display handles, pipeline-overridable
constants and per-slice 3D attachments. See [CHANGELOG.md](CHANGELOG.md) for the full list.

The previous guide (v0.4.x → v0.5.0) is in [MIGRATION.md](MIGRATION.md).

---

## Error scopes: device-scoped Push and Pop

`PushErrorScope` now returns an error and `PopErrorScope` takes no instance argument and returns
a typed error. The device keeps its owning instance internally for the pop's event processing.

**Before (v0.5.x):**

```go
device.PushErrorScope(wgpu.ErrorFilterValidation)
// ... GPU work ...
errType, message := device.PopErrorScope(instance)          // panicked on stack underflow
// or:
errType, message, err := device.PopErrorScopeAsync(instance)
```

**After (v0.6.0):**

```go
if err := device.PushErrorScope(wgpu.ErrorFilterValidation); err != nil {
    // invalid or unsupported filter; nothing was pushed
}
// ... GPU work ...
gpuErr, err := device.PopErrorScope()
switch {
case err != nil:
    // ErrErrorScopeEmpty: a pop without a matching push on a live device.
    // Other errors: the device is nil/released or the call could not run.
case gpuErr != nil:
    // A scope caught an error; classify it:
    if errors.Is(gpuErr, wgpu.ErrValidation) { ... }
default:
    // The scope caught nothing, or the device is lost.
}
```

The four cases, lost-first: a lost device answers `(nil, nil)` without inspecting the stack; a
captured error returns `*GPUError`; a clean scope returns `(nil, nil)`; an empty stack on a live
device returns `(nil, ErrErrorScopeEmpty)` — no panic, no abort.

`PopErrorScopeAsync` is removed: its only difference was avoiding the old panic, and
`PopErrorScope` now answers that case with `ErrErrorScopeEmpty`. To classify a captured error,
use `errors.Is(gpuErr, wgpu.ErrValidation)`, `wgpu.ErrOutOfMemory`, `wgpu.ErrInternal`, or read
`gpuErr.Type` / `gpuErr.Message`.

### ErrorFilter values changed

`ErrorFilter` now uses wgpu's public numbering. The wire values are converted by name
internally; only code that stored the numbers or built `ErrorFilter(1)` by hand is affected.

| Constant | v0.5.x | v0.6.0 |
|---|---|---|
| `ErrorFilterValidation` | 1 | **0** |
| `ErrorFilterOutOfMemory` | 2 | **1** |
| `ErrorFilterInternal` | 3 | **2** |

**wgpu-native v29 limitation:** v29 implements only Validation and OutOfMemory, and it panics
(aborting the process across FFI) on any other filter. `PushErrorScope(ErrorFilterInternal)` now
returns an error and pushes nothing.

## Device loss has its own identity

`ErrDeviceLost` is a plain sentinel now: `errors.Is(err, wgpu.ErrDeviceLost)` is no longer true
for an unknown-type `*WGPUError`. A loss is reported through the new device API, not through an
error type:

```go
device.SetLostCallback(func(info wgpu.DeviceLostInfo) {
    log.Printf("device lost: reason=%v message=%s", info.Reason, info.Message)
})

if info, lost := device.LostInfo(); lost {
    // first observation wins; Release reports Destroyed
}
```

`DeviceLostReason` is renumbered to wgpu's public values and its underlying type is now `int`:
`DeviceLostReasonUnknown` is 0 (was 1), `DeviceLostReasonDestroyed` is 1 (was 2). The
wgpu-native extension reasons (`CallbackCancelled`, `FailedCreation`) are removed.

wgpu-native v29 notes: its only device-lost dispatch hardcodes `Destroyed`, so a callback-delivered
driver loss is recorded as `DeviceLostReasonUnknown`; `Release` records `Destroyed` itself. The
callback runs on the goroutine of the next observation point — `Queue.Submit`, `Device.Poll`,
`Surface.Present` or `Device.Release` — not through `Instance.ProcessEvents`, and it must not
enqueue GPU work or release the device, its queue or its surfaces.

## New fields: use keyed literals

New fields were added to existing descriptor structs. Keyed literals are unaffected; **unkeyed
literals of these types no longer compile**:

- `RenderPassColorAttachment.DepthSlice *uint32` — render into one slice of a 3D-texture view.
  nil means undefined; an explicit `0xFFFFFFFF` is rejected with the validation filter.
- `ComputePipelineDescriptor.Constants`, `VertexState.Constants`, `FragmentState.Constants`
  (`map[string]float64`) — pipeline-overridable constants; keys are the shader's override
  identifiers or `@id` numbers; an empty key or a non-finite value is rejected before the call.
- `InstanceDescriptor.Display` (`DisplayHandle`) — the platform display connection for
  wgpu-native's GLES backend on Wayland:

```go
instance, err := wgpu.CreateInstance(&wgpu.InstanceDescriptor{
    Display: wgpu.DisplayHandleFromWayland(wlDisplay),
})
// every surface from this instance must use the same connection:
surface, err := instance.CreateSurfaceFromWaylandSurface(wlDisplay, wlSurface)
```

A nil display and a surface whose connection differs from the instance's are rejected in Go with
`ErrInvalidDisplayHandle` / `ErrMismatchingDisplayHandle` before reaching wgpu-native.

## Quick checklist

- Replace every `PopErrorScope(instance)` / `PopErrorScopeAsync(instance)` with
  `PopErrorScope()` and the four-case contract; check `PushErrorScope`'s new error return.
- Replace stored `ErrorFilter` numbers with the constants; drop `ErrorFilterInternal` pushes.
- Stop relying on `errors.Is(err, ErrDeviceLost)`; use `LostInfo` / `SetLostCallback`.
- Renumber `DeviceLostReason` comparisons.
- Update unkeyed literals of the three descriptor types to keyed literals.

# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## v0.6.3 (2026-12-20)

### Changed

- **deps:** golang.org/x/sys v0.47.0 → v0.51.0 (used by the Windows examples). Its `go.mod`
  requires Go 1.26.0, which the Go 1.27 floor already covers; the `go` line stays `go 1.27.0`.
  No public API change.

## v0.6.2 (2026-12-16)

### Changed

- **deps:** goffi v0.6.9 → v0.6.10. It passes arm64 small structs by each target's
  alignment rules and sends Windows arm64 variadic arguments in X registers instead of
  V registers (goffi #158, by @cssbruno), pools by-reference struct copies on Windows
  amd64 and arm64 so a copy within the 512-byte inline buffer stops allocating per call
  (#159, by @samyfodil), and keeps inline stack words in refilled System V amd64
  argument blocks, avoiding an extra allocation for calls with up to 16 stack words
  (#161, by @samyfodil). No public API change.

## v0.6.1 (2026-12-14)

### Changed

- Requires Go 1.27 or newer (was Go 1.25). The `go` line is `go 1.27.0`; CI tests the floor
  (`go-version-file: go.mod`) and the newest Go release; the README carries the single
  requirements line and the Go-version badge is gone.
- **deps:** goffi v0.6.8 → v0.6.9 (the release itself requires Go 1.27). It validates type
  descriptors at call-interface preparation, raises the Windows call-slot limit to 42, makes
  the Linux cgo `dlopen` path opt-in with `-tags goffi_cgo_dl`, and fixes the arm64 argument
  layout allocation and the fakecgo spill slots.

## v0.6.0 (2026-12-11)

See [docs/MIGRATION-v0.6.md](docs/MIGRATION-v0.6.md) for before → after examples of the
breaking changes below.

### Breaking

- **Error scopes are device-scoped**: `PushErrorScope(ErrorFilter) error` and
  `PopErrorScope() (*GPUError, error)` replace the previous signatures. The `*Instance`
  argument is gone: the device keeps its owning instance internally for the pop's event
  processing. `PopErrorScope` has a four-case contract, lost-first:

  | Outcome | Meaning |
  |---|---|
  | `(nil, nil)` | the device is lost — the stack is not inspected |
  | `(*GPUError, nil)` | the scope caught an error |
  | `(nil, nil)` | the scope caught nothing (the common path) |
  | `(nil, ErrErrorScopeEmpty)` | the live device's scope stack was empty |

  `PushErrorScope` returns an error for a filter outside the three WebGPU filters and
  pushes nothing. The deprecated panicking `PopErrorScope(*Instance)` wrapper is gone.
- **`PopErrorScopeAsync` removed**: it existed only to avoid the old panic on stack
  underflow, and `PopErrorScope` now answers that case with `ErrErrorScopeEmpty`.
  Migration: replace `errType, msg, err := d.PopErrorScopeAsync(inst)` with
  `gpuErr, err := d.PopErrorScope()` and read `gpuErr.Type` / `gpuErr.Message`; classify
  the error with `errors.Is(gpuErr, wgpu.ErrValidation)` and the other category sentinels.
- **`ErrorFilter` renumbered to wgpu's public numbering**: `ErrorFilterValidation` is now
  0 (was 1), `ErrorFilterOutOfMemory` 1 (was 2), `ErrorFilterInternal` 2 (was 3). The wire
  values are unchanged — the conversion is by name in `convert.go`. Code that stored the
  numeric values, or built `ErrorFilter(1)` to mean validation, must use the constants.
  **wgpu-native v29 limitation:** v29 implements only Validation and OutOfMemory, and its
  `wgpuDevicePushErrorScope` panics on any other filter (a process abort across FFI).
  `PushErrorScope(ErrorFilterInternal)` now returns an error and pushes nothing instead of
  aborting.
- **`ErrDeviceLost` is a plain sentinel** (`errors.New`), no longer a `*WGPUError` of type
  `ErrorTypeUnknown`: `errors.Is(err, ErrDeviceLost)` is no longer true for an unknown-type
  operation error. A device loss is reported by `Device.LostInfo` and
  `Device.SetLostCallback`, not by an error type, and a lost device answers
  `PopErrorScope` with `(nil, nil)`.
- **`DeviceLostReason` renumbered to wgpu's public numbering**:
  `DeviceLostReasonUnknown` is now 0 (was 1) and `DeviceLostReasonDestroyed` 1 (was 2); the
  underlying type is now `int`. The wgpu-native extension reasons (`CallbackCancelled`,
  `FailedCreation`) and their deprecated aliases are removed; a wire reason without a public
  counterpart reports as `DeviceLostReasonUnknown`.

### Added

- **Device-lost reporting**: `Device.SetLostCallback(func(DeviceLostInfo))` and
  `Device.LostInfo() (DeviceLostInfo, bool)` mirror wgpu's frozen API. The device-lost
  callback is registered at device creation. wgpu-native v29 invokes it synchronously
  from whichever API call first observes the loss through the non-fatal error path; the
  binding records the loss there, and the registered function runs at the next
  observation point — `Queue.Submit`, `Device.Poll`, `Surface.Present` or
  `Device.Release` — on that call's goroutine, before its native operation. The first
  observation wins and is never overwritten (a `Release` after a driver loss keeps the
  driver's reason and does not fire again); `Release` reports
  `DeviceLostReasonDestroyed`; each registration is delivered at most once, and a
  registration made on an already-lost device receives the stored info once. The
  callback runs before the observation point's native call, so it must not enqueue GPU
  work, release the device, its queue or its surfaces, or call `Surface.Configure`.
  **wgpu-native v29 limitation:** v29's only dispatch hardcodes
  `WGPUDeviceLostReason_Destroyed` even for a driver-initiated loss, so a
  callback-delivered loss is recorded as `DeviceLostReasonUnknown`; v29 also routes
  `Queue.Submit` and `Device.Poll` device errors through a fatal path, so a loss those
  calls are the first to discover can abort the process — a loss already recorded by a
  non-fatal call is delivered first.
- **`GPUError`** with `Type ErrorFilter` and `Message`, returned by `PopErrorScope` and
  classified with `errors.Is` against `ErrValidation`, `ErrOutOfMemory` and
  `ErrInternal`.
- **`ErrErrorScopeEmpty`**, the `PopErrorScope` answer for a live device with no scope on
  its stack.
- **`Instance.CreateSurfaceFromSwapChainPanel`** (Windows, DX12): a surface from an
  `ISwapChainPanelNative` pointer, through wgpu-native's `WGPUSurfaceSourceSwapChainPanel`.
  wgpu-native creates a composition swap chain and hands it to the object, which can be a WinUI
  `SwapChainPanel` or the caller's own implementation that places the swap chain in a
  DirectComposition tree, e.g. under a WebView2 composition controller that has to stay visible
  in fullscreen.
- **Pipeline-overridable constants**: `Constants map[string]float64` on
  `ComputePipelineDescriptor`, `VertexState` and `FragmentState`, mirroring gogpu/wgpu. Keys are
  the shader's override identifiers or `@id` numbers as strings; nil or empty means every
  override takes its shader default. Constants travel as `WGPUConstantEntry`; an empty key or a
  non-finite value (NaN, ±Inf) is rejected before the native call.
- **`InstanceDescriptor.Display` and `DisplayHandle`**: the platform display connection (X11 via
  Xlib, or Wayland) for wgpu-native's GLES backend on Wayland, mirroring gogpu/wgpu.
  `DisplayHandleFromXlib`, `DisplayHandleFromWayland`, `IsZero`; the zero value means none.
  `CreateInstance` rejects a nil display pointer with `ErrInvalidDisplayHandle` (wgpu-native
  aborts on a NULL display), and `CreateSurfaceFromXlibWindow`/`CreateSurfaceFromWaylandSurface`
  reject a nil pointer or a connection different from the instance's with
  `ErrInvalidDisplayHandle`/`ErrMismatchingDisplayHandle` before reaching wgpu-native.
- **`RenderPassColorAttachment.DepthSlice *uint32`**: render into one slice of a 3D-texture
  view. nil means undefined (the wire sentinel); an explicit `0xFFFFFFFF` is rejected with the
  validation filter instead of being read as undefined. The view-shape rule (a 3D view requires
  a slice, a 2D view forbids one) stays wgpu-core's validation and arrives through the error
  scope.

### Fixed

- **Out-of-enum values are rejected before the native call**: `MapMode`, `LoadOp`/`StoreOp`
  (color and depth/stencil), `ErrorFilter` and `StripIndexFormat` are validated in Go, so an
  invalid value returns a `*WGPUError` instead of reaching wgpu-native's panic paths.

## v0.5.6 (2026-12-10)

Bugs at the boundary with wgpu-native v29: some crash the process, some render wrong, and Go
memory handed to wgpu-native could move or be freed during the call. All are fixed. Every fix has
a test; each one but the surface status behaviour fails on v0.5.5, and that behaviour has its own
tests for every status.

Thanks to @YindSoft (#32) and @Tnze (#34, #31) for reporting several of the v29 boundary cases;
the surface/present fix below is @YindSoft's.

### Fixed

- **Linux amd64 and Intel macOS: every program aborted at `RequestAdapter`** (since v0.5.0)
  with wgpu-native's "invalid callback" panic. webgpu.h passes some structs **by value**, and the
  binding passed a pointer to them instead. Win64 happens to pass large structs that way, so
  Windows worked; x86-64 System V copies a struct over 16 bytes onto the stack, and both System V
  and AArch64 pass a 16-byte struct in two registers. Affected calls: the callback info of
  `RequestAdapter`, `RequestDevice`, `MapAsync`/`Map` and `PopErrorScope` (40 bytes; broken on
  System V amd64), the label of `InsertDebugMarker`/`PushDebugGroup` on command and render pass
  encoders (16 bytes; broken on Linux, macOS and Windows arm64), and the struct freed by
  `wgpuSupportedFeaturesFreeMembers` (16 bytes), `wgpuAdapterInfoFreeMembers` and
  `wgpuSurfaceCapabilitiesFreeMembers`. These are now passed as the platform ABI requires: as
  struct arguments through goffi on Linux and macOS, and split into registers on Windows arm64.
  The 96-byte `WGPUAdapterInfo` (freed by `Adapter.Info`) needs goffi v0.6.8, which fixed struct
  arguments over 72 bytes on System V amd64. Verified on Linux amd64 with Vulkan (lavapipe):
  v0.5.5's loader aborts in every GPU test, the fixed one passes them.
- **Go memory passed to wgpu-native could move or be freed during the call** (every release so
  far). Descriptors, out-params, labels, entry arrays and user data were passed as `uintptr` through
  the `Proc` interface. Go keeps an object in place for a call only when the conversion is in the
  argument list of an assembly function, and an interface call in between loses that. When the
  goroutine stack grew on the way to the native call, the stack was copied, and wgpu-native read or
  wrote the old, freed copy. Heap arrays referenced only from wire-struct fields could also be
  collected mid-call. Out-params then came back zeroed: `Surface.GetCurrentTexture` (every frame),
  `Adapter.Info`, `Adapter.Features`, `Device.Features`, adapter and device limits,
  `Surface.GetCapabilities`. Descriptors could be read from freed memory. Every address passed to
  wgpu-native is now pinned with `runtime.Pinner` for the duration of the call.
- **`RenderPassEncoder.SetViewport` set a wrong viewport on Linux, macOS and Windows arm64**
  (every release so far). Its six `float` parameters were passed in integer registers, while
  System V and AArch64 read floats from the FP registers. Windows amd64 worked only because the Go
  runtime copies the first four arguments into XMM0-3 too. The floats are now declared to goffi,
  and Windows arm64 calls `SetViewport` through goffi. Verified on Linux amd64 with lavapipe: with
  v0.5.5's loader the viewport readback test fails, with the fixed one it passes.
- **`Adapter.Info` strings and callback error messages could hold freed memory** (every release so
  far). They aliased bytes owned by wgpu-native: `Adapter.Info` frees its strings before returning,
  and the messages of `RequestAdapter`, `RequestDevice`, `MapAsync`/`Map` and `PopErrorScope` live
  only for the callback. On Linux the adapter name came back with its first bytes overwritten. The
  strings are now copied into Go memory.
- **`InstanceDescriptor.Backends` and `Flags` were ignored** (since v0.5.0). `CreateInstance`
  sent an empty descriptor, so every instance got all backends and the default flags; on Windows
  a DX12 or GL selection returned the Vulkan adapter. They now travel in wgpu-native's
  `WGPUInstanceExtras`, converted to its bit values (which differ from gputypes for Vulkan, GL and
  every flag). Zero keeps wgpu-native's defaults, and unknown bits are an error.
- **Render pipelines with a vertex buffer aborted the process.** wgpu-native panicked with "invalid
  vertex format for vertex attribute". The vertex attribute struct sent to wgpu-native lacked the
  `nextInChain` field that v29 added, so every attribute was read shifted (since v0.5.0).
- **Explicit bind group layouts aborted the process.** wgpu-native panicked with "invalid bind group
  layout entry". This hit `CreateBindGroupLayout`, `CreatePipelineLayout` and any pipeline built on
  them. The entry struct lacked the `bindingArraySize` field that v29 added, so the buffer, sampler
  and texture parts were read 8 bytes early (since v0.5.0).
- **Render passes with a depth/stencil attachment crashed** (access violation in `BeginRenderPass`).
  The attachment struct lacked the `nextInChain` field that v29 added (since v0.5.0).
- **`Buffer.MapState()` and `MappedRange.Bytes()` aborted the process.** They called
  `wgpuBufferGetMapState`, which wgpu-native v29 exports but does not implement. The map state is
  now tracked in Go, from `MappedAtCreation`, `MapAsync`/`Map` and their completion, `Unmap`,
  `Destroy` and `Release`. A late callback from an aborted map cannot overwrite a newer one.
- **Render pipelines: cull mode, front face and strip topology were sent with the wrong values.**
  `PrimitiveState.Topology`, `FrontFace` and `CullMode` were passed to wgpu-native without
  conversion. Since gputypes v0.5.0 (our v0.5.1, dfbca02), gputypes numbers them from 0, while
  `webgpu.h` reserves 0 for `Undefined`. As a result, `CullModeBack` culled front faces,
  `CullModeFront` culled nothing, `FrontFaceCW` acted as CCW and `TriangleStrip` drew a triangle
  list. The defaults (TriangleList, CCW, None) worked by accident. These values now go through
  converters, and `CreateRenderPipeline` returns an error for values outside the enums instead of
  letting wgpu-native abort.
- `RequestAdapterOptions.PowerPreference` was written into a 4-byte C field as 1 byte. The upper
  bytes held whatever the struct padding held. It is now a full `uint32`.
- **`Buffer.GetMappedRange` and `MappedRange` aborted the process on an unmapped buffer or an invalid
  range.** wgpu-native's `wgpuBufferGetMappedRange` turns every error into a fatal panic across the C
  boundary, so a misaligned offset, a misaligned size or a range past the end of the buffer killed the
  program. The checks now run in Go first — mapped state, 8-byte offset alignment, 4-byte size alignment,
  and the range inside the buffer — and the call returns nil or an error.
- **`CreateShaderModuleSPIRV` sent the code size after the code pointer** (since v0.5.0). The struct did
  not match `WGPUShaderSourceSPIRV`, so wgpu-native read the size as an address and crashed with an access
  violation. The struct is fixed and the header layout test now covers it.
- **`Surface.GetCurrentTexture` dropped the result on error statuses, and `Present` ignored a failed
  presentation.** A Lost, Timeout, Occluded or Error status returned no result at all, so the caller could
  neither see the status nor release anything defensively, and a lost swapchain image made the next call
  abort with "Surface image is already acquired". The result is now always returned with its status,
  `Texture` is set only when wgpu-native hands one out (defensive: the v29 error statuses return none),
  `SurfaceTexture.Release` is nil-safe, and `Present` reports a failed presentation so callers skip the
  release. Adapted from #32 by @YindSoft.

### Known issues

- **Linux, GL backend: concurrent `RequestAdapter` aborts** with EGL `BadAccess` (or crashes)
  when one thread requests an adapter while another drops one. This is in wgpu-native v29's GL
  backend (wgpu-hal, [gfx-rs/wgpu#7973](https://github.com/gfx-rs/wgpu/issues/7973)): adapter
  enumeration makes the shared EGL context current under a lock that dropping an adapter does
  not take. Seen in every run on Mesa (lavapipe); Vulkan is not affected. Workaround:
  `CreateInstance(&wgpu.InstanceDescriptor{Backends: gputypes.BackendsPrimary})`.

### Changed

- **deps:** goffi v0.6.3 → v0.6.8. On System V amd64 it passes struct arguments over 72 bytes
  (it panicked before) and 9–16 byte structs that no longer fit in registers, and it classifies
  nested float members as SSE. Since v0.6.6 a call whose argument count differs from its call
  interface is an error.

### Added

- Upstream test data under `wgpu/testdata/upstream/`, each with its LICENSE and PROVENANCE:
  - `webgpu.h` from the commit wgpu-native v29.0.0.0 pins;
  - wgpu-native v29.0.0.0 `src/unimplemented.rs` and `ffi/wgpu.h` (the native extensions).
- No-GPU tests, run in CI:
  - every enum converter and every enum passed by direct cast, checked against `webgpu.h`;
  - the C layout of every struct passed to wgpu-native (72 structs, including the `wgpu.h`
    extensions `NativeLimits`, `PipelineLayoutExtras` and `InstanceExtras` with its display-handle
    union), computed from the headers and compared field by field (offset and size);
  - the instance backend and flag conversions, against the `wgpu.h` constants;
  - a guard that the binding calls none of the `unimplemented!()` entry points of wgpu-native v29;
  - the buffer map state transitions;
  - every out-param API with a stand-in native call that grows the stack before writing;
  - a type-checked guard that no `unsafe.Pointer` is converted to `uintptr` outside the pinning
    helper;
  - every parameter and return of every function the binding calls, from `webgpu.h` and
    `wgpu.h`: by-value structs and floats must be declared to the loader, float returns must
    use the float return path, and a function or type the headers do not declare fails the test;
  - every native call passes exactly one argument per C parameter of its prototype;
  - a C probe library, built at test time, called through the unix loader with those structs and
    floats (required in Linux and macOS CI via `WEBGPU_REQUIRE=cc`);
  - strings read from wgpu-native memory are copies.
- Local-only GPU tests (`TestPrimitiveStateReadback`, `TestViewportReadback`,
  `TestWireLayoutReadback`, `TestBufferMapStateReadback`, `TestAdapterInfoAndFeatures`,
  `TestInstanceBackendSelection`) for culling, front face, strip topology, viewport, vertex
  attributes, depth testing, explicit bind group layouts with compute, buffer map state, adapter
  info, and backend selection.

## v0.5.5 (2026-08-02)

### Changed

- **deps:** goffi v0.6.2 → v0.6.3 — ARM64 HFA return checkptr crash fix, 9-16B struct return silent corruption fix (reported by @jbunds on Apple M1)

## v0.5.4 (2026-07-24)

### Added

- Android `ANativeWindow*` surface creation through
  `Instance.CreateSurfaceFromAndroidNativeWindow`, including v29 wire-layout
  and zero-handle validation tests ([#24](https://github.com/go-webgpu/webgpu/pull/24) by [@besmpl](https://github.com/besmpl))
- `Queue.GetTimestampPeriod()` — returns GPU timestamp tick duration in nanoseconds via platform-correct float32 ABI path ([#23](https://github.com/go-webgpu/webgpu/pull/23) by [@besmpl](https://github.com/besmpl))
- `float32Proc` interface and shared `callFloat32` path for procedures with native float returns

### Fixed

- **macOS/Linux: RequestAdapter no longer hangs** — callback entry points now correctly reconstruct `WGPUStringView` from two integer registers on Unix amd64/arm64 and Windows ARM64, preserving `userdata` for request completion. Windows x64 retains its indirect-aggregate convention. Closes [#17](https://github.com/go-webgpu/webgpu/issues/17) ([#25](https://github.com/go-webgpu/webgpu/pull/25) by [@besmpl](https://github.com/besmpl))
- `go vet` warning in `loader_windows.go` — use `ptrFromUintptr` for DLL function address conversion
- Consolidate three separate `require` directives in `go.mod` into a single block

### Changed

- **deps:** goffi v0.6.0 → v0.6.2 — Windows x64 float return via XMM0 capture, Android ARM64 preview

## v0.5.3 (2026-07-12)

### Changed

- **deps:** goffi v0.5.2 → v0.6.0 — assembly-level errno capture, callback stack safety fix, zero-allocation FFI
- **deps:** gputypes v0.5.0 → v0.5.1
- **deps:** golang.org/x/sys v0.42.0 → v0.47.0

### Fixed

- Adapt to goffi v0.6.0 breaking change: `CallFunction` now returns `(syscall.Errno, error)`
- Fix all golangci-lint issues: unchecked `Buffer.Unmap()` errors in examples, `os.Remove` in setup, variable shadowing

### Highlights (from goffi v0.6.0)

- **errno capture** — first pure-Go FFI with correct errno on Linux (captured in assembly trampoline, ~3-5ns overhead)
- **Callback stack fix** — `sync.Pool` + `runtime.Pinner` prevents goroutine stack move corruption during C callbacks
- **Zero-allocation FFI** — ABI-safe struct layout eliminates allocations in steady state

## v0.5.2 (2026-05-27)

### Fixed

- **Security:** HTTP download timeout (120s) — was: no timeout, hangs forever on network issues
- **Security:** Decompression bomb protection via `io.LimitReader` (200MB cap, gosec G110)
- **Security:** HTTP status code validation — was: no check for 404/500 responses
- **Correctness:** `dst.Close()` error checked on write path — was: unchecked, corrupted library on Windows
- **Correctness:** macOS prints `DYLD_LIBRARY_PATH` — was: `LD_LIBRARY_PATH` (wrong for macOS)
- **Correctness:** `wgpu.Init()` searches `./lib/` directory — auto-setup default location now auto-discovered

### Added

- Download progress indicator with Content-Length (MB)
- 10 new tests: `Download()` (happy/404/network error), `FindLibrary()` (env/missing/lib-dir)
- Package documentation for `internal/nativelib`
- README: `WGPU_NATIVE_PATH` instructions for all platforms after auto-setup

## v0.5.1 (2026-05-27)

### Added

- **Auto-setup tool** — `go run github.com/go-webgpu/webgpu/cmd/setup@latest` downloads correct wgpu-native binary for your platform
- **setup package** — public API: `setup.Install(dir)`, `setup.FindLibrary()`, `setup.Version`
- **internal/nativelib** — platform detection, download, zip extraction with tests

### Changed

- **deps:** goffi v0.5.0 → v0.5.2

## v0.5.0 (2026-05-26)

### Breaking Changes
- **wgpu-native v29.0.0.0**: Migrated from v27.0.4.0 to v29.0.0.0 with stable webgpu-headers
- **API redesign**: All `Create*` methods now return `(*T, error)` instead of `*T`
- **Method renames**: `GetQueue()` → `Queue()`, `GetSize()` → `Size()`, `GetLimits()` → `Limits()`, etc.
- **Struct layout changes**: `Limits` field order fixed (ABI-breaking), `VertexBufferLayout` gains `nextInChain`
- **Removed types**: `SupportedLimits`, `ChainedStructOut`, `InstanceCapabilities`
- **Enum changes**: `SurfaceGetCurrentTextureStatus` simplified, `InstanceFlag_Default` semantic change
- **gputypes aliases**: Types re-exported for single-import ergonomics
- **Buffer.MapAsync** signature changed: `(mode, offset, size) (*MapPending, error)` — device argument removed, now stored in Buffer
- **Buffer.Unmap()** returns `error` (always nil per WebGPU spec; signature matches gogpu/wgpu)
- **Queue.Submit** returns `(uint64, error)` — submission index via `wgpuQueueSubmitForIndex` extension
- **Adapter.Limits()** returns `Limits` value (not pointer, no error) — cached at creation
- **Device.Limits()** returns `Limits` value (not pointer, no error) — cached at creation
- **BindGroupLayoutEntry** uses pointer sub-layouts (`*BufferBindingLayout`, `*SamplerBindingLayout`, etc.)
- **SamplerDescriptor.MaxAnisotropy** renamed to **Anisotropy**
- **Surface.Configure(device, config) error** — device is now a separate first argument
- **Surface.GetCurrentTexture()** returns `(*SurfaceTexture, bool, error)` — added suboptimal flag
- **Surface.Present(texture ...*SurfaceTexture) error** — takes optional texture argument

### Added
- 271 enterprise ABI verification tests (`TestABI*`)
- gputypes type aliases and constant re-exports in `wgpu` package
- New v29 API functions: `GetFeatures`, `GetInstanceFeatures`, `BufferReadMappedRange`, etc.
- New enums: `InstanceFeatureName`, `ComponentSwizzle`, `PredefinedColorSpace`, `ToneMappingMode`
- New instance flags: `GPUBasedValidation`, `Debugging`, `AdvancedDebugging`, `WithEnv`
- **`Buffer.Map(ctx, mode, offset, size) error`** — context-aware blocking mapping; drives Device.Poll internally
- **`Buffer.MapAsync(mode, offset, size) (*MapPending, error)`** — truly non-blocking, resolves on next Device.Poll
- **`Buffer.MappedRange(offset, size) (*MappedRange, error)`** — type-safe view over mapped memory
- **`MapPending`** type with `Status() (ready bool, err error)` and `Wait(ctx) error` methods
- **`MappedRange`** type with `Bytes() []byte`, `Len() int`, and `Offset() uint64` methods
- **`Queue.Submit`** returns submission index `uint64` via `wgpuQueueSubmitForIndex` wgpu-native extension
- **`ImageCopyTexture`** — Go-typed descriptor for texture copy/write source (holds `*Texture`)
- **`ImageDataLayout`** — Go-typed buffer layout descriptor for WriteTexture / copy operations
- **`BufferTextureCopy`** — region descriptor combining `ImageCopyTexture` + `ImageDataLayout` + extent
- **`TextureCopy`** — region descriptor for texture-to-texture copies
- **`CommandEncoder.CopyTextureToBuffer(src *Texture, dst *Buffer, regions []BufferTextureCopy)`** — region-based copy

### Changed
- `convert.go`: Removed 6 identity converters (TextureFormat now matches v29 natively)
- `wgpuAdapterEnumerateFeatures` → `wgpuAdapterGetFeatures` (single-call pattern)
- PushConstants → Immediates rename throughout
- `Buffer` now stores `*Device` reference internally for Poll-driven blocking Map
- All public descriptors use Go-idiomatic types: `string` labels, `bool` flags, pointer sub-structs, slice fields

### Removed
- `SupportedLimits` wrapper struct
- `ChainedStructOut` type (aliased to `ChainedStruct`)
- `InstanceCapabilities` struct
- DX11 backend support (`InstanceBackendDX11`)
- `SurfaceGetCurrentTextureStatusOutOfMemory`, `SurfaceGetCurrentTextureStatusDeviceLost`

### Dependencies
- wgpu-native: v27.0.4.0 → v29.0.0.0
- goffi: v0.5.0 (unchanged)
- gputypes: v0.3.0 (unchanged)

---

## [0.4.3] - 2026-03-29

### Changed

- Update goffi v0.4.2 → v0.5.0 — Windows ARM64 (Snapdragon X) and FreeBSD amd64 support
- Update gputypes v0.2.0 → v0.3.0 — `TextureUsage.ContainsUnknownBits()` method
- Update golang.org/x/sys v0.41.0 → v0.42.0

---

## [0.4.2] - 2026-03-04

### Changed

- Update goffi v0.4.1 → v0.4.2 — purego compatibility fix (`nofakecgo` build tag for `_cgo_init` linker collision)
- Update golang.org/x/sys v0.40.0 → v0.41.0

---

## [0.4.1] - 2026-03-02

### Changed

- Update goffi v0.4.0 → v0.4.1 — ABI compliance hotfix (float32 encoding, stack spill for 7+ args, struct return, runtime.KeepAlive)

---

## [0.4.0] - 2026-02-27

### Added

- **Null handle guards** on all public FFI methods — prevents SIGSEGV when passing nil/released objects
- **85 null guard tests** (`TestNullGuard_*`) — CI-safe, no GPU required
- **`WGPU_NATIVE_PATH` env var** — override library path for custom wgpu-native locations
- **`ptrFromUintptr` helper** — eliminates all `go vet` unsafe.Pointer warnings in FFI code

### Changed

- `loadLibrary` now returns `(Library, error)` — proper error propagation on init failure
- Windows: eager DLL loading via `dll.Load()` — errors at `Init()` instead of first FFI call
- `Init()` returns descriptive error messages with library path and override hint
- CI: wgpu-native binary downloaded in all workflows — tests run against real library, no skips
- CI: removed `-unsafeptr=false` go vet workaround — all warnings properly fixed

### Fixed

- **15 `go vet` warnings** — all `possible misuse of unsafe.Pointer` eliminated via `ptrFromUintptr`
- Silent library loading failures — `Init()` now properly reports missing DLL/so/dylib

---

## [0.3.2] - 2026-02-27

### Changed

- **goffi:** v0.3.9 → v0.4.0 (crosscall2 integration for C-thread callbacks, fakecgo trampoline fixes)

---

## [0.3.1] - 2026-02-18

### Changed

- **goffi:** v0.3.8 → v0.3.9 (ARM64 callback trampoline fix, symbol rename to avoid linker collision)

---

## [0.3.0] - 2026-02-09

### Added

- **Surface.GetCapabilities()** — query supported formats, present modes, alpha modes
- **Device.GetFeatures()** — enumerate all features enabled on the device
- **Device.HasFeature()** — check if a specific feature is enabled
- **Device.GetLimits()** — retrieve device limits (experimental, may return error)
- **Typed error system** — `WGPUError` with `errors.Is()`/`errors.As()` support
- **Sentinel errors** — `ErrValidation`, `ErrOutOfMemory`, `ErrInternal`, `ErrDeviceLost`
- **Resource leak detection** — `SetDebugMode(true)`, `ReportLeaks()`, zero overhead when disabled
- **Thread safety documentation** — `doc.go` with threading model, safe/unsafe operations
- **Fuzz testing** — 14 fuzz targets for FFI boundary (enum conversions, struct sizes, math)
- **API stability policy** — `STABILITY.md` with stable/experimental classification
- **Comprehensive godoc** — all exported symbols documented for pkg.go.dev
- **Release automation** — GitHub Actions workflow for automated release on tag push

### Changed

- Error-returning functions now use `checkInit()` instead of `mustInit()` panic
- `PopErrorScope` deprecated in favor of `PopErrorScopeAsync`
- Package doc consolidated into single `doc.go` (no more duplicate package comments)
- `CONTRIBUTING.md` expanded with architecture, error handling, fuzz testing, stability sections

### Fixed

- Struct size assertions for C ABI compatibility (DrawIndirectArgs, StringView, etc.)

---

## [0.2.1] - 2026-01-29

### Changed

- **goffi:** v0.3.7 → v0.3.8
- **golang.org/x/sys:** v0.39.0 → v0.40.0

---

## [0.2.0] - 2026-01-29

### Changed

- **BREAKING:** All WebGPU types now use `github.com/gogpu/gputypes` directly
  - `TextureFormat`, `BufferUsage`, `ShaderStage`, etc. are now from gputypes
  - Enum values now match webgpu.h specification (fixes compatibility issues)
  - Example: `wgpu.TextureFormatBGRA8Unorm` → `gputypes.TextureFormatBGRA8Unorm`
- **goffi:** v0.3.7 (ARM64 Darwin improvements)

### Added

- Integration with [gogpu ecosystem](https://github.com/gogpu) via gputypes
- Full webgpu.h spec compliance for enum values
- Comprehensive conversion layer (`wgpu/convert.go`) for wgpu-native v27 compatibility
  - TextureFormat (~45 formats), VertexFormat (~30 formats)
  - VertexStepMode, TextureSampleType, TextureViewDimension, StorageTextureAccess
  - Wire structs with correct FFI padding (uint64 flags)

### Fixed

- TextureFormat enum values mismatch (BGRA8Unorm was 0x17, now correct 0x1B)
- Compatibility with gogpu Rust backend
- Struct padding in BindGroupLayout wire structs (sampler, texture, storage)
- PipelineLayout creation in examples (use CreatePipelineLayoutSimple)
- GetModuleHandleW: kernel32.dll instead of user32.dll (all Windows examples)
- Sampler MaxAnisotropy default (wgpu-native requires >= 1)
- Texture SampleCount/MipLevelCount defaults (wgpu-native requires >= 1)
- render_bundle shader: fallback without primitive_index (works on all GPUs)

### Migration Guide

Update imports in your code:
```go
import (
    "github.com/go-webgpu/webgpu/wgpu"
    "github.com/gogpu/gputypes"  // NEW
)

// Before:
config.Format = wgpu.TextureFormatBGRA8Unorm

// After:
config.Format = gputypes.TextureFormatBGRA8Unorm
```

---

## [0.1.1] - 2024-12-24

### Changed

- **goffi:** v0.3.1 → v0.3.3 (PointerType argument passing hotfix)
- **golang.org/x/sys:** v0.38.0 → v0.39.0

### Fixed

- Critical bug in PointerType argument passing ([goffi#4](https://github.com/go-webgpu/goffi/issues/4))

### Infrastructure

- Branch protection enabled for `main`
- All changes now require Pull Requests
- Updated CONTRIBUTING.md with PR workflow

---

## [0.1.0] - 2024-11-28

### Added

#### Core API
- WebGPU Instance, Adapter, Device creation
- Buffer creation and management (MapAsync, GetMappedRange, Unmap)
- Texture creation and management (2D, depth, render targets)
- Sampler API with filtering and address modes
- Shader module compilation (WGSL)

#### Pipelines
- Compute Pipeline with workgroups
- Render Pipeline with vertex/fragment stages
- Pipeline Layout and Bind Group Layout
- Bind Groups for resource binding

#### Rendering
- Command Encoder and Queue submission
- Render Pass with color and depth attachments
- Vertex buffers with custom layouts
- Index buffers (Uint16, Uint32)
- Depth buffer support (DepthStencilState)
- MRT (Multiple Render Targets) support
- RenderBundle API for pre-recording render commands

#### Advanced Features
- Instanced rendering (VertexStepModeInstance)
- Indirect drawing (DrawIndirect, DrawIndexedIndirect)
- Indirect compute dispatch (DispatchWorkgroupsIndirect)
- QuerySet API for GPU timestamps
- Error Handling API (PushErrorScope, PopErrorScope)

#### Cross-Platform
- Windows support via syscall.LazyDLL
- Linux support via goffi (CGO_ENABLED=0)
- macOS support via goffi (CGO_ENABLED=0)
- Platform-specific Surface creation (HWND, X11, Wayland, Metal)

#### Math Helpers
- Mat4 (4x4 matrix) with Identity, Translate, Scale, Rotate, Perspective, LookAt
- Vec3, Vec4 vector types with common operations

#### Examples
- Triangle (basic rendering)
- Colored triangle (vertex colors)
- Rotating triangle (uniform buffers)
- Textured quad (texture sampling)
- 3D cube (depth buffer, transforms)
- MRT (multiple render targets)
- Compute shader (parallel processing)
- Instanced rendering (25 objects in 1 draw call)
- RenderBundle (pre-recorded commands)
- Timestamp query (GPU timing)
- Error handling (error scopes)

#### Infrastructure
- Zero-CGO architecture using goffi for FFI
- GitHub Actions CI/CD (Linux, macOS, Windows)
- golangci-lint configuration for FFI code
- Pre-release validation script
- Comprehensive test suite (76+ tests)

### Dependencies
- github.com/go-webgpu/goffi v0.3.1
- wgpu-native v24.0.3.1

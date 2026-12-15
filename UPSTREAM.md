# Upstream Dependencies

This document tracks upstream dependencies, pinned versions, and compatibility for go-webgpu.

---

## Pinned Versions

| Dependency | Version | Commit | Date |
|------------|---------|--------|------|
| **wgpu-native** | [v29.0.0.0](https://github.com/gfx-rs/wgpu-native/releases/tag/v29.0.0.0) | — | 2026-04-10 |
| **webgpu.h** | wgpu-native bundled | [`7d3186c`](https://github.com/webgpu-native/webgpu-headers/commit/7d3186c3dd2c708703524027b46b8703534ab3cc) | stable |
| **goffi** | [v0.6.10](https://github.com/go-webgpu/goffi/releases/tag/v0.6.10) | [`0b4ffe8`](https://github.com/go-webgpu/goffi/commit/0b4ffe8cf18e80fa3a449383bbc3395f7740b970) | 2026-12-15 |
| **gputypes** | [v0.5.1](https://github.com/gogpu/gputypes/releases/tag/v0.5.1) | [`239da90`](https://github.com/gogpu/gputypes/commit/239da90) | 2026-07-12 |

## Compatibility Matrix

| go-webgpu | wgpu-native | goffi | gputypes | Go |
|-----------|-------------|-------|----------|----|
| v0.6.2 | v29.0.0.0 | v0.6.10 | v0.5.1 | 1.27+ |
| v0.6.1 | v29.0.0.0 | v0.6.9 | v0.5.1 | 1.27+ |
| v0.6.0 | v29.0.0.0 | v0.6.8 | v0.5.1 | 1.25+ |
| v0.5.6 | v29.0.0.0 | v0.6.8 | v0.5.1 | 1.25+ |
| v0.5.5 | v29.0.0.0 | v0.6.3 | v0.5.1 | 1.25+ |
| v0.5.4 | v29.0.0.0 | v0.6.2 | v0.5.1 | 1.25+ |
| v0.5.3 | v29.0.0.0 | v0.6.0 | v0.5.1 | 1.25+ |
| v0.5.0 | v29.0.0.0 | v0.5.0 | v0.3.0 | 1.25+ |
| v0.4.3 | v27.0.4.0 | v0.5.0 | v0.3.0 | 1.25+ |
| v0.4.2 | v27.0.4.0 | v0.4.2 | v0.2.0 | 1.25+ |
| v0.4.1 | v27.0.4.0 | v0.4.1 | v0.2.0 | 1.25+ |
| v0.4.0 | v27.0.4.0 | v0.4.0 | v0.2.0 | 1.25+ |
| v0.3.2 | v27.0.4.0 | v0.4.0 | v0.2.0 | 1.25+ |
| v0.3.1 | v27.0.4.0 | v0.3.9 | v0.2.0 | 1.25+ |
| v0.3.0 | v27.0.4.0 | v0.3.8 | v0.2.0 | 1.25+ |
| v0.2.1 | v27.0.4.0 | v0.3.8 | v0.2.0 | 1.25+ |
| v0.2.0 | v27.0.4.0 | v0.3.7 | v0.2.0 | 1.25+ |
| v0.1.1 | v24.0.3.1 | v0.3.3 | — | 1.23+ |
| v0.1.0 | v24.0.3.1 | v0.3.1 | — | 1.23+ |

## Binary Dependencies

wgpu-native is a **binary dependency** (not a Go module). Users must have the shared library available at runtime:

| Platform | Library | Location |
|----------|---------|----------|
| Windows | `wgpu_native.dll` | Same directory as executable or `%PATH%` |
| Linux | `libwgpu_native.so` | `LD_LIBRARY_PATH` or `/usr/local/lib` |
| macOS | `libwgpu_native.dylib` | `DYLD_LIBRARY_PATH` or `/usr/local/lib` |

Download pre-built binaries: [wgpu-native releases](https://github.com/gfx-rs/wgpu-native/releases)

## Upstream Repositories

| Project | Role | URL |
|---------|------|-----|
| **wgpu-native** | C API to wgpu (Rust) | https://github.com/gfx-rs/wgpu-native |
| **wgpu** | Rust WebGPU implementation | https://github.com/gfx-rs/wgpu |
| **webgpu-headers** | WebGPU C header spec | https://github.com/webgpu-native/webgpu-headers |
| **goffi** | Pure Go FFI library | https://github.com/go-webgpu/goffi |
| **gputypes** | Shared WebGPU type defs | https://github.com/gogpu/gputypes |

## Our Contributions to Upstream

| PR / Issue | Project | Status | Description |
|------------|---------|--------|-------------|
| [PR #543](https://github.com/gfx-rs/wgpu-native/pull/543) | wgpu-native | **Merged** | docs: update Go binding to go-webgpu/webgpu |
| [Issue #546 comment](https://github.com/gfx-rs/wgpu-native/issues/546) | wgpu-native | Open | webgpu.h / wgpu.h header inconsistencies |

## Breaking Changes Watch

### wgpu-native

wgpu follows a ~12-week release cadence. Major releases regularly include breaking changes. The project has **no SemVer stability guarantee** yet.

**Key risks for go-webgpu:**

- **webgpu.h header updates** — enum values, struct layouts, function signatures may change
- **wgpu.h extensions** — wgpu-native specific API beyond the standard header
- **Enum value remapping** — our `convert.go` maps between gputypes (spec) and wgpu-native (internal)

**Tracking:**
- Watch [wgpu-native releases](https://github.com/gfx-rs/wgpu-native/releases)
- Watch [wgpu CHANGELOG](https://github.com/gfx-rs/wgpu/blob/trunk/CHANGELOG.md)
- Watch [webgpu-headers](https://github.com/webgpu-native/webgpu-headers) for spec changes
- Issue [#3](https://github.com/go-webgpu/webgpu/issues/3) tracks webgpu-headers upgrade in wgpu-native

### gputypes

gputypes numbers its enums for Go (the common default is the zero value), not by webgpu.h: since
gputypes v0.5.0, PrimitiveTopology, FrontFace and CullMode differ from webgpu.h, as do the binding types,
VertexFormat and VertexStepMode. `wgpu/convert.go` converts every enum that differs.
`wgpu/convert_header_test.go` checks every converter and every direct cast against the vendored
`wgpu/testdata/upstream/github.com/webgpu-native/webgpu-headers/webgpu.h` (the commit wgpu-native pins), so a
gputypes renumbering fails `go test` instead of reaching the GPU.

## Update Checklist

### Updating wgpu-native

1. Download new release binaries from [wgpu-native releases](https://github.com/gfx-rs/wgpu-native/releases)
2. Compare `ffi/webgpu.h` and `ffi/wgpu.h` with previous version for breaking changes
3. Refresh the vendored test data in `wgpu/testdata/upstream/` to the new release (steps in each
   `PROVENANCE`): `webgpu.h` (the new webgpu-headers pin), and wgpu-native's `src/unimplemented.rs`
   and `ffi/wgpu.h`
4. Update the wire structs until `go test ./wgpu -run TestABIHeaderStructLayouts` passes
5. Update enum mappings in `wgpu/convert.go` until `go test ./wgpu -run TestABIHeader` passes. That
   run also fails on a by-value struct or float parameter the loader does not declare
   (`byValueDecls` in `wgpu/loader.go`), on a float return not called through `float32Proc`, and on
   any called function or type the headers do not declare
6. Update function signatures in binding files if API changed. `TestABICallArity` checks every
   call's argument count against its prototype, and `TestABIUnimplementedEntryPoints` fails if the
   binding calls an entry point the new release leaves `unimplemented!()`
7. Run `go test ./wgpu/...` locally (with GPU) to verify, including the local-only
   `TestPrimitiveStateReadback`, `TestViewportReadback`, `TestWireLayoutReadback`,
   `TestBufferMapStateReadback`, `TestAdapterInfoAndFeatures` and `TestInstanceBackendSelection`.
   Run the same GPU tests on Linux
   too (Vulkan; lavapipe works without a GPU), since by-value structs and floats differ there
8. Update this file with new pinned version and commit
9. Update `CHANGELOG.md`

### Updating goffi

1. Read goffi's CHANGELOG from the current version to the new one: call-interface checks, struct
   classification and calling-convention changes decide what to re-test
2. `go get github.com/go-webgpu/goffi@vX.Y.Z`
3. `go mod tidy`
4. Run tests with `GOWORK=off`, so that no local goffi checkout takes its place:
   - `go test ./...` on Windows with a GPU;
   - on Linux (WSL with gcc), `WEBGPU_REQUIRE=cc go test -race ./wgpu -run TestABI`:
     `TestABIByValueStructProbe` calls a C library through the unix loader with every by-value
     shape webgpu.h uses;
   - the local-only GPU tests on Linux (lavapipe)
5. Update this file

### Updating gputypes

1. `go get github.com/gogpu/gputypes@vX.Y.Z`
2. Check if enum values were added or renumbered — update `convert.go`
3. `go mod tidy`
4. Run tests; `go test ./wgpu -run TestABIHeader` must pass (it fails on any renumbering)
5. Update this file

---

*Last updated: 2026-10-30 (v0.5.6)*

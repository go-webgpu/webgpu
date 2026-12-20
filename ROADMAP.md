# go-webgpu Roadmap

> **Mission**: Production-grade Zero-CGO WebGPU bindings for Go

[![GitHub Project](https://img.shields.io/badge/GitHub-Project%20Board-blue?style=flat-square&logo=github)](https://github.com/go-webgpu/webgpu/projects)
[![GitHub Issues](https://img.shields.io/github/issues/go-webgpu/webgpu?style=flat-square&logo=github)](https://github.com/go-webgpu/webgpu/issues)

---

## Disclaimer

> **This roadmap represents our current plans and priorities, not commitments.**
> Features, timelines, and priorities may change based on community feedback, technical constraints, and ecosystem developments. For the most current status, see our [GitHub Issues](https://github.com/go-webgpu/webgpu/issues) and [Project Board](https://github.com/go-webgpu/webgpu/projects).

---

## Vision

Enable **GPU-accelerated graphics and compute in pure Go** — no CGO, no complexity, just Go.

### Why go-webgpu?

| Challenge | Our Solution |
|-----------|--------------|
| CGO complexity | Zero-CGO via [goffi](https://github.com/go-webgpu/goffi) FFI |
| Cross-compilation pain | Pure Go builds for all platforms |
| WebGPU fragmentation | Unified API via [gputypes](https://github.com/gogpu/gputypes) |
| Vendor lock-in | Open source, part of [gogpu ecosystem](https://github.com/gogpu) |

---

## Current Status

| Metric | Status |
|--------|--------|
| **Latest Release** | ![GitHub Release](https://img.shields.io/github/v/release/go-webgpu/webgpu?style=flat-square) |
| **Platforms** | Windows, Linux, macOS (x64, arm64) |
| **API Coverage** | ~80% WebGPU (estimate) |
| **Examples** | 15 working demos |
| **Test Coverage** | ![Codecov](https://img.shields.io/codecov/c/github/go-webgpu/webgpu?style=flat-square) |

### Technology Stack

| Component | Version | Role |
|-----------|---------|------|
| [wgpu-native](https://github.com/gfx-rs/wgpu-native) | v29.0.0.0 | WebGPU implementation (Rust) |
| [goffi](https://github.com/go-webgpu/goffi) | v0.6.10 | Zero-CGO FFI layer |
| [gputypes](https://github.com/gogpu/gputypes) | v0.5.1 | WebGPU type definitions |

---

## Roadmap Phases

We use GitHub labels to track feature progress:

| Label | Meaning |
|-------|---------|
| `phase:exploring` | Under consideration, gathering feedback |
| `phase:design` | Actively designing solution |
| `phase:development` | Implementation in progress |
| `phase:preview` | Available for testing |
| `phase:stable` | Production ready |

---

## Now: Stability & Ecosystem

**Focus**: Ensure rock-solid foundation for production use.

| Feature | Status | Issue |
|---------|--------|-------|
| gputypes integration | ✅ `stable` | — |
| wgpu-native v27 compatibility | ✅ `stable` | — |
| wgpu-native v29 migration (stable webgpu-headers) | ✅ `stable` | [#3](https://github.com/go-webgpu/webgpu/issues/3) |
| webgpu-headers upgrade | ✅ `stable` | [#3](https://github.com/go-webgpu/webgpu/issues/3) |
| All 15 examples working | ✅ `stable` | — |
| Enum conversion layer (convert.go) | ✅ `stable` | — |
| Error returns on all Create* methods | ✅ `stable` | — |
| gputypes type aliases (single-import) | ✅ `stable` | — |
| 271 ABI verification tests | ✅ `stable` | — |

---

## Next: Advanced Features

**Focus**: Complete WebGPU API coverage and extended wgpu-native capabilities.

| Feature | Status | Issue |
|---------|--------|-------|
| Full gogpu/wgpu API parity | ✅ `stable` | — |
| Buffer mapping (Map with context, async MapPending) | ✅ `stable` | — |
| Region-based copy operations (CopyTextureToBuffer) | ✅ `stable` | — |
| Queue submission index (wgpuQueueSubmitForIndex) | ✅ `stable` | — |
| wgpu-native extensions: logging (`wgpuSetLogCallback`) | `exploring` | — |
| wgpu-native extensions: backend selection (`WGPUInstanceExtras`) | `exploring` | — |
| Storage textures | `exploring` | — |
| Texture arrays | `exploring` | — |
| Occlusion queries | `exploring` | — |
| Pipeline statistics | `exploring` | — |
| Multi-draw indirect | `exploring` | — |

---

## Later: Performance & DX

**Focus**: Optimize performance and developer experience.

| Feature | Status | Issue |
|---------|--------|-------|
| Builder pattern for descriptors | `exploring` | — |
| Command buffer pooling | `exploring` | — |
| Descriptor caching | `exploring` | — |
| Memory-mapped staging | `exploring` | — |
| Error wrapping with context | `exploring` | — |

---

## Future: Extended Examples

| Example | Demonstrates | Status |
|---------|--------------|--------|
| PBR Renderer | Material system, lighting | `exploring` |
| Shadow Mapping | Depth textures, multi-pass | `exploring` |
| Post-processing | Framebuffers, effects | `exploring` |
| Particle System | Compute + render | `exploring` |
| Text Rendering | SDF fonts, atlases | `exploring` |
| Deferred Shading | G-buffer, MRT | `exploring` |

---

## v1.0 Requirements

Before we tag v1.0.0 stable:

- [ ] 100% WebGPU API coverage
- [ ] 90%+ test coverage
- [ ] Comprehensive documentation
- [ ] Performance benchmarks
- [ ] Security review
- [ ] API stability guarantee

**v1.0 Guarantees**:
- No breaking changes in v1.x.x
- Semantic versioning
- Long-term support commitment

---

## Out of Scope

Features we **do not plan** to implement:

| Feature | Reason |
|---------|--------|
| WebGL fallback | WebGPU-only library |
| DirectX 11 backend | wgpu-native uses D3D12 |
| OpenGL backend | wgpu-native uses Vulkan/Metal |
| Custom shader language | WGSL standard only |
| Browser support | Native applications only |

---

## How to Contribute

We welcome contributions! Here's how to get involved:

### 1. Find an Issue

- [`good-first-issue`](https://github.com/go-webgpu/webgpu/labels/good-first-issue) — Great for newcomers
- [`help-wanted`](https://github.com/go-webgpu/webgpu/labels/help-wanted) — Community contributions welcome
- [`priority:high`](https://github.com/go-webgpu/webgpu/labels/priority%3Ahigh) — Most impactful work

### 2. Propose Features

Open a [Feature Request](https://github.com/go-webgpu/webgpu/issues/new?template=feature_request.md) to discuss before implementing.

### 3. Submit PRs

See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

### 4. Join Discussion

- [GitHub Discussions](https://github.com/go-webgpu/webgpu/discussions) — Questions, ideas, showcase
- [Issues](https://github.com/go-webgpu/webgpu/issues) — Bug reports, feature requests

---

## Upstream Dependencies

We track these projects for updates:

| Project | What We Track | Our Issue |
|---------|---------------|-----------|
| [wgpu-native](https://github.com/gfx-rs/wgpu-native) | Releases, security fixes | [#3](https://github.com/go-webgpu/webgpu/issues/3) |
| [webgpu-headers](https://github.com/webgpu-native/webgpu-headers) | Spec changes | [#3](https://github.com/go-webgpu/webgpu/issues/3) |
| [goffi](https://github.com/go-webgpu/goffi) | Performance, platforms | — |
| [gputypes](https://github.com/gogpu/gputypes) | Type definitions | — |

---

## Release History

| Version | Date | Highlights |
|---------|------|------------|
| **v0.6.3** | 2026-12-20 | x/sys v0.47.0 → v0.51.0 (its Go 1.26 requirement is covered by the Go 1.27 floor); no API change |
| **v0.6.2** | 2026-12-16 | goffi v0.6.10: arm64 small-struct alignment, pooled by-reference copies, System V amd64 inline stack words |
| **v0.6.1** | 2026-12-14 | Go 1.27 floor (`go 1.27.0`, the single README requirements line, CI floor and parity checks), goffi v0.6.9 |
| **v0.6.0** | 2026-12-11 | Display handles (X11/Wayland, GLES), pipeline-overridable constants, `DepthSlice` for 3D-texture attachments, input validation before native calls, and a breaking error-surface rework: device-lost identity (`LostInfo`/`SetLostCallback`), device-scoped `PushErrorScope`/`PopErrorScope` with the four-case contract, `ErrorFilter` renumbered, `PopErrorScopeAsync` removed |
| **v0.5.6** | 2026-12-10 | wgpu-native v29 ABI fixes (by-value structs, wire layouts, pinned Go memory, enum converters, map state, InstanceExtras), goffi v0.6.8, surface texture on error statuses and `Present` reporting |
| **v0.5.5** | 2026-08-02 | goffi v0.6.3 (ARM64 HFA checkptr fix) |
| v0.5.4 | 2026-07-24 | macOS `RequestAdapter` hang fix, Android native-window surface, `Queue.GetTimestampPeriod`, goffi v0.6.2 |
| v0.5.3 | 2026-07-12 | goffi v0.6.0 (errno and callback fixes), gputypes v0.5.1, x/sys v0.47.0, lint cleanup |
| v0.5.2 | 2026-05-27 | setup tool hardening (13 security, correctness and UX fixes) |
| v0.5.1 | 2026-05-27 | auto-setup tool: `cmd/setup`, `setup`, `internal/nativelib` |
| **v0.5.0** | 2026-05-27 | wgpu-native v29, error returns, method renames, gputypes aliases, 271 ABI tests, Buffer.Map/MapAsync/MappedRange, Queue.Submit index, CopyTextureToBuffer regions, gogpu/wgpu API parity |
| **v0.4.3** | 2026-03-29 | goffi v0.5.0 (Windows ARM64/Snapdragon X, FreeBSD amd64) |
| v0.4.2 | 2026-03-04 | goffi v0.4.2 (purego nofakecgo fix) |
| v0.4.1 | 2026-03-02 | goffi v0.4.1 (ABI compliance hotfix) |
| v0.4.0 | 2026-02-27 | Null handle guards, 85 null guard tests, WGPU_NATIVE_PATH env var |
| v0.3.2 | 2026-02-27 | goffi v0.4.0 (crosscall2 integration) |
| v0.3.1 | 2026-02-18 | goffi v0.3.9 (ARM64 callback fix) |
| v0.3.0 | 2026-02-09 | Error scopes, typed errors, resource leak detection, fuzz testing, API stability policy |
| **v0.2.0** | 2026-01-29 | gputypes integration, wgpu-native v27, all examples fixed |
| v0.1.4 | 2026-01-03 | goffi v0.3.7 (ARM64 Darwin) |
| v0.1.3 | 2025-12-29 | goffi v0.3.6 (ARM64 HFA fix) |
| v0.1.2 | 2025-12-27 | goffi v0.3.5 |
| v0.1.1 | 2024-12-24 | goffi hotfix, PR workflow |
| v0.1.0 | 2024-11-28 | Initial release, 11 examples, 5 platforms |

See [CHANGELOG.md](CHANGELOG.md) for detailed release notes.

---

## Related Projects

| Project | Description |
|---------|-------------|
| [gogpu](https://github.com/gogpu) | Pure Go WebGPU ecosystem |
| [gputypes](https://github.com/gogpu/gputypes) | Shared WebGPU type definitions |
| [goffi](https://github.com/go-webgpu/goffi) | Zero-CGO FFI for Go |

---

<p align="center">
  <sub>This roadmap is inspired by <a href="https://github.com/github/roadmap">GitHub's public roadmap</a> practices.</sub>
</p>

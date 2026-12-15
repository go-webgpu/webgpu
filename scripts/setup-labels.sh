#!/bin/bash
# Setup GitHub labels for go-webgpu/webgpu
# Run: bash scripts/setup-labels.sh
#
# Core labels follow the machine-wide standard (labels.md, labels.tsv in new-repo-go);
# area: and os: are this repo's own labels.

set -e

echo "Syncing labels for go-webgpu/webgpu..."

# Priority
gh label create "priority: critical" --color "b60205" --description "Release blocker, crash or data loss" --force
gh label create "priority: high" --color "d93f0b" --description "Important for the next release" --force
gh label create "priority: medium" --color "fbca04" --description "Normal priority" --force
gh label create "priority: low" --color "fef2c0" --description "Backlog, nice to have" --force

# Type
gh label create "type: bug" --color "d73a4a" --description "Something isn't working" --force
gh label create "type: feature" --color "a2eeef" --description "New capability" --force
gh label create "type: enhancement" --color "1d76db" --description "Improve an existing feature" --force
gh label create "type: docs" --color "0e8a16" --description "Documentation only" --force
gh label create "type: refactor" --color "5319e7" --description "Code cleanup, no behavior change" --force
gh label create "type: performance" --color "ff7619" --description "Speed or memory improvement" --force
gh label create "type: security" --color "b60205" --description "Security issue (details only in a private advisory)" --force
gh label create "type: test" --color "c2e0c6" --description "Test coverage" --force
gh label create "type: dependencies" --color "0366d6" --description "Dependency update (Dependabot)" --force

# Impact
gh label create "impact: breaking" --color "e11d21" --description "Breaks importers or users: needs a major (or minor under v1)" --force

# Status
gh label create "status: triage" --color "d4c5f9" --description "Needs initial review" --force
gh label create "status: confirmed" --color "0052cc" --description "Verified, ready for work" --force
gh label create "status: in-progress" --color "fbca04" --description "Being worked on" --force
gh label create "status: blocked" --color "e11d21" --description "Waiting on an external dependency" --force
gh label create "status: needs-info" --color "e2a1c2" --description "Waiting for the reporter" --force
gh label create "status: review" --color "6f42c1" --description "In code review" --force

# Resolution
gh label create "~duplicate" --color "cfd3d7" --description "Duplicate of another issue" --force
gh label create "~wontfix" --color "ffffff" --description "Will not be done" --force
gh label create "~invalid" --color "e4e669" --description "Not reproducible or not valid" --force
gh label create "~stale" --color "ededed" --description "Closed: no reply from the reporter" --force

# Effort (relative size, never time)
gh label create "effort: s" --color "c2e0c6" --description "Small: local change, one area" --force
gh label create "effort: m" --color "c5def5" --description "Medium: several areas or a public API addition" --force
gh label create "effort: l" --color "f9d0c4" --description "Large: cross-cutting or breaking; usually split" --force

# Contributor
gh label create "good first issue" --color "7057ff" --description "Good for newcomers" --force
gh label create "help wanted" --color "008672" --description "Extra attention is wanted" --force
gh label create "mentor available" --color "0e8a16" --description "A maintainer will guide the work" --force

# Area (repo-specific)
gh label create "area: wgpu" --color "0052cc" --description "wgpu/ package (core bindings)" --force
gh label create "area: examples" --color "0052cc" --description "examples/ directory" --force
gh label create "area: ffi" --color "0052cc" --description "goffi integration, FFI issues" --force
gh label create "area: types" --color "0052cc" --description "Type definitions, gputypes" --force
gh label create "area: build" --color "0052cc" --description "Build, CI/CD, releases" --force

# Platform (repo-specific)
gh label create "os: windows" --color "006b75" --description "Windows-specific" --force
gh label create "os: linux" --color "006b75" --description "Linux-specific" --force
gh label create "os: macos" --color "006b75" --description "macOS-specific" --force

echo "Done! Synced 38 labels."

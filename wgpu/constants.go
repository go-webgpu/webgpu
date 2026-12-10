package wgpu

// Pipeline-overridable constants: each programmable stage (compute, vertex,
// fragment) may carry WGPUConstantEntry values that override the shader's WGSL
// `override` declarations. WGPUComputeState, WGPUVertexState and WGPUFragmentState
// read them as constantCount/constants pairs.
//
// The value range is checked here, before any native call: webgpu.h declares
// the key a NonNullInputString and a non-finite value a NonFiniteFloatValueError,
// which wgpu-native would otherwise report only as an async validation error
// after a pipeline handle already existed.

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"structs"
)

// constantEntryWire is the FFI-compatible C-layout struct for WGPUConstantEntry
// (webgpu.h): nextInChain(8) + key(16) + value(8) = 32 bytes.
type constantEntryWire struct {
	_           structs.HostLayout
	nextInChain uintptr    // *ChainedStruct
	key         StringView // WGPUStringView, a NonNullInputString
	value       float64    // double
}

// stageConstants builds the WGPUConstantEntry array for a programmable stage.
//
// Keys are sorted, so the wire order is deterministic whatever the map's
// iteration order is. The returned count and pointer go straight into a
// ConstantCount/Constants wire pair; a nil or empty map gives 0, 0 and every
// override keeps its WGSL default. The entry array and every key are pinned
// through pins until the call returns.
//
// The error names the offending key and is a *WGPUError; the caller tags it
// with its operation via constantsError.
func stageConstants(pins *ffiPins, m map[string]float64) (count uintptr, ptr uintptr, err error) {
	if len(m) == 0 {
		return 0, 0, nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	entries := make([]constantEntryWire, len(keys))
	for i, k := range keys {
		v := m[k]
		switch {
		case k == "":
			return 0, 0, &WGPUError{Message: "constant key is empty"}
		case math.IsNaN(v):
			return 0, 0, &WGPUError{Message: fmt.Sprintf("constant %q: value is NaN", k)}
		case math.IsInf(v, 1):
			return 0, 0, &WGPUError{Message: fmt.Sprintf("constant %q: value is +Inf", k)}
		case math.IsInf(v, -1):
			return 0, 0, &WGPUError{Message: fmt.Sprintf("constant %q: value is -Inf", k)}
		}
		entries[i] = constantEntryWire{
			key:   pins.stringView(k),
			value: v,
		}
	}
	return uintptr(len(entries)), pinSlice(pins, entries), nil
}

// constantsError tags err (a *WGPUError from stageConstants) with the public
// operation that rejected the constants.
func constantsError(op string, err error) error {
	var wgpuErr *WGPUError
	if errors.As(err, &wgpuErr) {
		wgpuErr.Op = op
	}
	return err
}

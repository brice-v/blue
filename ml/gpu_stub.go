//go:build !cgo

package ml

import (
	"fmt"

	"blue/borncgo/tensor"
)

// newGPUEngine is the pure-Go fallback: builds without cgo have no WebGPU
// backend, so device="gpu" reports a clear error.
func newGPUEngine() (tensor.Backend, error) {
	return nil, fmt.Errorf("gpu backend not built (needs cgo)")
}

// gpuIsAvailable is false in non-cgo builds.
func gpuIsAvailable() bool {
	return false
}

// GPUInfo has no adapter to describe in non-cgo builds.
func GPUInfo() (map[string]string, bool) {
	return nil, false
}

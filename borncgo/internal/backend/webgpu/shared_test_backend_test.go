//go:build !js

package webgpu

import (
	"sync"
	"testing"
)

// sharedBackend is one process-wide backend for the op-level GPU tests.
// Do NOT go back to a backend per test: a full webgpu.New() per test is a
// new Vulkan instance + adapter + logical device, and ~85+ create/destroy
// cycles in one process trip a persistent wgpu-native/driver failure after
// which every device request fails. Tests that assert per-backend internals
// (pools, caches, encoder batches, stats, release semantics) keep their own
// backend; the op tests run sequentially and share this one.
var (
	sharedBackendOnce sync.Once
	sharedBackend     *Backend
	sharedBackendErr  error
)

// sharedTestBackend returns the process-wide backend for op tests. The
// computeAvailable gate in TestMain already skipped GPU tests when no
// device could be created, so a creation failure here is a hard error.
func sharedTestBackend(t *testing.T) *Backend {
	t.Helper()
	sharedBackendOnce.Do(func() {
		sharedBackend, sharedBackendErr = New()
	})
	if sharedBackendErr != nil {
		t.Fatalf("shared test backend unavailable: %v", sharedBackendErr)
	}
	return sharedBackend
}

func releaseSharedBackend() {
	if sharedBackend != nil {
		sharedBackend.Release()
		sharedBackend = nil
	}
}

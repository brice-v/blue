package nn

import (
	"math/rand"
	"sync"
	"sync/atomic"

	"blue/borncgo/internal/tensor"
)

var (
	globalRNG   atomic.Pointer[rand.Rand]
	globalRNGMu sync.Mutex
)

// SetSeed sets the global random seed for ALL random operations:
// weight initialization (Xavier, Embedding) AND tensor creation (Randn, Rand).
//
// Call this before creating models to ensure reproducible initialization.
// Without calling SetSeed, initialization uses Go's auto-seeded global rand
// (non-deterministic across runs).
//
// Thread-safe: can be called concurrently with model creation.
//
// Example:
//
//	nn.SetSeed(42)
//	model1 := NewLinear(784, 128, backend)
//
//	nn.SetSeed(42)
//	model2 := NewLinear(784, 128, backend) // identical weights to model1
func SetSeed(seed int64) {
	globalRNGMu.Lock()
	defer globalRNGMu.Unlock()
	globalRNG.Store(rand.New(rand.NewSource(seed))) //nolint:gosec // deterministic for reproducibility
	tensor.SetSeed(seed)
}

// ResetSeed clears the seeded RNG, reverting to Go's auto-seeded global rand.
func ResetSeed() {
	globalRNGMu.Lock()
	defer globalRNGMu.Unlock()
	globalRNG.Store(nil)
	tensor.ResetSeed()
}

func fillRandFloat64(count int, fn func(i int, v float64)) {
	if globalRNG.Load() != nil {
		globalRNGMu.Lock()
		defer globalRNGMu.Unlock()
		if r := globalRNG.Load(); r != nil {
			for i := range count {
				fn(i, r.Float64())
			}
			return
		}
	}
	for i := range count {
		fn(i, rand.Float64()) //nolint:gosec // ML uses math/rand intentionally
	}
}

func fillRandNormFloat64(count int, fn func(i int, v float64)) {
	if globalRNG.Load() != nil {
		globalRNGMu.Lock()
		defer globalRNGMu.Unlock()
		if r := globalRNG.Load(); r != nil {
			for i := range count {
				fn(i, r.NormFloat64())
			}
			return
		}
	}
	for i := range count {
		fn(i, rand.NormFloat64()) //nolint:gosec // ML uses math/rand intentionally
	}
}

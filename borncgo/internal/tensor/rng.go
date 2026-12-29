package tensor

import (
	"math/rand"
	"sync"
	"sync/atomic"
)

var (
	globalRNG   atomic.Pointer[rand.Rand]
	globalRNGMu sync.Mutex
)

// SetSeed sets the global random seed for tensor random operations (Randn, Rand).
//
// Call this before creating random tensors to ensure reproducible results.
// Thread-safe.
func SetSeed(seed int64) {
	globalRNGMu.Lock()
	defer globalRNGMu.Unlock()
	globalRNG.Store(rand.New(rand.NewSource(seed))) //nolint:gosec // deterministic for reproducibility
}

// ResetSeed clears the seeded RNG, reverting to Go's auto-seeded global rand.
func ResetSeed() {
	globalRNGMu.Lock()
	defer globalRNGMu.Unlock()
	globalRNG.Store(nil)
}

// RandFloat64 returns a random float64 from the seeded or global source.
func RandFloat64() float64 {
	if globalRNG.Load() == nil {
		return rand.Float64() //nolint:gosec // ML uses math/rand intentionally
	}
	globalRNGMu.Lock()
	defer globalRNGMu.Unlock()
	if r := globalRNG.Load(); r != nil {
		return r.Float64()
	}
	return rand.Float64() //nolint:gosec // ML uses math/rand intentionally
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

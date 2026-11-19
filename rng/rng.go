// Package rng provides a fast cryptographically secure random number
// generator for use inside oblivious algorithms.
//
// Reading crypto/rand for every value is a system call or a locked
// global generator per draw, which dominated the old implementation's
// profile. Rand instead draws a seed from crypto/rand once and expands
// it with ChaCha8 (math/rand/v2), which is cryptographically strong.
//
// A Rand is not safe for concurrent use: give each goroutine its own.
package rng

import (
	crand "crypto/rand"
	"math/bits"
	"math/rand/v2"

	"github.com/adely-rya/oram/ct"
)

// Rand is a ChaCha8 stream generator.
type Rand struct {
	stream *rand.ChaCha8
}

// New returns a generator seeded from the operating system.
// crypto/rand.Read never fails (since Go 1.24 it aborts the program
// instead), so there is no error to return.
func New() *Rand {
	var seed [32]byte
	crand.Read(seed[:])
	return NewSeeded(seed)
}

// NewSeeded returns a generator with a fixed seed, for reproducible tests
// and benchmarks. Never use a fixed seed in production.
func NewSeeded(seed [32]byte) *Rand {
	return &Rand{stream: rand.NewChaCha8(seed)}
}

// Uint64 returns a uniformly random 64-bit value.
func (r *Rand) Uint64() uint64 {
	return r.stream.Uint64()
}

// Uint64N returns a random value in [0, n). n must be public and nonzero.
//
// It takes the high 64 bits of a 128-bit product instead of rejecting
// out-of-range draws, so it always does the same work. The price is a bias
// of at most n/2^64 per value, which is negligible for ORAM-sized n. For
// n a power of two it is exactly uniform.
func (r *Rand) Uint64N(n uint64) uint64 {
	if n == 0 {
		panic("rng: Uint64N(0)")
	}
	hi, _ := bits.Mul64(r.stream.Uint64(), n)
	return hi
}

// Bit returns a uniformly random ct.Bit.
func (r *Rand) Bit() ct.Bit {
	return ct.Bit(r.stream.Uint64() >> 63)
}

// Fork returns a new generator seeded from this one, to hand to another
// goroutine (a Rand itself must not be shared). Forking from a seeded
// generator in a fixed order gives reproducible children.
func (r *Rand) Fork() *Rand {
	var seed [32]byte
	r.stream.Read(seed[:])
	return NewSeeded(seed)
}

// Read fills p with random bytes.
func (r *Rand) Read(p []byte) {
	r.stream.Read(p)
}

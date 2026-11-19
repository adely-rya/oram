package rng

import (
	crand "crypto/rand"
	"encoding/binary"
	"math"
	"testing"
)

func seed(b byte) [32]byte {
	var s [32]byte
	for i := range s {
		s[i] = b + byte(i)
	}
	return s
}

// Tests and benchmarks need reproducible streams; the same seed must give
// the same sequence and different seeds different sequences.
func TestSeededIsDeterministic(t *testing.T) {
	a, b, c := NewSeeded(seed(1)), NewSeeded(seed(1)), NewSeeded(seed(2))
	same, diff := true, true
	for i := 0; i < 1000; i++ {
		x, y, z := a.Uint64(), b.Uint64(), c.Uint64()
		same = same && x == y
		diff = diff && x != z
	}
	if !same {
		t.Fatal("same seed produced different streams")
	}
	if !diff {
		t.Fatal("different seeds produced a colliding value within 1000 draws")
	}
}

// New must seed from the OS, so two generators must not agree.
func TestNewIsSeededFromOS(t *testing.T) {
	a, b := New(), New()
	for i := 0; i < 4; i++ {
		if a.Uint64() == b.Uint64() {
			t.Fatal("two New() generators produced the same value")
		}
	}
}

func TestUint64NRange(t *testing.T) {
	r := NewSeeded(seed(3))
	for _, n := range []uint64{1, 2, 3, 7, 1000, 1 << 32, 1<<63 + 1, math.MaxUint64} {
		for i := 0; i < 10_000; i++ {
			if v := r.Uint64N(n); v >= n {
				t.Fatalf("Uint64N(%d) = %d, out of range", n, v)
			}
		}
	}
}

// n = 0 has no valid output; it is a programming error.
func TestUint64NZeroPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Uint64N(0) did not panic")
		}
	}()
	NewSeeded(seed(4)).Uint64N(0)
}

// A loose chi-square check that Uint64N is not visibly biased for a small
// n that is not a power of two. With 9 degrees of freedom, 30 is far in
// the tail (p < 0.001), so a correct generator essentially never fails.
func TestUint64NUniform(t *testing.T) {
	r := NewSeeded(seed(5))
	const n, draws = 10, 200_000
	var counts [n]float64
	for i := 0; i < draws; i++ {
		counts[r.Uint64N(n)]++
	}
	expected := float64(draws) / n
	chi2 := 0.0
	for _, c := range counts {
		chi2 += (c - expected) * (c - expected) / expected
	}
	if chi2 > 30 {
		t.Fatalf("chi-square = %.1f for counts %v, looks biased", chi2, counts)
	}
}

func TestBit(t *testing.T) {
	r := NewSeeded(seed(6))
	ones := 0
	const draws = 100_000
	for i := 0; i < draws; i++ {
		b := r.Bit()
		if b != 0 && b != 1 {
			t.Fatalf("Bit() = %d, want 0 or 1", b)
		}
		ones += int(b)
	}
	// 6 standard deviations of a fair coin.
	if d := math.Abs(float64(ones) - draws/2); d > 6*math.Sqrt(draws/4) {
		t.Fatalf("Bit() returned %d ones in %d draws, looks biased", ones, draws)
	}
}

// Children must differ from the parent and from each other, and forking
// a seeded generator must be reproducible.
func TestFork(t *testing.T) {
	p := NewSeeded(seed(8))
	a, b := p.Fork(), p.Fork()
	pa := NewSeeded(seed(8))
	a2, b2 := pa.Fork(), pa.Fork()
	for i := 0; i < 100; i++ {
		x, y, z := a.Uint64(), b.Uint64(), p.Uint64()
		if x == y || x == z || y == z {
			t.Fatal("forked generators collided with each other or the parent")
		}
		if x != a2.Uint64() || y != b2.Uint64() {
			t.Fatal("forking the same seed in the same order gave different children")
		}
	}
}

func TestReadFillsBuffer(t *testing.T) {
	r := NewSeeded(seed(7))
	buf := make([]byte, 1000)
	r.Read(buf)
	zeros := 0
	for _, b := range buf {
		if b == 0 {
			zeros++
		}
	}
	if zeros > 20 { // expected about 4
		t.Fatalf("Read left %d zero bytes out of 1000", zeros)
	}
}

// Drawing randomness sits inside every ORAM access and every shuffle
// level, so it must not allocate.
func TestNoAllocations(t *testing.T) {
	r := New()
	buf := make([]byte, 64)
	var sink uint64
	allocs := testing.AllocsPerRun(1000, func() {
		sink += r.Uint64() + r.Uint64N(12345) + uint64(r.Bit())
		r.Read(buf)
	})
	if allocs != 0 {
		t.Fatalf("allocations per run = %v, want 0", allocs)
	}
	_ = sink
}

// The reason this package exists: reading crypto/rand for every draw is a
// system call or a locked global generator per value.
func BenchmarkRngUint64(b *testing.B) {
	r := New()
	var sink uint64
	for i := 0; i < b.N; i++ {
		sink += r.Uint64()
	}
	_ = sink
}

func BenchmarkCryptoRandUint64(b *testing.B) {
	var buf [8]byte
	var sink uint64
	for i := 0; i < b.N; i++ {
		crand.Read(buf[:])
		sink += binary.LittleEndian.Uint64(buf[:])
	}
	_ = sink
}

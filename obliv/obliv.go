// Package obliv provides oblivious algorithms: their sequence of memory
// accesses depends only on public sizes, never on the data.
//
// Each algorithm works on any element type through the functions it needs,
// supplied by the caller: Sort takes a Less and a CondSwap, Compact and
// Shuffle only a CondSwap. Every algorithm runs serially by default and in
// parallel when given the Threads option:
//
//	obliv.Sort(xs, less, swap)                   // serial
//	obliv.Sort(xs, less, swap, obliv.Threads(8)) // parallel
//
// The parallel versions run exactly the same network of (conditional)
// swaps as the serial ones; they only run independent parts of it on
// different goroutines. Sort and Compact therefore produce exactly the
// serial result, and every algorithm touches the same set of position
// pairs as its serial version. What goroutines may change is the order in
// which those pairs are touched, which is decided by the scheduler, not by
// the data.
//
// Faster forms specialized to flat word arrays may be added later; the
// generic form then serves as their reference implementation in tests.
package obliv

import (
	"sync"

	"github.com/adely-rya/oram/ct"
)

// Less reports whether *a orders strictly before *b (1) or not (0). It is
// what Sort compares with.
//
// Like CondSwap, it must be constant-time: its running time and memory
// accesses must not depend on the element values. With the Threads option
// it is called concurrently on disjoint elements, so it must not share
// mutable state.
type Less[T any] func(a, b *T) ct.Bit

// CondSwap swaps *a and *b in place if c == 1 and leaves them unchanged if
// c == 0, in time and with memory accesses independent of c and of the
// values. Every algorithm here moves elements only through it.
type CondSwap[T any] func(c ct.Bit, a, b *T)

// LessUint64 is Less for uint64 elements.
func LessUint64(a, b *uint64) ct.Bit { return ct.Less(*a, *b) }

// SwapUint64 is CondSwap for uint64 elements.
func SwapUint64(c ct.Bit, a, b *uint64) {
	t := (*a ^ *b) & c.Mask()
	*a ^= t
	*b ^= t
}

// Rand is the randomness Shuffle needs.
type Rand interface {
	// Uint64N returns a random value in [0, n) in time independent of
	// the value drawn.
	Uint64N(n uint64) uint64
	// Bit returns a random ct.Bit.
	Bit() ct.Bit
}

// ForkRand is randomness that can also hand an independent generator to
// another goroutine. *rng.Rand satisfies ForkRand[*rng.Rand].
type ForkRand[R any] interface {
	Rand
	// Fork returns a new generator seeded from this one. Forking in a
	// fixed order keeps a seeded run reproducible even though the
	// children then run concurrently.
	Fork() R
}

// DefaultMinSpan follows SONIC's default for elements of at most 128 bytes
// (sortshuffle/par/bitonic.hpp, bitonic_options_default). SONIC lowers or
// raises it for other element sizes; tune it with a benchmark.
const DefaultMinSpan = 2048

// Option configures one call of an algorithm.
//
// It takes and returns the configuration by value: passing a pointer to an
// unknown function would make the configuration escape to the heap, and
// the serial algorithms promise not to allocate.
type Option func(config) config

type config struct {
	threads int
	minSpan int
}

// Threads spreads the work over n goroutines. n <= 1 runs serially (the
// default).
func Threads(n int) Option {
	return func(c config) config {
		c.threads = n
		return c
	}
}

// MinSpan sets the smallest range worth splitting across goroutines;
// smaller ranges run serially, since starting a goroutine costs more than
// the work. n <= 0 means DefaultMinSpan. It has no effect without Threads.
func MinSpan(n int) Option {
	return func(c config) config {
		c.minSpan = n
		return c
	}
}

func newConfig(opts []Option) config {
	c := config{threads: 1, minSpan: DefaultMinSpan}
	for _, opt := range opts {
		c = opt(c)
	}
	if c.minSpan <= 0 {
		c.minSpan = DefaultMinSpan
	}
	return c
}

func (c config) parallel() bool { return c.threads > 1 }

// splitThreads divides a thread budget between two independent subtasks,
// as SONIC's split_threads does.
//
// Callers have at least 2 threads, so both halves get at least 1.
func splitThreads(threads int) (left, right int) {
	return threads / 2, threads - threads/2
}

// both runs f on the current goroutine and g on a new one, and returns
// when both are done.
func both(f, g func()) {
	var wg sync.WaitGroup
	wg.Go(g)
	f()
	wg.Wait()
}

// forRange calls body(i) for every i in [lo, hi). When the range is long
// enough it is cut into one contiguous chunk per thread. The iterations
// must be independent of each other.
func forRange(lo, hi, threads, minSpan int, body func(i int)) {
	n := hi - lo
	if threads <= 1 || n < minSpan {
		for i := lo; i < hi; i++ {
			body(i)
		}
		return
	}
	chunk := (n + threads - 1) / threads
	var wg sync.WaitGroup
	for start := lo; start < hi; start += chunk {
		end := min(start+chunk, hi)
		wg.Go(func() {
			for i := start; i < end; i++ {
				body(i)
			}
		})
	}
	wg.Wait()
}

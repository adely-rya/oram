package obliv

import (
	"math/bits"

	"github.com/adely-rya/oram/ct"
)

// Sort sorts xs in ascending order of ops.Less with a bitonic sorting
// network that works for any length.
//
// The positions it compares depend only on len(xs). It performs
// O(n log² n) comparisons. Run serially it allocates nothing. It is not
// stable: to order equal keys, include a tie-breaker in ops.Less.
//
// With Threads, independent halves run concurrently (see the package
// documentation); the result is identical to the serial one.
func Sort[T any](xs []T, ops Ops[T], opts ...Option) {
	c := newConfig(opts)
	if !c.parallel() {
		sortRange(xs, 0, len(xs), true, &ops)
		return
	}
	// A separate copy, so that only the parallel path pays for ops
	// escaping to the heap (goroutines capture it).
	pops := ops
	sortPar(xs, 0, len(xs), true, &pops, c.threads, c.minSpan)
}

// sortRange sorts xs[lo:lo+n] ascending if asc, descending otherwise.
// Sorting the two halves in opposite directions makes the whole range
// bitonic (it falls then rises), which merge then sorts.
func sortRange[T any](xs []T, lo, n int, asc bool, ops *Ops[T]) {
	if n <= 1 {
		return
	}
	m := n / 2
	sortRange(xs, lo, m, !asc, ops)
	sortRange(xs, lo+m, n-m, asc, ops)
	merge(xs, lo, n, asc, ops)
}

// merge sorts the bitonic range xs[lo:lo+n].
// It compares each element with the one m positions later, where m is
// the largest power of two strictly below n. Afterwards every element of
// the first m positions orders before every element of the rest, so the
// two parts can be merged independently. Using a power of two (rather
// than n/2) is what makes this work for lengths that are not powers of
// two.
func merge[T any](xs []T, lo, n int, asc bool, ops *Ops[T]) {
	if n <= 1 {
		return
	}
	m := 1 << (bits.Len(uint(n-1)) - 1)
	for i := lo; i < lo+n-m; i++ {
		compareSwap(xs, i, i+m, asc, ops)
	}
	merge(xs, lo, m, asc, ops)
	merge(xs, lo+m, n-m, asc, ops)
}

// compareSwap puts xs[i] and xs[j] (i < j) in the order asc asks for.
// The branch on asc is fine: the direction is fixed by the shape of the
// network, not by the data.
func compareSwap[T any](xs []T, i, j int, asc bool, ops *Ops[T]) {
	a, b := &xs[i], &xs[j]
	var c ct.Bit
	if asc {
		c = ops.Less(b, a) // out of order if b < a
	} else {
		c = ops.Less(a, b) // out of order if a < b
	}
	ops.CondSwap(c, a, b)
}

// sortPar is sortRange with the two halves run concurrently, as in
// SONIC's sortshuffle/par/bitonic.hpp.
func sortPar[T any](xs []T, lo, n int, asc bool, ops *Ops[T], threads, minSpan int) {
	if threads <= 1 || n < minSpan {
		sortRange(xs, lo, n, asc, ops)
		return
	}
	m := n / 2
	lt, rt := splitThreads(threads)
	both(
		func() { sortPar(xs, lo, m, !asc, ops, lt, minSpan) },
		func() { sortPar(xs, lo+m, n-m, asc, ops, rt, minSpan) },
	)
	mergePar(xs, lo, n, asc, ops, threads, minSpan)
}

// mergePar is merge with the two halves run concurrently. Unlike SONIC,
// the compare loop at the top of a long merge is also split across
// threads, since its pairs (i, i+m) are disjoint.
func mergePar[T any](xs []T, lo, n int, asc bool, ops *Ops[T], threads, minSpan int) {
	if threads <= 1 || n < minSpan {
		merge(xs, lo, n, asc, ops)
		return
	}
	m := 1 << (bits.Len(uint(n-1)) - 1)
	forRange(lo, lo+n-m, threads, minSpan, func(i int) {
		compareSwap(xs, i, i+m, asc, ops)
	})
	lt, rt := splitThreads(threads)
	both(
		func() { mergePar(xs, lo, m, asc, ops, lt, minSpan) },
		func() { mergePar(xs, lo+m, n-m, asc, ops, rt, minSpan) },
	)
}

package obliv

import (
	"math/bits"

	"github.com/adely-rya/oram/ct"
)

// Sort sorts xs in ascending order of less with a bitonic sorting
// network that works for any length.
//
// The positions it compares depend only on len(xs). It performs
// O(n log² n) comparisons. Run serially it allocates nothing. It is not
// stable: to order equal keys, include a tie-breaker in less.
//
// With Threads, independent halves run concurrently (see the package
// documentation); the result is identical to the serial one.
func Sort[T any](xs []T, less Less[T], swap CondSwap[T], opts ...Option) {
	c := newConfig(opts)
	if !c.parallel() {
		sortRange(xs, 0, len(xs), true, less, swap)
		return
	}
	sortPar(xs, 0, len(xs), true, less, swap, c.threads, c.minSpan)
}

// sortRange sorts xs[lo:lo+n] ascending if asc, descending otherwise.
// Sorting the two halves in opposite directions makes the whole range
// bitonic (it falls then rises), which merge then sorts.
func sortRange[T any](xs []T, lo, n int, asc bool, less Less[T], swap CondSwap[T]) {
	if n <= 1 {
		return
	}
	half := n / 2
	sortRange(xs, lo, half, !asc, less, swap)
	sortRange(xs, lo+half, n-half, asc, less, swap)
	merge(xs, lo, n, asc, less, swap)
}

// merge sorts the bitonic range xs[lo:lo+n].
//
// It compares each element with the one stride positions later, where
// stride is the largest power of two strictly below n. Afterwards every
// element of the first stride positions orders before every element of
// the rest, so the two parts can be merged independently. Using a power of
// two (rather than n/2) is what makes this work for lengths that are not
// powers of two.
func merge[T any](xs []T, lo, n int, asc bool, less Less[T], swap CondSwap[T]) {
	if n <= 1 {
		return
	}
	stride := powerOfTwoBelow(n)
	for i := lo; i < lo+n-stride; i++ {
		compareSwap(xs, i, i+stride, asc, less, swap)
	}
	merge(xs, lo, stride, asc, less, swap)
	merge(xs, lo+stride, n-stride, asc, less, swap)
}

// powerOfTwoBelow returns the largest power of two strictly less than n
// (n >= 2): 4 for n = 5, but 2 for n = 4.
func powerOfTwoBelow(n int) int {
	return 1 << (bits.Len(uint(n-1)) - 1)
}

// compareSwap puts xs[i] and xs[j] (i < j) in the order asc asks for.
// The branch on asc is fine: the direction is fixed by the shape of the
// network, not by the data.
func compareSwap[T any](xs []T, i, j int, asc bool, less Less[T], swap CondSwap[T]) {
	a, b := &xs[i], &xs[j]
	var outOfOrder ct.Bit
	if asc {
		outOfOrder = less(b, a)
	} else {
		outOfOrder = less(a, b)
	}
	swap(outOfOrder, a, b)
}

// sortPar is sortRange with the two halves run concurrently, as in
// SONIC's sortshuffle/par/bitonic.hpp.
func sortPar[T any](xs []T, lo, n int, asc bool, less Less[T], swap CondSwap[T], threads, minSpan int) {
	if threads <= 1 || n < minSpan {
		sortRange(xs, lo, n, asc, less, swap)
		return
	}
	half := n / 2
	leftThreads, rightThreads := splitThreads(threads)
	both(
		func() { sortPar(xs, lo, half, !asc, less, swap, leftThreads, minSpan) },
		func() { sortPar(xs, lo+half, n-half, asc, less, swap, rightThreads, minSpan) },
	)
	mergePar(xs, lo, n, asc, less, swap, threads, minSpan)
}

// mergePar is merge with the two halves run concurrently. Unlike SONIC,
// the compare loop at the top of a long merge is also split across
// threads, since its pairs (i, i+stride) are disjoint.
func mergePar[T any](xs []T, lo, n int, asc bool, less Less[T], swap CondSwap[T], threads, minSpan int) {
	if threads <= 1 || n < minSpan {
		merge(xs, lo, n, asc, less, swap)
		return
	}
	stride := powerOfTwoBelow(n)
	forRange(lo, lo+n-stride, threads, minSpan, func(i int) {
		compareSwap(xs, i, i+stride, asc, less, swap)
	})
	leftThreads, rightThreads := splitThreads(threads)
	both(
		func() { mergePar(xs, lo, stride, asc, less, swap, leftThreads, minSpan) },
		func() { mergePar(xs, lo+stride, n-stride, asc, less, swap, rightThreads, minSpan) },
	)
}

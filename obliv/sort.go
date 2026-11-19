// Package obliv provides oblivious algorithms: their sequence of memory
// accesses depends only on public sizes, never on the data.
//
// Each algorithm comes in a generic form that works on any element type
// through caller-supplied operations (Ops). Faster forms specialized to
// flat word arrays may be added later; the generic form then serves as
// their reference implementation in tests.
package obliv

import (
	"math/bits"

	"github.com/adely-rya/oram/ct"
)

// Ops are the operations the algorithms need on an element.
// Both must be constant-time: their running time and memory accesses
// must not depend on the element values or on the condition.
type Ops[T any] struct {
	// Less returns 1 if *a orders strictly before *b.
	Less func(a, b *T) ct.Bit
	// CondSwap swaps *a and *b in place if c == 1.
	CondSwap func(c ct.Bit, a, b *T)
}

// Sort sorts xs in ascending order of ops.Less with a bitonic sorting
// network that works for any length.
//
// The positions it compares depend only on len(xs). It performs
// O(n log² n) comparisons and allocates nothing. It is not stable: to
// order equal keys, include a tie-breaker in ops.Less.
func Sort[T any](xs []T, ops Ops[T]) {
	sortRange(xs, 0, len(xs), true, &ops)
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

package obliv

import (
	"math/bits"

	"github.com/adely-rya/oram/ct"
)

// Compact moves the elements whose mark is 1 to the front of xs, keeping
// their relative order (ORCompact, Sasy, Johnson and Goldberg, CCS'22;
// the same algorithm as SONIC's sortshuffle/ser/orshuffle.hpp).
//
// The positions it swaps depend only on len(xs); the marks only decide
// whether each swap happens. The order of the unmarked elements left at
// the back is unspecified. ops.Less is not used.
//
// Unlike SONIC, it counts marks in a range on the fly instead of building
// a prefix-sum array, so it allocates nothing. marks is not modified and
// refers to the elements' original positions.
func Compact[T any](xs []T, marks []ct.Bit, ops Ops[T]) {
	if len(marks) != len(xs) {
		panic("obliv: Compact length mismatch")
	}
	orCompact(xs, marks, 0, len(xs), &ops)
}

// countMarks returns how many of marks[lo:lo+n] are 1.
// It reads every mark in the range and only adds, so it is constant-time.
func countMarks(marks []ct.Bit, lo, n int) uint64 {
	var c uint64
	for _, m := range marks[lo : lo+n] {
		c += uint64(m)
	}
	return c
}

// orCompact compacts xs[lo:lo+n] for any n.
// It splits the range into a short left part of length n2 and a
// power-of-two right part of length n1, compacts the left part
// recursively, compacts the right part with an offset so its marked
// elements end up right after the left part's, and then swaps the two
// parts into place.
func orCompact[T any](xs []T, marks []ct.Bit, lo, n int, ops *Ops[T]) {
	if n <= 1 {
		return
	}
	n1 := 1 << (bits.Len(uint(n)) - 1) // largest power of two <= n
	n2 := n - n1

	var m uint64 // marked elements in the left part (secret)
	if n2 > 0 {
		m = countMarks(marks, lo, n2)
		orCompact(xs, marks, lo, n2, ops)
	}

	// Rotate the right part so its marked elements start at position
	// n2 - m of it, i.e. right after the left part's marked elements once
	// the parts are swapped. An offset of n1 means no rotation.
	z := uint64(n1-n2) + m
	z = ct.Select(ct.Eq(z, uint64(n1)), 0, z)
	orOffCompact(xs, marks, lo+n2, n1, z, ops)

	for i := 0; i < n2; i++ {
		c := ct.Not(ct.Less(uint64(i), m)) // i >= m
		ops.CondSwap(c, &xs[lo+i], &xs[lo+i+n1])
	}
}

// orOffCompact compacts xs[lo:lo+n] (n a power of two) so that its marked
// elements end up, in order, starting at position z and wrapping around.
// z < n is secret.
func orOffCompact[T any](xs []T, marks []ct.Bit, lo, n int, z uint64, ops *Ops[T]) {
	if n <= 1 {
		return
	}
	if n == 2 {
		// Swap if only the right one is marked (to bring it to the front),
		// flipped when the target position is 1 instead of 0.
		c := (ct.Not(marks[lo]) & marks[lo+1]) ^ ct.Bit(z)
		ops.CondSwap(c, &xs[lo], &xs[lo+1])
		return
	}

	half := n / 2
	h := uint64(half)
	m := countMarks(marks, lo, half) // marked in the left half (secret)

	orOffCompact(xs, marks, lo, half, z&(h-1), ops)
	orOffCompact(xs, marks, lo+half, half, (z+m)&(h-1), ops)

	// s says whether the two halves' contents must be exchanged as a
	// whole; position i is exchanged when s differs from i >= (z+m) mod h.
	s := ct.Not(ct.Less((z&(h-1))+m, h)) ^ ct.Not(ct.Less(z, h))
	boundary := (z + m) & (h - 1)
	for i := 0; i < half; i++ {
		c := s ^ ct.Not(ct.Less(uint64(i), boundary))
		ops.CondSwap(c, &xs[lo+i], &xs[lo+i+half])
	}
}

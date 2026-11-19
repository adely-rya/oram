package obliv

import (
	"math/bits"

	"github.com/adely-rya/oram/ct"
)

// Compact moves the elements whose mark is 1 to the front of xs, keeping
// their relative order (ORCompact, Sasy, Johnson and Goldberg, "Fast Fully
// Oblivious Compaction and Shuffling", CCS'22, Algorithms 1 and 2; the same
// algorithm as SONIC's sortshuffle/ser/orshuffle.hpp).
//
// The positions it swaps depend only on len(xs); the marks only decide
// whether each swap happens. The order of the unmarked elements left at
// the back is unspecified. ops.Less is not used.
//
// Unlike SONIC, it counts marks in a range on the fly instead of building
// a prefix-sum array, so run serially it allocates nothing. marks is not
// modified and refers to the elements' original positions.
//
// With Threads, independent parts run concurrently (see the package
// documentation); the result is identical to the serial one.
func Compact[T any](xs []T, marks []ct.Bit, ops Ops[T], opts ...Option) {
	if len(marks) != len(xs) {
		panic("obliv: Compact length mismatch")
	}
	c := newConfig(opts)
	if !c.parallel() {
		orCompact(xs, marks, 0, len(xs), &ops)
		return
	}
	parallelOps := ops // see Sort: confines the heap allocation to this path
	orCompactPar(xs, marks, 0, len(xs), &parallelOps, c.threads, c.minSpan)
}

// countMarks returns how many of marks[lo:lo+n] are 1.
// It reads every mark in the range and only adds, so it is constant-time.
func countMarks(marks []ct.Bit, lo, n int) uint64 {
	var count uint64
	for _, m := range marks[lo : lo+n] {
		count += uint64(m)
	}
	return count
}

// orCompact compacts xs[lo:lo+n] for any n (ORCompact, Algorithm 1).
//
// The range is split into a short left part and a power-of-two right part
// (splitForCompact). The left part is compacted recursively, which puts
// its leftMarked marked elements at its front. The right part is
// compacted with orOffCompact, rotated so that its marked elements start
// leftLen-leftMarked positions before its end (rightPartOffset). The final
// loop swaps position i with position i+rightLen for i >= leftMarked:
// that moves the right part's first marked elements from the end of the
// range to directly after the left part's, and the rest already follow
// from position leftLen on.
func orCompact[T any](xs []T, marks []ct.Bit, lo, n int, ops *Ops[T]) {
	if n <= 1 {
		return
	}
	leftLen, rightLen := splitForCompact(n)
	var leftMarked uint64 // secret
	if leftLen > 0 {
		leftMarked = countMarks(marks, lo, leftLen)
		orCompact(xs, marks, lo, leftLen, ops)
	}
	orOffCompact(xs, marks, lo+leftLen, rightLen, rightPartOffset(leftLen, rightLen, leftMarked), ops)

	for i := 0; i < leftLen; i++ {
		swap := ct.Not(ct.Less(uint64(i), leftMarked)) // i >= leftMarked
		ops.CondSwap(swap, &xs[lo+i], &xs[lo+i+rightLen])
	}
}

// splitForCompact splits a range of n >= 2 elements as ORCompact does:
// the right part is the largest power of two not above n, the left part
// the rest (empty when n is a power of two). The left part is never the
// longer one.
func splitForCompact(n int) (leftLen, rightLen int) {
	rightLen = 1 << (bits.Len(uint(n)) - 1)
	return n - rightLen, rightLen
}

// rightPartOffset returns where in the right part its marked elements must
// start: (rightLen - leftLen + leftMarked) mod rightLen. The sum lies in
// [rightLen-leftLen, rightLen], so the reduction only has to map rightLen
// to 0, which a constant-time select does; a division could take time
// depending on the secret leftMarked.
func rightPartOffset(leftLen, rightLen int, leftMarked uint64) uint64 {
	offset := uint64(rightLen-leftLen) + leftMarked
	return ct.Select(ct.Eq(offset, uint64(rightLen)), 0, offset)
}

// orOffCompact compacts xs[lo:lo+n], n a power of two, so that its marked
// elements end up in their original order at positions offset, offset+1,
// ..., wrapping around from n-1 to 0 (OROffCompact, Algorithm 2). The
// offset is secret and below n.
//
// Each half is compacted recursively with the offset that puts its marked
// elements in the right columns (newOffCompactStep); a column is a pair of
// positions (i, i+half). The final loop then exchanges the two halves in
// exactly the columns where the elements ended up in the wrong half.
func orOffCompact[T any](xs []T, marks []ct.Bit, lo, n int, offset uint64, ops *Ops[T]) {
	if n <= 1 {
		return
	}
	if n == 2 {
		// Swap if only the right one is marked (to bring it to the front),
		// flipped when the target position is 1 instead of 0.
		swap := (ct.Not(marks[lo]) & marks[lo+1]) ^ ct.Bit(offset)
		ops.CondSwap(swap, &xs[lo], &xs[lo+1])
		return
	}

	half := n / 2
	step := newOffCompactStep(offset, uint64(half), countMarks(marks, lo, half))
	orOffCompact(xs, marks, lo, half, step.leftOffset, ops)
	orOffCompact(xs, marks, lo+half, half, step.rightOffset, ops)
	for i := 0; i < half; i++ {
		ops.CondSwap(step.swapColumn(i), &xs[lo+i], &xs[lo+i+half])
	}
}

// offCompactStep holds the secret quantities of one OROffCompact step on a
// range of 2*half positions. The serial and the parallel versions share it
// so that they cannot drift apart.
type offCompactStep struct {
	leftOffset  uint64 // offset for the left half: offset mod half
	rightOffset uint64 // offset for the right half: (offset + leftMarked) mod half
	flip        ct.Bit // s in Algorithm 2
}

// newOffCompactStep computes the step for a range compacted at offset
// whose left half holds leftMarked marked elements. half is a power of
// two, so x & (half-1) is x mod half; unlike %, it takes constant time.
func newOffCompactStep(offset, half, leftMarked uint64) offCompactStep {
	leftOffset := offset & (half - 1)
	return offCompactStep{
		leftOffset:  leftOffset,
		rightOffset: (offset + leftMarked) & (half - 1),
		flip:        ct.Not(ct.Less(leftOffset+leftMarked, half)) ^ ct.Not(ct.Less(offset, half)),
	}
}

// swapColumn reports whether positions i and i+half must be exchanged:
// flip XOR (i >= rightOffset), as in Algorithm 2 (proof in the paper).
func (s offCompactStep) swapColumn(i int) ct.Bit {
	return s.flip ^ ct.Not(ct.Less(uint64(i), s.rightOffset))
}

// orCompactPar is orCompact with the left and right parts compacted
// concurrently (they are disjoint) and the final swap loop split across
// threads.
func orCompactPar[T any](xs []T, marks []ct.Bit, lo, n int, ops *Ops[T], threads, minSpan int) {
	if threads <= 1 || n < minSpan {
		orCompact(xs, marks, lo, n, ops)
		return
	}
	leftLen, rightLen := splitForCompact(n)
	var leftMarked uint64
	if leftLen > 0 {
		leftMarked = countMarks(marks, lo, leftLen)
	}
	rightOffset := rightPartOffset(leftLen, rightLen, leftMarked)

	// The right part is never shorter than the left one; when the left one
	// is too short to split, give the right one every thread instead of
	// leaving half of them idle.
	leftThreads, rightThreads := splitThreads(threads)
	if leftLen < minSpan {
		leftThreads, rightThreads = 1, threads
	}
	both(
		func() {
			if leftLen > 0 {
				orCompactPar(xs, marks, lo, leftLen, ops, leftThreads, minSpan)
			}
		},
		func() { orOffCompactPar(xs, marks, lo+leftLen, rightLen, rightOffset, ops, rightThreads, minSpan) },
	)

	forRange(0, leftLen, threads, minSpan, func(i int) {
		swap := ct.Not(ct.Less(uint64(i), leftMarked))
		ops.CondSwap(swap, &xs[lo+i], &xs[lo+i+rightLen])
	})
}

// orOffCompactPar is orOffCompact with the two halves compacted
// concurrently and the column loop split across threads.
func orOffCompactPar[T any](xs []T, marks []ct.Bit, lo, n int, offset uint64, ops *Ops[T], threads, minSpan int) {
	// n <= 2 must go to the serial code: its length-2 base case uses a
	// different swap rule from the general step (equivalent for
	// compaction, but it orders the unmarked elements differently), and we
	// promise results identical to the serial run.
	if threads <= 1 || n < minSpan || n <= 2 {
		orOffCompact(xs, marks, lo, n, offset, ops)
		return
	}
	half := n / 2
	step := newOffCompactStep(offset, uint64(half), countMarks(marks, lo, half))

	leftThreads, rightThreads := splitThreads(threads)
	both(
		func() { orOffCompactPar(xs, marks, lo, half, step.leftOffset, ops, leftThreads, minSpan) },
		func() { orOffCompactPar(xs, marks, lo+half, half, step.rightOffset, ops, rightThreads, minSpan) },
	)
	forRange(0, half, threads, minSpan, func(i int) {
		ops.CondSwap(step.swapColumn(i), &xs[lo+i], &xs[lo+i+half])
	})
}

package obliv

import "github.com/adely-rya/oram/ct"

// Shuffle permutes xs uniformly at random (ORShuffle, Sasy, Johnson and
// Goldberg, "Fast Fully Oblivious Compaction and Shuffling", CCS'22).
// SONIC's sort/shuffle library contains the same algorithm
// (sortshuffle/ser/orshuffle.hpp), though SONIC's ORAM itself shuffles
// bucket slots by sorting on random tags instead.
//
// It marks a random half of the elements, compacts them to the front, and
// shuffles each half recursively. The positions it swaps depend only on
// len(xs); the randomness only decides whether each swap happens. It
// performs O(n log² n) swaps and allocates one array of n marks (see
// ShuffleWith to pass it in).
//
// With Threads, the two halves are shuffled concurrently, each with its
// own generator forked from r, and the compaction runs in parallel. The
// swapped positions are the same set as the serial run's, but the random
// choices differ from the serial run's for the same seed. Forking happens
// in a fixed order, so a seeded parallel run is still reproducible.
func Shuffle[T any, R ForkRand[R]](xs []T, swap CondSwap[T], r R, opts ...Option) {
	ShuffleWith(xs, make([]ct.Bit, len(xs)), swap, r, opts...)
}

// ShuffleWith is Shuffle with the caller's scratch marks (len(marks) ==
// len(xs)), for callers that shuffle many small arrays and want no
// allocation per call. The contents of marks are overwritten.
func ShuffleWith[T any, R ForkRand[R]](xs []T, marks []ct.Bit, swap CondSwap[T], r R, opts ...Option) {
	if len(marks) != len(xs) {
		panic("obliv: ShuffleWith needs len(marks) == len(xs)")
	}
	c := newConfig(opts)
	if !c.parallel() {
		shuffleRange(xs, marks, swap, r)
		return
	}
	shufflePar(xs, marks, swap, r, c.threads, c.minSpan)
}

// shuffleRange shuffles xs. Moving a uniformly random half (ceil(n/2)
// elements) to the front and then shuffling each half independently makes
// every permutation equally likely. marks is scratch space as long as xs.
func shuffleRange[T any](xs []T, marks []ct.Bit, swap CondSwap[T], r Rand) {
	n := len(xs)
	if n <= 1 {
		return
	}
	if n == 2 {
		swap(r.Bit(), &xs[0], &xs[1])
		return
	}
	markHalf(marks, r)
	orCompact(xs, marks, 0, n, swap)

	frontLen := (n + 1) / 2
	shuffleRange(xs[:frontLen], marks[:frontLen], swap, r)
	shuffleRange(xs[frontLen:], marks[frontLen:], swap, r)
}

// markHalf marks exactly ceil(n/2) of the n positions, every such subset
// being equally likely. Position i is marked with probability
// needed / positionsLeft, the classic sequential sampling rule, computed
// without branching on the secret count.
func markHalf(marks []ct.Bit, r Rand) {
	n := uint64(len(marks))
	needed := (n + 1) / 2 // secret after the first draw
	for i := range marks {
		positionsLeft := n - uint64(i)
		mark := ct.Less(r.Uint64N(positionsLeft), needed)
		marks[i] = mark
		needed -= uint64(mark)
	}
}

// shufflePar is shuffleRange with the two halves shuffled concurrently.
// markHalf stays serial (one pass over the range).
func shufflePar[T any, R ForkRand[R]](xs []T, marks []ct.Bit, swap CondSwap[T], r R, threads, minSpan int) {
	n := len(xs)
	if threads <= 1 || n < minSpan {
		shuffleRange(xs, marks, swap, r)
		return
	}
	markHalf(marks, r)
	orCompactPar(xs, marks, 0, n, swap, threads, minSpan)

	frontLen := (n + 1) / 2
	// Fork both children here, in a fixed order, before either runs.
	frontRand, backRand := r.Fork(), r.Fork()
	frontThreads, backThreads := splitThreads(threads)
	both(
		func() { shufflePar(xs[:frontLen], marks[:frontLen], swap, frontRand, frontThreads, minSpan) },
		func() { shufflePar(xs[frontLen:], marks[frontLen:], swap, backRand, backThreads, minSpan) },
	)
}

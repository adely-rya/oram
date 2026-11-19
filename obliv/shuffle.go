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
// performs O(n log² n) swaps and allocates one array of n marks.
// ops.Less is not used.
//
// With Threads, the two halves are shuffled concurrently, each with its
// own generator forked from r, and the compaction runs in parallel. The
// swapped positions are the same set as the serial run's, but the random
// choices differ from the serial run's for the same seed. Forking happens
// in a fixed order, so a seeded parallel run is still reproducible.
func Shuffle[T any, R ForkRand[R]](xs []T, ops Ops[T], r R, opts ...Option) {
	c := newConfig(opts)
	marks := make([]ct.Bit, len(xs))
	if !c.parallel() {
		shuffleRange(xs, marks, &ops, r)
		return
	}
	pops := ops // see Sort: only the parallel path lets ops escape
	shufflePar(xs, marks, &pops, r, c.threads, c.minSpan)
}

func shuffleRange[T any](xs []T, marks []ct.Bit, ops *Ops[T], r Rand) {
	n := len(xs)
	if n <= 1 {
		return
	}
	if n == 2 {
		ops.CondSwap(r.Bit(), &xs[0], &xs[1])
		return
	}
	markHalf(marks, r)
	orCompact(xs, marks, 0, n, ops)

	left := (n + 1) / 2
	shuffleRange(xs[:left], marks[:left], ops, r)
	shuffleRange(xs[left:], marks[left:], ops, r)
}

// markHalf marks exactly ceil(n/2) of the n positions, every such subset
// being equally likely. Position i is marked with probability
// (marks still needed) / (positions left), the classic sequential
// sampling rule, computed without branching on the secret count.
func markHalf(marks []ct.Bit, r Rand) {
	n := uint64(len(marks))
	remaining := (n + 1) / 2 // marks still needed (secret after the first draw)
	for i := range marks {
		left := n - uint64(i)
		m := ct.Less(r.Uint64N(left), remaining)
		marks[i] = m
		remaining -= uint64(m)
	}
}

// shufflePar is shuffleRange with the two halves shuffled concurrently.
// markHalf stays serial (one pass over the range).
func shufflePar[T any, R ForkRand[R]](xs []T, marks []ct.Bit, ops *Ops[T], r R, threads, minSpan int) {
	n := len(xs)
	if threads <= 1 || n < minSpan {
		shuffleRange(xs, marks, ops, r)
		return
	}
	markHalf(marks, r)
	orCompactPar(xs, marks, 0, n, ops, threads, minSpan)

	left := (n + 1) / 2
	// Fork both children here, in a fixed order, before either runs.
	rl, rr := r.Fork(), r.Fork()
	lt, rt := splitThreads(threads)
	both(
		func() { shufflePar(xs[:left], marks[:left], ops, rl, lt, minSpan) },
		func() { shufflePar(xs[left:], marks[left:], ops, rr, rt, minSpan) },
	)
}

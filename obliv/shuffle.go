package obliv

import "github.com/adely-rya/oram/ct"

// Rand is the randomness Shuffle needs. *rng.Rand satisfies it; tests may
// pass a seeded one for reproducible runs.
type Rand interface {
	// Uint64N returns a random value in [0, n) in time independent of
	// the value drawn.
	Uint64N(n uint64) uint64
	// Bit returns a random ct.Bit.
	Bit() ct.Bit
}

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
func Shuffle[T any](xs []T, ops Ops[T], r Rand) {
	marks := make([]ct.Bit, len(xs))
	shuffleRange(xs, marks, &ops, r)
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

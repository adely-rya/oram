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
//
// Shuffle は xs を一様ランダムに並べ替える(ORShuffle。Sasy, Johnson,
// Goldberg「Fast Fully Oblivious Compaction and Shuffling」CCS'22)。
// SONIC の sort/shuffle ライブラリにも同じアルゴリズムがある
// (sortshuffle/ser/orshuffle.hpp)が、SONIC の ORAM 自体はバケットのスロットを
// ランダムなタグでソートして並べ替えている。
//
// ランダムに半分の要素に印を付け、それを先頭に詰め、それぞれの半分を再帰的に
// シャッフルする。入れ替える位置は len(xs) だけで決まり、乱数は各入れ替えを
// 行うかどうかだけを決める。入れ替えの回数は O(n log² n) で、n 個の印の配列を
// 1回確保する(渡すときは ShuffleWith)。
//
// Threads を付けると、2つの半分をそれぞれ r から Fork した生成器で並行に
// シャッフルし、詰める処理も並列に行う。入れ替える位置の集合は逐次版と同じだが、
// 同じ seed でも乱数による選択は逐次版と異なる。Fork は決まった順序で行うので、
// seed を固定した並列の実行は再現できる。
func Shuffle[T any, R ForkRand[R]](xs []T, swap CondSwap[T], r R, opts ...Option) {
	ShuffleWith(xs, make([]ct.Bit, len(xs)), swap, r, opts...)
}

// ShuffleWith is Shuffle with the caller's scratch marks (len(marks) ==
// len(xs)), for callers that shuffle many small arrays and want no
// allocation per call. The contents of marks are overwritten.
//
// ShuffleWith は、印の作業領域 marks(len(marks) == len(xs))を呼ぶ側が渡す
// Shuffle。小さな配列を何度もシャッフルし、呼ぶたびの確保を避けたいときに使う。
// marks の中身は上書きする。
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
//
// shuffleRange は xs をシャッフルする。一様ランダムに選んだ半分(ceil(n/2) 個)
// を先頭に移し、それぞれの半分を独立にシャッフルすると、すべての並べ替えが
// 等確率になる。marks は xs と同じ長さの作業領域。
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
//
// markHalf は n 個の位置のうちちょうど ceil(n/2) 個に印を付け、そのような
// 部分集合はどれも等確率になる。位置 i には確率 needed / positionsLeft で印を
// 付ける(定番の逐次サンプリングの規則)。秘密の個数で分岐せずに計算する。
func markHalf(marks []ct.Bit, r Rand) {
	n := uint64(len(marks))
	needed := (n + 1) / 2 // secret after the first draw / 最初の1回を引いた後は秘密
	for i := range marks {
		positionsLeft := n - uint64(i)
		mark := ct.Less(r.Uint64N(positionsLeft), needed)
		marks[i] = mark
		needed -= uint64(mark)
	}
}

// shufflePar is shuffleRange with the two halves shuffled concurrently.
// markHalf stays serial (one pass over the range).
//
// shufflePar は、2つの半分を並行にシャッフルする shuffleRange。
// markHalf は逐次のまま(範囲を1回なめるだけ)。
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
	// 子を走らせる前に、ここで決まった順序で両方を Fork する。
	frontRand, backRand := r.Fork(), r.Fork()
	frontThreads, backThreads := splitThreads(threads)
	both(
		func() { shufflePar(xs[:frontLen], marks[:frontLen], swap, frontRand, frontThreads, minSpan) },
		func() { shufflePar(xs[frontLen:], marks[frontLen:], swap, backRand, backThreads, minSpan) },
	)
}

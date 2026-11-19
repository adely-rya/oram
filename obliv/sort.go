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
//
// Sort は、任意の長さに使えるビトニックソートのネットワークで、xs を ops.Less の
// 昇順に並べる。
//
// 比較する位置は len(xs) だけで決まる。比較の回数は O(n log² n)。逐次で動かす
// ときはアロケーションしない。安定ではないので、等しいキーの順序を決めたいときは
// ops.Less に同点を崩す比較を含めること。
//
// Threads を付けると独立な半分どうしを並行に走らせる(パッケージの説明を参照)。
// 結果は逐次版と同一である。
func Sort[T any](xs []T, ops Ops[T], opts ...Option) {
	c := newConfig(opts)
	if !c.parallel() {
		sortRange(xs, 0, len(xs), true, &ops)
		return
	}
	// The goroutines capture a pointer to the ops, which moves it to the
	// heap. Copying it here confines that allocation to the parallel path.
	// ゴルーチンが ops へのポインタを捕まえるので ops はヒープに移る。ここで
	// コピーしておけば、そのアロケーションは並列の経路だけで済む。
	parallelOps := ops
	sortPar(xs, 0, len(xs), true, &parallelOps, c.threads, c.minSpan)
}

// sortRange sorts xs[lo:lo+n] ascending if asc, descending otherwise.
// Sorting the two halves in opposite directions makes the whole range
// bitonic (it falls then rises), which merge then sorts.
//
// sortRange は xs[lo:lo+n] を、asc なら昇順に、そうでなければ降順に並べる。
// 2つの半分を逆向きに並べると範囲全体がビトニック列(下がってから上がる)になり、
// それを merge が並べる。
func sortRange[T any](xs []T, lo, n int, asc bool, ops *Ops[T]) {
	if n <= 1 {
		return
	}
	half := n / 2
	sortRange(xs, lo, half, !asc, ops)
	sortRange(xs, lo+half, n-half, asc, ops)
	merge(xs, lo, n, asc, ops)
}

// merge sorts the bitonic range xs[lo:lo+n].
//
// It compares each element with the one stride positions later, where
// stride is the largest power of two strictly below n. Afterwards every
// element of the first stride positions orders before every element of
// the rest, so the two parts can be merged independently. Using a power of
// two (rather than n/2) is what makes this work for lengths that are not
// powers of two.
//
// merge はビトニック列の範囲 xs[lo:lo+n] を並べる。
//
// 各要素を stride 個後ろの要素と比べる。stride は n 未満で最大の2の冪である。
// その後は、先頭 stride 個のどの要素も残りのどの要素より前に並ぶので、2つの部分を
// 独立に merge できる。n/2 ではなく2の冪を使うことで、長さが2の冪でなくても
// 正しく動く。
func merge[T any](xs []T, lo, n int, asc bool, ops *Ops[T]) {
	if n <= 1 {
		return
	}
	stride := powerOfTwoBelow(n)
	for i := lo; i < lo+n-stride; i++ {
		compareSwap(xs, i, i+stride, asc, ops)
	}
	merge(xs, lo, stride, asc, ops)
	merge(xs, lo+stride, n-stride, asc, ops)
}

// powerOfTwoBelow returns the largest power of two strictly less than n
// (n >= 2): 4 for n = 5, but 2 for n = 4.
//
// powerOfTwoBelow は n 未満(n >= 2)で最大の2の冪を返す。n = 5 なら 4、
// n = 4 なら 2。
func powerOfTwoBelow(n int) int {
	return 1 << (bits.Len(uint(n-1)) - 1)
}

// compareSwap puts xs[i] and xs[j] (i < j) in the order asc asks for.
// The branch on asc is fine: the direction is fixed by the shape of the
// network, not by the data.
//
// compareSwap は xs[i] と xs[j](i < j)を asc が求める順に並べる。
// asc での分岐は問題ない。向きはネットワークの形で決まり、データには依存しない。
func compareSwap[T any](xs []T, i, j int, asc bool, ops *Ops[T]) {
	a, b := &xs[i], &xs[j]
	var outOfOrder ct.Bit
	if asc {
		outOfOrder = ops.Less(b, a)
	} else {
		outOfOrder = ops.Less(a, b)
	}
	ops.CondSwap(outOfOrder, a, b)
}

// sortPar is sortRange with the two halves run concurrently, as in
// SONIC's sortshuffle/par/bitonic.hpp.
//
// sortPar は、2つの半分を並行に走らせる sortRange(SONIC の
// sortshuffle/par/bitonic.hpp と同じ方式)。
func sortPar[T any](xs []T, lo, n int, asc bool, ops *Ops[T], threads, minSpan int) {
	if threads <= 1 || n < minSpan {
		sortRange(xs, lo, n, asc, ops)
		return
	}
	half := n / 2
	leftThreads, rightThreads := splitThreads(threads)
	both(
		func() { sortPar(xs, lo, half, !asc, ops, leftThreads, minSpan) },
		func() { sortPar(xs, lo+half, n-half, asc, ops, rightThreads, minSpan) },
	)
	mergePar(xs, lo, n, asc, ops, threads, minSpan)
}

// mergePar is merge with the two halves run concurrently. Unlike SONIC,
// the compare loop at the top of a long merge is also split across
// threads, since its pairs (i, i+stride) are disjoint.
//
// mergePar は、2つの半分を並行に走らせる merge。SONIC と違い、長い merge の
// 先頭の比較ループもスレッドに分ける。ペア (i, i+stride) は互いに重ならないため。
func mergePar[T any](xs []T, lo, n int, asc bool, ops *Ops[T], threads, minSpan int) {
	if threads <= 1 || n < minSpan {
		merge(xs, lo, n, asc, ops)
		return
	}
	stride := powerOfTwoBelow(n)
	forRange(lo, lo+n-stride, threads, minSpan, func(i int) {
		compareSwap(xs, i, i+stride, asc, ops)
	})
	leftThreads, rightThreads := splitThreads(threads)
	both(
		func() { mergePar(xs, lo, stride, asc, ops, leftThreads, minSpan) },
		func() { mergePar(xs, lo+stride, n-stride, asc, ops, rightThreads, minSpan) },
	)
}

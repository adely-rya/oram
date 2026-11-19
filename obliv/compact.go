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
//
// Compact は、印が 1 の要素を相対順序を保ったまま xs の先頭に寄せる
// (ORCompact。Sasy, Johnson, Goldberg「Fast Fully Oblivious Compaction and
// Shuffling」CCS'22 の Algorithm 1 と 2。SONIC の sortshuffle/ser/orshuffle.hpp
// と同じアルゴリズム)。
//
// 入れ替える位置は len(xs) だけで決まり、印は各入れ替えを行うかどうかだけを
// 決める。後ろに残る印の無い要素の順序は不定。ops.Less は使わない。
//
// SONIC と違い、累積和の配列を作らず区間の印をその場で数えるので、逐次で動かす
// ときはアロケーションしない。marks は書き換えず、要素の元の位置を指す。
//
// Threads を付けると独立な部分を並行に走らせる(パッケージの説明を参照)。
// 結果は逐次版と同一である。
func Compact[T any](xs []T, marks []ct.Bit, ops Ops[T], opts ...Option) {
	if len(marks) != len(xs) {
		panic("obliv: Compact length mismatch")
	}
	c := newConfig(opts)
	if !c.parallel() {
		orCompact(xs, marks, 0, len(xs), &ops)
		return
	}
	parallelOps := ops // see Sort: confines the heap allocation to this path / Sort を参照:アロケーションを並列の経路に限る
	orCompactPar(xs, marks, 0, len(xs), &parallelOps, c.threads, c.minSpan)
}

// countMarks returns how many of marks[lo:lo+n] are 1.
// It reads every mark in the range and only adds, so it is constant-time.
//
// countMarks は marks[lo:lo+n] のうち 1 の個数を返す。
// 範囲内のすべての印を読んで足すだけなので定数時間である。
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
//
// orCompact は任意の n について xs[lo:lo+n] を詰める(ORCompact、Algorithm 1)。
//
// 範囲を、短い左の部分と2の冪の長さの右の部分に分ける(splitForCompact)。左の
// 部分を再帰で詰めると、その leftMarked 個の印付き要素が左の部分の先頭に来る。
// 右の部分は orOffCompact で詰め、印付き要素が右の部分の末尾から
// leftLen-leftMarked 個手前で始まるように回転させておく(rightPartOffset)。
// 最後のループで、i >= leftMarked の位置 i と i+rightLen を入れ替える。これで右の
// 部分の最初の印付き要素が範囲の末尾から左の部分の印付き要素の直後に移り、残りは
// 既に位置 leftLen 以降に続いている。
func orCompact[T any](xs []T, marks []ct.Bit, lo, n int, ops *Ops[T]) {
	if n <= 1 {
		return
	}
	leftLen, rightLen := splitForCompact(n)
	var leftMarked uint64 // secret / 秘密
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
//
// splitForCompact は n >= 2 個の要素の範囲を ORCompact と同じように分ける。
// 右の部分は n 以下で最大の2の冪の長さ、左の部分は残り(n が2の冪なら空)。
// 左の部分が長い方になることはない。
func splitForCompact(n int) (leftLen, rightLen int) {
	rightLen = 1 << (bits.Len(uint(n)) - 1)
	return n - rightLen, rightLen
}

// rightPartOffset returns where in the right part its marked elements must
// start: (rightLen - leftLen + leftMarked) mod rightLen. The sum lies in
// [rightLen-leftLen, rightLen], so the reduction only has to map rightLen
// to 0, which a constant-time select does; a division could take time
// depending on the secret leftMarked.
//
// rightPartOffset は、右の部分の印付き要素が右の部分のどこから始まるべきかを
// 返す:(rightLen - leftLen + leftMarked) mod rightLen。和は
// [rightLen-leftLen, rightLen] に収まるので、剰余は rightLen を 0 に写すだけで
// よく、定数時間の選択で済む。割り算を使うと、秘密の leftMarked によって時間が
// 変わり得る。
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
//
// orOffCompact は、n が2の冪の xs[lo:lo+n] を詰め、印付き要素を元の順序のまま
// 位置 offset, offset+1, ... に置く(n-1 の次は 0 に戻る。OROffCompact、
// Algorithm 2)。offset は秘密で、n 未満である。
//
// 各半分を、印付き要素が正しい列に来るようなオフセットで再帰的に詰める
// (newOffCompactStep)。列とは位置のペア (i, i+half) のこと。最後のループで、
// 要素が間違った半分に入っている列だけ、2つの半分を入れ替える。
func orOffCompact[T any](xs []T, marks []ct.Bit, lo, n int, offset uint64, ops *Ops[T]) {
	if n <= 1 {
		return
	}
	if n == 2 {
		// Swap if only the right one is marked (to bring it to the front),
		// flipped when the target position is 1 instead of 0.
		// 右だけに印があれば(先頭に持ってくるため)入れ替える。目標の位置が
		// 0 ではなく 1 なら、その判定を反転する。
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
//
// offCompactStep は、2*half 個の位置の範囲に対する OROffCompact の1ステップの
// 秘密の量をまとめたもの。逐次版と並列版がこれを共有するので、両者が食い違う
// ことはない。
type offCompactStep struct {
	leftOffset  uint64 // offset for the left half: offset mod half / 左半分のオフセット
	rightOffset uint64 // offset for the right half: (offset + leftMarked) mod half / 右半分のオフセット
	flip        ct.Bit // s in Algorithm 2 / Algorithm 2 の s
}

// newOffCompactStep computes the step for a range compacted at offset
// whose left half holds leftMarked marked elements. half is a power of
// two, so x & (half-1) is x mod half; unlike %, it takes constant time.
//
// newOffCompactStep は、offset で詰める範囲で、左半分に leftMarked 個の印付き
// 要素があるときのステップを計算する。half は2の冪なので x & (half-1) は
// x mod half に等しく、% と違って定数時間で計算できる。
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
//
// swapColumn は位置 i と i+half を入れ替えるべきかを返す:
// flip XOR (i >= rightOffset)。Algorithm 2 のとおり(証明は論文にある)。
func (s offCompactStep) swapColumn(i int) ct.Bit {
	return s.flip ^ ct.Not(ct.Less(uint64(i), s.rightOffset))
}

// orCompactPar is orCompact with the left and right parts compacted
// concurrently (they are disjoint) and the final swap loop split across
// threads.
//
// orCompactPar は、左右の部分を並行に詰め(互いに重ならない)、最後の入れ替えの
// ループをスレッドに分ける orCompact。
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
	// 右の部分が左より短くなることはない。左が短すぎて分けられないときは、
	// スレッドの半分を遊ばせずに、すべてを右の部分に回す。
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
//
// orOffCompactPar は、2つの半分を並行に詰め、列のループをスレッドに分ける
// orOffCompact。
func orOffCompactPar[T any](xs []T, marks []ct.Bit, lo, n int, offset uint64, ops *Ops[T], threads, minSpan int) {
	// n <= 2 must go to the serial code: its length-2 base case uses a
	// different swap rule from the general step (equivalent for
	// compaction, but it orders the unmarked elements differently), and we
	// promise results identical to the serial run.
	// n <= 2 は逐次のコードに回さなければならない。長さ2の基底の場合は一般の
	// ステップと異なる入れ替えの規則を使う(詰める結果としては同等だが、印の無い
	// 要素の並びが変わる)。逐次版と同一の結果を約束しているため。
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

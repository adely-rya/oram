// Package ct provides constant-time primitives.
//
// Every function here runs the same instructions and touches the same
// memory regardless of the secret values it is given. Conditions are
// passed as Bit (0 or 1) and turned into masks, never into branches.
//
// The compiler gives no guarantee that this stays branch-free, so the
// scalar functions are checked on the compiled code by
// tools/ctcheck.sh (run it on every architecture you measure on).
//
// ct パッケージは定数時間のプリミティブを提供する。
//
// ここにある関数は、与えられた秘密の値によらず同じ命令を実行し、同じメモリに
// 触れる。条件は Bit(0 か 1)として渡され、分岐ではなくマスクに変換される。
//
// コンパイラは分岐が出ないことを保証しないので、スカラーの関数はコンパイル後の
// コードを tools/ctcheck.sh で検査する(計測するすべてのアーキテクチャで実行すること)。
package ct

import "math/bits"

// Bit is a secret condition. It must be exactly 0 or 1; any other value
// breaks Mask and therefore every function built on it.
//
// Bit は秘密の条件。値は必ず 0 か 1 でなければならない。それ以外の値は Mask を
// 壊し、その上に作られたすべての関数を壊す。
type Bit uint64

// Mask returns 0 for Bit 0 and all ones for Bit 1.
// Unsigned subtraction wraps around: 0 - 1 is all ones.
//
// Mask は Bit 0 に対して 0 を、Bit 1 に対して全ビット 1 を返す。
// 符号なしの引き算は巡回するので、0 - 1 は全ビット 1 になる。
func (b Bit) Mask() uint64 {
	return -uint64(b)
}

// Not flips a Bit. XOR with 1 is correct only because b is 0 or 1.
//
// Not は Bit を反転する。1 との XOR で正しく反転できるのは、b が 0 か 1 だからである。
func Not(b Bit) Bit {
	return b ^ 1
}

// IsZero returns 1 if x == 0 and 0 otherwise.
// For x != 0, at least one of x and -x has its top bit set, so
// (x | -x) >> 63 is 1 exactly when x is nonzero; flipping it gives the
// answer.
//
// IsZero は x == 0 なら 1 を、そうでなければ 0 を返す。
// x != 0 のとき、x と -x の少なくとも一方は最上位ビットが立つので、
// (x | -x) >> 63 は x が 0 でないときちょうど 1 になる。それを反転したものが答え。
func IsZero(x uint64) Bit {
	return Bit(((x | -x) >> 63) ^ 1)
}

// Eq returns 1 if a == b and 0 otherwise. a ^ b is zero exactly when
// the two are equal.
//
// Eq は a == b なら 1 を、そうでなければ 0 を返す。a ^ b は両者が等しいときに
// ちょうど 0 になる。
func Eq(a, b uint64) Bit {
	return IsZero(a ^ b)
}

// Less returns 1 if a < b (unsigned) and 0 otherwise.
// a - b borrows exactly when a < b. bits.Sub64 is a compiler intrinsic
// that becomes a subtract-with-borrow, not a compare and jump. Reading
// the top bit of a-b instead is wrong when the operands differ by 2^63
// or more.
//
// Less は a < b(符号なし)なら 1 を、そうでなければ 0 を返す。
// a - b はちょうど a < b のときに借り(borrow)が出る。bits.Sub64 はコンパイラの
// 組み込み関数で、比較とジャンプではなく借り付き引き算の命令になる。代わりに
// a-b の最上位ビットを見る方法は、両者の差が 2^63 以上のときに誤る。
func Less(a, b uint64) Bit {
	_, borrow := bits.Sub64(a, b, 0)
	return Bit(borrow)
}

// Select returns x if c == 1 and y if c == 0.
// (x ^ y) & mask is either the difference x^y or 0; XOR-ing it into y
// gives x or leaves y.
//
// Select は c == 1 なら x を、c == 0 なら y を返す。
// (x ^ y) & mask は差分 x^y か 0 のどちらかで、それを y に XOR すると x になるか
// y のまま残る。
func Select(c Bit, x, y uint64) uint64 {
	return y ^ ((x ^ y) & c.Mask())
}

// CondCopyWords copies src into dst if c == 1 and leaves dst unchanged if
// c == 0. Both cases read and write every word, so whether a copy
// happened is not observable. The length is public, so it may be checked
// with a branch; a mismatch is a programming error and panics.
//
// CondCopyWords は c == 1 なら src を dst にコピーし、c == 0 なら dst を
// そのままにする。どちらの場合もすべてのワードを読み書きするので、コピーが
// 起きたかどうかは観測できない。長さは公開値なので分岐で検査してよい。長さの
// 不一致はプログラムの誤りなので panic する。
func CondCopyWords(c Bit, dst, src []uint64) {
	if len(dst) != len(src) {
		panic("ct: CondCopyWords length mismatch")
	}
	m := c.Mask()
	for i := range dst {
		dst[i] ^= (dst[i] ^ src[i]) & m
	}
}

// CondSwapWords swaps a and b if c == 1 and leaves them unchanged if
// c == 0. Applying the masked difference to both sides also works when a
// and b alias: the difference is then 0 and nothing changes.
// A length mismatch panics, as in CondCopyWords.
//
// CondSwapWords は c == 1 なら a と b を入れ替え、c == 0 ならそのままにする。
// マスクした差分を両側に適用するので、a と b が同じ領域を指していても正しく動く
// (そのとき差分は 0 で、何も変わらない)。
// 長さの不一致は CondCopyWords と同様に panic する。
func CondSwapWords(c Bit, a, b []uint64) {
	if len(a) != len(b) {
		panic("ct: CondSwapWords length mismatch")
	}
	m := c.Mask()
	for i := range a {
		t := (a[i] ^ b[i]) & m
		a[i] ^= t
		b[i] ^= t
	}
}

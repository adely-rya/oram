// Package ct provides constant-time primitives.
//
// Every function here runs the same instructions and touches the same
// memory regardless of the secret values it is given. Conditions are
// passed as Bit (0 or 1) and turned into masks, never into branches.
//
// The compiler gives no guarantee that this stays branch-free, so the
// scalar functions are checked on the compiled code by
// tools/ctcheck.sh (run it on every architecture you measure on).
package ct

import "math/bits"

// Bit is a secret condition. It must be exactly 0 or 1; any other value
// breaks Mask and therefore every function built on it.
type Bit uint64

// Mask returns 0 for Bit 0 and all ones for Bit 1.
// Unsigned subtraction wraps around: 0 - 1 is all ones.
func (b Bit) Mask() uint64 {
	return -uint64(b)
}

// Not flips a Bit. XOR with 1 is correct only because b is 0 or 1.
func Not(b Bit) Bit {
	return b ^ 1
}

// IsZero returns 1 if x == 0 and 0 otherwise.
// For x != 0, at least one of x and -x has its top bit set, so
// (x | -x) >> 63 is 1 exactly when x is nonzero; flipping it gives the
// answer.
func IsZero(x uint64) Bit {
	return Bit(((x | -x) >> 63) ^ 1)
}

// Eq returns 1 if a == b and 0 otherwise. a ^ b is zero exactly when
// the two are equal.
func Eq(a, b uint64) Bit {
	return IsZero(a ^ b)
}

// Less returns 1 if a < b (unsigned) and 0 otherwise.
// a - b borrows exactly when a < b. bits.Sub64 is a compiler intrinsic
// that becomes a subtract-with-borrow, not a compare and jump. Reading
// the top bit of a-b instead is wrong when the operands differ by 2^63
// or more.
func Less(a, b uint64) Bit {
	_, borrow := bits.Sub64(a, b, 0)
	return Bit(borrow)
}

// Select returns x if c == 1 and y if c == 0.
// (x ^ y) & mask is either the difference x^y or 0; XOR-ing it into y
// gives x or leaves y.
func Select(c Bit, x, y uint64) uint64 {
	return y ^ ((x ^ y) & c.Mask())
}

// CondCopyWords copies src into dst if c == 1 and leaves dst unchanged if
// c == 0. Both cases read and write every word, so whether a copy
// happened is not observable. The length is public, so it may be checked
// with a branch; a mismatch is a programming error and panics.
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

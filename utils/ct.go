package utils

import "crypto/subtle"

// CtEq64 returns 1 if a == b, otherwise 0.
//
// Fixed-time with respect to a and b.
func CtEq64(a uint64, b uint64) uint64 {
	lo := subtle.ConstantTimeEq(int32(a), int32(b))
	hi := subtle.ConstantTimeEq(int32(a>>32), int32(b>>32))
	return uint64(lo & hi)
}

// CtSelect64 returns x if bit == 1, otherwise y.
//
// Fixed-time with respect to bit, x, and y.
func CtSelect64(bit uint64, x uint64, y uint64) uint64 {
	mask := uint64(0) - (bit & 1)
	return (x & mask) | (y & ^mask)
}

// CtBool keeps the old function name.
//
// Do not use this for secret bool values.
// Secret booleans should be represented as 0/1 int or uint64.
func CtBool(b bool) int {
	if b {
		return 1
	}
	return 0
}

// CtNot returns 1 if x == 0, otherwise 0.
// x is treated as a 0/1 bit.
func CtNot(x int) int {
	return subtle.ConstantTimeSelect(x&1, 0, 1)
}

// CtEqUint64 returns 1 if a == b, otherwise 0.
func CtEqUint64(a, b uint64) int {
	return int(CtEq64(a, b))
}

// CtSelectBit returns newValue if take == 1, otherwise oldValue.
//
// take, oldValue, and newValue are treated as 0/1 bits.
func CtSelectBit(take int, oldValue int, newValue int) int {
	return subtle.ConstantTimeSelect(
		take&1,
		newValue&1,
		oldValue&1,
	)
}

// CtSelectBool keeps the old function name.
//
// This is safe for public oldValue/newValue.
// Do not use bool for secret bits. Use CtSelectBit instead.
func CtSelectBool(take int, oldValue bool, newValue bool) bool {
	selected := CtSelectBit(
		take,
		CtBool(oldValue),
		CtBool(newValue),
	)

	return selected == 1
}

// CtSelectValue keeps the old function name for compatibility.
//
// This is NOT a constant-time generic selector.
// Go cannot provide a safe, simple, fixed-access-pattern implementation
// for arbitrary T.
//
// Use CtSelect64, CtSelectBit, or CtSelectBytes for secret values.
func CtSelectValue[T any](take int, oldValue T, newValue T) T {
	if take&1 == 1 {
		return newValue
	}
	return oldValue
}

// CtSelectBytes writes newValue into dst if take == 1,
// otherwise oldValue into dst.
//
// Access pattern is fixed with respect to take and byte contents.
// The lengths are public and must match.
func CtSelectBytes(take int, dst []byte, oldValue []byte, newValue []byte) {
	if len(dst) != len(oldValue) || len(dst) != len(newValue) {
		panic("CtSelectBytes: length mismatch")
	}

	t := take & 1

	for i := 0; i < len(dst); i++ {
		dst[i] = byte(subtle.ConstantTimeSelect(
			t,
			int(newValue[i]),
			int(oldValue[i]),
		))
	}
}

// CtSelectUint64s writes newValue into dst if take == 1,
// otherwise oldValue into dst.
//
// Access pattern is fixed with respect to take and element contents.
// The lengths are public and must match.
func CtSelectUint64s(take int, dst []uint64, oldValue []uint64, newValue []uint64) {
	if len(dst) != len(oldValue) || len(dst) != len(newValue) {
		panic("CtSelectUint64s: length mismatch")
	}

	t := uint64(take & 1)

	for i := 0; i < len(dst); i++ {
		dst[i] = CtSelect64(t, newValue[i], oldValue[i])
	}
}

package utils

import "math/bits"

func NextPowerOfTwo(value uint64) uint64 {
	if value <= 1 {
		return 1
	}
	return uint64(1) << bits.Len64(value-1)
}

func TreeSize(leaves uint64) uint64 {
	return 2*leaves - 1
}

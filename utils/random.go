package utils

import (
	"crypto/rand"
	"math/big"
)

func RandUint64(N uint64) (uint64, error) {
	r, err := rand.Int(rand.Reader, new(big.Int).SetUint64(N))
	if err != nil {
		return 0, err
	}

	return r.Uint64(), nil
}

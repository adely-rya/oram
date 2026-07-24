package core

import (
	"crypto/subtle"
	"fmt"
)

const BasicDataSize = 32

type BasicData [BasicDataSize]uint8

type Comparable interface {
	Cmp(Comparable) int
}

type Ordered interface {
	Less(Ordered) int
}

type Selectable[T any] interface {
	// Select must use a memory-access pattern independent of condition and values.
	Select(T, int) T
}

func Cmp[V Comparable](base, another V) int {
	result := base.Cmp(another)
	return result
}

func Less[V Ordered](base, another V) int {
	result := base.Less(another)
	return result
}

func Select[V Selectable[V]](base, candidate V, condition int) V {
	return base.Select(candidate, condition)
}

func (base BasicData) Cmp(another Comparable) int {
	a := another.(BasicData)
	return subtle.ConstantTimeCompare(base[:], a[:])
}

func (base BasicData) Less(another Ordered) int {
	less := 0
	greater := 0

	a := base
	b := another.(BasicData)

	for i := 0; i < len(base); i++ {
		ai := int(a[i])
		bi := int(b[i])

		eq := subtle.ConstantTimeByteEq(a[i], b[i])
		aLess := subtle.ConstantTimeLessOrEq(ai, bi) & (eq ^ 1)
		aGreater := subtle.ConstantTimeLessOrEq(bi, ai) & (eq ^ 1)
		undecided := (less | greater) ^ 1

		less |= undecided & aLess
		greater |= undecided & aGreater
	}

	return less
}

func (data BasicData) Select(candidate BasicData, condition int) BasicData {
	result := BasicData{}
	condition = subtle.ConstantTimeEq(int32(condition), 1)

	for i := 0; i < BasicDataSize; i++ {
		result[i] = uint8(subtle.ConstantTimeSelect(
			condition,
			int(candidate[i]),
			int(data[i]),
		))
	}

	return result
}

type Serializable interface {
	Serialize() ([]byte, error)
	Deserialize([]byte) (Serializable, error)
}

func (data BasicData) Serialize() ([]byte, error) {
	out := make([]byte, BasicDataSize)
	copy(out, data[:])
	return out, nil
}

func (data BasicData) Deserialize(buf []byte) (Serializable, error) {
	if len(buf) != BasicDataSize {
		return BasicData{}, fmt.Errorf("core: basic data size mismatch: got=%d, want=%d", len(buf), BasicDataSize)
	}

	var out BasicData
	copy(out[:], buf)
	return out, nil
}

func (data BasicData) ContentSize() uint64 {
	return BasicDataSize
}

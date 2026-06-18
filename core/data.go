package core

import (
	"crypto/subtle"
	"fmt"
)

const BasicDataSize = 32

type BasicData [BasicDataSize]uint8

type CTData interface {
	Select(CTData, int) CTData
}

func (data BasicData) Select(candidate CTData, condition int) CTData {
	candidateData := candidate.(BasicData)
	result := BasicData{}
	condition = subtle.ConstantTimeEq(int32(condition), 1)

	for i := 0; i < BasicDataSize; i++ {
		result[i] = uint8(subtle.ConstantTimeSelect(
			condition,
			int(candidateData[i]),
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

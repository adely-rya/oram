package core

import "crypto/subtle"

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

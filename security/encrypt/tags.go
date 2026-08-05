package encrypt

import "encoding/binary"

type Tag func(index uint64) []byte

func DefaultTag(index uint64) []byte {
	additonal := make([]byte, 8)
	binary.LittleEndian.PutUint64(additonal, index)

	return additonal
}

type Tags struct {
	Read  Tag
	Write Tag
}

func DefaultTags() Tags {
	return Tags{
		Read:  DefaultTag,
		Write: DefaultTag,
	}
}

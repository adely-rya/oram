package merkle

import (
	"fmt"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/storage"
)

type MerkleNode[V core.Serializable] struct {
	Data       V
	MerkleHash core.BasicData
}

func (n MerkleNode[V]) Size() uint64 {
	var zero V

	sized, ok := any(zero).(interface{ Size() uint64 })
	if !ok {
		return 0
	}

	return sized.Size() + core.BasicDataSize
}

func (n MerkleNode[V]) Encode() ([]byte, error) {
	return n.Serialize()
}

func (n MerkleNode[V]) Decode(buf []byte) (storage.FileValue, error) {
	value, err := n.Deserialize(buf)
	if err != nil {
		return nil, err
	}

	return value.(MerkleNode[V]), nil
}

func (n MerkleNode[V]) Serialize() ([]byte, error) {
	data, err := n.Data.Serialize()
	if err != nil {
		return nil, fmt.Errorf("merkle: serialize node data: %w", err)
	}

	out := make([]byte, len(data)+core.BasicDataSize)
	copy(out, data)
	copy(out[len(data):], n.MerkleHash[:])

	return out, nil
}

func (n MerkleNode[V]) Deserialize(buf []byte) (core.Serializable, error) {
	if len(buf) < core.BasicDataSize {
		return MerkleNode[V]{}, fmt.Errorf(
			"merkle: serialized node too short: got=%d, minimum=%d",
			len(buf),
			core.BasicDataSize,
		)
	}

	dataSize := len(buf) - core.BasicDataSize
	var zero V

	decoded, err := zero.Deserialize(buf[:dataSize])
	if err != nil {
		return MerkleNode[V]{}, fmt.Errorf(
			"merkle: deserialize node data: %w",
			err,
		)
	}

	data, ok := decoded.(V)
	if !ok {
		return MerkleNode[V]{}, fmt.Errorf(
			"merkle: deserialized node data has type %T, want %T",
			decoded,
			zero,
		)
	}

	node := MerkleNode[V]{Data: data}
	copy(node.MerkleHash[:], buf[dataSize:])

	return node, nil
}

func (n MerkleNode[V]) CalcMerkleHash(
	index uint64,
	left *core.BasicData,
	right *core.BasicData,
) (core.BasicData, error) {
	serialized, err := n.Data.Serialize()
	if err != nil {
		return core.BasicData{}, err
	}

	return hashNode(index, serialized, left, right), nil
}

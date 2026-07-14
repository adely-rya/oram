package tree

import (
	"fmt"

	"github.com/adely-rya/oram/core"
)

type BasicTree[Value any, Extension any] struct {
	Storage core.IO[Node[Value, Extension]]
}

func NewBasicTree[
	Value any,
	Extension any,
	S core.IO[Node[Value, Extension]],
](N uint64, init func(uint64) S) *BasicTree[Value, Extension] {
	nodeCount := uint64(0)
	if N > 0 {
		nodeCount = 2*N - 1
	}

	storage := init(nodeCount)
	return &BasicTree[Value, Extension]{
		Storage: storage,
	}

}

func (t *BasicTree[Value, Extension]) Size() uint64 {
	if t == nil || t.Storage == nil {
		return 0
	}

	return t.Storage.Size()
}

func (t *BasicTree[Value, Extension]) InnerIndex(index uint64) (uint64, error) {
	N := t.Size()
	if index >= N {
		return 0, fmt.Errorf(
			"node index out of range: nodeIndex=%d, range=[0, %d]",
			index,
			N-1,
		)
	}

	return index, nil
}

func (t *BasicTree[Value, Extension]) Read(index uint64) (Value, error) {
	var zero Value

	innerIndex, err := t.InnerIndex(index)
	if err != nil {
		return zero, err
	}

	node, err := t.Storage.Read(innerIndex)
	if err != nil {
		return zero, err
	}

	return node.Value, nil
}

func (t *BasicTree[Value, Extension]) Write(value Value, index uint64) error {
	innerIndex, err := t.InnerIndex(index)
	if err != nil {
		return err
	}

	node, err := t.Storage.Read(innerIndex)
	if err != nil {
		return err
	}

	node.Value = value
	return t.Storage.Write(node, innerIndex)
}

type BasicNode = Node[core.BasicData, any]

type BasicBasicTree = BasicTree[core.BasicData, any]

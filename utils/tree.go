package utils

import (
	"fmt"

	"github.com/adely-rya/oram/core"
)

type Node[Value any, Extension any] struct {
	Value     Value
	Extension Extension
}

func NewNode[Value any, Extension any](value Value, extension Extension) *Node[Value, Extension] {
	return &Node[Value, Extension]{
		Value:     value,
		Extension: extension,
	}
}

type Tree[Value any, Extension any] struct {
	Nodes []Node[Value, Extension]
}

func NewTree[Value any, Extension any](N uint64) *Tree[Value, Extension] {
	nodeCount := uint64(0)
	if N > 0 {
		nodeCount = 2*N - 1
	}

	return &Tree[Value, Extension]{
		Nodes: make([]Node[Value, Extension], nodeCount),
	}
}

func (t *Tree[Value, Extension]) Size() uint64 {
	if t == nil {
		return 0
	}

	return uint64(len(t.Nodes))
}

func (t *Tree[Value, Extension]) InnerIndex(index uint64) (uint64, error) {
	if t == nil || len(t.Nodes) == 0 {
		return 0, fmt.Errorf("tree has no nodes")
	}

	N := uint64(len(t.Nodes))

	if index >= N {
		return 0, fmt.Errorf(
			"node index out of range: nodeIndex=%d, range=[0, %d]",
			index,
			N-1,
		)
	}

	return index, nil
}

func (t *Tree[Value, Extension]) Read(index uint64) (*Node[Value, Extension], error) {
	innerIndex, err := t.InnerIndex(index)
	if err != nil {
		return nil, err
	}
	return &t.Nodes[innerIndex], nil
}

func (t *Tree[Value, Extension]) Write(node *Node[Value, Extension], index uint64) error {
	innerIndex, err := t.InnerIndex(index)
	if err != nil {
		return err
	}
	t.Nodes[innerIndex] = *node

	return nil
}

type BasicNode = Node[core.BasicData, any]

type BasicTree = Tree[core.BasicData, any]

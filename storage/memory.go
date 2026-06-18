package storage

import (
	"github.com/adely-rya/oram/utils"
)

type MemoryTreeStorage[T any] struct {
	tree *utils.Tree[T, uint8]
}

func NewMemoryTreeStorage[T any](leafCount uint64) *MemoryTreeStorage[T] {
	return &MemoryTreeStorage[T]{
		tree: utils.NewTree[T, uint8](leafCount),
	}
}

func (storage *MemoryTreeStorage[T]) Size() uint64 {
	return storage.tree.Size()
}

func (storage *MemoryTreeStorage[T]) Read(index uint64) (T, error) {
	var zero T

	node, err := storage.tree.Read(index)
	if err != nil {
		return zero, err
	}

	return node.Value, nil
}

func (storage *MemoryTreeStorage[T]) Write(value T, index uint64) error {
	node, err := storage.tree.Read(index)
	if err != nil {
		return err
	}

	node.Value = value
	return storage.tree.Write(node, index)
}

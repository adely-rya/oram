package storage

import "fmt"

const (
	memoryBlockBits = 12
	memoryBlockSize = uint64(1 << memoryBlockBits)
	memoryBlockMask = memoryBlockSize - 1
)

type MemoryStorage[T any] struct {
	blocks [][]T
	size   uint64
}

func NewMemoryStorage[T any](size uint64) *MemoryStorage[T] {
	storage := &MemoryStorage[T]{}
	_ = storage.Resize(size)
	return storage
}

func (storage *MemoryStorage[T]) Size() uint64 {
	return storage.size
}

func (storage *MemoryStorage[T]) Resize(size uint64) error {
	blockCount := memoryBlocks(size)
	for uint64(len(storage.blocks)) < blockCount {
		storage.blocks = append(storage.blocks, make([]T, memoryBlockSize))
	}

	if size < storage.size {
		if blockCount > 0 && size&memoryBlockMask != 0 {
			clear(storage.blocks[blockCount-1][size&memoryBlockMask:])
		}
		for i := blockCount; i < uint64(len(storage.blocks)); i++ {
			clear(storage.blocks[i])
		}
		clear(storage.blocks[blockCount:])
		storage.blocks = storage.blocks[:blockCount:blockCount]
	}
	storage.size = size
	return nil
}

func memoryBlocks(size uint64) uint64 {
	if size == 0 {
		return 0
	}
	return 1 + (size-1)/memoryBlockSize
}

func (storage *MemoryStorage[T]) Read(index uint64) (T, error) {
	var zero T
	if index >= storage.Size() {
		return zero, fmt.Errorf(
			"storage index out of range: index=%d, size=%d",
			index,
			storage.Size(),
		)
	}
	return storage.blocks[index>>memoryBlockBits][index&memoryBlockMask], nil
}

func (storage *MemoryStorage[T]) Write(value T, index uint64) error {
	if index >= storage.Size() {
		return fmt.Errorf(
			"storage index out of range: index=%d, size=%d",
			index,
			storage.Size(),
		)
	}
	storage.blocks[index>>memoryBlockBits][index&memoryBlockMask] = value
	return nil
}

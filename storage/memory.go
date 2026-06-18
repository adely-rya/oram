package storage

import "fmt"

type MemoryStorage[T any] struct {
	values []T
}

func NewMemoryStorage[T any](size uint64) *MemoryStorage[T] {
	return &MemoryStorage[T]{
		values: make([]T, size),
	}
}

func (storage *MemoryStorage[T]) Size() uint64 {
	return uint64(len(storage.values))
}

func (storage *MemoryStorage[T]) Read(index uint64) (T, error) {
	var zero T

	if index >= uint64(len(storage.values)) {
		return zero, fmt.Errorf("storage index out of range: index=%d, size=%d", index, len(storage.values))
	}

	return storage.values[index], nil
}

func (storage *MemoryStorage[T]) Write(value T, index uint64) error {
	if index >= uint64(len(storage.values)) {
		return fmt.Errorf("storage index out of range: index=%d, size=%d", index, len(storage.values))
	}

	storage.values[index] = value
	return nil
}

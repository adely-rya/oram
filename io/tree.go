package io

type TreeORAMClientIO[T any] interface {
	LeafCount() uint64
	Read(uint64) ([]T, error)
	Write([]T, uint64) error
}

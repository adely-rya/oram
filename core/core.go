package core

type IO[T any] interface {
	Read(uint64) (T, error)
	Write(T, uint64) error
	Size() uint64
}

type NewIO[V any] func(uint64) (IO[V], error)

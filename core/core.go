package core

type IO[T any] interface {
	Read(uint64) (T, error)
	Write(T, uint64) error
	Size() uint64
}

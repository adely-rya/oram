package storage

type Storage[T any] interface {
	Read(uint64) (T, error)
	Write(T, uint64) error
	Size() uint64
}

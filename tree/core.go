package tree

type Tree[Value any] interface {
	Size() uint64
	Read(index uint64) (Value, error)
	Write(value Value, index uint64) error
}

package core

import (
	"fmt"
	"sync"
)

// Codec converts values of type T to and from records of exactly Size()
// bytes. Fixed size matters for obliviousness: the length of what is
// stored must never depend on the value.
type Codec[T any] interface {
	Size() int
	// Encode writes *v into dst, which is exactly Size() bytes.
	Encode(dst []byte, v *T)
	// Decode reads src, exactly Size() bytes, into *v.
	Decode(src []byte, v *T) error
}

// IO gives typed access to a Store: record i holds one value of type T.
type IO[T any] struct {
	s    Store
	c    Codec[T]
	bufs sync.Pool
}

// NewIO returns typed access to s through c. The codec must fill exactly
// one record.
func NewIO[T any](s Store, c Codec[T]) (*IO[T], error) {
	if c.Size() != s.RecordSize() {
		return nil, fmt.Errorf("%w: codec size %d, record size %d", ErrRecordSize, c.Size(), s.RecordSize())
	}
	io := &IO[T]{s: s, c: c}
	size := s.RecordSize()
	io.bufs.New = func() any {
		b := make([]byte, size)
		return &b
	}
	return io, nil
}

func (io *IO[T]) Len() uint64 { return io.s.Len() }

// Store returns the store underneath, for code that needs record-level
// access alongside typed access (for example to copy raw records).
func (io *IO[T]) Store() Store { return io.s }

// Read decodes record i into *v.
func (io *IO[T]) Read(i uint64, v *T) error {
	buf := io.bufs.Get().(*[]byte)
	defer io.bufs.Put(buf)
	if err := io.s.ReadAt(i, *buf); err != nil {
		return err
	}
	return io.c.Decode(*buf, v)
}

// Write encodes *v into record i.
func (io *IO[T]) Write(i uint64, v *T) error {
	buf := io.bufs.Get().(*[]byte)
	defer io.bufs.Put(buf)
	io.c.Encode(*buf, v)
	return io.s.WriteAt(i, *buf)
}

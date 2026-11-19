package core

import (
	"fmt"
	"sync"
)

// Codec converts values of type T to and from records of exactly Size()
// bytes. Fixed size matters for obliviousness: the length of what is
// stored must never depend on the value.
//
// Codec は型 T の値と、ちょうど Size() バイトのレコードとを相互に変換する。
// 固定長であることはオブリビアス性のために重要で、保存するものの長さが値に
// 依存してはならない。
type Codec[T any] interface {
	Size() int
	// Encode writes *v into dst, which is exactly Size() bytes.
	// Encode は *v を、ちょうど Size() バイトの dst に書く。
	Encode(dst []byte, v *T)
	// Decode reads src, exactly Size() bytes, into *v.
	// Decode は、ちょうど Size() バイトの src を読んで *v に入れる。
	Decode(src []byte, v *T) error
}

// IO gives typed access to a Store: record i holds one value of type T.
//
// IO は Store への型付きのアクセスを与える。レコード i に型 T の値を1つ入れる。
type IO[T any] struct {
	s    Store
	c    Codec[T]
	bufs sync.Pool
}

// NewIO returns typed access to s through c. The codec must fill exactly
// one record.
//
// NewIO は、c を通した s への型付きのアクセスを返す。codec はちょうど1レコードを
// 埋めなければならない。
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
//
// Store は下にある Store を返す。型付きのアクセスと並んで、レコード単位の
// アクセスが必要なコード(たとえば生のレコードをコピーする)のためのもの。
func (io *IO[T]) Store() Store { return io.s }

// Read decodes record i into *v.
//
// Read はレコード i を変換して *v に入れる。
func (io *IO[T]) Read(i uint64, v *T) error {
	buf := io.bufs.Get().(*[]byte)
	defer io.bufs.Put(buf)
	if err := io.s.ReadAt(i, *buf); err != nil {
		return err
	}
	return io.c.Decode(*buf, v)
}

// Write encodes *v into record i.
//
// Write は *v を符号化してレコード i に書く。
func (io *IO[T]) Write(i uint64, v *T) error {
	buf := io.bufs.Get().(*[]byte)
	defer io.bufs.Put(buf)
	io.c.Encode(*buf, v)
	return io.s.WriteAt(i, *buf)
}

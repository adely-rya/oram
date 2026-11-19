package core

// Memory is a Store held in one contiguous byte slice; record i occupies
// data[i*size : (i+1)*size]. A fresh Memory is all zeros.
//
// Memory は1本の連続したバイトスライスに置く Store。レコード i は
// data[i*size : (i+1)*size] を占める。新しい Memory はすべてゼロ。
type Memory struct {
	data []byte
	n    uint64
	size int
}

// NewMemory returns a zeroed in-memory store of n records of recordSize
// bytes. Like make, it panics on sizes that cannot be allocated.
//
// NewMemory は、recordSize バイトのレコード n 個からなる、ゼロで埋めたメモリ上の
// Store を返す。make と同じく、確保できない大きさでは panic する。
func NewMemory(n uint64, recordSize int) *Memory {
	total, err := storeBytes(n, recordSize)
	if err != nil {
		panic(err)
	}
	return &Memory{data: make([]byte, total), n: n, size: recordSize}
}

func (m *Memory) Len() uint64     { return m.n }
func (m *Memory) RecordSize() int { return m.size }

// at returns record i of the backing slice; i must already be checked.
//
// at は元のスライスのレコード i を返す。i は検査済みでなければならない。
func (m *Memory) at(i uint64) []byte {
	off := int(i) * m.size
	return m.data[off : off+m.size]
}

func (m *Memory) ReadAt(i uint64, dst []byte) error {
	if err := checkAccess(m, i, dst); err != nil {
		return err
	}
	copy(dst, m.at(i))
	return nil
}

func (m *Memory) WriteAt(i uint64, src []byte) error {
	if err := checkAccess(m, i, src); err != nil {
		return err
	}
	copy(m.at(i), src)
	return nil
}

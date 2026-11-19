package core

import (
	"fmt"
	"os"
)

// File is a Store backed by a file of exactly n*size bytes, laid out like
// Memory. Records are read and written with pread/pwrite (os.File.ReadAt
// and WriteAt), which are safe to run concurrently.
//
// File は、ちょうど n*size バイトのファイルに置く Store で、並びは Memory と同じ。
// レコードの読み書きには pread/pwrite(os.File の ReadAt と WriteAt)を使い、
// これらは並行に実行しても安全である。
type File struct {
	f    *os.File
	n    uint64
	size int
}

// NewFile opens (creating if needed) the file at path as a store of n
// records of recordSize bytes. A new file is all zeros; an existing file
// keeps its contents and is resized to n*recordSize bytes.
//
// NewFile は path のファイルを(無ければ作って)開き、recordSize バイトの
// レコード n 個の Store とする。新しいファイルはすべてゼロ。既存のファイルは
// 中身を保ったまま n*recordSize バイトに大きさを合わせる。
func NewFile(path string, n uint64, recordSize int) (*File, error) {
	total, err := storeBytes(n, recordSize)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := f.Truncate(int64(total)); err != nil {
		f.Close()
		return nil, err
	}
	return &File{f: f, n: n, size: recordSize}, nil
}

func (f *File) Len() uint64     { return f.n }
func (f *File) RecordSize() int { return f.size }

func (f *File) ReadAt(i uint64, dst []byte) error {
	if err := checkAccess(f, i, dst); err != nil {
		return err
	}
	k, err := f.f.ReadAt(dst, int64(i)*int64(f.size))
	if err != nil {
		return err
	}
	if k != f.size {
		return fmt.Errorf("core: short read of record %d: %d of %d bytes", i, k, f.size)
	}
	return nil
}

func (f *File) WriteAt(i uint64, src []byte) error {
	if err := checkAccess(f, i, src); err != nil {
		return err
	}
	_, err := f.f.WriteAt(src, int64(i)*int64(f.size))
	return err
}

// Close closes the underlying file.
//
// Close は元のファイルを閉じる。
func (f *File) Close() error { return f.f.Close() }

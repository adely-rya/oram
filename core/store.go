// Package core is the storage layer every ORAM in this library is built on.
//
// It has three layers, each depending only on the interface of the one
// below:
//
//	IO[T]   typed access: a Codec[T] turns values into record bytes
//	Sealed  authenticated encryption of every record (the only crypto code)
//	Store   fixed-size byte records in memory (Memory) or in a file (File)
//
// An ORAM is written against Store or IO[T] alone, so where the records
// live and whether they are encrypted is decided once, where the store is
// built. The contract every Store keeps is checked by package storetest.
//
// core パッケージは、このライブラリのすべての ORAM の土台となる保存の層である。
//
// 3つの層からなり、それぞれは1つ下の層のインターフェースだけに依存する:
//
//	IO[T]   型付きのアクセス。Codec[T] が値をレコードのバイト列に変換する
//	Sealed  すべてのレコードの認証付き暗号化(暗号を扱うのはここだけ)
//	Store   固定長のバイト列のレコード。メモリ上(Memory)かファイル上(File)
//
// ORAM は Store か IO[T] だけを相手に書くので、レコードをどこに置くか、暗号化
// するかどうかは、Store を組み立てる1か所で決まる。すべての Store が守る約束は
// storetest パッケージで検査する。
package core

import (
	"errors"
	"fmt"
)

// Store is a fixed number of fixed-size byte records, addressed by index.
// Fixed sizes are what ORAM's security argument assumes: an observer sees
// which record was accessed, never how much was read.
//
// Contract (checked by storetest.Run):
//   - Len and RecordSize never change.
//   - ReadAt and WriteAt take a buffer of exactly RecordSize bytes. They
//     copy it and do not keep it. A wrong index or buffer size is an
//     error, not a panic.
//   - Calls on distinct records may run concurrently. Calls on the same
//     record must be ordered by the caller.
//   - A fresh store's contents are unspecified; write a record before
//     reading it.
//
// Store は、番号で指定する、決まった個数の固定長バイト列のレコードである。
// 固定長は ORAM の安全性の議論が前提とするもので、観測者に見えるのはどのレコードに
// アクセスしたかだけで、どれだけ読んだかは見えない。
//
// 約束(storetest.Run で検査する):
//   - Len と RecordSize は変わらない。
//   - ReadAt と WriteAt は、ちょうど RecordSize バイトのバッファを受け取る。
//     中身はコピーし、バッファを保持しない。番号やバッファの大きさの誤りは
//     panic ではなくエラーにする。
//   - 別々のレコードへの呼び出しは並行に行ってよい。同じレコードへの呼び出しの
//     順序は呼び出し側が決める。
//   - 新しい Store の中身は不定。読む前に書くこと。
type Store interface {
	Len() uint64
	RecordSize() int
	ReadAt(i uint64, dst []byte) error
	WriteAt(i uint64, src []byte) error
}

// Rawer is implemented by stores that wrap another store. Raw returns the
// wrapped store, whose records can be copied as-is: migration moves
// ciphertext this way without decrypting it.
//
// Rawer は別の Store を包む Store が実装する。Raw は包まれた Store を返し、その
// レコードはそのままコピーできる。マイグレーションはこれを使って、暗号文を
// 復号せずに運ぶ。
type Rawer interface {
	Raw() Store
}

var (
	// ErrOutOfRange reports a record index >= Len().
	// ErrOutOfRange はレコード番号が Len() 以上であることを表す。
	ErrOutOfRange = errors.New("core: record index out of range")
	// ErrRecordSize reports a buffer whose length is not RecordSize().
	// ErrRecordSize はバッファの長さが RecordSize() と違うことを表す。
	ErrRecordSize = errors.New("core: buffer length does not match the record size")
)

// checkAccess validates the arguments of ReadAt and WriteAt.
//
// checkAccess は ReadAt と WriteAt の引数を検査する。
func checkAccess(s Store, i uint64, b []byte) error {
	if i >= s.Len() {
		return fmt.Errorf("%w: %d >= %d", ErrOutOfRange, i, s.Len())
	}
	if len(b) != s.RecordSize() {
		return fmt.Errorf("%w: %d != %d", ErrRecordSize, len(b), s.RecordSize())
	}
	return nil
}

// storeBytes returns n*recordSize, the size of the whole store. It rejects
// sizes whose product would overflow an int instead of silently
// allocating a smaller store.
//
// storeBytes は Store 全体の大きさ n*recordSize を返す。積が int からあふれる
// 大きさは、黙って小さな Store を確保する代わりにエラーにする。
func storeBytes(n uint64, recordSize int) (int, error) {
	if n == 0 || recordSize <= 0 {
		return 0, fmt.Errorf("core: need a positive record count and size, got n=%d size=%d", n, recordSize)
	}
	const maxInt = int(^uint(0) >> 1)
	if n > uint64(maxInt/recordSize) {
		return 0, fmt.Errorf("core: %d records of %d bytes is too large", n, recordSize)
	}
	return int(n) * recordSize, nil
}

// Fill writes v to every record of s. An encrypted store cannot be read
// before it is written, so an ORAM typically fills its stores first.
//
// Fill は s のすべてのレコードに v を書く。暗号化した Store は書く前に読めない
// ので、ORAM はふつう最初に Store を埋める。
func Fill(s Store, v []byte) error {
	for i := uint64(0); i < s.Len(); i++ {
		if err := s.WriteAt(i, v); err != nil {
			return err
		}
	}
	return nil
}

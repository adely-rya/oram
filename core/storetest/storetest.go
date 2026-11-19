// Package storetest checks that a core.Store implementation keeps the
// contract every ORAM in this library relies on. Every Store, and every
// wrapper around one, should pass Run.
//
// The contract is what lets an ORAM be written once against core.Store and
// then run on memory, on a file, with or without encryption, without any
// change to the ORAM.
//
// storetest パッケージは、core.Store の実装が、このライブラリのすべての ORAM が
// 頼る約束を守っているかを検査する。すべての Store と、それを包むものはすべて、
// Run に合格すべきである。
//
// この約束があるからこそ、ORAM を core.Store に対して1回書けば、メモリ上でも
// ファイル上でも、暗号化の有無にかかわらず、ORAM を一切変えずに動かせる。
package storetest

import (
	"bytes"
	"fmt"
	"sync"
	"testing"

	"github.com/adely-rya/oram/core"
)

// New makes an empty store of n records of recordSize bytes for one subtest.
// The contents of a fresh store are unspecified (an encrypted store cannot
// even be read before it is written), so Run writes before it reads.
//
// New は、1つのサブテスト用に、recordSize バイトのレコード n 個の空の Store を
// 作る。新しい Store の中身は不定(暗号化した Store は書く前に読むことすら
// できない)なので、Run は読む前に必ず書く。
type New func(t *testing.T, n uint64, recordSize int) core.Store

// pattern fills b with bytes derived from (record, version), so that every
// write in a test is distinguishable from every other.
//
// pattern は (record, version) から作ったバイト列で b を埋め、テスト中のどの
// 書き込みも他と区別できるようにする。
func pattern(b []byte, idx uint64, version int) {
	for i := range b {
		b[i] = byte(uint64(i)*31 + idx*7 + uint64(version)*131 + 1)
	}
}

// Run runs the contract checks against stores made by newStore.
//
// Run は newStore が作る Store に対して約束の検査を行う。
func Run(t *testing.T, newStore New) {
	t.Run("SizeIsReported", func(t *testing.T) {
		for _, c := range []struct {
			n    uint64
			size int
		}{{1, 1}, {7, 13}, {64, 256}} {
			s := newStore(t, c.n, c.size)
			if s.Len() != c.n || s.RecordSize() != c.size {
				t.Fatalf("store made with n=%d record=%d reports Len=%d RecordSize=%d",
					c.n, c.size, s.Len(), s.RecordSize())
			}
		}
	})

	t.Run("ReadsBackWhatWasWritten", func(t *testing.T) {
		const n, size = 50, 40
		s := newStore(t, n, size)
		buf := make([]byte, size)
		for i := uint64(0); i < n; i++ {
			pattern(buf, i, 0)
			if err := s.WriteAt(i, buf); err != nil {
				t.Fatalf("WriteAt(%d): %v", i, err)
			}
		}
		// Overwrite every other record; the rest must be untouched.
		// 1つおきにレコードを上書きする。残りは変わってはならない。
		for i := uint64(0); i < n; i += 2 {
			pattern(buf, i, 1)
			if err := s.WriteAt(i, buf); err != nil {
				t.Fatalf("WriteAt(%d): %v", i, err)
			}
		}
		want := make([]byte, size)
		for i := uint64(0); i < n; i++ {
			pattern(want, i, int(1-i%2))
			if err := s.ReadAt(i, buf); err != nil {
				t.Fatalf("ReadAt(%d): %v", i, err)
			}
			if !bytes.Equal(buf, want) {
				t.Fatalf("record %d: read %x, want %x", i, buf, want)
			}
		}
	})

	// The store must copy: callers reuse their buffers immediately.
	// Store はコピーしなければならない。呼び出し側はすぐにバッファを使い回す。
	t.Run("DoesNotRetainBuffers", func(t *testing.T) {
		s := newStore(t, 2, 16)
		src := make([]byte, 16)
		pattern(src, 0, 0)
		if err := s.WriteAt(0, src); err != nil {
			t.Fatal(err)
		}
		want := bytes.Clone(src)
		clear(src) // the caller reuses its buffer
		got := make([]byte, 16)
		if err := s.ReadAt(0, got); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatal("changing the source buffer after WriteAt changed the stored record")
		}
		clear(got) // and the read buffer
		again := make([]byte, 16)
		if err := s.ReadAt(0, again); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(again, want) {
			t.Fatal("changing the buffer returned by ReadAt changed the stored record")
		}
	})

	// Bad indices and buffer sizes are errors, never panics or silent
	// truncation.
	// 不正な番号やバッファの大きさはエラーにする。panic や黙った切り詰めは不可。
	t.Run("RejectsBadArguments", func(t *testing.T) {
		const n, size = 4, 8
		s := newStore(t, n, size)
		ok := make([]byte, size)
		if err := s.WriteAt(0, ok); err != nil {
			t.Fatal(err)
		}
		cases := map[string]func() error{
			"ReadAt(n)":         func() error { return s.ReadAt(n, ok) },
			"WriteAt(n)":        func() error { return s.WriteAt(n, ok) },
			"ReadAt(huge)":      func() error { return s.ReadAt(1<<63, ok) },
			"ReadAt short buf":  func() error { return s.ReadAt(0, make([]byte, size-1)) },
			"ReadAt long buf":   func() error { return s.ReadAt(0, make([]byte, size+1)) },
			"WriteAt short buf": func() error { return s.WriteAt(0, make([]byte, size-1)) },
			"WriteAt long buf":  func() error { return s.WriteAt(0, make([]byte, size+1)) },
		}
		for name, f := range cases {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("%s panicked (%v); want an error", name, r)
					}
				}()
				if err := f(); err == nil {
					t.Errorf("%s succeeded; want an error", name)
				}
			}()
		}
	})

	// Distinct records may be used concurrently (SONIC reads and writes
	// different buckets from several goroutines). Run with -race.
	// 別々のレコードは並行に使ってよい(SONIC は複数のゴルーチンから別々の
	// バケットを読み書きする)。-race 付きで実行すること。
	t.Run("ConcurrentDistinctRecords", func(t *testing.T) {
		const workers, perWorker, size = 8, 32, 24
		s := newStore(t, workers*perWorker, size)
		var wg sync.WaitGroup
		errs := make(chan error, workers)
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				buf := make([]byte, size)
				want := make([]byte, size)
				for round := 0; round < 20; round++ {
					for k := 0; k < perWorker; k++ {
						i := uint64(k*workers + w) // interleaved with other workers
						pattern(buf, i, round)
						if err := s.WriteAt(i, buf); err != nil {
							errs <- err
							return
						}
					}
					for k := 0; k < perWorker; k++ {
						i := uint64(k*workers + w)
						pattern(want, i, round)
						if err := s.ReadAt(i, buf); err != nil {
							errs <- err
							return
						}
						if !bytes.Equal(buf, want) {
							errs <- fmt.Errorf("worker %d record %d round %d: read the wrong bytes", w, i, round)
							return
						}
					}
				}
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatal(err)
		}
	})
}

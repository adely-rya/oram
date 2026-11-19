package core_test

import (
	"bytes"
	"errors"
	"strconv"
	"testing"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/core/storetest"
)

// nonceSizes lists every supported AEAD; each security test runs on all.
var nonceSizes = []core.NonceSize{core.Nonce192, core.Nonce96}

func nonceName(n core.NonceSize) string { return "nonce" + strconv.Itoa(int(n)*8) }

// eachNonce runs f as a subtest for every supported nonce size.
func eachNonce(t *testing.T, f func(t *testing.T, nonce core.NonceSize)) {
	for _, n := range nonceSizes {
		t.Run(nonceName(n), func(t *testing.T) { f(t, n) })
	}
}

func testKey(b byte) core.Key {
	var k core.Key
	for i := range k {
		k[i] = b + byte(i)
	}
	return k
}

func newSealer(t testing.TB, keyByte byte, nonce core.NonceSize) *core.Sealer {
	t.Helper()
	k, err := core.NewSealer(testKey(keyByte), nonce)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// newSealed returns a sealed store of n records of plain bytes each, and the
// plain store underneath it so tests can inspect and tamper with the
// ciphertext.
func newSealed(t testing.TB, n uint64, plain int, key *core.Sealer, domain uint64) (*core.Sealed, *core.Memory) {
	t.Helper()
	inner := core.NewMemory(n, key.SealedRecordSize(plain))
	s, err := core.Seal(inner, key, domain)
	if err != nil {
		t.Fatal(err)
	}
	return s, inner
}

func TestSealedMemoryContract(t *testing.T) {
	eachNonce(t, func(t *testing.T, nonce core.NonceSize) {
		key := newSealer(t, 1, nonce)
		storetest.Run(t, func(t *testing.T, n uint64, size int) core.Store {
			s, _ := newSealed(t, n, size, key, 7)
			return s
		})
	})
}

func TestSealedFileContract(t *testing.T) {
	eachNonce(t, func(t *testing.T, nonce core.NonceSize) {
		key := newSealer(t, 2, nonce)
		storetest.Run(t, func(t *testing.T, n uint64, size int) core.Store {
			s, err := core.Seal(newFile(t, n, key.SealedRecordSize(size)), key, 7)
			if err != nil {
				t.Fatal(err)
			}
			return s
		})
	})
}

// Sealing is a store wrapping a store, so it can be stacked like any other
// (useless in practice, but it proves Seal depends only on the interface).
func TestSealedStacks(t *testing.T) {
	outer, inner := newSealer(t, 3, core.Nonce192), newSealer(t, 4, core.Nonce96)
	storetest.Run(t, func(t *testing.T, n uint64, size int) core.Store {
		raw := core.NewMemory(n, inner.SealedRecordSize(outer.SealedRecordSize(size)))
		a, err := core.Seal(raw, inner, 1)
		if err != nil {
			t.Fatal(err)
		}
		b, err := core.Seal(a, outer, 2)
		if err != nil {
			t.Fatal(err)
		}
		return b
	})
}

func TestNonceSizes(t *testing.T) {
	if core.Nonce192.Overhead() != 24+16 || core.Nonce96.Overhead() != 12+16 {
		t.Fatalf("overheads %d and %d, want 40 and 28", core.Nonce192.Overhead(), core.Nonce96.Overhead())
	}
	for _, bad := range []core.NonceSize{0, 8, 16, 32} {
		if _, err := core.NewSealer(testKey(1), bad); err == nil {
			t.Errorf("NewSealer accepted a %d-byte nonce", bad)
		}
	}
	for _, n := range nonceSizes {
		if got := newSealer(t, 1, n).NonceSize(); got != n {
			t.Errorf("Sealer made with %d reports nonce size %d", n, got)
		}
	}
}

func TestSealedSizes(t *testing.T) {
	eachNonce(t, func(t *testing.T, nonce core.NonceSize) {
		key := newSealer(t, 1, nonce)
		s, inner := newSealed(t, 3, 100, key, 0)
		if s.RecordSize() != 100 {
			t.Fatalf("sealed RecordSize = %d, want the plaintext size 100", s.RecordSize())
		}
		if inner.RecordSize() != 100+nonce.Overhead() || key.SealedRecordSize(100) != 100+nonce.Overhead() {
			t.Fatalf("inner RecordSize = %d, SealedRecordSize(100) = %d, overhead %d",
				inner.RecordSize(), key.SealedRecordSize(100), nonce.Overhead())
		}
		if s.Raw() != core.Store(inner) {
			t.Fatal("Raw() does not return the wrapped store")
		}
		// The inner records must leave room for at least one byte of plaintext.
		for _, size := range []int{1, nonce.Overhead() - 1, nonce.Overhead()} {
			if _, err := core.Seal(core.NewMemory(1, size), key, 0); err == nil {
				t.Errorf("Seal over %d-byte records (no room for plaintext) succeeded", size)
			}
		}
	})
}

// An encrypted record that was never written holds no valid ciphertext.
// Reading it must fail loudly rather than return zeros.
func TestSealedUnwrittenRecordIsAnError(t *testing.T) {
	eachNonce(t, func(t *testing.T, nonce core.NonceSize) {
		s, _ := newSealed(t, 2, 16, newSealer(t, 1, nonce), 0)
		if err := s.ReadAt(1, make([]byte, 16)); !errors.Is(err, core.ErrAuth) {
			t.Fatalf("reading a never-written sealed record returned %v, want ErrAuth", err)
		}
	})
}

func write(t *testing.T, s core.Store, i uint64, b []byte) {
	t.Helper()
	if err := s.WriteAt(i, b); err != nil {
		t.Fatal(err)
	}
}

func rawRecord(t *testing.T, s core.Store, i uint64) []byte {
	t.Helper()
	b := make([]byte, s.RecordSize())
	if err := s.ReadAt(i, b); err != nil {
		t.Fatal(err)
	}
	return b
}

// Every byte of the ciphertext (nonce, body, tag) is authenticated.
func TestSealedDetectsTampering(t *testing.T) {
	eachNonce(t, func(t *testing.T, nonce core.NonceSize) {
		s, inner := newSealed(t, 1, 32, newSealer(t, 1, nonce), 0)
		write(t, s, 0, bytes.Repeat([]byte{0xab}, 32))
		orig := rawRecord(t, inner, 0)
		for pos := range orig {
			bad := bytes.Clone(orig)
			bad[pos] ^= 0x01
			write(t, inner, 0, bad)
			if err := s.ReadAt(0, make([]byte, 32)); !errors.Is(err, core.ErrAuth) {
				t.Fatalf("flipping a bit in ciphertext byte %d gave %v, want ErrAuth", pos, err)
			}
		}
		write(t, inner, 0, orig)
		if err := s.ReadAt(0, make([]byte, 32)); err != nil {
			t.Fatalf("the restored ciphertext no longer opens: %v", err)
		}
	})
}

// The record index is bound into the ciphertext (AAD): a ciphertext moved to
// another record must not open there.
func TestSealedBindsRecordIndex(t *testing.T) {
	eachNonce(t, func(t *testing.T, nonce core.NonceSize) {
		s, inner := newSealed(t, 2, 16, newSealer(t, 1, nonce), 0)
		write(t, s, 0, []byte("record zero.....")[:16])
		write(t, inner, 1, rawRecord(t, inner, 0))
		if err := s.ReadAt(1, make([]byte, 16)); err == nil {
			t.Fatal("a ciphertext copied from record 0 to record 1 opened at record 1")
		}
	})
}

// The domain is bound too: a ciphertext from one store (say, bucket data)
// must not open in another store (say, bucket metadata) under the same key.
func TestSealedBindsDomain(t *testing.T) {
	eachNonce(t, func(t *testing.T, nonce core.NonceSize) {
		key := newSealer(t, 1, nonce)
		data, dataInner := newSealed(t, 1, 16, key, 1)
		meta, metaInner := newSealed(t, 1, 16, key, 2)
		write(t, data, 0, make([]byte, 16))
		write(t, metaInner, 0, rawRecord(t, dataInner, 0))
		if err := meta.ReadAt(0, make([]byte, 16)); err == nil {
			t.Fatal("a ciphertext from domain 1 opened in domain 2")
		}
	})
}

func TestSealedBindsKey(t *testing.T) {
	eachNonce(t, func(t *testing.T, nonce core.NonceSize) {
		a, aInner := newSealed(t, 1, 16, newSealer(t, 1, nonce), 0)
		b, bInner := newSealed(t, 1, 16, newSealer(t, 9, nonce), 0)
		write(t, a, 0, make([]byte, 16))
		write(t, bInner, 0, rawRecord(t, aInner, 0))
		if err := b.ReadAt(0, make([]byte, 16)); err == nil {
			t.Fatal("a ciphertext opened under a different key")
		}
	})
}

// A ciphertext sealed with one nonce size must not open as the other, even
// under the same key bytes.
func TestSealedBindsNonceSize(t *testing.T) {
	a, aInner := newSealed(t, 1, 16, newSealer(t, 1, core.Nonce192), 0)
	write(t, a, 0, make([]byte, 16))
	// Same inner record length on both sides: 16+40 = 28+28.
	b, bInner := newSealed(t, 1, 28, newSealer(t, 1, core.Nonce96), 0)
	write(t, bInner, 0, rawRecord(t, aInner, 0))
	if err := b.ReadAt(0, make([]byte, 28)); err == nil {
		t.Fatal("a 192-bit-nonce ciphertext opened as a 96-bit-nonce one")
	}
}

// Writing the same plaintext again must give a different ciphertext: a
// confidential VM's memory encryption is deterministic per address, so a
// repeated ciphertext would show the hypervisor that a record did not change.
func TestSealedReencryptsEveryWrite(t *testing.T) {
	eachNonce(t, func(t *testing.T, nonce core.NonceSize) {
		s, inner := newSealed(t, 1, 16, newSealer(t, 1, nonce), 0)
		value := make([]byte, 16)
		seen := map[string]bool{}
		for i := 0; i < 1000; i++ {
			write(t, s, 0, value)
			c := string(rawRecord(t, inner, 0))
			if seen[c] {
				t.Fatalf("write %d of the same value repeated an earlier ciphertext", i)
			}
			seen[c] = true
		}
	})
}

// Migration copies ciphertext as-is. With the same key, domain and record
// index, the copy must open at the destination.
func TestSealedRawCopyOpensAtDestination(t *testing.T) {
	eachNonce(t, func(t *testing.T, nonce core.NonceSize) {
		key := newSealer(t, 5, nonce)
		src, _ := newSealed(t, 4, 16, key, 3)
		dst, _ := newSealed(t, 4, 16, key, 3)
		want := []byte("migrate me......")[:16]
		write(t, src, 2, want)
		buf := make([]byte, src.Raw().RecordSize())
		if err := src.Raw().ReadAt(2, buf); err != nil {
			t.Fatal(err)
		}
		if err := dst.Raw().WriteAt(2, buf); err != nil {
			t.Fatal(err)
		}
		got := make([]byte, 16)
		if err := dst.ReadAt(2, got); err != nil {
			t.Fatalf("copied ciphertext does not open at the destination: %v", err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("destination read %q, want %q", got, want)
		}
	})
}

// The ciphertext must not contain the plaintext.
func TestSealedHidesPlaintext(t *testing.T) {
	eachNonce(t, func(t *testing.T, nonce core.NonceSize) {
		s, inner := newSealed(t, 1, 64, newSealer(t, 1, nonce), 0)
		secret := bytes.Repeat([]byte("SECRET!!"), 8)
		write(t, s, 0, secret)
		if bytes.Contains(rawRecord(t, inner, 0), []byte("SECRET")) {
			t.Fatal("the plaintext appears in the stored ciphertext")
		}
	})
}

func TestSealedDoesNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("sync.Pool drops items under -race")
	}
	eachNonce(t, func(t *testing.T, nonce core.NonceSize) {
		s, _ := newSealed(t, 4, 256, newSealer(t, 1, nonce), 0)
		buf := make([]byte, 256)
		write(t, s, 1, buf) // warm the buffer pool
		allocs := testing.AllocsPerRun(100, func() {
			_ = s.WriteAt(1, buf)
			_ = s.ReadAt(1, buf)
		})
		if allocs != 0 {
			t.Fatalf("%v allocations per sealed write+read, want 0", allocs)
		}
	})
}

func BenchmarkSealed(b *testing.B) {
	for _, nonce := range nonceSizes {
		key := newSealer(b, 1, nonce)
		for _, size := range []int{64, 4096} {
			s, _ := newSealed(b, 1, size, key, 0)
			buf := make([]byte, size)
			b.Run(nonceName(nonce)+"/write+read/"+strconv.Itoa(size), func(b *testing.B) {
				b.SetBytes(int64(2 * size))
				for i := 0; i < b.N; i++ {
					_ = s.WriteAt(0, buf)
					_ = s.ReadAt(0, buf)
				}
			})
		}
	}
}

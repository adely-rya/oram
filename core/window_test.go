package core_test

import (
	"bytes"
	"testing"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/core/storetest"
)

// A window keeps the Store contract, over plain and sealed stores, at the
// start, in the middle and at the end of the inner store.
func TestWindowContract(t *testing.T) {
	for _, pad := range []struct{ before, after uint64 }{{0, 0}, {3, 5}, {7, 0}} {
		storetest.Run(t, func(t *testing.T, n uint64, size int) core.Store {
			inner := core.NewMemory(pad.before+n+pad.after, size)
			w, err := core.NewWindow(inner, pad.before, n)
			if err != nil {
				t.Fatal(err)
			}
			return w
		})
	}
	key := newSealer(t, 1, core.Nonce192)
	storetest.Run(t, func(t *testing.T, n uint64, size int) core.Store {
		sealed, _ := newSealed(t, n+4, size, key, 0)
		w, err := core.NewWindow(sealed, 2, n)
		if err != nil {
			t.Fatal(err)
		}
		return w
	})
}

// Record i of the window is record first+i of the inner store, and the
// window touches nothing outside its range.
func TestWindowTranslatesIndices(t *testing.T) {
	inner := core.NewMemory(10, 4)
	w, err := core.NewWindow(inner, 3, 4)
	if err != nil {
		t.Fatal(err)
	}
	for i := uint64(0); i < 4; i++ {
		write(t, w, i, []byte{byte(i + 1), 0, 0, 0})
	}
	for i := uint64(0); i < 10; i++ {
		got := rawRecord(t, inner, i)
		want := make([]byte, 4)
		if i >= 3 && i < 7 {
			want[0] = byte(i - 3 + 1)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("inner record %d = %v, want %v", i, got, want)
		}
	}
}

// Windows onto a Sealed store and onto its Raw store at the same position
// line up, so a bucket's ciphertext can be copied window to window.
func TestWindowOverSealedRawCopy(t *testing.T) {
	key := newSealer(t, 5, core.Nonce192)
	src, _ := newSealed(t, 8, 16, key, 1)
	dst, _ := newSealed(t, 8, 16, key, 1)
	srcWin, _ := core.NewWindow(src, 4, 2)
	dstWin, _ := core.NewWindow(dst, 4, 2)
	srcRaw, _ := core.NewWindow(src.Raw(), 4, 2)
	dstRaw, _ := core.NewWindow(dst.Raw(), 4, 2)

	want := []byte("window copy.....")
	write(t, srcWin, 1, want)
	write(t, dstRaw, 1, rawRecord(t, srcRaw, 1))
	if got := rawRecord(t, dstWin, 1); !bytes.Equal(got, want) {
		t.Fatalf("copied ciphertext reads %q at the destination, want %q", got, want)
	}
}

func TestNewWindowRejectsBadRanges(t *testing.T) {
	inner := core.NewMemory(10, 4)
	for _, c := range []struct{ first, n uint64 }{{0, 0}, {10, 1}, {8, 3}, {0, 11}, {1 << 63, 2}, {2, 1<<64 - 1}} {
		if _, err := core.NewWindow(inner, c.first, c.n); err == nil {
			t.Errorf("NewWindow(first=%d, n=%d) over 10 records succeeded", c.first, c.n)
		}
	}
	if _, err := core.NewWindow(inner, 0, 10); err != nil {
		t.Errorf("a window over the whole store was rejected: %v", err)
	}
}

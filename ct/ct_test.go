package ct

import (
	"math"
	"math/rand/v2"
	"testing"
)

// edgeValues are the inputs most likely to expose sign, borrow and
// shift mistakes in mask arithmetic.
var edgeValues = []uint64{
	0, 1, 2, 3,
	math.MaxUint32 - 1, math.MaxUint32, math.MaxUint32 + 1,
	1<<63 - 1, 1 << 63, 1<<63 + 1,
	math.MaxUint64 - 1, math.MaxUint64,
}

// pairs yields every edge pair plus deterministic random pairs.
func pairs(t *testing.T, f func(a, b uint64)) {
	t.Helper()
	for _, a := range edgeValues {
		for _, b := range edgeValues {
			f(a, b)
		}
	}
	r := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < 100_000; i++ {
		a, b := r.Uint64(), r.Uint64()
		f(a, b)
		f(a, a) // equal pairs are rare in random data
	}
}

func toBit(b bool) Bit {
	if b {
		return 1
	}
	return 0
}

// isBit fails when a predicate returns anything other than 0 or 1.
// A Bit outside {0,1} silently breaks every Mask/Select downstream.
func isBit(t *testing.T, name string, b Bit) {
	t.Helper()
	if b != 0 && b != 1 {
		t.Fatalf("%s returned %d, want 0 or 1", name, b)
	}
}

func TestMask(t *testing.T) {
	if got := Bit(0).Mask(); got != 0 {
		t.Fatalf("Bit(0).Mask() = %#x, want 0", got)
	}
	if got := Bit(1).Mask(); got != math.MaxUint64 {
		t.Fatalf("Bit(1).Mask() = %#x, want all ones", got)
	}
}

func TestNot(t *testing.T) {
	if Not(0) != 1 || Not(1) != 0 {
		t.Fatalf("Not(0)=%d Not(1)=%d, want 1 and 0", Not(0), Not(1))
	}
}

func TestIsZero(t *testing.T) {
	pairs(t, func(a, _ uint64) {
		got := IsZero(a)
		isBit(t, "IsZero", got)
		if got != toBit(a == 0) {
			t.Fatalf("IsZero(%#x) = %d", a, got)
		}
	})
}

func TestEq(t *testing.T) {
	pairs(t, func(a, b uint64) {
		got := Eq(a, b)
		isBit(t, "Eq", got)
		if got != toBit(a == b) {
			t.Fatalf("Eq(%#x, %#x) = %d", a, b, got)
		}
	})
}

// Less is the unsigned comparison. The 1<<63 edge values catch an
// implementation that accidentally compares as signed.
func TestLess(t *testing.T) {
	pairs(t, func(a, b uint64) {
		got := Less(a, b)
		isBit(t, "Less", got)
		if got != toBit(a < b) {
			t.Fatalf("Less(%#x, %#x) = %d", a, b, got)
		}
	})
}

func TestSelect(t *testing.T) {
	pairs(t, func(x, y uint64) {
		if got := Select(1, x, y); got != x {
			t.Fatalf("Select(1, %#x, %#x) = %#x, want x", x, y, got)
		}
		if got := Select(0, x, y); got != y {
			t.Fatalf("Select(0, %#x, %#x) = %#x, want y", x, y, got)
		}
	})
}

func randWords(r *rand.Rand, n int) []uint64 {
	w := make([]uint64, n)
	for i := range w {
		w[i] = r.Uint64()
	}
	return w
}

func TestCondCopyWords(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for _, n := range []int{0, 1, 2, 7, 64} {
		for _, c := range []Bit{0, 1} {
			src := randWords(r, n)
			dst := randWords(r, n)
			orig := append([]uint64(nil), dst...)
			srcOrig := append([]uint64(nil), src...)

			CondCopyWords(c, dst, src)

			for i := range dst {
				want := orig[i]
				if c == 1 {
					want = src[i]
				}
				if dst[i] != want {
					t.Fatalf("n=%d c=%d: dst[%d] = %#x, want %#x", n, c, i, dst[i], want)
				}
				if src[i] != srcOrig[i] {
					t.Fatalf("n=%d c=%d: src[%d] was modified", n, c, i)
				}
			}
		}
	}
}

func TestCondSwapWords(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for _, n := range []int{0, 1, 2, 7, 64} {
		for _, c := range []Bit{0, 1} {
			a := randWords(r, n)
			b := randWords(r, n)
			a0 := append([]uint64(nil), a...)
			b0 := append([]uint64(nil), b...)

			CondSwapWords(c, a, b)

			for i := range a {
				wantA, wantB := a0[i], b0[i]
				if c == 1 {
					wantA, wantB = b0[i], a0[i]
				}
				if a[i] != wantA || b[i] != wantB {
					t.Fatalf("n=%d c=%d: index %d = (%#x, %#x), want (%#x, %#x)",
						n, c, i, a[i], b[i], wantA, wantB)
				}
			}
		}
	}
}

// Swapping a slice with itself must leave it unchanged (aliasing case
// that a naive XOR-swap gets wrong only if it is written incorrectly).
func TestCondSwapWordsAliased(t *testing.T) {
	a := []uint64{1, 2, 3}
	CondSwapWords(1, a, a)
	if a[0] != 1 || a[1] != 2 || a[2] != 3 {
		t.Fatalf("self swap changed the slice: %v", a)
	}
}

// Length is public, so a mismatch is a programming error and must
// panic rather than silently copying a prefix.
func TestWordsLengthMismatchPanics(t *testing.T) {
	for name, f := range map[string]func(){
		"CondCopyWords": func() { CondCopyWords(1, make([]uint64, 2), make([]uint64, 3)) },
		"CondSwapWords": func() { CondSwapWords(1, make([]uint64, 3), make([]uint64, 2)) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("%s did not panic on length mismatch", name)
				}
			}()
			f()
		}()
	}
}

// These run in every inner loop of sort/stash/scan, so they must not
// allocate.
func TestNoAllocations(t *testing.T) {
	a := make([]uint64, 8)
	b := make([]uint64, 8)
	var sink uint64
	allocs := testing.AllocsPerRun(100, func() {
		CondCopyWords(1, a, b)
		CondSwapWords(1, a, b)
		sink += Select(Eq(sink, 3)|Less(sink, 9)|IsZero(sink), 1, 2)
	})
	if allocs != 0 {
		t.Fatalf("allocations per run = %v, want 0", allocs)
	}
	_ = sink
}

// branchFree lists the scalar functions that tools/ctcheck.sh
// disassembles and requires to contain no conditional branch.
// Referencing them as values keeps standalone symbols in the test
// binary even when the calls above are inlined.
var branchFree = []any{
	Bit.Mask, Not, IsZero, Eq, Less, Select,
}

func TestBranchFreeListIsReferenced(t *testing.T) {
	if len(branchFree) == 0 {
		t.Fatal("branchFree list is empty")
	}
}

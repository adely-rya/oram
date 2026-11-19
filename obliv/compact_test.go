package obliv

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
	"unsafe"

	"github.com/adely-rya/oram/ct"
)

// identity returns n records whose Payload is their original position,
// so the output tells us where every element came from.
func identity(n int) []rec {
	xs := make([]rec, n)
	for i := range xs {
		xs[i] = rec{Key: uint64(i) * 7, Payload: uint64(i)}
	}
	return xs
}

func randMarks(r *rand.Rand, n int, pOne float64) []ct.Bit {
	m := make([]ct.Bit, n)
	for i := range m {
		if r.Float64() < pOne {
			m[i] = 1
		}
	}
	return m
}

// checkCompacted fails unless got (the result of compacting identity(n)
// under marks) puts exactly the marked elements first, in their original
// order, and is a permutation of the input.
func checkCompacted(t *testing.T, marks []ct.Bit, got []rec) {
	t.Helper()
	n := len(marks)
	var want []uint64
	for i, m := range marks {
		if m == 1 {
			want = append(want, uint64(i))
		}
	}
	for k, w := range want {
		if got[k].Payload != w {
			t.Fatalf("n=%d marks=%v: position %d holds element %d, want %d (marked elements must come first, in order)",
				n, marks, k, got[k].Payload, w)
		}
	}
	seen := make([]bool, n)
	for _, g := range got {
		if g.Payload >= uint64(n) || seen[g.Payload] {
			t.Fatalf("n=%d marks=%v: output is not a permutation of the input", n, marks)
		}
		if g.Key != g.Payload*7 {
			t.Fatalf("n=%d: element %d was torn (key and payload separated)", n, g.Payload)
		}
		seen[g.Payload] = true
	}
}

func TestCompactRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(10, 10))
	sizes := []int{}
	for n := 0; n <= 300; n++ {
		sizes = append(sizes, n)
	}
	sizes = append(sizes, 1023, 1024, 1025, 4097)
	for _, n := range sizes {
		for _, p := range []float64{0, 0.1, 0.5, 0.9, 1} {
			marks := randMarks(r, n, p)
			xs := identity(n)
			Compact(xs, marks, recOps)
			checkCompacted(t, marks, xs)
		}
	}
}

// Compact never looks at the elements, only at the marks, so trying every
// mark pattern for a given n checks every possible input of that length.
func TestCompactAllMarkPatterns(t *testing.T) {
	for n := 1; n <= 14; n++ {
		marks := make([]ct.Bit, n)
		for pattern := 0; pattern < 1<<n; pattern++ {
			for i := range marks {
				marks[i] = ct.Bit(pattern >> i & 1)
			}
			xs := identity(n)
			Compact(xs, marks, recOps)
			checkCompacted(t, marks, xs)
		}
	}
}

func TestCompactDoesNotModifyMarks(t *testing.T) {
	r := rand.New(rand.NewPCG(11, 11))
	marks := randMarks(r, 100, 0.5)
	before := slices.Clone(marks)
	Compact(identity(100), marks, recOps)
	if !slices.Equal(marks, before) {
		t.Fatal("Compact modified the marks slice")
	}
}

func TestCompactLengthMismatchPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Compact did not panic when len(marks) != len(xs)")
		}
	}()
	Compact(identity(4), make([]ct.Bit, 3), recOps)
}

// swapTrace records the position pairs passed to CondSwap.
func swapTrace(xs []rec, marks []ct.Bit) [][2]int {
	base := uintptr(unsafe.Pointer(unsafe.SliceData(xs)))
	size := unsafe.Sizeof(rec{})
	pos := func(p *rec) int { return int((uintptr(unsafe.Pointer(p)) - base) / size) }
	var tr [][2]int
	ops := Ops[rec]{
		Less: recLess,
		CondSwap: func(c ct.Bit, a, b *rec) {
			tr = append(tr, [2]int{pos(a), pos(b)})
			recSwap(c, a, b)
		},
	}
	Compact(xs, marks, ops)
	return tr
}

// Obliviousness: which positions are (conditionally) swapped must depend
// only on n, not on the marks.
func TestCompactTraceDependsOnlyOnLength(t *testing.T) {
	r := rand.New(rand.NewPCG(12, 12))
	for _, n := range []int{0, 1, 2, 3, 5, 8, 13, 31, 64, 100, 257} {
		patterns := map[string][]ct.Bit{
			"none":   make([]ct.Bit, n),
			"all":    make([]ct.Bit, n),
			"first":  make([]ct.Bit, n),
			"last":   make([]ct.Bit, n),
			"random": randMarks(r, n, 0.5),
		}
		for i := 0; i < n; i++ {
			patterns["all"][i] = 1
		}
		if n > 0 {
			patterns["first"][0] = 1
			patterns["last"][n-1] = 1
		}

		ref := swapTrace(identity(n), patterns["none"])
		for name, marks := range patterns {
			if tr := swapTrace(identity(n), marks); !slices.Equal(tr, ref) {
				t.Fatalf("n=%d: marks %q produced a different swap trace", n, name)
			}
		}
		for _, p := range ref {
			if p[0] < 0 || p[1] >= n || p[0] >= p[1] {
				t.Fatalf("n=%d: bad pair %v", n, p)
			}
		}
	}
}

func TestCompactNoAllocations(t *testing.T) {
	r := rand.New(rand.NewPCG(13, 13))
	xs := identity(1000)
	marks := randMarks(r, 1000, 0.5)
	allocs := testing.AllocsPerRun(10, func() { Compact(xs, marks, recOps) })
	if allocs != 0 {
		t.Fatalf("Compact allocated %v times per run, want 0", allocs)
	}
}

func BenchmarkCompact(b *testing.B) {
	for _, n := range []int{1 << 10, 1 << 14, 1 << 18} {
		marks := randMarks(rand.New(rand.NewPCG(14, 14)), n, 0.5)
		src := identity(n)
		xs := make([]rec, n)
		for _, th := range benchThreads() {
			b.Run(strconv.Itoa(n)+"/threads="+strconv.Itoa(th), func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					copy(xs, src)
					Compact(xs, marks, recOps, Threads(th))
				}
			})
		}
	}
}

func TestCompactParallelMatchesSerial(t *testing.T) {
	r := rand.New(rand.NewPCG(21, 21))
	for _, pc := range parConfigs {
		for _, n := range parSizes {
			for _, prob := range []float64{0, 0.3, 0.5, 1} {
				marks := randMarks(r, n, prob)
				want := identity(n)
				Compact(want, marks, recOps)
				got := identity(n)
				Compact(got, marks, recOps, pc.opts...)
				if !slices.Equal(got, want) {
					t.Fatalf("%s n=%d p=%.1f: parallel Compact differs from serial Compact", pc.name, n, prob)
				}
			}
		}
	}
}

// Every mark pattern for small n, with the smallest MinSpan the code
// allows, so every parallel branch (including the n <= 2 guard) runs.
func TestCompactParallelAllMarkPatterns(t *testing.T) {
	for n := 1; n <= 12; n++ {
		marks := make([]ct.Bit, n)
		for pattern := 0; pattern < 1<<n; pattern++ {
			for i := range marks {
				marks[i] = ct.Bit(pattern >> i & 1)
			}
			want := identity(n)
			Compact(want, marks, recOps)
			got := identity(n)
			Compact(got, marks, recOps, Threads(4), MinSpan(1))
			if !slices.Equal(got, want) {
				t.Fatalf("n=%d marks=%v: parallel Compact differs from serial Compact", n, marks)
			}
		}
	}
}

func TestCompactParallelTouchesSamePairs(t *testing.T) {
	r := rand.New(rand.NewPCG(25, 25))
	for _, n := range pairTestSizes {
		marksA, marksB := randMarks(r, n, 0.5), randMarks(r, n, 0.9)
		checkSamePairs(t, "Compact", n,
			func() []rec { return identity(n) },
			func(xs []rec, ops Ops[rec]) { Compact(xs, marksA, ops) },
			func(xs []rec, ops Ops[rec]) { Compact(xs, marksB, ops, pairTestOpts...) },
		)
	}
}

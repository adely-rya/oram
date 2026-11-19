package obliv

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
	"unsafe"

	"github.com/adely-rya/oram/ct"
)

// rec is the element type used by the tests: a key to sort on and a
// payload that lets us check the output is a permutation of the input.
type rec struct {
	Key     uint64
	Payload uint64
}

func recLess(a, b *rec) ct.Bit { return ct.Less(a.Key, b.Key) }

func recSwap(c ct.Bit, a, b *rec) {
	m := c.Mask()
	t := (a.Key ^ b.Key) & m
	a.Key ^= t
	b.Key ^= t
	t = (a.Payload ^ b.Payload) & m
	a.Payload ^= t
	b.Payload ^= t
}

func randRecs(r *rand.Rand, n int, keyRange uint64) []rec {
	xs := make([]rec, n)
	for i := range xs {
		xs[i] = rec{Key: r.Uint64N(keyRange), Payload: uint64(i)}
	}
	return xs
}

// checkSorted fails unless got is ascending by Key and is a permutation
// of in (compared as multisets of (Key, Payload)).
func checkSorted(t *testing.T, in, got []rec) {
	t.Helper()
	for i := 1; i < len(got); i++ {
		if got[i-1].Key > got[i].Key {
			t.Fatalf("n=%d: not sorted at %d: %d > %d", len(got), i, got[i-1].Key, got[i].Key)
		}
	}
	cmp := func(a, b rec) int {
		if a.Key != b.Key {
			if a.Key < b.Key {
				return -1
			}
			return 1
		}
		switch {
		case a.Payload < b.Payload:
			return -1
		case a.Payload > b.Payload:
			return 1
		}
		return 0
	}
	want := slices.Clone(in)
	slices.SortFunc(want, cmp)
	have := slices.Clone(got)
	slices.SortFunc(have, cmp)
	if !slices.Equal(want, have) {
		t.Fatalf("n=%d: output is not a permutation of the input", len(got))
	}
}

// Every length up to 300 covers all the non-power-of-two split shapes;
// the larger ones cover sizes just around powers of two.
func TestSortRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	sizes := []int{}
	for n := 0; n <= 300; n++ {
		sizes = append(sizes, n)
	}
	sizes = append(sizes, 1023, 1024, 1025, 4097)
	for _, n := range sizes {
		for _, keyRange := range []uint64{1 << 62, 4} { // distinct-ish and many duplicates
			in := randRecs(r, n, keyRange)
			got := slices.Clone(in)
			Sort(got, recLess, recSwap)
			checkSorted(t, in, got)
		}
	}
}

func TestSortPresortedAndReversed(t *testing.T) {
	for _, n := range []int{1, 2, 3, 17, 64, 100} {
		asc := make([]rec, n)
		desc := make([]rec, n)
		for i := range asc {
			asc[i] = rec{Key: uint64(i), Payload: uint64(i)}
			desc[i] = rec{Key: uint64(n - i), Payload: uint64(i)}
		}
		for _, in := range [][]rec{asc, desc} {
			got := slices.Clone(in)
			Sort(got, recLess, recSwap)
			checkSorted(t, in, got)
		}
	}
}

// Zero-one principle: a comparator network sorts every input iff it
// sorts every 0/1 input. Exhausting all 2^n 0/1 inputs therefore proves
// the network correct for that n, not just for the inputs we tried.
func TestSortZeroOnePrinciple(t *testing.T) {
	for n := 1; n <= 16; n++ {
		xs := make([]rec, n)
		for mask := 0; mask < 1<<n; mask++ {
			ones := 0
			for i := range xs {
				xs[i] = rec{Key: uint64(mask >> i & 1)}
				ones += mask >> i & 1
			}
			Sort(xs, recLess, recSwap)
			for i := range xs {
				want := uint64(0)
				if i >= n-ones {
					want = 1
				}
				if xs[i].Key != want {
					t.Fatalf("n=%d input=%0*b: position %d = %d", n, n, mask, i, xs[i].Key)
				}
			}
		}
	}
}

// trace records which pair of positions every Less and CondSwap call
// touched. Positions are recovered from the pointers the sort passes in.
type trace struct {
	base  uintptr
	less  [][2]int
	swaps [][2]int
}

func (tr *trace) pos(p *rec) int {
	return int((uintptr(unsafe.Pointer(p)) - tr.base) / unsafe.Sizeof(rec{}))
}

func tracedFuncs(tr *trace) recFuncs {
	return recFuncs{
		less: func(a, b *rec) ct.Bit {
			tr.less = append(tr.less, [2]int{tr.pos(a), tr.pos(b)})
			return recLess(a, b)
		},
		swap: func(c ct.Bit, a, b *rec) {
			tr.swaps = append(tr.swaps, [2]int{tr.pos(a), tr.pos(b)})
			recSwap(c, a, b)
		},
	}
}

func runTraced(xs []rec) *trace {
	tr := &trace{base: uintptr(unsafe.Pointer(unsafe.SliceData(xs)))}
	f := tracedFuncs(tr)
	Sort(xs, f.less, f.swap)
	return tr
}

// Obliviousness: the sequence of compared/swapped positions must depend
// only on n. We compare inputs that drive the data-dependent outcomes as
// far apart as possible (all equal, ascending, descending, random).
func TestSortTraceDependsOnlyOnLength(t *testing.T) {
	r := rand.New(rand.NewPCG(2, 2))
	for _, n := range []int{0, 1, 2, 3, 5, 8, 13, 31, 64, 100, 257} {
		inputs := map[string][]rec{
			"equal":  make([]rec, n),
			"asc":    make([]rec, n),
			"desc":   make([]rec, n),
			"random": randRecs(r, n, 1<<62),
		}
		for i := 0; i < n; i++ {
			inputs["asc"][i].Key = uint64(i)
			inputs["desc"][i].Key = uint64(n - i)
		}

		ref := runTraced(inputs["equal"])
		for name, in := range inputs {
			tr := runTraced(in)
			if !slices.Equal(tr.swaps, ref.swaps) || !slices.Equal(tr.less, ref.less) {
				t.Fatalf("n=%d: %s input produced a different access trace", n, name)
			}
		}

		// Every CondSwap must be preceded by a Less on the same pair, and
		// every pair must be two distinct in-range positions.
		if len(ref.less) != len(ref.swaps) {
			t.Fatalf("n=%d: %d Less calls but %d CondSwap calls", n, len(ref.less), len(ref.swaps))
		}
		for k, p := range ref.swaps {
			if p[0] < 0 || p[1] >= n || p[0] == p[1] {
				t.Fatalf("n=%d: bad pair %v", n, p)
			}
			l := ref.less[k]
			if l != p && l != [2]int{p[1], p[0]} {
				t.Fatalf("n=%d: Less on %v but CondSwap on %v", n, l, p)
			}
		}
	}
}

// The number of comparators of a bitonic network is a public function of
// n; pin it for powers of two, where it has the closed form
// (n/4)·log2(n)·(log2(n)+1).
func TestSortComparatorCount(t *testing.T) {
	for k := 1; k <= 12; k++ {
		n := 1 << k
		want := n * k * (k + 1) / 4
		got := len(runTraced(make([]rec, n)).swaps)
		if got != want {
			t.Fatalf("n=%d: %d comparators, want %d", n, got, want)
		}
	}
}

func TestSortNoAllocations(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 3))
	xs := randRecs(r, 1000, 1<<62)
	allocs := testing.AllocsPerRun(10, func() { Sort(xs, recLess, recSwap) })
	if allocs != 0 {
		t.Fatalf("Sort allocated %v times per run, want 0", allocs)
	}
}

func BenchmarkSort(b *testing.B) {
	for _, n := range []int{1 << 10, 1 << 14, 1 << 18} {
		src := randRecs(rand.New(rand.NewPCG(4, 4)), n, 1<<62)
		xs := make([]rec, n)
		for _, th := range benchThreads() {
			b.Run(strconv.Itoa(n)+"/threads="+strconv.Itoa(th), func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					copy(xs, src)
					Sort(xs, recLess, recSwap, Threads(th))
				}
			})
		}
	}
}

// The parallel version runs the same network as the serial one, so the
// output must be identical, not merely also sorted.
func TestSortParallelMatchesSerial(t *testing.T) {
	r := rand.New(rand.NewPCG(20, 20))
	for _, pc := range parConfigs {
		for _, n := range parSizes {
			in := randRecs(r, n, 16) // many duplicates: equal keys expose ordering differences
			want := slices.Clone(in)
			Sort(want, recLess, recSwap)
			got := slices.Clone(in)
			Sort(got, recLess, recSwap, pc.opts...)
			if !slices.Equal(got, want) {
				t.Fatalf("%s n=%d: parallel Sort differs from serial Sort", pc.name, n)
			}
		}
	}
}

func TestSortParallelTouchesSamePairs(t *testing.T) {
	r := rand.New(rand.NewPCG(22, 22))
	for _, n := range pairTestSizes {
		checkSamePairs(t, "Sort", n,
			func() []rec { return randRecs(r, n, 1<<62) },
			func(xs []rec, f recFuncs) { Sort(xs, f.less, f.swap) },
			func(xs []rec, f recFuncs) { Sort(xs, f.less, f.swap, pairTestOpts...) },
		)
	}
}

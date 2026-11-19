package obliv

import (
	"math"
	"slices"
	"strconv"
	"testing"
	"unsafe"

	"github.com/adely-rya/oram/ct"
	"github.com/adely-rya/oram/rng"
)

func testRand(b byte) *rng.Rand {
	var s [32]byte
	s[0] = b
	return rng.NewSeeded(s)
}

// *rng.Rand is what production code passes; make sure it satisfies the
// interface Shuffle asks for.
var _ Rand = (*rng.Rand)(nil)

func TestShuffleIsPermutation(t *testing.T) {
	r := testRand(1)
	sizes := []int{}
	for n := 0; n <= 300; n++ {
		sizes = append(sizes, n)
	}
	sizes = append(sizes, 1023, 1024, 1025, 4097)
	for _, n := range sizes {
		xs := identity(n)
		Shuffle(xs, recOps, r)
		seen := make([]bool, n)
		for _, x := range xs {
			if x.Payload >= uint64(n) || seen[x.Payload] {
				t.Fatalf("n=%d: output is not a permutation of the input", n)
			}
			if x.Key != x.Payload*7 {
				t.Fatalf("n=%d: element %d was torn", n, x.Payload)
			}
			seen[x.Payload] = true
		}
	}
}

func permIndex(xs []rec) string {
	b := make([]byte, len(xs))
	for i, x := range xs {
		b[i] = byte('0' + x.Payload)
	}
	return string(b)
}

func factorial(n int) int {
	f := 1
	for i := 2; i <= n; i++ {
		f *= i
	}
	return f
}

// Every permutation must be equally likely. For small n we can count all
// n! outcomes and run a chi-square test. The threshold is the p = 1e-6
// critical value, approximated by the Wilson–Hilferty formula, so a
// correct shuffle essentially never fails while a biased one (e.g. one
// that never moves the first element) fails at once.
func TestShuffleIsUniform(t *testing.T) {
	r := testRand(2)
	for _, n := range []int{2, 3, 4, 5} {
		perms := factorial(n)
		trials := 2000 * perms
		counts := map[string]int{}
		for i := 0; i < trials; i++ {
			xs := identity(n)
			Shuffle(xs, recOps, r)
			counts[permIndex(xs)]++
		}
		if len(counts) != perms {
			t.Fatalf("n=%d: saw %d distinct permutations, want %d", n, len(counts), perms)
		}
		expected := float64(trials) / float64(perms)
		chi2 := 0.0
		for _, c := range counts {
			d := float64(c) - expected
			chi2 += d * d / expected
		}
		k := float64(perms - 1)
		const z = 4.753 // standard normal quantile for p = 1e-6
		crit := k * math.Pow(1-2/(9*k)+z*math.Sqrt(2/(9*k)), 3)
		if chi2 > crit {
			t.Fatalf("n=%d: chi-square %.1f > %.1f, permutations are not uniform", n, chi2, crit)
		}
	}
}

// markHalf must mark exactly ceil(n/2) positions, and every position must
// be equally likely to be marked.
func TestMarkHalf(t *testing.T) {
	r := testRand(3)
	for n := 1; n <= 40; n++ {
		marks := make([]ct.Bit, n)
		markHalf(marks, r)
		if got := countMarks(marks, 0, n); got != uint64((n+1)/2) {
			t.Fatalf("n=%d: marked %d positions, want %d", n, got, (n+1)/2)
		}
	}

	const n, trials = 7, 70_000
	var hits [n]int
	marks := make([]ct.Bit, n)
	for i := 0; i < trials; i++ {
		markHalf(marks, r)
		for j, m := range marks {
			hits[j] += int(m)
		}
	}
	p := 4.0 / 7.0
	sd := math.Sqrt(trials * p * (1 - p))
	for j, h := range hits {
		if math.Abs(float64(h)-trials*p) > 6*sd {
			t.Fatalf("position %d marked %d times in %d trials, want about %.0f", j, h, trials, trials*p)
		}
	}
}

// Obliviousness: the swapped positions depend only on n; the randomness
// and the data only decide whether each swap happens.
func TestShuffleTraceDependsOnlyOnLength(t *testing.T) {
	for _, n := range []int{0, 1, 2, 3, 5, 8, 13, 64, 100} {
		trace := func(seed byte) [][2]int {
			xs := identity(n)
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
			Shuffle(xs, ops, testRand(seed))
			return tr
		}
		ref := trace(10)
		for seed := byte(11); seed < 20; seed++ {
			if !slices.Equal(trace(seed), ref) {
				t.Fatalf("n=%d: seed %d produced a different swap trace", n, seed)
			}
		}
	}
}

func TestShuffleIsReproducibleWithSeed(t *testing.T) {
	a, b := identity(100), identity(100)
	Shuffle(a, recOps, testRand(4))
	Shuffle(b, recOps, testRand(4))
	if !slices.Equal(a, b) {
		t.Fatal("the same seed produced different shuffles")
	}
}

// Shuffle needs one scratch array of n marks; it must not allocate more.
func TestShuffleAllocations(t *testing.T) {
	xs := identity(1000)
	r := testRand(5)
	allocs := testing.AllocsPerRun(10, func() { Shuffle(xs, recOps, r) })
	if allocs > 1 {
		t.Fatalf("Shuffle allocated %v times per run, want at most 1", allocs)
	}
}

func BenchmarkShuffle(b *testing.B) {
	for _, n := range []int{1 << 10, 1 << 14, 1 << 18} {
		xs := identity(n)
		for _, th := range benchThreads() {
			b.Run(strconv.Itoa(n)+"/threads="+strconv.Itoa(th), func(b *testing.B) {
				r := testRand(6)
				for i := 0; i < b.N; i++ {
					Shuffle(xs, recOps, r, Threads(th))
				}
			})
		}
	}
}

func TestShuffleParallelIsPermutation(t *testing.T) {
	for _, pc := range parConfigs {
		for _, n := range parSizes {
			xs := identity(n)
			Shuffle(xs, recOps, testRand(byte(n)), pc.opts...)
			seen := make([]bool, n)
			for _, x := range xs {
				if x.Payload >= uint64(n) || seen[x.Payload] || x.Key != x.Payload*7 {
					t.Fatalf("%s n=%d: output is not a permutation of the input", pc.name, n)
				}
				seen[x.Payload] = true
			}
		}
	}
}

// Forking happens in a fixed order before the children run, so a seeded
// parallel run must be reproducible despite the goroutines.
func TestShuffleParallelIsReproducibleWithSeed(t *testing.T) {
	a, b := identity(1000), identity(1000)
	Shuffle(a, recOps, testRand(7), Threads(8), MinSpan(4))
	Shuffle(b, recOps, testRand(7), Threads(8), MinSpan(4))
	if !slices.Equal(a, b) {
		t.Fatal("the same seed produced different parallel shuffles")
	}
}

// The forked generators must not break uniformity. MinSpan 4 makes n = 5
// and 6 take the parallel path at the top level.
func TestShuffleParallelIsUniform(t *testing.T) {
	r := testRand(8)
	for _, n := range []int{4, 5, 6} {
		perms := factorial(n)
		trials := 1000 * perms
		counts := map[string]int{}
		for i := 0; i < trials; i++ {
			xs := identity(n)
			Shuffle(xs, recOps, r.Fork(), Threads(2), MinSpan(4))
			counts[permIndex(xs)]++
		}
		if len(counts) != perms {
			t.Fatalf("n=%d: saw %d distinct permutations, want %d", n, len(counts), perms)
		}
		expected := float64(trials) / float64(perms)
		chi2 := 0.0
		for _, c := range counts {
			d := float64(c) - expected
			chi2 += d * d / expected
		}
		k := float64(perms - 1)
		crit := k * math.Pow(1-2/(9*k)+4.753*math.Sqrt(2/(9*k)), 3)
		if chi2 > crit {
			t.Fatalf("n=%d: chi-square %.1f > %.1f, permutations are not uniform", n, chi2, crit)
		}
	}
}

func TestShuffleParallelTouchesSamePairs(t *testing.T) {
	for _, n := range pairTestSizes {
		checkSamePairs(t, "Shuffle", n,
			func() []rec { return identity(n) },
			func(xs []rec, ops Ops[rec]) { Shuffle(xs, ops, testRand(1)) },
			func(xs []rec, ops Ops[rec]) { Shuffle(xs, ops, testRand(2), pairTestOpts...) },
		)
	}
}

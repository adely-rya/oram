package twotier

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"

	"github.com/adely-rya/oram/ct"
)

// counterKernels returns the values of useAVX2 to test: the scalar kernel
// always, the AVX2 kernel when it is built and the CPU has AVX2.
func counterKernels() []bool {
	if avx2Available() {
		return []bool{false, true}
	}
	return []bool{false}
}

func kernelName(avx2 bool) string {
	if avx2 {
		return "avx2"
	}
	return "scalar"
}

// withKernel makes new CounterScans use the given kernel until the test ends.
func withKernel(t testing.TB, avx2 bool) {
	old := useAVX2
	useAVX2 = avx2
	t.Cleanup(func() { useAVX2 = old })
}

// splitModes are the ways Lookup can divide its work: as keySplit decides
// (by entries when there are more goroutines than bins), always by bins,
// always by entries.
var splitModes = []string{"auto", "bins", "entries"}

// withSplit makes new CounterScans divide their work as mode says until the
// test ends.
func withSplit(t testing.TB, mode string) {
	old := keySplit
	switch mode {
	case "bins":
		keySplit = func(int, int) bool { return false }
	case "entries":
		keySplit = func(int, int) bool { return true }
	}
	t.Cleanup(func() { keySplit = old })
}

// referenceCounterScan is the specification of CounterScan.Lookup: LookupAll
// with the visit function its doc comment gives (PMCHAIN's scan before
// CounterScan existed).
func referenceCounterScan(tb *Table, entries []uint64, base uint64, c CounterMatch) {
	tb.LookupAll(len(entries)/2, func(j int) uint64 { return entries[2*j] }, func(j int, slot *Item, match ct.Bit) {
		ctr := &entries[2*j+1]
		slot.Value[c.IndexWord] = ct.Select(match, base+uint64(j), slot.Value[c.IndexWord])
		slot.Value[c.CounterWord] = ct.Select(match, *ctr, slot.Value[c.CounterWord])
		slot.Meta |= uint64(match) * c.Matched
		*ctr += uint64(match)
	})
}

// counterCase is one random table and position map.
type counterCase struct {
	p       Params
	prfSeed byte
	c       CounterMatch
	entries []uint64 // (key, counter) pairs
	base    uint64
}

// newCounterCase draws a case from r. Every real item's key is in the
// position map, except for about one in eight; the position map also has
// keys that are in no item. Dummies carry keys of the position map (they
// must not match), and key 0 (that of fillers and padding lanes) is in the
// position map. Bins are sized for an average load equal to BinSize, as
// PMCHAIN does, so that tier 1 overflows and tier 2 is exercised.
func newCounterCase(r *rand.Rand) (counterCase, []Item) {
	binSize := []int{3, 4, 12, 64}[r.IntN(4)]
	n := 1 + r.IntN(600)
	valueWords := 2 + r.IntN(4)
	perm := r.Perm(valueWords)
	cc := counterCase{
		p:       Params{Bins: (n + binSize - 1) / binSize, BinSize: binSize, ValueWords: valueWords},
		prfSeed: byte(r.IntN(256)),
		c:       CounterMatch{IndexWord: perm[0], CounterWord: perm[1], Matched: 1 << r.IntN(8)},
		base:    r.Uint64N(1 << 40),
	}

	keys := r.Perm(4 * n) // distinct; key 0 is among them
	var entryKeys []uint64
	items := make([]Item, n)
	for i := range items {
		it := &items[i]
		it.Key = uint64(keys[i])
		it.Real = 1
		if r.IntN(4) == 0 {
			it.Real = 0
		}
		it.Meta = r.Uint64()
		it.Value = make([]uint64, valueWords)
		for j := range it.Value {
			it.Value[j] = r.Uint64()
		}
		if it.Real == 0 || r.IntN(8) != 0 {
			entryKeys = append(entryKeys, it.Key)
		}
	}
	for _, k := range keys[n : 2*n] { // keys of no item
		if r.IntN(2) == 0 {
			entryKeys = append(entryKeys, uint64(k))
		}
	}
	if !slices.Contains(entryKeys, 0) {
		entryKeys = append(entryKeys, 0)
	}
	r.Shuffle(len(entryKeys), func(i, j int) { entryKeys[i], entryKeys[j] = entryKeys[j], entryKeys[i] })
	for _, k := range entryKeys {
		ctr := r.Uint64N(1000)
		if r.IntN(16) == 0 {
			ctr = math.MaxUint64 - r.Uint64N(2) // the increment wraps around
		}
		cc.entries = append(cc.entries, k, ctr)
	}
	return cc, items
}

// table builds the case's table with the given items and threads; two calls
// with the same items give identical tables (fixed PRF key).
func (cc counterCase) table(t testing.TB, items []Item, threads int) (*Table, error) {
	p := cc.p
	p.Threads = threads
	tb := newTable(p, len(items), testPRF(t, p.Bins, cc.prfSeed))
	return tb, tb.build(items, swapSlots)
}

// counterScanInChunks runs a CounterScan over entries split at random
// points (empty chunks included), with base following the split.
func counterScanInChunks(r *rand.Rand, tb *Table, entries []uint64, base uint64, c CounterMatch) {
	s := tb.BeginCounterScan(c)
	n := len(entries) / 2
	cuts := []int{0, n}
	for range r.IntN(5) {
		cuts = append(cuts, r.IntN(n+1))
	}
	slices.Sort(cuts)
	for i := 1; i < len(cuts); i++ {
		lo, hi := cuts[i-1], cuts[i]
		s.Lookup(entries[2*lo:2*hi], base+uint64(lo))
	}
	s.Finish()
}

func sameSlots(a, b *Table) error {
	for j := range a.slots {
		x, y := &a.slots[j], &b.slots[j]
		if x.binIndex != y.binIndex || x.item.Key != y.item.Key || x.item.Real != y.item.Real ||
			x.item.Meta != y.item.Meta || !slices.Equal(x.item.Value, y.item.Value) {
			return fmt.Errorf("slot %d: got %+v, want %+v", j, *x, *y)
		}
	}
	return nil
}

// secondBatch returns n items for a later batch over the same position
// map: keys drawn from the position map (some repeated, so later copies are
// dummies) or outside it.
func secondBatch(r *rand.Rand, cc counterCase, n int) []Item {
	items := make([]Item, n)
	seen := map[uint64]bool{}
	for i := range items {
		it := &items[i]
		it.Key = cc.entries[2*r.IntN(len(cc.entries)/2)]
		if r.IntN(8) == 0 {
			it.Key = 1<<50 + r.Uint64N(1<<20) // not in the position map
		}
		it.Real = 1
		if r.IntN(4) == 0 || seen[it.Key] {
			it.Real = 0
		}
		seen[it.Key] = seen[it.Key] || it.Real == 1
		it.Meta = r.Uint64()
		it.Value = make([]uint64, cc.p.ValueWords)
		for j := range it.Value {
			it.Value[j] = r.Uint64()
		}
	}
	return items
}

// countMatches counts the slots of a tier that hold a real item whose key
// is in the position map, i.e. the slots a scan matches.
func countMatches(tb *Table, tier int, entries []uint64) int {
	keys := map[uint64]bool{}
	for j := 0; j < len(entries); j += 2 {
		keys[entries[j]] = true
	}
	nbM := tb.p.Bins * tb.p.BinSize
	count := 0
	for j := tier * nbM; j < (tier+1)*nbM; j++ {
		if it := &tb.slots[j].item; it.Real == 1 && keys[it.Key] {
			count++
		}
	}
	return count
}

// CounterScan, with either kernel, any number of threads and any split
// into Lookup calls, leaves the table and the counters exactly as the
// reference (LookupAll with the visit function) does, over two batches
// (the second sees the counters advanced by the first).
func TestCounterScanMatchesLookupAll(t *testing.T) {
	var matches [2]int // per tier, over all reference runs
	runs := 0
	for seed := range uint64(60) {
		r := rand.New(rand.NewPCG(seed, 0xc0))
		cc, items1 := newCounterCase(r)
		items2 := secondBatch(r, cc, len(items1))

		// The reference, serially.
		wantEntries := slices.Clone(cc.entries)
		var want [2]*Table
		for batch, items := range [][]Item{items1, items2} {
			tb, err := cc.table(t, items, 1)
			if err != nil {
				t.Fatalf("seed %d: %v; pick another seed", seed, err)
			}
			for tier := range 2 {
				matches[tier] += countMatches(tb, tier, wantEntries)
			}
			referenceCounterScan(tb, wantEntries, cc.base, cc.c)
			want[batch] = tb
		}

		for _, avx2 := range counterKernels() {
			withKernel(t, avx2)
			for _, mode := range splitModes {
				withSplit(t, mode)
				for _, threads := range []int{1, 3, 4, 8} {
					entries := slices.Clone(cc.entries)
					for batch, items := range [][]Item{items1, items2} {
						tb, err := cc.table(t, items, threads)
						if err != nil {
							t.Fatal(err)
						}
						counterScanInChunks(r, tb, entries, cc.base, cc.c)
						if err := sameSlots(tb, want[batch]); err != nil {
							t.Fatalf("seed %d %s split=%s threads=%d batch %d (M=%d, %d bins): %v", seed, kernelName(avx2), mode, threads, batch, cc.p.BinSize, cc.p.Bins, err)
						}
					}
					if !slices.Equal(entries, wantEntries) {
						t.Fatalf("seed %d %s split=%s threads=%d: counters differ from the reference", seed, kernelName(avx2), mode, threads)
					}
					runs++
				}
			}
		}
	}
	t.Logf("kernels %v (default %s); %d runs; matches in the reference: %d in tier 1, %d in tier 2",
		counterKernels(), CounterScanKernel(), runs, matches[0], matches[1])
	if matches[0] == 0 || matches[1] == 0 {
		t.Fatal("no match in some tier; the test would prove nothing there")
	}
}

// Obliviousness of CounterScan: the kernel is called, for every entry, on
// the entry's tier-1 bin and then its tier-2 bin, and on nothing else. So the
// memory touched is the same as LookupAll's and depends only on the stored
// keys and the PRF key: two tables with different requests give the same
// trace. The trace is recorded through lookup's kernel parameter.
func TestCounterScanTraceDependsOnlyOnKeys(t *testing.T) {
	for seed := range uint64(10) {
		r := rand.New(rand.NewPCG(seed, 0x7a))
		cc, itemsA := newCounterCase(r)
		itemsB := secondBatch(r, cc, len(itemsA))
		g := groupsPerBin(cc.p.BinSize)
		n := len(cc.entries) / 2

		// want: the bins LookupAll visits for each entry, as tier*Bins+b.
		want := make([][]int, n)
		ref, err := cc.table(t, itemsA, 1)
		if err != nil {
			t.Fatal(err)
		}
		ref.LookupAll(n, func(j int) uint64 { return cc.entries[2*j] }, func(j int, slot *Item, _ ct.Bit) {
			pos := (uintptrOf(slot) - uintptrOf(&ref.slots[0].item)) / sizeofSlot()
			if tb := int(pos) / cc.p.BinSize; len(want[j]) == 0 || want[j][len(want[j])-1] != tb {
				want[j] = append(want[j], tb)
			}
		})

		for _, avx2 := range counterKernels() {
			kernel := matchBinScalar
			if avx2 {
				kernel = matchBinAVX2
			}
			for _, mode := range splitModes[1:] {
				withSplit(t, mode)
				for _, threads := range []int{1, 4} {
					trace := func(items []Item) [][]int {
						tb, err := cc.table(t, items, threads)
						if err != nil {
							t.Fatal(err)
						}
						s := tb.BeginCounterScan(cc.c)
						got := make([][]int, n) // got[j] is appended to by one goroutine at a time
						s.lookup(slices.Clone(cc.entries), 0, func(lanes []laneGroup, key, index, counter uint64) uint64 {
							if len(lanes) != g {
								t.Errorf("kernel given %d lane groups, want %d", len(lanes), g)
							}
							got[index] = append(got[index], laneOffset(t, s, &lanes[0])/g)
							return kernel(lanes, key, index, counter)
						})
						s.Finish()
						return got
					}
					a, b := trace(itemsA), trace(itemsB)
					if !slices.EqualFunc(a, want, slices.Equal) {
						t.Fatalf("seed %d %s split=%s threads=%d: bins differ from LookupAll's", seed, kernelName(avx2), mode, threads)
					}
					if !slices.EqualFunc(b, want, slices.Equal) {
						t.Fatalf("seed %d %s split=%s threads=%d: bins depend on the requests", seed, kernelName(avx2), mode, threads)
					}
				}
			}
		}
	}
}

// The kernels against a lane-by-lane specification, with values chosen to
// catch mask mistakes: keys and data of all ones, several matches in one
// bin (outside the precondition, but the kernel must still be exact), real
// set on non-matching lanes and cleared on matching ones.
func TestCounterKernels(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 0x11))
	special := []uint64{0, 1, math.MaxUint64, 1 << 63, math.MaxUint64 - 1}
	word := func() uint64 {
		if r.IntN(3) == 0 {
			return special[r.IntN(len(special))]
		}
		return r.Uint64()
	}
	for range 2000 {
		lanes := make([]laneGroup, 1+r.IntN(20))
		key, index, counter := word(), word(), word()
		for i := range lanes {
			lg := &lanes[i]
			for l := range laneCount {
				lg.key[l] = word()
				if r.IntN(4) == 0 {
					lg.key[l] = key
				}
				lg.real[l] = 0
				if r.IntN(2) == 0 {
					lg.real[l] = math.MaxUint64
				}
				lg.index[l], lg.counter[l], lg.hit[l] = word(), word(), word()
			}
		}
		want := slices.Clone(lanes)
		var wantFound uint64
		for i := range want {
			lg := &want[i]
			for l := range laneCount {
				if lg.real[l] != 0 && lg.key[l] == key {
					lg.index[l], lg.counter[l], lg.hit[l] = index, counter, math.MaxUint64
					wantFound = 1
				}
			}
		}
		for _, avx2 := range counterKernels() {
			kernel := matchBinScalar
			if avx2 {
				kernel = matchBinAVX2
			}
			got := slices.Clone(lanes)
			if found := kernel(got, key, index, counter); found != wantFound || !slices.Equal(got, want) {
				t.Fatalf("%s: found %d (want %d); lanes equal: %v", kernelName(avx2), found, wantFound, slices.Equal(got, want))
			}
		}
	}
}

func TestCounterScanMisuse(t *testing.T) {
	r := rand.New(rand.NewPCG(4, 4))
	cc, items := newCounterCase(r)
	tb, err := cc.table(t, items, 2)
	if err != nil {
		t.Fatal(err)
	}
	mustPanic := func(name string, f func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s did not panic", name)
			}
		}()
		f()
	}
	mustPanic("IndexWord == CounterWord", func() { tb.BeginCounterScan(CounterMatch{IndexWord: 1, CounterWord: 1}) })
	mustPanic("CounterWord out of range", func() { tb.BeginCounterScan(CounterMatch{IndexWord: 0, CounterWord: cc.p.ValueWords}) })
	s := tb.BeginCounterScan(cc.c)
	mustPanic("second BeginCounterScan", func() { tb.BeginCounterScan(cc.c) })
	mustPanic("Extract before Finish", func() { tb.Extract(newOutputs(len(items), cc.p.ValueWords)) })
	mustPanic("odd entries", func() { s.Lookup([]uint64{1, 2, 3}, 0) })
	s.Lookup(cc.entries, 0)
	s.Finish()
	mustPanic("second Finish", s.Finish)
	mustPanic("Lookup after Finish", func() { s.Lookup(cc.entries, 0) })
	tb.Extract(newOutputs(len(items), cc.p.ValueWords)) // fine after Finish
}

func newOutputs(n, valueWords int) []Item {
	out := make([]Item, n)
	for i := range out {
		out[i].Value = make([]uint64, valueWords)
	}
	return out
}

// laneOffset returns the index of lane group p in the scan's table: in
// lanes, or (when the work is split by entries) in one goroutine's copy.
func laneOffset(t *testing.T, s *CounterScan, p *laneGroup) int {
	for _, lanes := range append([][]laneGroup{s.lanes}, s.priv...) {
		lo := uintptrOf(&lanes[0])
		if a := uintptrOf(p); a >= lo && a < lo+uintptr(len(lanes))*sizeofLaneGroup() {
			return int((a - lo) / sizeofLaneGroup())
		}
	}
	t.Errorf("kernel given lanes outside the scan's tables")
	return -1
}

func uintptrOf[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }
func sizeofSlot() uintptr           { return unsafe.Sizeof(slot{}) }
func sizeofLaneGroup() uintptr      { return unsafe.Sizeof(laneGroup{}) }

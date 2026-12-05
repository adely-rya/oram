package twotier

import (
	"cmp"
	"crypto/aes"
	"errors"
	"math/rand/v2"
	"slices"
	"sync/atomic"
	"testing"
	"unsafe"

	"github.com/adely-rya/oram/ct"
)

// testPRF returns a PRF with a fixed AES key, so that two tables can be
// built with the same bin assignment.
func testPRF(t testing.TB, bins int, seed byte) prf {
	t.Helper()
	key := [16]byte{seed}
	block, err := aes.NewCipher(key[:])
	if err != nil {
		t.Fatal(err)
	}
	return prf{block: block, bins: uint64(bins)}
}

// snoopyParams are the sizes Snoopy uses for a batch of n requests.
func snoopyParams(n, valueWords int) Params {
	bins := (n*10000000 + 22377985 - 1) / 22377985 // ceil(n / 2.2377985)
	return Params{Bins: max(bins, 1), BinSize: 12, ValueWords: valueWords}
}

// randomItems returns n items with distinct keys for the real ones; about
// a quarter are dummies, all with key 0.
func randomItems(r *rand.Rand, n, valueWords int) []Item {
	items := make([]Item, n)
	for i := range items {
		it := &items[i]
		it.Key = uint64(1000 + i)
		it.Real = 1
		if r.IntN(4) == 0 {
			it.Key, it.Real = 0, 0
		}
		it.Meta = r.Uint64()
		it.Value = make([]uint64, valueWords)
		for j := range it.Value {
			it.Value[j] = r.Uint64()
		}
	}
	return items
}

type itemHeader struct {
	key, meta, value0 uint64
}

func sortedHeaders(items []Item) []itemHeader {
	var hs []itemHeader
	for _, it := range items {
		if it.Real == 1 {
			hs = append(hs, itemHeader{it.Key, it.Meta, it.Value[0]})
		}
	}
	slices.SortFunc(hs, func(a, b itemHeader) int {
		return cmp.Or(cmp.Compare(a.key, b.key), cmp.Compare(a.meta, b.meta), cmp.Compare(a.value0, b.value0))
	})
	return hs
}

// Invariants of a built table: every table slot of bin b has binIndex b,
// every real item is in exactly one table slot, and a real item is in
// tier t, bin b only if its tier-t PRF value is b. Small bins make tier 1
// overflow often, so tier 2 is exercised.
func TestBuildInvariants(t *testing.T) {
	const valueWords = 2
	r := rand.New(rand.NewPCG(1, 1))
	for _, binSize := range []int{2, 3, 4, 12} {
		inTier2 := 0
		for _, n := range []int{0, 1, 2, 5, 31, 64, 257} {
			for trial := range 20 {
				items := randomItems(r, n, valueWords)
				p := snoopyParams(n, valueWords)
				p.BinSize = binSize
				f := testPRF(t, p.Bins, byte(trial))
				tb := newTable(p, n, f)
				err := tb.build(items, swapSlots)
				if errors.Is(err, ErrOverflow) {
					continue // possible with tiny bins
				}
				if err != nil {
					t.Fatal(err)
				}
				var placed []Item
				for tier, domain := range []uint64{domainTier1, domainTier2} {
					for b := range p.Bins {
						start := (tier*p.Bins + b) * binSize
						for _, s := range tb.slots[start : start+binSize] {
							if s.binIndex != uint64(b) {
								t.Fatalf("M=%d n=%d: tier %d bin %d holds binIndex %d", binSize, n, tier, b, s.binIndex)
							}
							if s.item.Real == 0 {
								continue
							}
							if got := f.binIndex(domain, s.item.Key, new([16]byte)); got != uint64(b) {
								t.Fatalf("M=%d n=%d: key %d in tier %d bin %d, PRF says %d", binSize, n, s.item.Key, tier, b, got)
							}
							if tier == 1 {
								inTier2++
							}
							placed = append(placed, s.item)
						}
					}
				}
				if !slices.Equal(sortedHeaders(placed), sortedHeaders(items)) {
					t.Fatalf("M=%d n=%d: real items in the tables differ from the input", binSize, n)
				}
			}
		}
		if binSize < 12 && inTier2 == 0 {
			t.Fatalf("M=%d: no item reached tier 2", binSize)
		}
		t.Logf("M=%d: %d items in tier 2", binSize, inTier2)
	}
}

// Lookup + Extract implement a batch of reads and writes against a map:
// Meta bit 0 is the write flag, bit 1 is set by visit on a match.
// Dummies never match; Extract returns every real item followed by zeros.
func TestLookupExtractRoundTrip(t *testing.T) {
	const valueWords = 3
	r := rand.New(rand.NewPCG(2, 2))
	for _, binSize := range []int{3, 12} { // 3: many items are found in tier 2
		for _, n := range []int{0, 1, 7, 64, 300} {
			for range 5 {
				// The dataset: keys 1000.. (some requested), plus keys never requested.
				stored := map[uint64][]uint64{}
				for k := uint64(1000); k < uint64(1000+n+50); k++ {
					stored[k] = []uint64{r.Uint64(), r.Uint64(), r.Uint64()}
				}
				items := randomItems(r, n, valueWords)
				for i := range items {
					items[i].Meta = r.Uint64N(2) // write flag
				}
				want := map[uint64][]uint64{} // expected output value per real key
				after := map[uint64][]uint64{}
				for k, v := range stored {
					after[k] = slices.Clone(v)
				}
				for _, it := range items {
					if it.Real == 0 {
						continue
					}
					want[it.Key] = slices.Clone(stored[it.Key])
					if it.Meta == 1 {
						after[it.Key] = slices.Clone(it.Value)
					}
				}

				p := snoopyParams(n, valueWords)
				p.BinSize = binSize
				tb, err := Build(items, p)
				if errors.Is(err, ErrOverflow) {
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				for k, v := range stored {
					tb.Lookup(k, func(s *Item, match ct.Bit) {
						write := ct.Bit(s.Meta & 1)
						ct.CondSwapWords(match&write, v, s.Value)
						ct.CondCopyWords(match&ct.Not(write), s.Value, v)
						s.Meta |= uint64(match) << 1
					})
				}
				// Dummies have key 0, which is not stored: looking it up must
				// match nothing.
				dummyMatched := false
				tb.Lookup(0, func(s *Item, match ct.Bit) {
					if match == 1 {
						dummyMatched = true
					}
				})
				if dummyMatched {
					t.Fatal("a dummy matched key 0")
				}
				for k, v := range stored {
					if !slices.Equal(v, after[k]) {
						t.Fatalf("n=%d: stored key %d = %v, want %v", n, k, v, after[k])
					}
				}

				out := make([]Item, n)
				for i := range out {
					out[i].Value = make([]uint64, valueWords)
					out[i].Key, out[i].Meta, out[i].Real = 7, 7, 1 // must be overwritten
				}
				tb.Extract(out)
				reals := 0
				for i, it := range out {
					if it.Real == 0 {
						if it.Key != 0 || it.Meta != 0 || slices.ContainsFunc(it.Value, func(w uint64) bool { return w != 0 }) {
							t.Fatalf("n=%d: non-real output %d not cleared: %+v", n, i, it)
						}
						continue
					}
					if i != reals {
						t.Fatalf("n=%d: real output %d after a non-real one", n, i)
					}
					reals++
					if it.Meta>>1 != 1 {
						t.Fatalf("n=%d: key %d was not matched", n, it.Key)
					}
					if !slices.Equal(it.Value, want[it.Key]) {
						t.Fatalf("n=%d: key %d returned %v, want %v", n, it.Key, it.Value, want[it.Key])
					}
				}
				if reals != len(want) {
					t.Fatalf("n=%d: %d real outputs, want %d", n, reals, len(want))
				}
			}
		}
	}
}

// With one slot per bin, many items overflow both tiers.
func TestBuildOverflow(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 3))
	items := randomItems(r, 512, 1)
	_, err := Build(items, Params{Bins: 300, BinSize: 1, ValueWords: 1})
	if !errors.Is(err, ErrOverflow) {
		t.Fatalf("err = %v, want ErrOverflow", err)
	}
}

func TestBuildRejectsBadInput(t *testing.T) {
	items := []Item{{Value: make([]uint64, 2)}}
	for _, p := range []Params{
		{Bins: 0, BinSize: 1, ValueWords: 2},
		{Bins: 1, BinSize: 0, ValueWords: 2},
		{Bins: 1 << 62, BinSize: 1, ValueWords: 2},
		{Bins: 4, BinSize: 4, ValueWords: 3}, // wrong value length
	} {
		if _, err := Build(items, p); err == nil {
			t.Fatalf("Build accepted %+v", p)
		}
	}
	many := make([]Item, 9)
	for i := range many {
		many[i].Value = make([]uint64, 1)
	}
	if _, err := Build(many, Params{Bins: 2, BinSize: 2, ValueWords: 1}); err == nil {
		t.Fatal("Build accepted more items than the two tiers hold")
	}
}

// buildTrace builds a table with a fixed PRF and records the position
// pairs passed to CondSwap.
func buildTrace(t *testing.T, items []Item, p Params) [][2]int {
	tb := newTable(p, len(items), testPRF(t, p.Bins, 9))
	base := uintptr(unsafe.Pointer(unsafe.SliceData(tb.slots)))
	size := unsafe.Sizeof(slot{})
	pos := func(s *slot) int { return int((uintptr(unsafe.Pointer(s)) - base) / size) }
	var tr [][2]int
	swap := func(c ct.Bit, a, b *slot) {
		tr = append(tr, [2]int{pos(a), pos(b)})
		swapSlots(c, a, b)
	}
	if err := tb.build(items, swap); err != nil {
		t.Fatal(err)
	}
	return tr
}

// Obliviousness of Build: the swapped positions depend only on the number
// of items and on Params, not on keys, realness or values.
func TestBuildTraceDependsOnlyOnSizes(t *testing.T) {
	r := rand.New(rand.NewPCG(4, 4))
	for _, n := range []int{1, 5, 64, 257} {
		p := snoopyParams(n, 1)
		random := randomItems(r, n, 1)
		allDummy := randomItems(r, n, 1)
		for i := range allDummy {
			allDummy[i].Real = 0
		}
		// Many real items in few bins: find keys that share tier-1 bins.
		f := testPRF(t, p.Bins, 9)
		crowded := randomItems(r, n, 1)
		k := uint64(1 << 40)
		for i := range crowded {
			for f.binIndex(domainTier1, k, new([16]byte)) >= 4 {
				k++
			}
			crowded[i].Key, crowded[i].Real = k, 1
			k++
		}
		ref := buildTrace(t, random, p)
		for name, items := range map[string][]Item{"all dummy": allDummy, "crowded": crowded} {
			if tr := buildTrace(t, items, p); !slices.Equal(tr, ref) {
				t.Fatalf("n=%d: workload %q produced a different swap trace", n, name)
			}
		}
	}
}

// Obliviousness of Lookup: the visited slots depend only on the looked-up
// key and the PRF key, not on the items in the table.
func TestLookupTraceDependsOnlyOnKey(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 5))
	const n = 100
	p := snoopyParams(n, 1)
	trace := func(items []Item) []int {
		tb := newTable(p, n, testPRF(t, p.Bins, 3))
		if err := tb.build(items, swapSlots); err != nil {
			t.Fatal(err)
		}
		base := uintptr(unsafe.Pointer(unsafe.SliceData(tb.slots)))
		size := unsafe.Sizeof(slot{})
		var tr []int
		for k := uint64(1000); k < 1200; k++ {
			tb.Lookup(k, func(s *Item, _ ct.Bit) {
				tr = append(tr, int((uintptr(unsafe.Pointer(s))-base)/size))
			})
		}
		return tr
	}
	a := randomItems(r, n, 1)
	b := randomItems(r, n, 1)
	for i := range b {
		b[i].Key += 50 // a different set of requested keys
	}
	if !slices.Equal(trace(a), trace(b)) {
		t.Fatal("Lookup visited different slots for different table contents")
	}
}

// Extract clears everything about non-real slots. Fillers are zero by
// construction, so the test first writes nonzero junk into every non-real
// slot of the tables (fillers and dummies alike): any non-real slot that
// reaches dst must then be cleared by Extract itself.
func TestExtractClearsNonReal(t *testing.T) {
	r := rand.New(rand.NewPCG(6, 6))
	for _, n := range []int{1, 32, 100} {
		items := randomItems(r, n, 2)
		p := snoopyParams(n, 2)
		tb, err := Build(items, p)
		if err != nil {
			t.Fatal(err)
		}
		for i := range tb.slots[:2*p.Bins*p.BinSize] {
			it := &tb.slots[i].item
			if it.Real == 0 {
				it.Key, it.Meta = 1<<40+uint64(i), 5
				it.Value[0], it.Value[1] = 7, 9
			}
		}
		out := make([]Item, n)
		for i := range out {
			out[i].Value = make([]uint64, 2)
		}
		tb.Extract(out)
		for i, it := range out {
			if it.Real == 0 && (it.Key != 0 || it.Meta != 0 || it.Value[0] != 0 || it.Value[1] != 0) {
				t.Fatalf("n=%d: non-real output %d not cleared: %+v", n, i, it)
			}
		}
	}
}

// visitRecord is one call of a visit function: the key's index, the slot
// (by position) and match.
type visitRecord struct {
	i, slot int
	match   ct.Bit
}

// LookupAll with any number of threads visits exactly the (key, slot)
// pairs that a loop of Lookup visits, with the same match bits, and leaves
// the table and the looked-up values in the same state. Build with Threads
// produces the same table as a serial Build. Run with -race: visit writes
// the slot and the key's value, so a slot or a key visited by two
// goroutines at once is reported.
func TestLookupAllMatchesLookup(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 7))
	const valueWords = 2
	for _, n := range []int{1, 50, 3000} { // 3000: Build's Sort and Compact are long enough to run in parallel
		for _, binSize := range []int{3, 12} {
			items := randomItems(r, n, valueWords)
			for i := range items {
				items[i].Meta = r.Uint64N(2)
			}
			p := snoopyParams(n, valueWords)
			p.BinSize = binSize
			keys := make([]uint64, n+40) // the requested keys and some others
			for i := range keys {
				keys[i] = uint64(1000 + i)
			}
			initial := make([][]uint64, len(keys))
			scratch := make([]uint64, 2*len(keys)+5)
			for i := range initial {
				initial[i] = []uint64{r.Uint64(), r.Uint64()}
			}

			// run builds a table with the given threads and looks up every
			// key, with LookupAll if all is set and a loop of Lookup if not.
			run := func(threads int, all bool) (*Table, [][]uint64, []visitRecord) {
				p := p
				p.Threads = threads
				tb := newTable(p, n, testPRF(t, p.Bins, 9))
				if err := tb.build(items, swapSlots); err != nil {
					t.Fatal("overflow with this seed; pick another")
				}
				values := make([][]uint64, len(keys))
				for i := range values {
					values[i] = slices.Clone(initial[i])
				}
				base := uintptr(unsafe.Pointer(unsafe.SliceData(tb.slots)))
				size := unsafe.Sizeof(slot{})
				perKey := make([][]visitRecord, len(keys)) // only goroutine handling key i appends here
				visit := func(i int, s *Item, match ct.Bit) {
					write := ct.Bit(s.Meta & 1)
					ct.CondSwapWords(match&write, values[i], s.Value)
					ct.CondCopyWords(match&ct.Not(write), s.Value, values[i])
					s.Meta |= uint64(match) << 1
					perKey[i] = append(perKey[i], visitRecord{i, int((uintptr(unsafe.Pointer(s)) - base) / size), match})
				}
				if all && threads%2 == 1 {
					tb.LookupAll(len(keys), func(i int) uint64 { return keys[i] }, visit)
				} else if all {
					// LookupAllWith with a reused work area that is longer than
					// needed and holds leftovers of an earlier call.
					// 前の呼び出しの残りが入った、必要より長い作業領域を使い回す。
					for j := range scratch {
						scratch[j] = r.Uint64()
					}
					tb.LookupAllWith(scratch, len(keys), func(i int) uint64 { return keys[i] }, visit)
				} else {
					for i, k := range keys {
						tb.Lookup(k, func(s *Item, match ct.Bit) { visit(i, s, match) })
					}
				}
				var visits []visitRecord
				for _, v := range perKey {
					visits = append(visits, v...)
				}
				slices.SortFunc(visits, func(a, b visitRecord) int {
					return cmp.Or(cmp.Compare(a.i, b.i), cmp.Compare(a.slot, b.slot))
				})
				return tb, values, visits
			}

			wantTable, wantValues, wantVisits := run(1, false)
			for _, threads := range []int{1, 2, 3, 8} {
				tb, values, visits := run(threads, true)
				if !slices.Equal(visits, wantVisits) {
					t.Fatalf("n=%d M=%d threads=%d: LookupAll visited different (key, slot) pairs than Lookup", n, binSize, threads)
				}
				if !slices.EqualFunc(values, wantValues, slices.Equal) {
					t.Fatalf("n=%d M=%d threads=%d: looked-up values differ", n, binSize, threads)
				}
				for j := range tb.slots {
					a, b := &tb.slots[j], &wantTable.slots[j]
					if a.binIndex != b.binIndex || a.item.Key != b.item.Key || a.item.Real != b.item.Real ||
						a.item.Meta != b.item.Meta || !slices.Equal(a.item.Value, b.item.Value) {
						t.Fatalf("n=%d M=%d threads=%d: slot %d differs from the serial run", n, binSize, threads, j)
					}
				}
			}
		}
	}
}

// LookupAll with more threads than bins, and with no keys.
func TestLookupAllEdges(t *testing.T) {
	items := randomItems(rand.New(rand.NewPCG(8, 8)), 2, 1)
	tb, err := Build(items, Params{Bins: 1, BinSize: 4, ValueWords: 1, Threads: 8})
	if err != nil {
		t.Fatal(err)
	}
	tb.LookupAll(0, func(int) uint64 { panic("no keys") }, func(int, *Item, ct.Bit) { panic("no keys") })
	matched := 0
	tb.LookupAll(2, func(i int) uint64 { return items[i].Key }, func(_ int, _ *Item, m ct.Bit) { matched += int(m) })
	want := int(items[0].Real + items[1].Real)
	if matched != want {
		t.Fatalf("matched %d, want %d", matched, want)
	}
	if _, err := Build(items, Params{Bins: 1, BinSize: 4, ValueWords: 1, Threads: -1}); err == nil {
		t.Fatal("negative Threads accepted")
	}
}

// Build with Threads really runs its swaps on several goroutines at once
// (a Build that ignored Threads would pass TestLookupAllMatchesLookup).
func TestBuildWithThreadsRunsConcurrently(t *testing.T) {
	items := randomItems(rand.New(rand.NewPCG(10, 10)), 3000, 1)
	p := snoopyParams(len(items), 1)
	p.Threads = 4
	var active, overlaps atomic.Int32
	swap := func(c ct.Bit, a, b *slot) {
		if active.Add(1) > 1 {
			overlaps.Add(1)
		}
		swapSlots(c, a, b)
		active.Add(-1)
	}
	tb := newTable(p, len(items), testPRF(t, p.Bins, 11))
	if err := tb.build(items, swap); err != nil {
		t.Fatal(err)
	}
	if overlaps.Load() == 0 {
		t.Fatal("Build with Threads(4) never swapped on two goroutines at once")
	}
}

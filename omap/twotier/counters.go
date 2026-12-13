package twotier

import (
	"fmt"
	"slices"

	"github.com/adely-rya/oram/ct"
)

// CounterMatch is what a CounterScan writes into a slot whose item matches a
// looked-up entry. This is the work of PMCHAIN's position map scan (C++
// sonic_omap pmchain, the mutator of o2th): copy the entry's index and
// counter into the request and advance the counter.
type CounterMatch struct {
	IndexWord   int    // Value word that receives the entry's index
	CounterWord int    // Value word that receives the entry's counter, before the increment
	Matched     uint64 // ORed into Meta
}

// CounterScan is LookupAll with a fixed visit function, the one of
// CounterMatch, so that it can run on a layout of the table made for it:
// four slots side by side, for AVX2 (counters_simd_amd64.go; used when
// built with GOEXPERIMENT=simd and run on a CPU with AVX2) or for a scalar
// loop (otherwise). CounterScanKernel reports which.
//
// Usage: BeginCounterScan, then Lookup once per range of entries, then
// Finish. The table's slots are brought up to date only by Finish; the table
// must not be used in between (Extract panics).
type CounterScan struct {
	t       *Table
	c       CounterMatch
	threads int  // goroutines that own bins: min(Threads, Bins)
	avx2    bool // fixed at Begin
	// split is set when the entries, not the bins, are divided among
	// Params.Threads goroutines (see keySplit); goroutine w then works on
	// its own copy priv[w] of lanes, merged into lanes by Finish.
	split bool
	priv  [][]laneGroup
	// lanes is the table (both tiers) in groups of four slots. Bin b of
	// tier tier is lanes[(tier*Bins+b)*G : (tier*Bins+b+1)*G] with G =
	// ceil(BinSize/4); the last group of a bin is padded with non-real
	// lanes when BinSize is not a multiple of four.
	lanes []laneGroup
	bins  []uint64 // scratch for the bins of one Lookup
}

const laneCount = 4

// laneGroup holds what the scan reads and writes of four slots. real is the
// slot's Real as a mask (0 or all ones); hit is the OR of the match masks,
// applied to Meta by Finish.
type laneGroup struct {
	key, real, index, counter, hit [laneCount]uint64
}

// keySplit decides, at BeginCounterScan, how Lookup divides its work among
// Params.Threads goroutines.
//
// By bins (false), as LookupAll does: goroutine w owns a range of bins and
// visits the entries whose bin is in it. At most Bins goroutines can work, so
// a batch of at most BinSize requests (one bin) scans the whole position map
// on one goroutine; and every goroutine reads every entry's bin to find its
// own.
//
// By entries (true, the default): goroutine w takes a contiguous range of
// entries and visits their bins in its own copy of the table; Finish merges
// the copies. Every goroutine works whatever the number of bins, at the cost
// of one copy of the table (Bins * 2 * BinSize * 40 bytes) per goroutine.
// Measured on an i9-14900K (4 threads, 2^20 entries, AVX2): 16.9 against 62
// ns/entry at 1 bin, 18.7 against 24.7 at 16 bins, 24.0 against 26.0 at 256.
//
// Tests replace it.
var keySplit = func(bins, threads int) bool { return true }

// useAVX2 selects the kernel of new CounterScans. It is set at start-up
// (counters_simd_amd64.go); tests flip it to compare the two kernels.
var useAVX2 = avx2Available()

// CounterScanKernel returns the kernel a CounterScan uses: "avx2" or
// "scalar".
func CounterScanKernel() string {
	if useAVX2 {
		return "avx2"
	}
	return "scalar"
}

// BeginCounterScan copies the table into the scan's layout. It takes time
// linear in the table size, not in the number of entries looked up, so a
// scan in many ranges costs it only once.
func (t *Table) BeginCounterScan(c CounterMatch) *CounterScan {
	w := t.p.ValueWords
	if c.IndexWord < 0 || c.IndexWord >= w || c.CounterWord < 0 || c.CounterWord >= w || c.IndexWord == c.CounterWord {
		panic(fmt.Sprintf("twotier: CounterMatch %+v with %d value words", c, w))
	}
	if t.counterScan {
		panic("twotier: a CounterScan is already open")
	}
	t.counterScan = true
	g := groupsPerBin(t.p.BinSize)
	s := &CounterScan{
		t:       t,
		c:       c,
		threads: min(t.p.threads(), t.p.Bins),
		avx2:    useAVX2,
		lanes:   make([]laneGroup, 2*t.p.Bins*g),
		split:   keySplit(t.p.Bins, t.p.threads()),
	}
	s.forEachOwnedBin(func(tb int) {
		m := t.p.BinSize
		for k := range m {
			it := &t.slots[tb*m+k].item
			lg := &s.lanes[tb*g+k/laneCount]
			l := k % laneCount
			lg.key[l] = it.Key
			lg.real[l] = it.Real.Mask()
			lg.index[l] = it.Value[c.IndexWord]
			lg.counter[l] = it.Value[c.CounterWord]
		}
	})
	if s.split {
		s.priv = make([][]laneGroup, t.p.threads())
		forEachThread(len(s.priv), func(w int) { s.priv[w] = slices.Clone(s.lanes) })
	}
	return s
}

// Lookup looks up len(entries)/2 entries. Entry j is the pair
// (entries[2j], entries[2j+1]) = (key, counter), and its index is base+j.
// For every entry it does what LookupAll does with this visit function:
//
//	func(j int, slot *Item, match ct.Bit) {
//		slot.Value[IndexWord] = ct.Select(match, base+j, slot.Value[IndexWord])
//		slot.Value[CounterWord] = ct.Select(match, entries[2j+1], slot.Value[CounterWord])
//		slot.Meta |= uint64(match) * Matched
//		entries[2j+1] += uint64(match)
//	}
//
// The bins read are the same: the entry's bin in each tier, a function of
// its key and the PRF key only, every slot of it, all tier-1 bins of the
// call before any tier-2 bin.
//
// The result is the same provided the real items of the table have distinct
// keys (Lookup's precondition). If two real items in one bin had the key of
// an entry, the visit function above would increment the counter twice and
// give the second slot the incremented value; this method increments once
// per bin and gives both slots the counter as it was on entering the bin.
//
// All calls of one scan together must look up distinct keys, as one call of
// LookupAll must.
func (s *CounterScan) Lookup(entries []uint64, base uint64) {
	kernel := matchBinScalar
	if s.avx2 {
		kernel = matchBinAVX2
	}
	s.lookup(entries, base, kernel)
}

// binKernel does the work of one entry on one bin: for every slot of lanes
// whose item is real and has key, copy (index, counter) into it and set its
// hit mask. It returns 1 if some slot matched and 0 otherwise. Every lane
// must be read and written the same way whatever the data.
type binKernel func(lanes []laneGroup, key, index, counter uint64) uint64

// lookup is Lookup with the kernel as a parameter, so that tests can record
// the bins it is called on.
func (s *CounterScan) lookup(entries []uint64, base uint64, kernel binKernel) {
	if len(entries)%2 != 0 {
		panic(fmt.Sprintf("twotier: %d entry words, want (key, counter) pairs", len(entries)))
	}
	if s.lanes == nil {
		panic("twotier: Lookup on a finished CounterScan")
	}
	if s.split {
		s.lookupSplit(entries, base, kernel)
		return
	}
	t := s.t
	n := len(entries) / 2
	if cap(s.bins) < n {
		s.bins = make([]uint64, n)
	}
	bins := s.bins[:n]
	g := groupsPerBin(t.p.BinSize)
	threads := s.threads
	for tier, domain := range []uint64{domainTier1, domainTier2} {
		forEachThread(threads, func(w int) {
			lo, hi := w*n/threads, (w+1)*n/threads
			buf := new([16]byte)
			for j := lo; j < hi; j++ {
				bins[j] = t.prf.binIndex(domain, entries[2*j], buf)
			}
		})
		// As in LookupAll, goroutine w handles the entries whose bin is
		// in its range [first, last). The branch is on the bin, which the
		// adversary sees anyway (see LookupAll).
		forEachThread(threads, func(w int) {
			first := uint64(w * t.p.Bins / threads)
			last := uint64((w + 1) * t.p.Bins / threads)
			tierStart := tier * t.p.Bins
			for j, b := range bins {
				if b < first || b >= last {
					continue
				}
				start := (tierStart + int(b)) * g
				lanes := s.lanes[start : start+g]
				key, ctr := entries[2*j], entries[2*j+1]
				entries[2*j+1] = ctr + kernel(lanes, key, base+uint64(j), ctr)
			}
		})
	}
}

// lookupSplit is lookup with the entries divided among the goroutines: each
// takes a contiguous range of entries and, for each, visits its tier-1 bin
// and then its tier-2 bin in its own copy of the table, the same bins in the
// same order as lookup (and LookupAll). Which goroutine visits a bin depends
// only on the entry's index. The entries' keys are distinct, so a slot
// matches in at most one copy, and the counter of an entry is only touched
// by the goroutine that has the entry.
func (s *CounterScan) lookupSplit(entries []uint64, base uint64, kernel binKernel) {
	t := s.t
	n := len(entries) / 2
	g := groupsPerBin(t.p.BinSize)
	workers := len(s.priv)
	forEachThread(workers, func(w int) {
		lanes := s.priv[w]
		buf := new([16]byte)
		for j := w * n / workers; j < (w+1)*n/workers; j++ {
			key, ctr := entries[2*j], entries[2*j+1]
			for tier, domain := range [2]uint64{domainTier1, domainTier2} {
				start := (tier*t.p.Bins + int(t.prf.binIndex(domain, key, buf))) * g
				ctr += kernel(lanes[start:start+g], key, base+uint64(j), ctr)
			}
			entries[2*j+1] = ctr
		}
	})
}

// Finish writes the results back into the table's slots and closes the scan.
func (s *CounterScan) Finish() {
	t := s.t
	if !t.counterScan || s.lanes == nil {
		panic("twotier: Finish of a closed CounterScan")
	}
	g := groupsPerBin(t.p.BinSize)
	s.forEachOwnedBin(func(tb int) {
		if s.split {
			// Take each lane from the copy whose hit mask is set (at most
			// one), with masks: every copy is read whatever the data.
			for i := tb * g; i < (tb+1)*g; i++ {
				lg := &s.lanes[i]
				for _, priv := range s.priv {
					p := &priv[i]
					for l := range laneCount {
						m := p.hit[l]
						lg.index[l] ^= (lg.index[l] ^ p.index[l]) & m
						lg.counter[l] ^= (lg.counter[l] ^ p.counter[l]) & m
						lg.hit[l] |= m
					}
				}
			}
		}
		m := t.p.BinSize
		for k := range m {
			it := &t.slots[tb*m+k].item
			lg := &s.lanes[tb*g+k/laneCount]
			l := k % laneCount
			it.Value[s.c.IndexWord] = lg.index[l]
			it.Value[s.c.CounterWord] = lg.counter[l]
			it.Meta |= lg.hit[l] & s.c.Matched
		}
	})
	s.lanes, s.priv = nil, nil
	t.counterScan = false
}

// forEachOwnedBin calls f with every bin of both tiers, numbered tier*Bins+b,
// on the goroutine that owns b in Lookup, so that each goroutine finds its
// bins in its own cache.
func (s *CounterScan) forEachOwnedBin(f func(tb int)) {
	bins, threads := s.t.p.Bins, s.threads
	forEachThread(threads, func(w int) {
		for tier := range 2 {
			for b := w * bins / threads; b < (w+1)*bins/threads; b++ {
				f(tier*bins + b)
			}
		}
	})
}

func groupsPerBin(binSize int) int { return (binSize + laneCount - 1) / laneCount }

// matchBinScalar is the binKernel for CPUs without AVX2. Padding lanes have
// real = 0 and never match.
func matchBinScalar(lanes []laneGroup, key, index, counter uint64) uint64 {
	var found uint64
	for i := range lanes {
		lg := &lanes[i]
		for l := range laneCount {
			m := ct.Eq(lg.key[l], key).Mask() & lg.real[l]
			lg.index[l] ^= (lg.index[l] ^ index) & m
			lg.counter[l] ^= (lg.counter[l] ^ counter) & m
			lg.hit[l] |= m
			found |= m
		}
	}
	return found & 1
}

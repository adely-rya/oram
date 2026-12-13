// Package twotier is the oblivious two-tier hash table of Chan, Guo, Lin and
// Shi ("Oblivious Hashing Revisited", ASIACRYPT 2017, Section 3), used by
// Snoopy's subORAM and by SONIC's O2TH (its subORAM and PMCHAIN's position
// map).
//
// The usage pattern is the same everywhere: Build a table over a batch of
// items (requests), Lookup every element of a dataset in it, letting the
// caller's visit function act on the matching slot, then Extract the items.
// The access pattern of Build and Extract depends only on the number of
// items and on Params; that of Lookup only on the looked-up key and a PRF
// key that is fresh for every Build.
//
// Layout of the slots (M = BinSize, nbM = Bins*M, n = number of items):
//
//	slots[0 : nbM]        tier-1 table; bin b is slots[b*M : (b+1)*M]
//	slots[nbM : nbM+n]    tier-1 overflow = tier-2 input
//	slots[nbM : 2nbM]     tier-2 table (after tier 2 is placed)
//	slots[2nbM : 2nbM+n]  tier-2 overflow; any real item there is ErrOverflow
package twotier

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"sync"

	"github.com/adely-rya/oram/ct"
	"github.com/adely-rya/oram/obliv"
)

// ErrOverflow reports that some real item fit in neither tier. Chan et al.
// show this happens with negligible probability for suitable Params and
// retry Build with a fresh key (Section 3.1, Remark 1); whether to retry is
// the caller's choice.
var ErrOverflow = errors.New("twotier: an item overflowed both tiers")

// Item is one element placed in the table. All fields are secret.
type Item struct {
	// Key is at most 64 bits: a constraint of this package for now.
	// Longer keys must not be hashed down to fit, since a collision would
	// make two keys share one value. binIndex packs the key and the tier
	// into a single 16-byte AES block, which also relies on this size.
	// SONIC's O2TH has the same limit (an integral key type).
	Key uint64
	// Real is 0 for a dummy: it is placed like a filler (after every real
	// item of its bin, so it never takes a real item's slot) and never
	// matches a Lookup.
	Real ct.Bit
	// Meta is carried through untouched for the caller (Snoopy keeps the
	// write flag here, for example).
	Meta  uint64
	Value []uint64 // ValueWords words
}

// Params sizes the table. They are public and chosen by the caller: Snoopy
// uses Bins = ceil(n/2.2377985), BinSize = 12; SONIC uses BinSize = 64,
// Bins = n/64. Chan et al. take BinSize = 5x the mean bin load.
type Params struct {
	Bins       int // bins per tier
	BinSize    int // slots per bin
	ValueWords int // length of Item.Value
	// Threads is the number of goroutines Build, LookupAll and Extract may
	// use; 0 or 1 runs serially.
	Threads int
}

// threads returns p.Threads, with 0 (the zero value) meaning 1.
func (p Params) threads() int { return max(p.Threads, 1) }

func (p Params) validate() error {
	if p.Bins <= 0 || p.BinSize <= 0 || p.ValueWords < 0 || p.Threads < 0 {
		return fmt.Errorf("twotier: invalid params %+v", p)
	}
	// The sort key is bin<<1 | notReal, so a bin number needs to fit in 63
	// bits; 2^62 leaves a margin.
	if uint64(p.Bins) >= 1<<62 {
		return fmt.Errorf("twotier: %d bins is too many", p.Bins)
	}
	// slots has 2*nbM + n ≤ 4*nbM entries (Build checks n ≤ 2*nbM).
	hi, lo := bits.Mul64(uint64(p.Bins), uint64(p.BinSize))
	if hi != 0 || lo > math.MaxInt/4 {
		return fmt.Errorf("twotier: %d bins of %d slots is too large", p.Bins, p.BinSize)
	}
	return nil
}

// slot is one position of the table: an item, or a filler (Real = 0, zero
// Key) that makes every bin receive at least BinSize elements.
type slot struct {
	// binIndex is the index of the bin this element wants to be in: the
	// current tier's PRF of the key for an item, the bin it was added to
	// fill for a filler. It is secret (it reveals where a key went), so it
	// is only compared and swapped in constant time, never used as an
	// index. After place, the table part holds binIndex == position / BinSize.
	binIndex uint64
	item     Item
}

func swapSlots(c ct.Bit, a, b *slot) {
	m := c.Mask()
	swap := func(x, y *uint64) {
		t := (*x ^ *y) & m
		*x ^= t
		*y ^= t
	}
	swap(&a.binIndex, &b.binIndex)
	swap(&a.item.Key, &b.item.Key)
	swap((*uint64)(&a.item.Real), (*uint64)(&b.item.Real))
	swap(&a.item.Meta, &b.item.Meta)
	ct.CondSwapWords(c, a.item.Value, b.item.Value)
}

// lessByBin orders by bin and, within a bin, real items before non-real
// ones (fillers and dummies), so that a bin overflows with fillers first.
func lessByBin(a, b *slot) ct.Bit {
	return ct.Less(a.binIndex<<1|uint64(ct.Not(a.item.Real)), b.binIndex<<1|uint64(ct.Not(b.item.Real)))
}

// prf maps keys to bins. The AES key is fresh for every Build, so where a
// key lands is unrelated across tables. AES is constant-time only with the
// hardware instructions (AES-NI on amd64, the crypto extensions on arm64),
// which the evaluation platform (SEV-SNP, amd64) has.
type prf struct {
	block cipher.Block
	bins  uint64
}

const (
	domainTier1 = 1
	domainTier2 = 2
)

func newPRF(bins int) (prf, error) {
	var key [16]byte
	if _, err := rand.Read(key[:]); err != nil {
		return prf{}, err
	}
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return prf{}, err
	}
	return prf{block: block, bins: uint64(bins)}, nil
}

// binIndex maps (domain, key) into [0, bins). It takes the high 64 bits of a
// 128-bit product instead of `%`, whose time depends on the operands on
// some CPUs; the bias is at most bins/2^64.
//
// The input block is [key (8 bytes) | domain (8 bytes)], exactly one AES
// block; see Item.Key for the 64-bit key limit this relies on.
//
// buf is the caller's scratch block. A local array would be moved to the
// heap on every call (the compiler cannot see through the cipher.Block
// interface), so callers keep one per goroutine and reuse it.
func (p prf) binIndex(domain, key uint64, buf *[16]byte) uint64 {
	binary.LittleEndian.PutUint64(buf[:8], key)
	binary.LittleEndian.PutUint64(buf[8:], domain)
	p.block.Encrypt(buf[:], buf[:])
	hi, _ := bits.Mul64(binary.LittleEndian.Uint64(buf[:8]), p.bins)
	return hi
}

// Table is a built two-tier hash table.
type Table struct {
	p     Params
	n     int // number of items given to Build
	prf   prf
	slots []slot
	marks []ct.Bit // scratch for Compact
	// counterScan is set between BeginCounterScan and Finish, while the
	// slots are out of date.
	counterScan bool
}

// Build places items into a new table. Items are copied; the caller's
// slices are not retained. Every Value must be p.ValueWords long (a public
// length, checked with a branch).
//
// Build is a single attempt: it returns ErrOverflow if a real item fits in
// neither tier.
func Build(items []Item, p Params) (*Table, error) {
	if err := p.validate(); err != nil {
		return nil, err
	}
	// Extract returns the items from the two tier tables, so they must have
	// room for all of them.
	if len(items) > 2*p.Bins*p.BinSize {
		return nil, fmt.Errorf("twotier: %d items exceed the %d slots of the two tiers", len(items), 2*p.Bins*p.BinSize)
	}
	for i := range items {
		if len(items[i].Value) != p.ValueWords {
			return nil, fmt.Errorf("twotier: item %d has %d value words, want %d", i, len(items[i].Value), p.ValueWords)
		}
	}
	f, err := newPRF(p.Bins)
	if err != nil {
		return nil, err
	}
	t := newTable(p, len(items), f)
	if err := t.build(items, swapSlots); err != nil {
		return nil, err
	}
	return t, nil
}

func newTable(p Params, n int, f prf) *Table {
	nbM := p.Bins * p.BinSize
	t := &Table{
		p:     p,
		n:     n,
		prf:   f,
		slots: make([]slot, 2*nbM+n),
		marks: make([]ct.Bit, max(nbM+n, 2*nbM)),
	}
	values := make([]uint64, len(t.slots)*p.ValueWords)
	for i := range t.slots {
		t.slots[i].item.Value = values[i*p.ValueWords : (i+1)*p.ValueWords]
	}
	return t
}

// build does the work of Build. swap is a parameter so that tests can
// record the positions it touches.
func (t *Table) build(items []Item, swap obliv.CondSwap[slot]) error {
	n := len(items)
	nbM := t.p.Bins * t.p.BinSize
	buf := new([16]byte) // scratch for binIndex

	// Tier 1: the items, then BinSize fillers for every bin.
	tier1 := t.slots[:nbM+n]
	for i := range items {
		s := &tier1[i]
		s.item.Key, s.item.Real, s.item.Meta = items[i].Key, items[i].Real, items[i].Meta
		copy(s.item.Value, items[i].Value)
		s.binIndex = t.prf.binIndex(domainTier1, s.item.Key, buf)
	}
	t.addFillers(tier1[n:])
	t.place(tier1, swap)

	// Tier 2: the tier-1 overflow (slots[nbM:nbM+n]) rebinned with the
	// tier-2 PRF, then fresh fillers. The non-real elements of the
	// overflow are rebinned too; they sort after the real items of their
	// new bin, so they take no real item's slot.
	tier2 := t.slots[nbM:]
	for i := range n {
		s := &tier2[i]
		s.binIndex = t.prf.binIndex(domainTier2, s.item.Key, buf)
	}
	t.addFillers(tier2[n:])
	t.place(tier2, swap)

	// Count over the whole tier-2 overflow and branch only on the total:
	// a failure is public anyway (Build returns an error).
	var overflow uint64
	for i := 2 * nbM; i < len(t.slots); i++ {
		overflow += uint64(t.slots[i].item.Real)
	}
	if overflow != 0 {
		return ErrOverflow
	}
	return nil
}

// addFillers writes BinSize fillers for each bin, bin 0 first.
func (t *Table) addFillers(fillers []slot) {
	for b := range t.p.Bins {
		for j := range t.p.BinSize {
			s := &fillers[b*t.p.BinSize+j]
			s.binIndex = uint64(b)
			s.item.Key, s.item.Real, s.item.Meta = 0, 0, 0
			clear(s.item.Value)
		}
	}
}

// place arranges xs so that its first Bins*BinSize elements are the table,
// bin b at [b*M, (b+1)*M), and the rest is the overflow (Chan et al.'s
// Placement, Section 3.2).
//
// Every bin has at least M elements because of its fillers, so keeping
// the first M of each bin leaves exactly M per bin. Sorting already put
// the bins in order, so an order-preserving Compact of the kept elements
// gives the table directly; Chan et al. and Snoopy's C++ sort a second
// time instead, with the same table as result, at O(n log^2 n) instead of
// O(n log n) (SONIC uses Compact as here, o2th/build.hpp).
func (t *Table) place(xs []slot, swap obliv.CondSwap[slot]) {
	threads := obliv.Threads(t.p.threads())
	obliv.Sort(xs, lessByBin, swap, threads)
	marks := t.marks[:len(xs)]
	markKept(xs, marks, t.p.BinSize)
	obliv.Compact(xs, marks, swap, threads)
}

// markKept sets marks[i] to 1 for the first binSize elements of each bin
// of the bin-sorted xs and to 0 for the rest (the excess). Counting starts
// at 1 on each bin's first element (Snoopy's C++ starts at 0 for every bin
// but bin 0 and keeps binSize+1; see UPSTREAM_BUGS.md S1).
func markKept(xs []slot, marks []ct.Bit, binSize int) {
	prev := uint64(math.MaxUint64) // equal to no bin
	var count uint64
	for i := range xs {
		first := ct.Not(ct.Eq(xs[i].binIndex, prev))
		count = ct.Select(first, 1, count+1)
		marks[i] = ct.Not(ct.Less(uint64(binSize), count))
		prev = xs[i].binIndex
	}
}

// Lookup calls visit on every slot of key's tier-1 bin and of key's
// tier-2 bin, with match = 1 exactly on the slot holding the real item
// with this key (at most one, as keys of real items must be distinct).
// visit may change the slot's Meta and Value, and nothing else.
//
// Precondition: a table must not be looked up twice with the same key
// (Chan et al.'s non-recurrence condition). The bins read are visible to
// the adversary; they are PRF outputs of the looked-up key under a key
// fresh for this table, so with distinct keys they look like independent
// uniform bins, independent of where Build put the items.
//
// It always reads h2(key), even when key was found in tier 1. Chan et al.
// read a random tier-2 bin in that case, and SONIC follows them
// (o2th/access.hpp). Their proof (Theorem 2) only needs the bins read to be
// uniform and independent of Build's access pattern, and h2(key) of an item
// that stayed in tier 1 is never used by Build, so always reading h2(key)
// passes the same argument (our reasoning; the paper does not discuss this
// variant). It is what Snoopy's paper describes and needs no randomness.
func (t *Table) Lookup(key uint64, visit func(slot *Item, match ct.Bit)) {
	buf := new([16]byte)
	t.visitBin(0, t.prf.binIndex(domainTier1, key, buf), key, visit)
	t.visitBin(1, t.prf.binIndex(domainTier2, key, buf), key, visit)
}

func (t *Table) visitBin(tier int, binIndex, key uint64, visit func(*Item, ct.Bit)) {
	m := t.p.BinSize
	start := (tier*t.p.Bins + int(binIndex)) * m
	for i := start; i < start+m; i++ {
		item := &t.slots[i].item
		visit(item, item.Real&ct.Eq(item.Key, key))
	}
}

// LookupAll looks up n keys, key(0) .. key(n-1), as n calls of Lookup
// would, but spread over Params.Threads goroutines. visit receives the index
// i of the key whose bin it is visiting. All tier-1 bins are visited before
// any tier-2 bin. The same preconditions as Lookup hold (distinct keys).
//
// Each goroutine owns a contiguous range of bins and, for every key in
// order, visits the key's bin if it is in its range (as Snoopy's C++
// _process_blocks does). So one slot is only ever visited by one goroutine,
// and for one tier one key is visited by one goroutine; the tiers are run
// one after the other so that a key is never visited twice at once. visit
// is therefore called concurrently only for different keys and different
// slots, and must be safe for that.
//
// Which goroutine handles a key branches on the key's bin. That reveals
// nothing beyond Lookup: the serial version already reads exactly the
// memory of that bin, and the security argument (see Lookup) allows the
// bins read to be seen.
func (t *Table) LookupAll(n int, key func(i int) uint64, visit func(i int, slot *Item, match ct.Bit)) {
	threads := min(t.p.threads(), t.p.Bins)
	keys := make([]uint64, n)
	bins := make([]uint64, n)
	for i := range keys {
		keys[i] = key(i)
	}
	for tier, domain := range []uint64{domainTier1, domainTier2} {
		forEachThread(threads, func(w int) {
			lo, hi := w*n/threads, (w+1)*n/threads
			buf := new([16]byte)
			for i := lo; i < hi; i++ {
				bins[i] = t.prf.binIndex(domain, keys[i], buf)
			}
		})
		forEachThread(threads, func(w int) {
			// Bins [first, last) belong to goroutine w.
			first := uint64(w * t.p.Bins / threads)
			last := uint64((w + 1) * t.p.Bins / threads)
			m := t.p.BinSize
			for i, b := range bins {
				if b < first || b >= last {
					continue
				}
				start := (tier*t.p.Bins + int(b)) * m
				for j := start; j < start+m; j++ {
					item := &t.slots[j].item
					visit(i, item, item.Real&ct.Eq(item.Key, keys[i]))
				}
			}
		})
	}
}

// forEachThread runs f(0) .. f(threads-1) on separate goroutines (f(0) on
// the current one) and returns when all are done.
func forEachThread(threads int, f func(w int)) {
	var wg sync.WaitGroup
	for w := 1; w < threads; w++ {
		wg.Go(func() { f(w) })
	}
	f(0)
	wg.Wait()
}

// Extract copies the real items of both tiers to the front of dst, in no
// particular order, and fills the rest of dst with Real = 0 and zero Key,
// Meta and Value. len(dst) must equal the number of items given to Build,
// so the output length reveals nothing; each dst[i].Value must be
// ValueWords long. The table must not be used after Extract (it reorders
// the slots).
func (t *Table) Extract(dst []Item) {
	if t.counterScan {
		panic("twotier: Extract during a CounterScan (call Finish first)")
	}
	if len(dst) != t.n {
		panic(fmt.Sprintf("twotier: Extract into %d items, want %d", len(dst), t.n))
	}
	for i := range dst {
		if len(dst[i].Value) != t.p.ValueWords {
			panic(fmt.Sprintf("twotier: dst[%d] has %d value words, want %d", i, len(dst[i].Value), t.p.ValueWords))
		}
	}
	nbM := t.p.Bins * t.p.BinSize
	tables := t.slots[:2*nbM]
	marks := t.marks[:2*nbM]
	for i := range tables {
		marks[i] = tables[i].item.Real
	}
	obliv.Compact(tables, marks, swapSlots, obliv.Threads(t.p.threads()))

	// Every real item is in a table (Build checked the overflow), and there
	// are at most n of them, so the first n slots hold them all.
	for i := range dst {
		src := &tables[i].item
		keep := src.Real.Mask()
		dst[i].Key = src.Key & keep
		dst[i].Real = src.Real
		dst[i].Meta = src.Meta & keep
		for j, w := range src.Value {
			dst[i].Value[j] = w & keep
		}
	}
}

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
//
// Package twotier は Chan, Guo, Lin, Shi「Oblivious Hashing Revisited」
// (ASIACRYPT 2017、§3)のオブリビアスな2段のハッシュ表。Snoopy の subORAM と、
// SONIC の O2TH(subORAM と PMCHAIN の位置マップ)が使う。
//
// どこでも使い方は同じで、アイテム(要求)のバッチで表を Build し、データの
// 各要素を Lookup して一致した枠に呼び出し側の visit を当て、最後にアイテムを
// Extract する。Build と Extract のアクセスパターンはアイテムの数と Params
// だけで決まり、Lookup のものは引くキーと、Build ごとに作り直す PRF の鍵だけで
// 決まる。
//
// 枠の配置は上のとおり(M = BinSize、nbM = Bins*M、n = アイテムの数)。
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
//
// ErrOverflow は、どちらの段にも収まらない実アイテムがあったことを表す。
// 適切な Params なら起きる確率は無視できる(Chan et al.)。原典は新しい鍵で
// Build をやり直す(§3.1 Remark 1)。やり直すかどうかは呼び出し側が決める。
var ErrOverflow = errors.New("twotier: an item overflowed both tiers")

// Item is one element placed in the table. All fields are secret.
//
// Item は表に置く要素1つ。すべてのフィールドが秘密。
type Item struct {
	// Key is at most 64 bits: a constraint of this package for now.
	// Longer keys must not be hashed down to fit, since a collision would
	// make two keys share one value. binIndex packs the key and the tier
	// into a single 16-byte AES block, which also relies on this size.
	// SONIC's O2TH has the same limit (an integral key type).
	//
	// Key は 64 ビットまで(今のところのこのパッケージの制約)。長いキーを
	// ハッシュで縮めて入れてはいけない(衝突すると2つのキーが1つの値を共有して
	// しまう)。binIndex はキーと段の番号を AES の1ブロック(16 バイト)に詰めて
	// おり、これもこの大きさに依存する。SONIC の O2TH も整数のキーに限っていて、
	// 同じ制限。
	Key uint64
	// Real is 0 for a dummy: it is placed like a filler (after every real
	// item of its bin, so it never takes a real item's slot) and never
	// matches a Lookup.
	//
	// Real が 0 ならダミー。フィラーと同じように置かれ(bin の中で実アイテムより
	// 後ろなので、実アイテムの枠を奪わない)、Lookup で一致しない。
	Real ct.Bit
	// Meta is carried through untouched for the caller (Snoopy keeps the
	// write flag here, for example).
	//
	// Meta は呼び出し側のためにそのまま運ぶ(例えば Snoopy は書き込みの印を置く)。
	Meta  uint64
	Value []uint64 // ValueWords words / ValueWords 語
}

// Params sizes the table. They are public and chosen by the caller: Snoopy
// uses Bins = ceil(n/2.2377985), BinSize = 12; SONIC uses BinSize = 64,
// Bins = n/64. Chan et al. take BinSize = 5x the mean bin load.
//
// Params は表の大きさ。公開値で、呼び出し側が決める。Snoopy は
// Bins = ceil(n/2.2377985)、BinSize = 12、SONIC は BinSize = 64、Bins = n/64。
// Chan et al. は BinSize を bin の平均負荷の5倍にする。
type Params struct {
	Bins       int // bins per tier / 1段あたりの bin の数
	BinSize    int // slots per bin / 1つの bin の枠の数
	ValueWords int // length of Item.Value / Item.Value の長さ
	// Threads is the number of goroutines Build, LookupAll and Extract may
	// use; 0 or 1 runs serially.
	//
	// Threads は Build・LookupAll・Extract が使ってよいゴルーチンの数。0 か 1 なら逐次。
	Threads int
}

// threads returns p.Threads, with 0 (the zero value) meaning 1.
//
// threads は p.Threads を返す。0(ゼロ値)は 1 とみなす。
func (p Params) threads() int { return max(p.Threads, 1) }

func (p Params) validate() error {
	if p.Bins <= 0 || p.BinSize <= 0 || p.ValueWords < 0 || p.Threads < 0 {
		return fmt.Errorf("twotier: invalid params %+v", p)
	}
	// The sort key is bin<<1 | notReal, so a bin number needs to fit in 63
	// bits; 2^62 leaves a margin.
	//
	// ソートのキーは bin<<1 | notReal なので、bin の番号は 63 ビットに収まる
	// 必要がある。2^62 で余裕を持たせる。
	if uint64(p.Bins) >= 1<<62 {
		return fmt.Errorf("twotier: %d bins is too many", p.Bins)
	}
	// slots has 2*nbM + n ≤ 4*nbM entries (Build checks n ≤ 2*nbM).
	//
	// slots は 2*nbM + n ≤ 4*nbM 個(Build が n ≤ 2*nbM を検査する)。
	hi, lo := bits.Mul64(uint64(p.Bins), uint64(p.BinSize))
	if hi != 0 || lo > math.MaxInt/4 {
		return fmt.Errorf("twotier: %d bins of %d slots is too large", p.Bins, p.BinSize)
	}
	return nil
}

// slot is one position of the table: an item, or a filler (Real = 0, zero
// Key) that makes every bin receive at least BinSize elements.
//
// slot は表の1つの位置。アイテムか、どの bin にも BinSize 個以上の要素が
// 来るようにするフィラー(Real = 0、Key はゼロ)のどちらか。
type slot struct {
	// binIndex is the index of the bin this element wants to be in: the
	// current tier's PRF of the key for an item, the bin it was added to
	// fill for a filler. It is secret (it reveals where a key went), so it
	// is only compared and swapped in constant time, never used as an
	// index. After place, the table part holds binIndex == position / BinSize.
	//
	// binIndex はこの要素が入りたい bin の番号。アイテムなら今の段の PRF(Key)、
	// フィラーなら埋めに来た bin。秘密の値(キーの行き先が分かる)なので、
	// 定数時間の比較と入れ替えにだけ使い、添字には使わない。place の後、
	// 表の部分では binIndex == 位置 / BinSize が成り立つ。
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
//
// lessByBin は bin の順に、同じ bin の中では実アイテムを実でないもの(フィラーと
// ダミー)より前に並べる。そのため bin からあふれるのはまずフィラーになる。
func lessByBin(a, b *slot) ct.Bit {
	return ct.Less(a.binIndex<<1|uint64(ct.Not(a.item.Real)), b.binIndex<<1|uint64(ct.Not(b.item.Real)))
}

// prf maps keys to bins. The AES key is fresh for every Build, so where a
// key lands is unrelated across tables. AES is constant-time only with the
// hardware instructions (AES-NI on amd64, the crypto extensions on arm64),
// which the evaluation platform (SEV-SNP, amd64) has.
//
// prf はキーを bin に写す。AES の鍵は Build ごとに新しいので、キーの行き先は
// 表どうしで無関係になる。AES が定数時間なのはハードウェア命令(amd64 の
// AES-NI、arm64 の暗号拡張)を使うときだけで、評価環境(SEV-SNP、amd64)は
// これを持つ。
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
// binIndex は (domain, key) を [0, bins) に写す。`%` は CPU によって時間がオペランドに
// 依存するので、代わりに 128 ビット積の上位 64 ビットを取る。偏りは bins/2^64 以下。
//
// The input block is [key (8 bytes) | domain (8 bytes)], exactly one AES
// block; see Item.Key for the 64-bit key limit this relies on.
//
// 入力ブロックは [key 8 バイト | domain 8 バイト] で、AES のちょうど1ブロック。
// これが依存するキーの 64 ビット制限は Item.Key を参照。
//
// buf is the caller's scratch block. A local array would be moved to the
// heap on every call (the compiler cannot see through the cipher.Block
// interface), so callers keep one per goroutine and reuse it.
//
// buf は呼ぶ側の作業領域。関数の中の配列にすると、呼ぶたびにヒープに移される
// (cipher.Block のインターフェースの先をコンパイラが見通せないため)ので、呼ぶ側が
// ゴルーチンごとに1つ持って使い回す。
func (p prf) binIndex(domain, key uint64, buf *[16]byte) uint64 {
	binary.LittleEndian.PutUint64(buf[:8], key)
	binary.LittleEndian.PutUint64(buf[8:], domain)
	p.block.Encrypt(buf[:], buf[:])
	hi, _ := bits.Mul64(binary.LittleEndian.Uint64(buf[:8]), p.bins)
	return hi
}

// Table is a built two-tier hash table.
//
// Table は作り終えた2段のハッシュ表。
type Table struct {
	p     Params
	n     int // number of items given to Build / Build に渡したアイテムの数
	prf   prf
	slots []slot
	marks []ct.Bit // scratch for Compact / Compact の作業領域
}

// Build places items into a new table. Items are copied; the caller's
// slices are not retained. Every Value must be p.ValueWords long (a public
// length, checked with a branch).
//
// Build is a single attempt: it returns ErrOverflow if a real item fits in
// neither tier.
//
// Build は items を新しい表に置く。アイテムはコピーし、呼び出し側のスライスは
// 保持しない。Value はすべて p.ValueWords 語でなければならない(公開値の長さ
// なので分岐で検査する)。
//
// Build は1回だけ試みる。どちらの段にも収まらない実アイテムがあれば
// ErrOverflow を返す。
func Build(items []Item, p Params) (*Table, error) {
	if err := p.validate(); err != nil {
		return nil, err
	}
	// Extract returns the items from the two tier tables, so they must have
	// room for all of them.
	// Extract は2段の表からアイテムを取り出すので、表に全件が入る余地が要る。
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
//
// build は Build の本体。テストで触った位置を記録できるように swap を引数に取る。
func (t *Table) build(items []Item, swap obliv.CondSwap[slot]) error {
	n := len(items)
	nbM := t.p.Bins * t.p.BinSize
	buf := new([16]byte) // binIndex の作業領域

	// Tier 1: the items, then BinSize fillers for every bin.
	// 1段目: アイテムと、各 bin に BinSize 個のフィラー。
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
	//
	// 2段目: 1段目のあふれ(slots[nbM:nbM+n])を2段目の PRF で付け替え、新しい
	// フィラーを足す。あふれの中の実でない要素も付け替わるが、新しい bin の
	// 実アイテムより後ろに並ぶので、実アイテムの枠を奪わない。
	tier2 := t.slots[nbM:]
	for i := range n {
		s := &tier2[i]
		s.binIndex = t.prf.binIndex(domainTier2, s.item.Key, buf)
	}
	t.addFillers(tier2[n:])
	t.place(tier2, swap)

	// Count over the whole tier-2 overflow and branch only on the total:
	// a failure is public anyway (Build returns an error).
	//
	// 2段目のあふれ全体で数え、分岐は合計にだけ掛ける。失敗は(Build がエラーを
	// 返すので)どのみち公開される。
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
//
// addFillers は bin 0 から順に、各 bin に BinSize 個のフィラーを書く。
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
//
// place は xs を、先頭 Bins*BinSize 個がちょうど表(bin b が [b*M, (b+1)*M))に、
// 残りがあふれになるように並べる(Chan et al. の Placement、§3.2)。
//
// どの bin にもフィラーがあるので要素は M 個以上あり、各 bin の先頭 M 個を残すと
// どの bin もちょうど M 個になる。ソートで bin はすでに順に並んでいるので、
// 残すものを順序を保って詰める(Compact)だけで表になる。Chan et al. と Snoopy の
// C++ は代わりにもう一度ソートする。結果の表は同じで、費用が O(n log² n) から
// O(n log n) に下がる(SONIC は o2th/build.hpp でここと同じく Compact を使う)。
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
//
// markKept は bin の順に並んだ xs で、各 bin の先頭 binSize 個の marks を 1 に、
// 残り(あふれ)を 0 にする。数え上げは各 bin の先頭を 1 個目とする(Snoopy の
// C++ は bin 0 以外を 0 から数えていて binSize+1 個残す。UPSTREAM_BUGS.md の S1)。
func markKept(xs []slot, marks []ct.Bit, binSize int) {
	prev := uint64(math.MaxUint64) // equal to no bin / どの bin とも違う値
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
//
// Lookup は key の1段目の bin と2段目の bin のすべての枠に visit を呼ぶ。
// match は、この key の実アイテムが入っている枠でだけ 1 になる(実アイテムの
// キーは互いに異なるので高々1つ)。visit が変えてよいのは枠の Meta と Value だけ。
//
// 前提: 1つの表を同じキーで2回引いてはならない(Chan et al. の non-recurrence
// 条件)。読む bin は攻撃者に見える。これはこの表のための新しい鍵での、引く
// キーの PRF の値なので、キーが互いに異なれば独立で一様な bin に見え、Build が
// アイテムをどこに置いたかとも独立である。
//
// 1段目で見つかったときも、常に h2(key) を読む。Chan et al. はその場合ランダムな
// 2段目の bin を読み、SONIC もそれに従う(o2th/access.hpp)。証明(Thm 2)が
// 必要とするのは読む bin が一様で Build のアクセスと独立なことだけで、1段目に
// 残ったアイテムの h2(key) は Build で一度も使われないので、常に h2(key) を
// 読んでも同じ議論が通る(こちらの判断で、論文はこの変形を論じていない)。
// Snoopy 論文の記述どおりで、乱数も要らない。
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
//
// LookupAll は n 個のキー key(0) .. key(n-1) を、Lookup を n 回呼ぶのと同じように
// 引くが、Params.Threads 本のゴルーチンに分けて行う。visit には、いま bin を
// 見ているキーの番号 i を渡す。1段目の bin をすべて見てから2段目を見る。前提は
// Lookup と同じ(キーは互いに異なる)。
//
// 各ゴルーチンは連続した bin の範囲を受け持ち、キーを順に見て、そのキーの bin が
// 自分の範囲にあれば visit を呼ぶ(Snoopy の C++ の _process_blocks と同じ)。
// そのため1つの枠を見るのは1つのゴルーチンだけで、1つの段で1つのキーを見るのも
// 1つのゴルーチンだけになる。段は順に処理するので、同じキーを同時に2回見ることは
// ない。visit が並行に呼ばれるのは、別のキー・別の枠に対してだけで、visit はそれに
// 耐えなければならない。
//
// どのゴルーチンがキーを処理するかは、キーの bin で分岐して決まる。これは Lookup
// 以上のことを漏らさない。逐次版もちょうどその bin のメモリを読んでおり、安全性の
// 議論(Lookup を参照)は読む bin が見えることを許しているからである。
func (t *Table) LookupAll(n int, key func(i int) uint64, visit func(i int, slot *Item, match ct.Bit)) {
	t.LookupAllWith(make([]uint64, 2*n), n, key, visit)
}

// LookupAllWith is LookupAll with a work area supplied by the caller, who
// can then reuse it across tables instead of allocating 16 bytes per key on
// every call. scratch must hold at least 2n words; its contents on entry
// are ignored and on return are unspecified.
//
// LookupAllWith は、作業領域を呼ぶ側が渡す LookupAll。呼ぶ側は表をまたいで使い回せるので、
// 呼ぶたびにキー1個あたり 16 バイトを確保せずに済む。scratch は 2n 語以上。入るときの中身は
// 使わず、戻ったときの中身は決まっていない。
func (t *Table) LookupAllWith(scratch []uint64, n int, key func(i int) uint64, visit func(i int, slot *Item, match ct.Bit)) {
	threads := min(t.p.threads(), t.p.Bins)
	keys := scratch[:n]
	bins := scratch[n : 2*n]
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
			// bin [first, last) がゴルーチン w の受け持ち。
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
//
// forEachThread は f(0) .. f(threads-1) を別々のゴルーチンで(f(0) は今の
// ゴルーチンで)実行し、すべて終わってから戻る。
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
//
// Extract は両方の段の実アイテムを dst の先頭に(順不同で)写し、dst の残りを
// Real = 0、Key・Meta・Value ゼロで埋める。len(dst) は Build に渡したアイテムの
// 数でなければならないので、出力の長さは何も漏らさない。dst[i].Value は
// ValueWords 語であること。Extract は枠を並べ替えるので、後で表を使ってはならない。
func (t *Table) Extract(dst []Item) {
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
	// 実アイテムはすべて表の中にあり(Build があふれを検査した)、高々 n 個なので、
	// 先頭 n 個の枠にすべて入っている。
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

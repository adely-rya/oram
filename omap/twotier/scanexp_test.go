package twotier

// 実験(ブランチ exp/simd-scan): PMCHAIN の位置マップ走査を分解し、SIMD 向けに組み替えた形と比べる。
// 本体(twotier.go)は変えていない。どの形も「各キーについて、そのキーの 2 つの bin の全枠に、
// 一致したかを定数時間で書く」という同じ仕事をし、結果が一致することをテストで確かめる。
//
//	current  いまの LookupAll + PMCHAIN の visit(枠ごとにクロージャを呼ぶ)
//	prf      bin の番号を出すだけ(AES 2 回/キー)
//	dispatch prf + キーを受け持ちのゴルーチンに振り分けるだけ(枠は見ない)
//	inline   dispatch + 枠の仕事をクロージャなしで直接書く(表の並びはいまのまま)
//	soa      dispatch + 枠の 5 つの値を別々の配列に並べ替えた表で、同じ仕事を 1 語ずつ
//	avx2     soa と同じ並びで、4 語ずつ AVX2 で(scanexp_avx2_test.go、GOEXPERIMENT=simd)

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/adely-rya/oram/ct"
)

const (
	expBinSize     = 64     // SONIC と同じ
	expMetaMatched = 1 << 1 // PMCHAIN の metaMatched
)

// scanEnv は実験の入力: 表(容量 c 件、半分が本物)と位置マップ(n 件のキーとカウンタ)。
type scanEnv struct {
	table   *Table
	keys    []uint64
	ctrs    []uint64
	threads int
}

func newScanEnv(tb testing.TB, n, c, valueWords, threads int) *scanEnv {
	r := rand.New(rand.NewPCG(uint64(n), uint64(c)))
	perm := r.Perm(n)
	items := make([]Item, c)
	values := make([]uint64, c*valueWords)
	for i := range items {
		items[i].Value = values[i*valueWords : (i+1)*valueWords]
		if i < c/2 {
			items[i].Key, items[i].Real = uint64(perm[i]), 1
		}
	}
	table, err := Build(items, Params{Bins: (c + expBinSize - 1) / expBinSize, BinSize: expBinSize, ValueWords: valueWords, Threads: threads})
	if err != nil {
		tb.Fatal(err)
	}
	e := &scanEnv{table: table, keys: make([]uint64, n), ctrs: make([]uint64, n), threads: threads}
	for i := range e.keys {
		e.keys[i], e.ctrs[i] = uint64(i), r.Uint64N(1000)
	}
	return e
}

// scanCurrent はいまの PMCHAIN の scan と同じ(suboram/pmchain の scan を写したもの)。
func scanCurrent(e *scanEnv) {
	visit := func(i int, slot *Item, match ct.Bit) {
		ctr := &e.ctrs[i]
		slot.Value[0] = ct.Select(match, uint64(i), slot.Value[0])
		slot.Value[1] = ct.Select(match, *ctr, slot.Value[1])
		slot.Meta |= uint64(match) * expMetaMatched
		*ctr += uint64(match)
	}
	e.table.LookupAll(len(e.keys), func(i int) uint64 { return e.keys[i] }, visit)
}

// lookupAllWith は LookupAll と同じ骨組み(bin を出し、受け持ちの bin のキーだけ処理する)で、
// 1 つのキーの 1 つの bin の仕事を binWork に任せる。binWork が呼ばれるのはキー 1 つにつき段ごとに 1 回。
func lookupAllWith(t *Table, keys []uint64, threads int, binWork func(start int, key uint64, i int)) {
	threads = min(threads, t.p.Bins)
	n := len(keys)
	bins := make([]uint64, n)
	for tier, domain := range []uint64{domainTier1, domainTier2} {
		forEachThread(threads, func(w int) {
			buf := new([16]byte)
			for i := w * n / threads; i < (w+1)*n/threads; i++ {
				bins[i] = t.prf.binIndex(domain, keys[i], buf)
			}
		})
		if binWork == nil { // prf だけ
			continue
		}
		forEachThread(threads, func(w int) {
			first, last := uint64(w*t.p.Bins/threads), uint64((w+1)*t.p.Bins/threads)
			for i, b := range bins {
				if b < first || b >= last {
					continue
				}
				binWork((tier*t.p.Bins+int(b))*t.p.BinSize, keys[i], i)
			}
		})
	}
}

func scanPRF(e *scanEnv)      { lookupAllWith(e.table, e.keys, e.threads, nil) }
func scanDispatch(e *scanEnv) { lookupAllWith(e.table, e.keys, e.threads, func(int, uint64, int) {}) }

// scanInline は current と同じ仕事を、枠ごとのクロージャ呼び出しなしで書いたもの。
func scanInline(e *scanEnv) {
	t := e.table
	m := t.p.BinSize
	lookupAllWith(t, e.keys, e.threads, func(start int, key uint64, i int) {
		ctr := e.ctrs[i]
		var found uint64
		for j := start; j < start+m; j++ {
			it := &t.slots[j].item
			mask := (it.Real & ct.Eq(it.Key, key)).Mask()
			it.Value[0] ^= (it.Value[0] ^ uint64(i)) & mask
			it.Value[1] ^= (it.Value[1] ^ ctr) & mask
			it.Meta |= mask & expMetaMatched
			found |= mask
		}
		e.ctrs[i] = ctr + found&1
	})
}

// soaTable は表の部分(2 段ぶん)の、走査が触る 5 つの値を別々の配列にしたもの。
// real は 0 か全ビット 1(マスクのまま持つ)。
type soaTable struct {
	key, real, meta, addr, ctr []uint64
}

func toSoA(t *Table) *soaTable {
	n := 2 * t.p.Bins * t.p.BinSize
	s := &soaTable{make([]uint64, n), make([]uint64, n), make([]uint64, n), make([]uint64, n), make([]uint64, n)}
	for j := range n {
		it := &t.slots[j].item
		s.key[j], s.real[j], s.meta[j], s.addr[j], s.ctr[j] = it.Key, it.Real.Mask(), it.Meta, it.Value[0], it.Value[1]
	}
	return s
}

// scanSoA は soaTable の上で同じ仕事を 1 語ずつ。
func scanSoA(e *scanEnv, s *soaTable) {
	m := e.table.p.BinSize
	lookupAllWith(e.table, e.keys, e.threads, func(start int, key uint64, i int) {
		ks, rs := s.key[start:start+m], s.real[start:start+m]
		ms, as, cs := s.meta[start:start+m], s.addr[start:start+m], s.ctr[start:start+m]
		ctr := e.ctrs[i]
		var found uint64
		for j := range ks {
			mask := ct.Eq(ks[j], key).Mask() & rs[j]
			as[j] ^= (as[j] ^ uint64(i)) & mask
			cs[j] ^= (cs[j] ^ ctr) & mask
			ms[j] |= mask & expMetaMatched
			found |= mask
		}
		e.ctrs[i] = ctr + found&1
	})
}

// ---- 正しさ: どの形も current と同じ結果になる ----

func scanVariants() map[string]func(*scanEnv, *soaTable) {
	v := map[string]func(*scanEnv, *soaTable){
		"inline": func(e *scanEnv, _ *soaTable) { scanInline(e) },
		"soa":    scanSoA,
	}
	addArchVariants(v)
	return v
}

// clone は同じ表(同じ PRF の鍵)と同じ位置マップを持つ、独立した写し。
func (e *scanEnv) clone() *scanEnv {
	t := *e.table
	t.slots = slices.Clone(e.table.slots)
	vw := t.p.ValueWords
	values := make([]uint64, len(t.slots)*vw)
	for i := range t.slots {
		v := values[i*vw : (i+1)*vw]
		copy(v, t.slots[i].item.Value)
		t.slots[i].item.Value = v
	}
	return &scanEnv{table: &t, keys: slices.Clone(e.keys), ctrs: slices.Clone(e.ctrs), threads: e.threads}
}

func TestScanVariantsAgree(t *testing.T) {
	for _, threads := range []int{1, 4} {
		orig := newScanEnv(t, 1<<14, 1024, 10, threads)
		want := orig.clone()
		scanCurrent(want)
		scanCurrent(want) // 2 回(カウンタが進んだ後の書き込みも比べる)
		ws := toSoA(want.table)
		if slices.Equal(ws.meta, toSoA(orig.table).meta) {
			t.Fatal("current matched nothing; the test would prove nothing")
		}
		for name, scan := range scanVariants() {
			got := orig.clone()
			var gs *soaTable
			if name == "inline" {
				scan(got, nil)
				scan(got, nil)
				gs = toSoA(got.table)
			} else {
				gs = toSoA(got.table)
				scan(got, gs)
				scan(got, gs)
			}
			if !slices.Equal(got.ctrs, want.ctrs) || !slices.Equal(gs.meta, ws.meta) ||
				!slices.Equal(gs.addr, ws.addr) || !slices.Equal(gs.ctr, ws.ctr) {
				t.Errorf("threads %d: %s differs from current", threads, name)
			}
		}
	}
}

// ---- 測定 ----
//
//	go test ./omap/twotier/ -run '^$' -bench ScanExp -benchtime 5x -args -expthreads 8
//
// ns/key は 1 回の走査(n キー、2 段)の時間 ÷ n。

func BenchmarkScanExp(b *testing.B) {
	for _, n := range []int{1 << 20, 1 << 22} {
		for _, c := range []int{4096, 32768} {
			e := newScanEnv(b, n, c, 10, *expThreads)
			s := toSoA(e.table)
			run := func(name string, f func()) {
				b.Run(fmt.Sprintf("%s/n=%d/c=%d/t=%d", name, n, c, e.threads), func(b *testing.B) {
					for b.Loop() {
						f()
					}
					b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(n), "ns/key")
				})
			}
			run("current", func() { scanCurrent(e) })
			run("prf", func() { scanPRF(e) })
			run("dispatch", func() { scanDispatch(e) })
			run("inline", func() { scanInline(e) })
			run("soa", func() { scanSoA(e, s) })
			for name, f := range archVariants() {
				run(name, func() { f(e, s) })
			}
		}
	}
}

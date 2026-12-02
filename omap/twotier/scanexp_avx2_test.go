//go:build goexperiment.simd && amd64

package twotier

import (
	"simd/archsimd"

	"github.com/adely-rya/oram/ct"
)

// scanAVX2 は scanSoA と同じ仕事を 4 語ずつ(AVX2 の 256 ビット)。比較・AND・XOR・OR だけで、分岐はない。
func scanAVX2(e *scanEnv, s *soaTable) {
	m := e.table.p.BinSize
	matched := archsimd.BroadcastUint64x4(expMetaMatched)
	lookupAllWith(e.table, e.keys, e.threads, func(start int, key uint64, i int) {
		kv := archsimd.BroadcastUint64x4(key)
		iv := archsimd.BroadcastUint64x4(uint64(i))
		ctr := e.ctrs[i]
		cv := archsimd.BroadcastUint64x4(ctr)
		var found archsimd.Uint64x4
		for j := start; j < start+m; j += 4 {
			mask := archsimd.LoadUint64x4(s.key[j:j+4]).Equal(kv).ToInt64x4().AsUint64x4().And(archsimd.LoadUint64x4(s.real[j : j+4]))
			a := archsimd.LoadUint64x4(s.addr[j : j+4])
			a.Xor(a.Xor(iv).And(mask)).Store(s.addr[j : j+4])
			c := archsimd.LoadUint64x4(s.ctr[j : j+4])
			c.Xor(c.Xor(cv).And(mask)).Store(s.ctr[j : j+4])
			archsimd.LoadUint64x4(s.meta[j : j+4]).Or(mask.And(matched)).Store(s.meta[j : j+4])
			found = found.Or(mask)
		}
		var f [4]uint64
		found.StoreArray(&f)
		e.ctrs[i] = ctr + (f[0]|f[1]|f[2]|f[3])&1
	})
}

var _ = ct.Eq

func archVariants() map[string]func(*scanEnv, *soaTable) {
	if !archsimd.X86.AVX2() {
		return nil
	}
	return map[string]func(*scanEnv, *soaTable){"avx2": scanAVX2}
}

func addArchVariants(v map[string]func(*scanEnv, *soaTable)) {
	for k, f := range archVariants() {
		v[k] = f
	}
}

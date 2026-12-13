//go:build goexperiment.simd

package twotier

import "simd/archsimd"

func avx2Available() bool { return archsimd.X86.AVX2() }

// matchBinAVX2 is the binKernel matchBinScalar, four slots at a time:
// VPCMPEQQ for the comparison and VPAND/VPXOR/VPOR for the selects, with no
// branch on the data. Only called when the CPU has AVX2.
func matchBinAVX2(lanes []laneGroup, key, index, counter uint64) uint64 {
	kv := archsimd.BroadcastUint64x4(key)
	iv := archsimd.BroadcastUint64x4(index)
	cv := archsimd.BroadcastUint64x4(counter)
	var found archsimd.Uint64x4
	for i := range lanes {
		lg := &lanes[i]
		m := archsimd.LoadUint64x4Array(&lg.key).Equal(kv).ToInt64x4().AsUint64x4().
			And(archsimd.LoadUint64x4Array(&lg.real))
		x := archsimd.LoadUint64x4Array(&lg.index)
		x.Xor(x.Xor(iv).And(m)).StoreArray(&lg.index)
		c := archsimd.LoadUint64x4Array(&lg.counter)
		c.Xor(c.Xor(cv).And(m)).StoreArray(&lg.counter)
		archsimd.LoadUint64x4Array(&lg.hit).Or(m).StoreArray(&lg.hit)
		found = found.Or(m)
	}
	var f [4]uint64
	found.StoreArray(&f)
	// The caller runs AES-NI (SSE) next, for the next entry's bin; on Intel
	// CPUs, SSE code after AVX code that left the upper halves of the Y
	// registers dirty pays a transition penalty (measured: the scan split by
	// entries, which alternates the two per entry, ran at less than half
	// speed on an i9-14900K). AMD Zen does not need it; it costs a cycle.
	archsimd.ClearAVXUpperBits()
	return (f[0] | f[1] | f[2] | f[3]) & 1
}

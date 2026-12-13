//go:build !(goexperiment.simd && amd64)

package twotier

// Without GOEXPERIMENT=simd on amd64, CounterScan always uses the scalar kernel.

func avx2Available() bool { return false }

func matchBinAVX2([]laneGroup, uint64, uint64, uint64) uint64 {
	panic("twotier: AVX2 kernel not built")
}

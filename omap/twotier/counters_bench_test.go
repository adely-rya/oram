package twotier

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"testing"
)

var benchThreads = flag.Int("counterthreads", 4, "BenchmarkCounterScan: goroutines")

// BenchmarkCounterScan measures one scan of a position map of n entries
// against a table of `capacity` requests (PMCHAIN's sizes: 64-slot bins,
// capacity/64 bins), with BeginCounterScan and Finish included. lookupall is
// the reference (LookupAll with the visit function, PMCHAIN's scan before
// CounterScan). ns/key is the time of one scan divided by n.
//
//	go test ./omap/twotier -run '^$' -bench CounterScan -args -counterthreads 4
//	GOEXPERIMENT=simd go test ./omap/twotier -run '^$' -bench CounterScan
func BenchmarkCounterScan(b *testing.B) {
	for _, vw := range []int{4, 514} { // 16-byte and 4-KiB values, plus the two header words
		for _, n := range []int{1 << 16, 1 << 18, 1 << 20} {
			const capacity = 4096
			r := rand.New(rand.NewPCG(uint64(n), uint64(vw)))
			items := make([]Item, capacity)
			values := make([]uint64, capacity*vw)
			perm := r.Perm(n)
			for i := range items { // all real, distinct stored keys
				items[i].Value = values[i*vw : (i+1)*vw]
				items[i].Key, items[i].Real = uint64(perm[i]), 1
			}
			p := Params{Bins: capacity / 64, BinSize: 64, ValueWords: vw, Threads: *benchThreads}
			tb, err := Build(items, p)
			if err != nil {
				b.Fatal(err)
			}
			entries := make([]uint64, 2*n)
			for j := range n {
				entries[2*j], entries[2*j+1] = uint64(j), r.Uint64N(1000)
			}
			c := CounterMatch{IndexWord: 0, CounterWord: 1, Matched: 2}
			run := func(name string, f func()) {
				b.Run(fmt.Sprintf("%s/vw=%d/n=%d/t=%d", name, vw, n, p.Threads), func(b *testing.B) {
					for b.Loop() {
						f()
					}
					b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(n), "ns/key")
				})
			}
			run("lookupall", func() { referenceCounterScan(tb, entries, 0, c) })
			for _, avx2 := range counterKernels() {
				run(kernelName(avx2), func() {
					old := useAVX2
					useAVX2 = avx2
					s := tb.BeginCounterScan(c)
					useAVX2 = old
					s.Lookup(entries, 0)
					s.Finish()
				})
			}
		}
	}
}

// BenchmarkCounterScanSplit compares the two ways Lookup divides its work
// (keySplit) over the number of bins, with the default kernel: one scan of
// 2^20 entries against tables of capacity/64 bins, 16-byte values.
//
//	GOEXPERIMENT=simd go test ./omap/twotier -run '^$' -bench CounterScanSplit -args -counterthreads 8
func BenchmarkCounterScanSplit(b *testing.B) {
	const n, vw = 1 << 20, 4
	for _, capacity := range []int{64, 256, 1024, 4096, 16384} {
		r := rand.New(rand.NewPCG(uint64(capacity), 7))
		items := make([]Item, capacity)
		values := make([]uint64, capacity*vw)
		perm := r.Perm(n)
		for i := range items {
			items[i].Value = values[i*vw : (i+1)*vw]
			items[i].Key, items[i].Real = uint64(perm[i]), 1
		}
		p := Params{Bins: capacity / 64, BinSize: 64, ValueWords: vw, Threads: *benchThreads}
		tb, err := Build(items, p)
		if err != nil {
			b.Fatal(err)
		}
		entries := make([]uint64, 2*n)
		for j := range n {
			entries[2*j], entries[2*j+1] = uint64(j), r.Uint64N(1000)
		}
		c := CounterMatch{IndexWord: 0, CounterWord: 1, Matched: 2}
		for _, split := range []bool{false, true} {
			name := map[bool]string{false: "bins", true: "entries"}[split]
			b.Run(fmt.Sprintf("%s/%s/bins=%d/t=%d", CounterScanKernel(), name, p.Bins, p.Threads), func(b *testing.B) {
				old := keySplit
				keySplit = func(int, int) bool { return split }
				defer func() { keySplit = old }()
				for b.Loop() {
					s := tb.BeginCounterScan(c)
					s.Lookup(entries, 0)
					s.Finish()
				}
				b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(n), "ns/key")
			})
		}
	}
}

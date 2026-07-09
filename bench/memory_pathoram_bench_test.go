package pathoram_test

import (
	"fmt"
	"testing"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/io/direct"
	"github.com/adely-rya/oram/oram/pathoram"
	"github.com/adely-rya/oram/storage"

	// nda_positonmap "github.com/adely-rya/oram/oram/pathoram/positionmap/no-depend-access"
	ct_positonmap "github.com/adely-rya/oram/oram/pathoram/positionmap/constant-time"
)

var sink core.BasicData
var DefaultPositonMapOption = pathoram.OptionCTPositionMap

type DefaultPositonMap = *ct_positonmap.PositionMap

// var DefaultPositonMapOption = pathoram.OptionNDAPositionMap
// type DefaultPositonMap = *nda_positonmap.PositionMap

func BenchmarkRead(b *testing.B) {
	for _, leaves := range leafCounts() {
		b.Run(fmt.Sprintf("leaves=%d", leaves), func(b *testing.B) {
			client := newBenchClient[core.BasicData](b, leaves)
			n := blockCount(leaves)

			seedBlocks(b, client, n)

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				got, err := client.Read(uint64(i % n))
				if err != nil {
					b.Fatalf("read failed: %v", err)
				}
				sink = got
			}
		})
	}
}

func BenchmarkWrite(b *testing.B) {
	for _, leaves := range leafCounts() {
		b.Run(fmt.Sprintf("leaves=%d", leaves), func(b *testing.B) {
			client := newBenchClient[core.BasicData](b, leaves)
			n := blockCount(leaves)
			value := basicData(0xff)

			seedBlocks(b, client, n)

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				if err := client.Write(value, uint64(i%n)); err != nil {
					b.Fatalf("write failed: %v", err)
				}
			}

			b.StopTimer()
			if b.N > 0 {
				assertReadBench(b, client, uint64((b.N-1)%n), value)
			}
		})
	}
}

func newBenchClient[T core.Selectable](b *testing.B, leaves uint64) *pathoram.ORAMClient[T, DefaultPositonMap] {
	b.Helper()

	store := storage.NewTree(
		leaves,
		storage.NewMemoryStorage[storage.Node[pathoram.Bucket[T], uint8]],
	)
	treeIO := direct.NewDirectTreeORAM(store)

	return pathoram.NewORAMClient(treeIO, pathoram.BUCKET_SIZE, DefaultPositonMapOption)
}

func leafCounts() []uint64 {
	return []uint64{8, 64, 1024, 134217728}
}

func blockCount(leaves uint64) int {
	n := int(leaves / 2)
	if n < 1 {
		return 1
	}
	if n > 256 {
		return 256
	}

	return n
}

func seedBlocks(
	b *testing.B,
	client *pathoram.ORAMClient[core.BasicData, DefaultPositonMap],
	n int,
) {
	b.Helper()

	for i := 0; i < n; i++ {
		if err := client.Write(basicData(byte(i)), uint64(i)); err != nil {
			b.Fatalf("seed write index=%d failed: %v", i, err)
		}
	}
}

func assertReadBench(
	b *testing.B,
	client *pathoram.ORAMClient[core.BasicData, DefaultPositonMap],
	index uint64,
	want core.BasicData,
) {
	b.Helper()

	got, err := client.Read(index)
	if err != nil {
		b.Fatalf("read index=%d failed: %v", index, err)
	}
	if got != want {
		b.Fatalf("read index=%d: got=%v want=%v", index, got, want)
	}

	sink = got
}

func basicData(seed byte) core.BasicData {
	var value core.BasicData
	for i := range value {
		value[i] = seed + byte(i)
	}

	return value
}

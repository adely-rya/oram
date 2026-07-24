package pathoram_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/adely-rya/oram"
	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/oram/pathoram"
	"github.com/adely-rya/oram/oram/pathoram/positionmap"
)

type encryptedFileBucket = pathoram.Bucket[core.BasicData]

func BenchmarkEncryptedFileRead(b *testing.B) {
	for _, leaves := range fileLeafCounts() {
		b.Run(fmt.Sprintf("leaves=%d", leaves), func(b *testing.B) {
			client, syncFile := newEncryptedFileBenchClient(b, leaves)
			n := blockCount(leaves)

			seedBlocks(b, client, n)
			if err := syncFile(); err != nil {
				b.Fatalf("sync seeded file storage failed: %v", err)
			}

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				got, err := client.Read(uint64(i % n))
				if err != nil {
					b.Fatalf("read failed: %v", err)
				}
				if err := syncFile(); err != nil {
					b.Fatalf("sync failed: %v", err)
				}
				sink = got
			}
		})
	}
}

func BenchmarkEncryptedFileWrite(b *testing.B) {
	for _, leaves := range fileLeafCounts() {
		b.Run(fmt.Sprintf("leaves=%d", leaves), func(b *testing.B) {
			client, syncFile := newEncryptedFileBenchClient(b, leaves)
			n := blockCount(leaves)
			value := basicData(0xff)

			seedBlocks(b, client, n)

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				if err := client.Write(value, uint64(i%n)); err != nil {
					b.Fatalf("write failed: %v", err)
				}
				if err := syncFile(); err != nil {
					b.Fatalf("sync failed: %v", err)
				}
			}

			b.StopTimer()
			if b.N > 0 {
				assertReadBench(b, client, uint64((b.N-1)%n), value)
			}
		})
	}
}

func newEncryptedFileBenchClient(
	b *testing.B,
	leaves uint64,
) (*pathoram.ORAMClient[core.BasicData, *positionmap.PositionMap], func() error) {
	b.Helper()

	store, err := oram.DefaultFileIO[encryptedFileBucket](
		fileBenchStoragePath(b),
		2*leaves-1,
	)
	if err != nil {
		b.Fatalf("new default file IO failed: %v", err)
	}
	b.Cleanup(func() {
		if err := store.Storage.Close(); err != nil {
			b.Errorf("close default file IO failed: %v", err)
		}
	})

	if err := store.Init(emptyEncryptedFileBucket()); err != nil {
		b.Fatalf("init default file IO failed: %v", err)
	}
	if err := store.Storage.Sync(); err != nil {
		b.Fatalf("sync initialized default file IO failed: %v", err)
	}

	return pathoram.Default(
		store,
	), store.Storage.Sync
}

func emptyEncryptedFileBucket() encryptedFileBucket {
	return make(encryptedFileBucket, pathoram.BUCKET_SIZE)
}

func fileLeafCounts() []uint64 {
	return []uint64{8, 64, 1024, 32768}
}

func fileBenchStoragePath(b *testing.B) string {
	b.Helper()
	return filepath.Join(b.TempDir(), "oram.db")
}

package pathoram_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/oram/pathoram"
	"github.com/adely-rya/oram/security/encrypt"
	"github.com/adely-rya/oram/security/linearscan"
	"github.com/adely-rya/oram/storage"
)

func BenchmarkEncryptedFileRead(b *testing.B) {
	for _, leaves := range fileLeafCounts() {
		b.Run(fmt.Sprintf("leaves=%d", leaves), func(b *testing.B) {
			client, syncFiles := newEncryptedFileBenchClient(b, leaves)
			n := blockCount(leaves)

			seedBlocks(b, client, n)
			if err := syncFiles(); err != nil {
				b.Fatalf("sync seeded file storage failed: %v", err)
			}

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				got, err := client.Read(uint64(i % n))
				if err != nil {
					b.Fatalf("read failed: %v", err)
				}
				if err := syncFiles(); err != nil {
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
			client, syncFiles := newEncryptedFileBenchClient(b, leaves)
			n := blockCount(leaves)
			value := basicData(0xff)

			seedBlocks(b, client, n)

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				if err := client.Write(value, uint64(i%n)); err != nil {
					b.Fatalf("write failed: %v", err)
				}
				if err := syncFiles(); err != nil {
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
) (*pathoram.ORAMClient[core.BasicData], func() error) {
	b.Helper()

	directory := b.TempDir()
	client, err := pathoram.DefaultOnFile[core.BasicData](
		leaves,
		filepath.Join(directory, "oram.db"),
		filepath.Join(directory, "positions.db"),
	)
	if err != nil {
		b.Fatalf("new default on-file client failed: %v", err)
	}

	store := encryptedFileStorage[pathoram.Bucket[core.BasicData]](
		client.Server.Storage,
	)
	positions := linearScanEncryptedFileStorage[pathoram.PositionEntry](
		client.PositionMap.Storage,
	)
	b.Cleanup(func() {
		if err := store.Close(); err != nil {
			b.Errorf("close default file storage failed: %v", err)
		}
		if err := positions.Close(); err != nil {
			b.Errorf("close default positions storage failed: %v", err)
		}
	})

	syncFiles := func() error {
		if err := store.Sync(); err != nil {
			return err
		}
		return positions.Sync()
	}
	if err := syncFiles(); err != nil {
		b.Fatalf("sync initialized default file storage failed: %v", err)
	}

	return client, syncFiles
}

func encryptedFileStorage[T encrypt.Encryptable](
	io core.IO[T],
) *storage.FileStorage[encrypt.Ciphertext[T]] {
	encrypted := io.(*encrypt.EncryptIO[
		T,
		encrypt.Ciphertext[T],
		*storage.FileStorage[encrypt.Ciphertext[T]],
	])

	return encrypted.Storage
}

func linearScanEncryptedFileStorage[T interface {
	encrypt.Encryptable
	core.Selectable
}](
	io core.IO[T],
) *storage.FileStorage[encrypt.Ciphertext[T]] {
	linearScan := io.(*linearscan.LinearScanIO[
		T,
		*encrypt.EncryptIO[
			T,
			encrypt.Ciphertext[T],
			*storage.FileStorage[encrypt.Ciphertext[T]],
		],
	])

	return linearScan.IO.Storage
}

func fileLeafCounts() []uint64 {
	return []uint64{8, 64, 1024, 32768}
}

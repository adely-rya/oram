package pathoram_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/encrypt"
	"github.com/adely-rya/oram/io/direct"
	"github.com/adely-rya/oram/oram/pathoram"
	"github.com/adely-rya/oram/storage"
)

var encryptedFileBenchKey = []byte("0123456789abcdef0123456789abcdef")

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
) (*pathoram.ORAMClient[core.BasicData, DefaultPositonMap], func() error) {
	b.Helper()

	fileStore, err := storage.NewFileStorage[encrypt.Ciphertext](
		fileBenchStoragePath(b),
		2*leaves-1,
	)
	if err != nil {
		b.Fatalf("new file storage failed: %v", err)
	}
	b.Cleanup(func() {
		if err := fileStore.Close(); err != nil {
			b.Errorf("close file storage failed: %v", err)
		}
	})

	enc, err := encrypt.NewEncryption[encryptedFileBucket, encrypt.Ciphertext](
		encryptedFileBenchKey,
	)
	if err != nil {
		b.Fatalf("new encryption failed: %v", err)
	}

	store := encrypt.NewEncryptionStorage(fileStore, enc)
	initEncryptedFileBenchStorage(b, store, fileStore.Sync)

	treeIO := direct.NewDirectTreeORAM(store)

	return pathoram.NewORAMClient(
		treeIO,
		pathoram.BUCKET_SIZE,
		DefaultPositonMapOption,
	), fileStore.Sync
}

func initEncryptedFileBenchStorage(
	b *testing.B,
	store interface {
		storage.Storage[encryptedFileBucket]
		Init(encryptedFileBucket) error
	},
	syncFile func() error,
) {
	b.Helper()

	if err := store.Init(emptyEncryptedFileBucket()); err != nil {
		b.Fatalf("init encrypted file storage failed: %v", err)
	}

	if err := syncFile(); err != nil {
		b.Fatalf("sync initialized file storage failed: %v", err)
	}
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

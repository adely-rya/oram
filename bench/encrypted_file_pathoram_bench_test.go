package pathoram_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/io/encrypt"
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

	store, err := storage.NewFileStorage[encrypt.BasicBucketCipher](
		fileBenchStoragePath(b),
		2*leaves-1,
	)
	if err != nil {
		b.Fatalf("new file storage failed: %v", err)
	}
	b.Cleanup(func() {
		if err := store.Close(); err != nil {
			b.Errorf("close file storage failed: %v", err)
		}
	})

	initEncryptedFileBenchStorage(b, store)

	treeIO, err := encrypt.NewEncryptionTreeORAM[encryptedFileBucket](
		store,
		encryptedFileBenchKey,
	)
	if err != nil {
		b.Fatalf("new encrypted tree ORAM failed: %v", err)
	}

	return pathoram.NewORAMClient(
		treeIO,
		pathoram.BUCKET_SIZE,
		DefaultPositonMapOption,
	), store.Sync
}

func initEncryptedFileBenchStorage(
	b *testing.B,
	store *storage.FileStorage[encrypt.BasicBucketCipher],
) {
	b.Helper()

	enc, err := encrypt.NewEncryption[encryptedFileBucket, encrypt.BasicBucketCipher](
		encryptedFileBenchKey,
	)
	if err != nil {
		b.Fatalf("new encryption failed: %v", err)
	}

	for i := uint64(0); i < store.Size(); i++ {
		cipherBucket, err := enc.Enc(emptyEncryptedFileBucket())
		if err != nil {
			b.Fatalf("encrypt empty bucket failed: %v", err)
		}
		if err := store.Write(cipherBucket, i); err != nil {
			b.Fatalf("init file storage index=%d failed: %v", i, err)
		}
	}

	if err := store.Sync(); err != nil {
		b.Fatalf("sync initialized file storage failed: %v", err)
	}
}

func emptyEncryptedFileBucket() encryptedFileBucket {
	return make(encryptedFileBucket, pathoram.BUCKET_SIZE)
}

func fileLeafCounts() []uint64 {
	return []uint64{8, 64, 1024, 134217728}
}

func fileBenchStoragePath(b *testing.B) string {
	b.Helper()
	return filepath.Join(b.TempDir(), "oram.db")
}

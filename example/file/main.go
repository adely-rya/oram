package main

import (
	"path/filepath"
	"runtime"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/io/encrypt"
	"github.com/adely-rya/oram/oram/pathoram"
	"github.com/adely-rya/oram/storage"
)

const (
	leafCount uint64 = 16
)

var (
	key = []byte("0123456789abcdef0123456789abcdef")
)

type bucket = pathoram.Bucket[core.BasicData]

func main() {
	enc, err := encrypt.NewEncryption[bucket, encrypt.BasicBucketCipher](key)
	check(err)

	store, err := storage.NewFileStorage[encrypt.BasicBucketCipher](
		storagePath(),
		2*leafCount-1,
	)
	check(err)
	defer func() {
		check(store.Close())
	}()

	for i := uint64(0); i < store.Size(); i++ {
		c := must(enc.Enc(emptyBucket()))
		check(store.Write(c, i))
	}

	tree, err := encrypt.NewEncryptionTreeORAM[bucket](
		store,
		key,
	)
	check(err)

	client := pathoram.NewORAMClient(
		tree,
		pathoram.BUCKET_SIZE,
		pathoram.OptionNDAPositionMap,
	)

	var data core.BasicData
	data[0] = 10

	check(client.Write(data, 10))

	_, err = client.Read(10)
	check(err)

	check(store.Sync())
}

func emptyBucket() bucket {
	return make(bucket, pathoram.BUCKET_SIZE)
}

func storagePath() string {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		return "oram.db"
	}

	return filepath.Join(filepath.Dir(filename), "oram.db")
}

func must[T any](v T, err error) T {
	check(err)
	return v
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

package main

import (
	"path/filepath"
	"runtime"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/oram/pathoram"
	"github.com/adely-rya/oram/security/encrypt"
	"github.com/adely-rya/oram/storage"
)

const (
	leafCount uint64 = 16
)

var (
	key = []byte("0123456789abcdef0123456789abcdef")
)

type bucket = pathoram.Bucket[core.BasicData]
type ciphertext = encrypt.Ciphertext[bucket]

func main() {
	enc, err := encrypt.NewEncryption[bucket, ciphertext](key)
	check(err)

	fileStore, err := storage.NewFileStorage[ciphertext](
		storagePath(),
		2*leafCount-1,
	)
	check(err)
	defer func() {
		check(fileStore.Close())
	}()

	store := encrypt.NewEncryptIO(fileStore, enc)
	check(store.Init(emptyBucket()))

	client := pathoram.NewORAMClient(
		store,
		pathoram.BUCKET_SIZE,
		pathoram.OptionNDAPositionMap,
	)

	var data core.BasicData
	data[0] = 10

	check(client.Write(data, 10))

	_, err = client.Read(10)
	check(err)

	check(fileStore.Sync())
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

func check(err error) {
	if err != nil {
		panic(err)
	}
}

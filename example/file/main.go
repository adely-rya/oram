package main

import (
	"path/filepath"
	"runtime"

	"github.com/adely-rya/oram"
	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/oram/pathoram"
)

const (
	leafCount uint64 = 16
)

type bucket = pathoram.Bucket[core.BasicData]

func main() {
	store, err := oram.DefaultFileIO[bucket](
		storagePath(),
		2*leafCount-1,
	)
	check(err)
	defer func() {
		check(store.Storage.Close())
	}()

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

	check(store.Storage.Sync())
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

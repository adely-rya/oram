package main

import (
	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/oram/pathoram"
	"github.com/adely-rya/oram/storage"
	"github.com/adely-rya/oram/tree"
)

func main() {
	const leafCount uint64 = 16

	store := tree.NewBasicTree(
		leafCount,
		storage.NewMemoryStorage[tree.Node[pathoram.Bucket[core.BasicData], uint8]],
	)
	client := pathoram.NewORAMClient(store, pathoram.BUCKET_SIZE, pathoram.OptionNDAPositionMap)

	var data core.BasicData
	data[0] = 10

	if err := client.Write(data, 10); err != nil {
		panic(err)
	}

	if _, err := client.Read(10); err != nil {
		panic(err)
	}
}

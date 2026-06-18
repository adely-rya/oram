package main

import (
	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/io/direct"
	"github.com/adely-rya/oram/oram/pathoram"
	"github.com/adely-rya/oram/storage"
)

func main() {
	const leafCount uint64 = 16

	store := storage.NewTree(
		leafCount,
		storage.NewMemoryStorage[storage.Node[pathoram.Bucket[core.BasicData], uint8]],
	)
	interf := direct.NewDirectTreeORAM(store)
	client := pathoram.NewORAMClient(interf, pathoram.BUCKET_SIZE, pathoram.OptionNDAPositionMap)

	var data core.BasicData
	data[0] = 10

	if err := client.Write(data, 10); err != nil {
		panic(err)
	}

	if _, err := client.Read(10); err != nil {
		panic(err)
	}
}

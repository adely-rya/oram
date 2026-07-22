package main

import (
	"github.com/adely-rya/oram"
	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/oram/pathoram"
)

func main() {
	const leafCount uint64 = 16

	store, err := oram.DefaultMemoryIO[pathoram.Bucket[core.BasicData]](
		2*leafCount - 1,
	)
	check(err)

	client := pathoram.NewORAMClient(store, pathoram.BUCKET_SIZE, pathoram.OptionNDAPositionMap)

	var data core.BasicData
	data[0] = 10

	check(client.Write(data, 10))

	_, err = client.Read(10)
	check(err)
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

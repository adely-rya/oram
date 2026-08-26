package main

import (
	"github.com/XXXX-1/oram/core"
	"github.com/XXXX-1/oram/oram/pathoram/recursive"
)

func main() {
	const leafCount uint64 = 128

	client, err := recursive.DefaultInMemory[core.BasicData](
		leafCount,
	)
	check(err)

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

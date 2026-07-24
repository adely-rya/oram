package main

import (
	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/oram/pathoram/recursive"
)

func main() {
	const leafCount uint64 = 16
	const positionMapCount = 1

	client, err := recursive.DefaultInMemory[core.BasicData](
		leafCount,
		positionMapCount,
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

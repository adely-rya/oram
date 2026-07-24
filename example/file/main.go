package main

import (
	"path/filepath"
	"runtime"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/oram/pathoram"
)

func main() {
	const leafCount uint64 = 16

	client, err := pathoram.DefaultOnFile[core.BasicData](
		leafCount,
		databasePath("oram.db"),
		databasePath("positions.db"),
	)
	check(err)

	var data core.BasicData
	data[0] = 10

	check(client.Write(data, 10))

	_, err = client.Read(10)
	check(err)
}

func databasePath(name string) string {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		return name
	}

	return filepath.Join(filepath.Dir(filename), name)
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

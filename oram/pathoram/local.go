package pathoram

import (
	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/oram/pathoram/positionmap"
)

var DefaultBucketSize = 4

func Default[T core.Selectable](
	storage core.IO[Bucket[T]],
) *ORAMClient[T, *positionmap.PositionMap] {
	server := NewServer(storage)
	n := server.Storage.Size()
	positionMap := positionmap.New(n)

	return NewClient(*server, positionMap, DefaultBucketSize)
}

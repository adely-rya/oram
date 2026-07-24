package pathoram

import (
	"github.com/adely-rya/oram"
	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/security/linearscan"
)

var DefaultBucketSize = 4

func Default[T core.Selectable](
	store core.IO[Bucket[T]],
	positions core.IO[PositionEntry],
) *ORAMClient[T] {
	server := NewServer(store)
	positionMap := NewPositionMap(positions)

	return NewClient(*server, positionMap, DefaultBucketSize)
}

// Due to being constant time algorithm, it takes a lot of time for accesing data.
func DefaultInMemory[T core.Selectable](max uint64) (*ORAMClient[T], error) {
	size := 2*max - 1
	store, err := oram.DefaultMemoryIO[Bucket[T]](
		size,
	)

	if err != nil {
		return nil, err
	}

	positions, err := oram.DefaultMemoryIO[PositionEntry](
		size,
	)

	ctPositions := linearscan.New(positions)

	return Default(store, ctPositions), nil
}

// Due to being constant time algorithm, it takes a lot of time for accesing data.
func DefaultOnFile[T core.Selectable](max uint64, storeName, positionsName string) (*ORAMClient[T], error) {
	size := 2*max - 1

	store, err := oram.DefaultFileIO[Bucket[T]](storeName, size)
	if err != nil {
		return nil, err
	}

	positions, err := oram.DefaultFileIO[PositionEntry](positionsName, size)
	if err != nil {
		return nil, err
	}

	if err := store.Init(make(Bucket[T], BUCKET_SIZE)); err != nil {
		return nil, err
	}

	if err := positions.Init(PositionEntry{}); err != nil {
		return nil, err
	}

	ctPositions := linearscan.New(positions)

	return Default(store, ctPositions), nil
}

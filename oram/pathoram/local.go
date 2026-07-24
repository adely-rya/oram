package pathoram

import (
	"github.com/adely-rya/oram"
	"github.com/adely-rya/oram/core"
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

// note: this is not non-secret depend access algorithm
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

	return Default(store, positions), nil
}

// note: this is not non-secret depend access algorithm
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

	return Default(store, positions), nil
}

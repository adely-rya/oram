package pathoram

import (
	"fmt"

	"github.com/adely-rya/oram/io"
	"github.com/adely-rya/oram/utils"
)

const DefaultBucketSize = 4

type Block[T any] struct {
	ID    uint64
	Data  T
	Valid bool
}

type Bucket[T any] []Block[T]

type ORAMClient[T any] struct {
	Stash            Stash[T]
	PositionMap      PositionMap
	TreeORAMClientIO io.TreeORAMClientIO[Bucket[T]]
	BucketSize       int
}

func NewORAMClient[T any](
	clientIO io.TreeORAMClientIO[Bucket[T]],
	bucketSize int,
) *ORAMClient[T] {
	if bucketSize <= 0 {
		bucketSize = DefaultBucketSize
	}

	return &ORAMClient[T]{
		Stash:            NewStash[T](),
		PositionMap:      NewPositionMap(),
		TreeORAMClientIO: clientIO,
		BucketSize:       bucketSize,
	}
}

func (oram *ORAMClient[T]) Read(index uint64) (T, error) {
	value, ok, err := oram.Access(index, nil)
	if err != nil {
		var zero T
		return zero, err
	}
	if !ok {
		var zero T
		return zero, fmt.Errorf("block not found: index=%d", index)
	}

	return value, nil
}

func (oram *ORAMClient[T]) Write(value T, index uint64) error {
	_, _, err := oram.Access(index, &value)
	return err
}

func (oram *ORAMClient[T]) Access(index uint64, writeValue *T) (T, bool, error) {
	var zero T
	leafCount := oram.TreeORAMClientIO.LeafCount()

	leaf, ok := oram.PositionMap.Get(index)
	if !ok {
		var err error
		leaf, err = utils.RandUint64(leafCount)
		if err != nil {
			return zero, false, err
		}

		oram.PositionMap.Set(index, leaf)
	}

	path, err := oram.TreeORAMClientIO.Read(leaf)
	if err != nil {
		return zero, false, err
	}
	oram.Stash.AddPath(path)

	nextLeaf, err := utils.RandUint64(leafCount)
	if err != nil {
		return zero, false, err
	}
	oram.PositionMap.Set(index, nextLeaf)

	value, ok := oram.Stash.Get(index)

	if writeValue != nil {
		value, ok = *writeValue, true
		oram.Stash.Put(Block[T]{
			ID:    index,
			Data:  *writeValue,
			Valid: true,
		})
	}

	writePath := oram.Stash.EvictToPath(leaf, len(path), oram.BucketSize, &oram.PositionMap)
	if err := oram.TreeORAMClientIO.Write(writePath, leaf); err != nil {
		return zero, false, err
	}

	return value, ok, nil
}

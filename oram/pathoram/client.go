package pathoram

import (
	"crypto/subtle"
	"fmt"
	"math"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/io"
	positionmap "github.com/adely-rya/oram/oram/pathoram/positionmap"
	"github.com/adely-rya/oram/utils"
)

const SECURITY_BITS = 128
const BUCKET_SIZE = 4

type Block[T core.CTData] struct {
	ID    uint64
	Data  T
	Valid int
}

type Bucket[T core.CTData] []Block[T]

func (block *Block[T]) Select(candidate *Block[T], condition int) *Block[T] {
	id := utils.CtSelect64(condition, candidate.ID, block.ID)
	valid := subtle.ConstantTimeSelect(condition, candidate.Valid, block.Valid)
	data := block.Data.Select(candidate.Data, condition).(T)

	return &Block[T]{
		ID:    id,
		Data:  data,
		Valid: valid,
	}
}

type ORAMClient[T core.CTData, P positionmap.PositionMap] struct {
	Stash            Stash[T]
	PositionMap      P
	TreeORAMClientIO io.TreeORAMClientIO[Bucket[T]]
	BucketSize       int
}

func NewORAMClient[T core.CTData, P positionmap.PositionMap](
	clientIO io.TreeORAMClientIO[Bucket[T]],
	bucketSize int,
	option OptionPositionMap[P],
) *ORAMClient[T, P] {
	if bucketSize <= 0 {
		bucketSize = BUCKET_SIZE
	}

	n := clientIO.LeafCount()
	positionMap := option(n)

	stashSize := uint64(math.Ceil(
		(float64(SECURITY_BITS) + math.Log2(14.0)) /
			(-math.Log2(0.6002)),
	))

	return &ORAMClient[T, P]{
		Stash:            NewStash[T](stashSize),
		PositionMap:      positionMap,
		TreeORAMClientIO: clientIO,
		BucketSize:       bucketSize,
	}
}

func (oram *ORAMClient[T, P]) Read(index uint64) (T, error) {
	value, ok, err := oram.Access(index, nil)
	if err != nil {
		var zero T
		return zero, err
	}
	if ok == 0 {
		var zero T
		return zero, fmt.Errorf("block not found: index=%d", index)
	}

	return value, nil
}

func (oram *ORAMClient[T, P]) Write(value T, index uint64) error {
	_, _, err := oram.Access(index, &value)
	return err
}

func (oram *ORAMClient[T, P]) Access(index uint64, writeValue *T) (T, int, error) {
	var zero T
	leafCount := oram.TreeORAMClientIO.LeafCount()

	leaf, ok := oram.PositionMap.Get(index)
	if ok == 0 {
		var err error
		leaf, err = utils.RandUint64(leafCount)
		if err != nil {
			return zero, 0, err
		}

		oram.PositionMap.Set(index, leaf)
	}

	path, err := oram.TreeORAMClientIO.Read(leaf)
	if err != nil {
		return zero, 0, err
	}
	oram.Stash.AddPath(path, oram.BucketSize)

	nextLeaf, err := utils.RandUint64(leafCount)
	if err != nil {
		return zero, 0, err
	}
	oram.PositionMap.Set(index, nextLeaf)

	value, ok := oram.Stash.Get(index)

	if writeValue != nil {
		value, ok = *writeValue, 1
		oram.Stash.Put(Block[T]{
			ID:    index,
			Data:  *writeValue,
			Valid: 1,
		})
	}

	writePath := oram.Stash.EvictToPath(leaf, len(path), oram.BucketSize, oram.PositionMap)
	if err := oram.TreeORAMClientIO.Write(writePath, leaf); err != nil {
		return zero, 0, err
	}

	return value, ok, nil
}

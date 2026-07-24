package pathoram

import (
	crand "crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/utils"
)

const SECURITY_BITS = 128
const BUCKET_SIZE = 4

var ErrBlockNotFound = errors.New("pathoram: block not found")

type Block[T core.Selectable] struct {
	ID    uint64
	Data  T
	Valid int
}

type Bucket[T core.Selectable] []Block[T]

func (block Block[T]) Select(candidate Block[T], condition int) Block[T] {
	id := utils.CtSelect64(condition, candidate.ID, block.ID)
	valid := subtle.ConstantTimeSelect(condition, candidate.Valid, block.Valid)
	data := selectData(block.Data, candidate.Data, condition)

	return Block[T]{
		ID:    id,
		Data:  data,
		Valid: valid,
	}
}

func selectData[T core.Selectable](oldValue T, newValue T, condition int) T {
	if oldData, ok := any(oldValue).(core.BasicData); ok {
		newData := any(newValue).(core.BasicData)
		var out core.BasicData
		condition = subtle.ConstantTimeEq(int32(condition), 1)

		for i := 0; i < core.BasicDataSize; i++ {
			out[i] = uint8(subtle.ConstantTimeSelect(
				condition,
				int(newData[i]),
				int(oldData[i]),
			))
		}

		return any(out).(T)
	}

	return oldValue.Select(newValue, condition).(T)
}

func randLeaf(leafCount uint64) (uint64, error) {
	var buf [8]byte
	if _, err := crand.Read(buf[:]); err != nil {
		return 0, err
	}

	return binary.LittleEndian.Uint64(buf[:]) & (leafCount - 1), nil
}

type ORAMClient[T core.Selectable] struct {
	Stash       Stash[T]
	PositionMap *PositionMap
	Server      PathORAMServer[Bucket[T], core.IO[Bucket[T]]]
	BucketSize  int
}

func NewClient[T core.Selectable](
	server PathORAMServer[Bucket[T], core.IO[Bucket[T]]],
	positionMap *PositionMap,
	bucketSize int,
) *ORAMClient[T] {
	if bucketSize <= 0 {
		bucketSize = BUCKET_SIZE
	}

	stashSize := uint64(math.Ceil(
		(float64(SECURITY_BITS) + math.Log2(14.0)) /
			(-math.Log2(0.6002)),
	))

	return &ORAMClient[T]{
		Stash:       NewStash[T](stashSize),
		PositionMap: positionMap,
		Server:      server,
		BucketSize:  bucketSize,
	}
}

func (oram *ORAMClient[T]) Read(index uint64) (T, error) {
	value, ok, err := oram.Access(index, nil)
	if err != nil {
		var zero T
		return zero, err
	}
	if ok == 0 {
		var zero T
		return zero, fmt.Errorf("%w: index=%d", ErrBlockNotFound, index)
	}

	return value, nil
}

func (oram *ORAMClient[T]) Write(value T, index uint64) error {
	_, _, err := oram.Access(index, &value)
	return err
}

func (oram *ORAMClient[T]) Size() uint64 {
	return oram.PositionMap.Size()
}

func (oram *ORAMClient[T]) Access(index uint64, writeValue *T) (T, int, error) {
	var zero T
	leafCount := oram.Server.LeafCount()

	position, err := oram.PositionMap.ReadOrEmpty(index)
	if err != nil {
		return zero, 0, err
	}

	leaf := position.Leaf
	if position.Valid == 0 {
		var err error
		leaf, err = randLeaf(leafCount)
		if err != nil {
			return zero, 0, err
		}

		if err := oram.PositionMap.Write(PositionEntry{
			Leaf:  leaf,
			Valid: 1,
		}, index); err != nil {
			return zero, 0, err
		}
	}

	path, err := oram.Server.ReadPath(leaf)
	if err != nil {
		return zero, 0, err
	}
	oram.Stash.AddPath(path, oram.BucketSize)

	nextLeaf, err := randLeaf(leafCount)
	if err != nil {
		return zero, 0, err
	}
	if err := oram.PositionMap.Write(PositionEntry{
		Leaf:  nextLeaf,
		Valid: 1,
	}, index); err != nil {
		return zero, 0, err
	}

	value, ok := oram.Stash.Get(index)

	if writeValue != nil {
		value, ok = *writeValue, 1
		oram.Stash.Put(Block[T]{
			ID:    index,
			Data:  *writeValue,
			Valid: 1,
		})
	}

	writePath, err := oram.Stash.EvictToPath(
		leaf,
		len(path),
		oram.BucketSize,
		oram.PositionMap,
	)
	if err != nil {
		return zero, 0, err
	}
	if err := oram.Server.WritePath(writePath, leaf); err != nil {
		return zero, 0, err
	}

	return value, ok, nil
}

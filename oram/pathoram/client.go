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

// The 14*0.6^R stash-overflow bound used below is proven for Z=5.
const BUCKET_SIZE = 5

var ErrBlockNotFound = errors.New("pathoram: block not found")
var ErrStashOverflow = errors.New("pathoram: stash overflow")

type Block[T core.Selectable[T]] struct {
	ID    uint64
	Leaf  uint64
	Data  T
	Valid int
}

type Bucket[T core.Selectable[T]] []Block[T]

func (block Block[T]) Select(candidate Block[T], condition int) Block[T] {
	id := utils.CtSelect64(condition, candidate.ID, block.ID)
	leaf := utils.CtSelect64(condition, candidate.Leaf, block.Leaf)
	valid := subtle.ConstantTimeSelect(condition, candidate.Valid, block.Valid)
	data := core.Select(block.Data, candidate.Data, condition)

	return Block[T]{
		ID:    id,
		Leaf:  leaf,
		Data:  data,
		Valid: valid,
	}
}

func randLeaf(leafCount uint64) (uint64, error) {
	var buf [8]byte
	if _, err := crand.Read(buf[:]); err != nil {
		return 0, err
	}

	return binary.LittleEndian.Uint64(buf[:]) & (leafCount - 1), nil
}

type ORAMClient[T core.Selectable[T]] struct {
	Stash       Stash[T]
	PositionMap PositionMapAccess
	Server      ORAMServer[Bucket[T], core.IO[Bucket[T]]]
	BucketSize  int
}

type accessState struct {
	index    uint64
	leaf     uint64
	nextLeaf uint64
	pathLen  int
}

func NewClient[T core.Selectable[T]](
	server ORAMServer[Bucket[T], core.IO[Bucket[T]]],
	positionMap PositionMapAccess,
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
	value, ok, state, err := oram.prepareAccess(index)
	if err != nil {
		return zero, 0, err
	}
	storedValue := value
	storedValid := ok

	if writeValue != nil {
		storedValue, storedValid = *writeValue, 1
	}
	if err := oram.commitAccess(state, storedValue, storedValid); err != nil {
		return zero, 0, err
	}

	return value, ok, nil
}

func (oram *ORAMClient[T]) prepareAccess(
	index uint64,
) (T, int, accessState, error) {
	var zero T
	leafCount := oram.Server.LeafCount()

	nextLeaf, err := randLeaf(leafCount)
	if err != nil {
		return zero, 0, accessState{}, err
	}

	fallbackLeaf, err := randLeaf(leafCount)
	if err != nil {
		return zero, 0, accessState{}, err
	}

	position, err := oram.PositionMap.Swap(PositionEntry{
		Leaf:  nextLeaf,
		Valid: 1,
	}, index)
	if err != nil {
		return zero, 0, accessState{}, err
	}

	leaf := utils.CtSelect64(position.Valid, position.Leaf, fallbackLeaf)
	path, err := oram.Server.ReadPath(leaf)
	if err != nil {
		return zero, 0, accessState{}, err
	}
	if oram.Stash.AddPath(path, oram.BucketSize) == 0 {
		return zero, 0, accessState{}, ErrStashOverflow
	}

	value, ok := oram.Stash.Get(index)
	state := accessState{
		index:    index,
		leaf:     leaf,
		nextLeaf: nextLeaf,
		pathLen:  len(path),
	}

	return value, ok, state, nil
}

func (oram *ORAMClient[T]) commitAccess(
	state accessState,
	value T,
	valid int,
) error {
	if oram.Stash.Put(Block[T]{
		ID:    state.index,
		Leaf:  state.nextLeaf,
		Data:  value,
		Valid: valid,
	}) == 0 {
		return ErrStashOverflow
	}

	writePath := oram.Stash.EvictToPath(
		state.leaf,
		state.pathLen,
		oram.BucketSize,
	)
	return oram.Server.WritePath(writePath, state.leaf)
}

package recursive

import (
	"fmt"

	"github.com/adely-rya/oram"
	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/oram/pathoram"
	"github.com/adely-rya/oram/security/linearscan"
)

type ORAMClient[T core.Selectable, I core.IO[pathoram.PositionEntry]] struct {
	Stash        pathoram.Stash[T]
	Client       pathoram.ORAMClient[T]
	PositionMaps []pathoram.PositionMap
}

func New[T core.Selectable, I core.IO[pathoram.PositionEntry]](
	client *pathoram.ORAMClient[T],
	positionMaps []pathoram.PositionMap,
) *ORAMClient[T, I] {
	return &ORAMClient[T, I]{
		Stash:        client.Stash,
		Client:       *client,
		PositionMaps: positionMaps,
	}
}

func Default[T core.Selectable, I core.IO[pathoram.PositionEntry]](
	store core.IO[pathoram.Bucket[T]],
	positionStores []core.IO[pathoram.Bucket[pathoram.PositionEntry]],
	positions I,
) *ORAMClient[T, I] {
	positionMaps := make([]pathoram.PositionMap, len(positionStores)+1)
	var positionIO core.IO[pathoram.PositionEntry] = positions

	for i := len(positionStores) - 1; i >= 0; i-- {
		positionClient := pathoram.Default(
			positionStores[i],
			positionIO,
		)

		positionMaps[i+1] = *positionClient.PositionMap
		positionIO = positionClient
	}

	client := pathoram.Default(store, positionIO)
	positionMaps[0] = *client.PositionMap

	return New[T, I](client, positionMaps)
}

func DefaultInMemory[T core.Selectable](
	max uint64,
	positionMapCount int,
) (*ORAMClient[T, core.IO[pathoram.PositionEntry]], error) {
	size := 2*max - 1

	store, err := oram.DefaultMemoryIO[pathoram.Bucket[T]](size)
	if err != nil {
		return nil, err
	}

	positionStores := make(
		[]core.IO[pathoram.Bucket[pathoram.PositionEntry]],
		positionMapCount,
	)
	for i := range positionStores {
		positionStores[i], err = oram.DefaultMemoryIO[pathoram.Bucket[pathoram.PositionEntry]](size)
		if err != nil {
			return nil, err
		}
	}

	positions, err := oram.DefaultMemoryIO[pathoram.PositionEntry](size)
	if err != nil {
		return nil, err
	}

	var ctPositions core.IO[pathoram.PositionEntry] = linearscan.New(positions)

	return Default[T](store, positionStores, ctPositions), nil
}

func DefaultOnFile[T core.Selectable](
	max uint64,
	storeName string,
	positionStoreNames []string,
	positionsName string,
) (*ORAMClient[T, core.IO[pathoram.PositionEntry]], error) {
	size := 2*max - 1

	store, err := oram.DefaultFileIO[pathoram.Bucket[T]](storeName, size)
	if err != nil {
		return nil, err
	}
	if err := store.Init(make(pathoram.Bucket[T], pathoram.BUCKET_SIZE)); err != nil {
		return nil, err
	}

	positionStores := make(
		[]core.IO[pathoram.Bucket[pathoram.PositionEntry]],
		len(positionStoreNames),
	)
	for i := range positionStoreNames {
		positionStore, err := oram.DefaultFileIO[pathoram.Bucket[pathoram.PositionEntry]](positionStoreNames[i], size)
		if err != nil {
			return nil, err
		}
		if err := positionStore.Init(make(
			pathoram.Bucket[pathoram.PositionEntry],
			pathoram.BUCKET_SIZE,
		)); err != nil {
			return nil, err
		}

		positionStores[i] = positionStore
	}

	positions, err := oram.DefaultFileIO[pathoram.PositionEntry](
		positionsName,
		size,
	)
	if err != nil {
		return nil, err
	}
	if err := positions.Init(pathoram.PositionEntry{}); err != nil {
		return nil, err
	}

	var ctPositions core.IO[pathoram.PositionEntry] = linearscan.New(positions)

	return Default(store, positionStores, ctPositions), nil
}

func (oram *ORAMClient[T, I]) Read(index uint64) (T, error) {
	value, ok, err := oram.Access(index, nil)
	if err != nil {
		var zero T
		return zero, err
	}
	if ok == 0 {
		var zero T
		return zero, fmt.Errorf("%w: index=%d", pathoram.ErrBlockNotFound, index)
	}

	return value, nil
}

func (oram *ORAMClient[T, I]) Write(value T, index uint64) error {
	_, _, err := oram.Access(index, &value)
	return err
}

func (oram *ORAMClient[T, I]) Size() uint64 {
	return oram.Client.Size()
}

func (oram *ORAMClient[T, I]) Access(index uint64, writeValue *T) (T, int, error) {
	return oram.Client.Access(index, writeValue)
}

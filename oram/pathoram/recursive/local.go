package recursive

import (
	"github.com/adely-rya/oram"
	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/oram/pathoram"
	"github.com/adely-rya/oram/security/linearscan"
	"github.com/adely-rya/oram/utils"
)

func Default[T core.Selectable[T]](
	store core.IO[pathoram.Bucket[T]],
	positionStores []core.IO[pathoram.Bucket[pathoram.PositionBlock]],
	positions pathoram.PositionStorage,
) *ORAMClient[T] {
	blockCounts := recursiveBlockCounts(
		(store.Size()+1)/2,
		len(positionStores),
	)
	bottomPositionMap := pathoram.NewPositionMap(positions)
	var positionMap pathoram.PositionMapAccess = bottomPositionMap

	positionClients := make(
		[]*pathoram.ORAMClient[pathoram.PositionBlock],
		len(positionStores),
	)
	for i := len(positionStores) - 1; i >= 0; i-- {
		server := pathoram.NewServer(positionStores[i])
		positionClient := pathoram.NewClient(
			*server,
			positionMap,
			pathoram.DefaultBucketSize,
		)
		positionClients[i] = positionClient
		positionMap = &RecursivePositionMap{
			client:     positionClient,
			entryCount: blockCounts[i],
		}
	}

	server := pathoram.NewServer(store)
	client := pathoram.NewClient(
		*server,
		positionMap,
		pathoram.DefaultBucketSize,
	)

	return &ORAMClient[T]{
		Client:            client,
		PositionClients:   positionClients,
		BottomPositionMap: bottomPositionMap,
	}
}

func DefaultInMemory[T core.Selectable[T]](
	max uint64,
	positionMapCount int,
) (*ORAMClient[T], error) {
	store, err := oram.DefaultMemoryIO[pathoram.Bucket[T]](utils.TreeSize(max))
	if err != nil {
		return nil, err
	}
	if err := initBuckets(store); err != nil {
		return nil, err
	}

	blockCounts := recursiveBlockCounts(max, positionMapCount)
	positionStores := make(
		[]core.IO[pathoram.Bucket[pathoram.PositionBlock]],
		positionMapCount,
	)
	for i := range positionStores {
		leaves := utils.NextPowerOfTwo(blockCounts[i+1])
		positionStores[i], err = oram.DefaultMemoryIO[pathoram.Bucket[pathoram.PositionBlock]](utils.TreeSize(leaves))
		if err != nil {
			return nil, err
		}
		if err := initBuckets(positionStores[i]); err != nil {
			return nil, err
		}
	}

	positions, err := oram.DefaultMemoryIO[pathoram.PositionEntry](
		blockCounts[len(blockCounts)-1],
	)
	if err != nil {
		return nil, err
	}

	return Default[T](
		store,
		positionStores,
		linearscan.New(positions),
	), nil
}

func DefaultOnFile[T core.Selectable[T]](
	max uint64,
	storeName string,
	positionStoreNames []string,
	positionsName string,
) (*ORAMClient[T], error) {
	store, err := oram.DefaultFileIO[pathoram.Bucket[T]](
		storeName,
		utils.TreeSize(max),
	)
	if err != nil {
		return nil, err
	}
	if err := store.Init(make(pathoram.Bucket[T], pathoram.BUCKET_SIZE)); err != nil {
		return nil, err
	}

	blockCounts := recursiveBlockCounts(max, len(positionStoreNames))
	positionStores := make(
		[]core.IO[pathoram.Bucket[pathoram.PositionBlock]],
		len(positionStoreNames),
	)
	for i := range positionStoreNames {
		leaves := utils.NextPowerOfTwo(blockCounts[i+1])
		positionStore, err := oram.DefaultFileIO[pathoram.Bucket[pathoram.PositionBlock]](
			positionStoreNames[i],
			utils.TreeSize(leaves),
		)
		if err != nil {
			return nil, err
		}
		if err := positionStore.Init(make(
			pathoram.Bucket[pathoram.PositionBlock],
			pathoram.BUCKET_SIZE,
		)); err != nil {
			return nil, err
		}
		positionStores[i] = positionStore
	}

	positions, err := oram.DefaultFileIO[pathoram.PositionEntry](
		positionsName,
		blockCounts[len(blockCounts)-1],
	)
	if err != nil {
		return nil, err
	}
	if err := positions.Init(pathoram.PositionEntry{}); err != nil {
		return nil, err
	}

	return Default(
		store,
		positionStores,
		linearscan.New(positions),
	), nil
}

func recursiveBlockCounts(max uint64, positionMapCount int) []uint64 {
	counts := make([]uint64, positionMapCount+1)
	counts[0] = max

	for i := 0; i < positionMapCount; i++ {
		counts[i+1] = (counts[i] +
			pathoram.PositionEntriesPerBlock - 1) /
			pathoram.PositionEntriesPerBlock
	}

	return counts
}

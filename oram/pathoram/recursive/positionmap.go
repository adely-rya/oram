package recursive

import "github.com/adely-rya/oram/oram/pathoram"

type RecursivePositionMap struct {
	client     *pathoram.ORAMClient[pathoram.PositionBlock]
	entryCount uint64
}

func (positionMap *RecursivePositionMap) Swap(
	replacement pathoram.PositionEntry,
	index uint64,
) (pathoram.PositionEntry, error) {
	blockIndex := index / pathoram.PositionEntriesPerBlock
	offset := index % pathoram.PositionEntriesPerBlock

	return pathoram.SwapPositionBlockEntry(
		positionMap.client,
		blockIndex,
		offset,
		replacement,
	)
}

func (positionMap *RecursivePositionMap) Size() uint64 {
	return positionMap.entryCount
}

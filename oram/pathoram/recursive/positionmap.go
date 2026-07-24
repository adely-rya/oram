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
	var previous pathoram.PositionEntry

	_, _, err := positionMap.client.AccessUpdate(
		blockIndex,
		func(block pathoram.PositionBlock) pathoram.PositionBlock {
			var updated pathoram.PositionBlock
			previous, updated = block.Swap(offset, replacement)
			return updated
		},
	)
	if err != nil {
		return pathoram.PositionEntry{}, err
	}

	return previous, nil
}

func (positionMap *RecursivePositionMap) Size() uint64 {
	return positionMap.entryCount
}

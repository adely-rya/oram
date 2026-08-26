package pathoram

// SwapPositionBlockEntry swaps one entry using one ORAM access.
// It scans every entry so offset never becomes a client-memory index.
func SwapPositionBlockEntry(
	client *ORAMClient[PositionBlock],
	blockIndex uint64,
	offset uint64,
	replacement PositionEntry,
) (PositionEntry, error) {
	var zero PositionEntry
	block, _, state, err := client.prepareAccess(blockIndex)
	if err != nil {
		return zero, err
	}

	previous, updated := block.Swap(offset, replacement)
	if err := client.commitAccess(state, updated, 1); err != nil {
		return zero, err
	}

	return previous, nil
}

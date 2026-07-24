package pathoram

import (
	"encoding/binary"
	"fmt"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/utils"
)

const (
	serializedEntrySize         = core.BasicDataSize
	positionEntryContentSize    = 16
	PositionEntriesPerBlock     = serializedEntrySize / positionEntryContentSize
	serializedPositionBlockSize = PositionEntriesPerBlock * positionEntryContentSize
)

type PositionEntry struct {
	Leaf  uint64
	Valid int
}

func (entry PositionEntry) Select(candidate PositionEntry, condition int) PositionEntry {
	return PositionEntry{
		Leaf:  utils.CtSelect64(condition, candidate.Leaf, entry.Leaf),
		Valid: utils.CtSelectBit(condition, entry.Valid, candidate.Valid),
	}
}

func (entry PositionEntry) Serialize() ([]byte, error) {
	buf := make([]byte, serializedEntrySize)
	binary.LittleEndian.PutUint64(buf[:8], entry.Leaf)
	binary.LittleEndian.PutUint64(buf[8:16], uint64(int64(entry.Valid)))
	return buf, nil
}

func (entry PositionEntry) Deserialize(buf []byte) (core.Serializable, error) {
	if len(buf) != serializedEntrySize {
		return PositionEntry{}, fmt.Errorf(
			"positionmap: serialized entry size mismatch: got=%d, want=%d",
			len(buf),
			serializedEntrySize,
		)
	}

	return PositionEntry{
		Leaf:  binary.LittleEndian.Uint64(buf[:8]),
		Valid: int(int64(binary.LittleEndian.Uint64(buf[8:16]))),
	}, nil
}

func (entry PositionEntry) ContentSize() uint64 {
	return serializedEntrySize
}

type PositionBlock [PositionEntriesPerBlock]PositionEntry

func (block PositionBlock) Select(candidate PositionBlock, condition int) PositionBlock {
	var result PositionBlock
	for i := 0; i < PositionEntriesPerBlock; i++ {
		result[i] = block[i].Select(candidate[i], condition)
	}
	return result
}

// Swap scans every entry so offset never becomes a client-memory index.
func (block PositionBlock) Swap(
	offset uint64,
	replacement PositionEntry,
) (PositionEntry, PositionBlock) {
	var previous PositionEntry
	var updated PositionBlock

	for i := 0; i < PositionEntriesPerBlock; i++ {
		match := utils.CtEqUint64(offset, uint64(i))
		previous = previous.Select(block[i], match)
		updated[i] = block[i].Select(replacement, match)
	}

	return previous, updated
}


func (block PositionBlock) Serialize() ([]byte, error) {
	buf := make([]byte, serializedPositionBlockSize)
	for i := 0; i < PositionEntriesPerBlock; i++ {
		start := i * positionEntryContentSize
		binary.LittleEndian.PutUint64(buf[start:start+8], block[i].Leaf)
		binary.LittleEndian.PutUint64(
			buf[start+8:start+positionEntryContentSize],
			uint64(int64(block[i].Valid)),
		)
	}
	return buf, nil
}

func (block PositionBlock) Deserialize(buf []byte) (core.Serializable, error) {
	if len(buf) != serializedPositionBlockSize {
		return PositionBlock{}, fmt.Errorf(
			"positionmap: serialized block size mismatch: got=%d, want=%d",
			len(buf),
			serializedPositionBlockSize,
		)
	}

	var result PositionBlock
	for i := 0; i < PositionEntriesPerBlock; i++ {
		start := i * positionEntryContentSize
		result[i] = PositionEntry{
			Leaf: binary.LittleEndian.Uint64(buf[start : start+8]),
			Valid: int(int64(binary.LittleEndian.Uint64(
				buf[start+8 : start+positionEntryContentSize],
			))),
		}
	}
	return result, nil
}

func (block PositionBlock) ContentSize() uint64 {
	return serializedPositionBlockSize
}

type PositionMapAccess interface {
	Swap(PositionEntry, uint64) (PositionEntry, error)
	Size() uint64
}

// PositionStorage atomically swaps one entry without exposing its index through
// the storage access pattern.
type PositionStorage interface {
	core.IO[PositionEntry]
	Swap(PositionEntry, uint64) (PositionEntry, error)
}

type PositionMap struct {
	Storage PositionStorage
}

func NewPositionMap(storage PositionStorage) *PositionMap {
	return &PositionMap{
		Storage: storage,
	}
}

func (positionMap *PositionMap) Swap(
	value PositionEntry,
	index uint64,
) (PositionEntry, error) {
	return positionMap.Storage.Swap(value, index)
}

func (positionMap *PositionMap) Size() uint64 {
	return positionMap.Storage.Size()
}

package pathoram

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/utils"
)

const serializedEntrySize = core.BasicDataSize

type PositionEntry struct {
	Leaf  uint64
	Valid int
}

func (entry PositionEntry) Select(candidate core.Selectable, condition int) core.Selectable {
	candidateEntry := candidate.(PositionEntry)

	return PositionEntry{
		Leaf:  utils.CtSelect64(condition, candidateEntry.Leaf, entry.Leaf),
		Valid: utils.CtSelectBit(condition, entry.Valid, candidateEntry.Valid),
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

type PositionMap struct {
	Storage core.IO[PositionEntry]
}

func NewPositionMap(storage core.IO[PositionEntry]) *PositionMap {
	return &PositionMap{
		Storage: storage,
	}
}

func (positionMap *PositionMap) Read(index uint64) (PositionEntry, error) {
	return positionMap.Storage.Read(index)
}

func (positionMap *PositionMap) Write(value PositionEntry, index uint64) error {
	return positionMap.Storage.Write(value, index)
}

func (positionMap *PositionMap) Size() uint64 {
	return positionMap.Storage.Size()
}

func (positionMap *PositionMap) ReadOrEmpty(
	blockID uint64,
) (PositionEntry, error) {
	entry, err := positionMap.Read(blockID)
	if errors.Is(err, ErrBlockNotFound) {
		return PositionEntry{}, nil
	}

	return entry, err
}

func (positionMap *PositionMap) OnPath(
	blockID uint64,
	pathLeaf uint64,
	depth int,
	pathLen int,
) (int, error) {
	entry, err := positionMap.ReadOrEmpty(blockID)
	if err != nil {
		return 0, err
	}

	height := pathLen - 1
	shift := uint(height - depth)

	prefixMatch := utils.CtEqUint64(entry.Leaf>>shift, pathLeaf>>shift)
	isRoot := utils.CtEqUint64(uint64(depth), 0)

	onPath := isRoot | (utils.CtNot(isRoot) & prefixMatch)

	return entry.Valid & onPath, nil
}

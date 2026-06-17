package pathoram

import (
	"fmt"
	"math/bits"

	"github.com/adely-rya/oram/storage"
)

type PathORAMServer[T any, S storage.Storage[T]] struct {
	Storage S
}

func NewPathORAMServer[T any, S storage.Storage[T]](store S) *PathORAMServer[T, S] {
	return &PathORAMServer[T, S]{
		Storage: store,
	}
}

func (oram *PathORAMServer[T, S]) LeafCount() uint64 {
	return (oram.Storage.Size() + 1) / 2
}

func (oram *PathORAMServer[T, S]) Path(leaf uint64) ([]uint64, error) {
	leafCount := oram.LeafCount()
	if leafCount == 0 {
		return nil, fmt.Errorf("tree has no leaves")
	}

	if leaf >= leafCount {
		return nil, fmt.Errorf(
			"leaf index out of range: leaf=%d, range=[0, %d]",
			leaf,
			leafCount-1,
		)
	}

	if leafCount&(leafCount-1) != 0 {
		return nil, fmt.Errorf("number of leaves must be a power of two: N=%d", leafCount)
	}

	nodeIndex := (leafCount - 1) + leaf

	pathLen := bits.Len64(leafCount)

	path := make([]uint64, pathLen)

	for i := pathLen; i > 0; i-- {
		path[i-1] = nodeIndex

		if nodeIndex == 0 {
			break
		}

		nodeIndex = (nodeIndex - 1) / 2
	}

	return path, nil
}

func (oram *PathORAMServer[T, S]) ReadPath(leafIndex uint64) ([]T, error) {
	nodeIndexes, err := oram.Path(leafIndex)
	if err != nil {
		return nil, err
	}

	leaves := []T{}
	for _, i := range nodeIndexes {
		leaf, err := oram.Storage.Read(i)
		if err != nil {
			return nil, err
		}

		leaves = append(leaves, leaf)
	}

	return leaves, nil
}

func (oram *PathORAMServer[T, S]) WritePath(leaves []T, leafIndex uint64) error {
	nodeIndexes, err := oram.Path(leafIndex)
	if err != nil {
		return err
	}

	if len(leaves) != len(nodeIndexes) {
		return fmt.Errorf("path length mismatch: got=%d want=%d", len(leaves), len(nodeIndexes))
	}

	for i := range leaves {
		err = oram.Storage.Write(leaves[i], nodeIndexes[i])
		if err != nil {
			return err
		}
	}

	return nil
}

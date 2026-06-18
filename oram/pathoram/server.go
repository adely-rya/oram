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
	nodeIndex, pathLen, err := oram.pathInfo(leaf)
	if err != nil {
		return nil, err
	}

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
	nodeIndex, pathLen, err := oram.pathInfo(leafIndex)
	if err != nil {
		return nil, err
	}

	leaves := make([]T, pathLen)
	for i := pathLen; i > 0; i-- {
		leaf, err := oram.Storage.Read(nodeIndex)
		if err != nil {
			return nil, err
		}

		leaves[i-1] = leaf
		if i > 1 {
			nodeIndex = (nodeIndex - 1) / 2
		}
	}

	return leaves, nil
}

func (oram *PathORAMServer[T, S]) WritePath(leaves []T, leafIndex uint64) error {
	nodeIndex, pathLen, err := oram.pathInfo(leafIndex)
	if err != nil {
		return err
	}

	if len(leaves) != pathLen {
		return fmt.Errorf("path length mismatch: got=%d want=%d", len(leaves), pathLen)
	}

	for i := pathLen; i > 0; i-- {
		err = oram.Storage.Write(leaves[i-1], nodeIndex)
		if err != nil {
			return err
		}

		if i > 1 {
			nodeIndex = (nodeIndex - 1) / 2
		}
	}

	return nil
}

func (oram *PathORAMServer[T, S]) pathInfo(leaf uint64) (uint64, int, error) {
	leafCount := oram.LeafCount()
	if leafCount == 0 {
		return 0, 0, fmt.Errorf("tree has no leaves")
	}

	if leaf >= leafCount {
		return 0, 0, fmt.Errorf(
			"leaf index out of range: leaf=%d, range=[0, %d]",
			leaf,
			leafCount-1,
		)
	}

	if leafCount&(leafCount-1) != 0 {
		return 0, 0, fmt.Errorf("number of leaves must be a power of two: N=%d", leafCount)
	}

	return (leafCount - 1) + leaf, bits.Len64(leafCount), nil
}

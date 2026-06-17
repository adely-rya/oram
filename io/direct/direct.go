package direct

import (
	"github.com/adely-rya/oram/oram/pathoram"
	"github.com/adely-rya/oram/storage"
)

type DirectTreeORAM[T any, S storage.Storage[T]] struct {
	OramServer pathoram.PathORAMServer[T, S]
}

func NewDirectTreeORAM[T any, S storage.Storage[T]](store S) *DirectTreeORAM[T, S] {
	return &DirectTreeORAM[T, S]{
		OramServer: *pathoram.NewPathORAMServer[T, S](store),
	}
}

func (storage DirectTreeORAM[T, S]) LeafCount() uint64 {
	return storage.OramServer.LeafCount()
}

func (storage DirectTreeORAM[T, S]) Read(index uint64) ([]T, error) {
	return storage.OramServer.ReadPath(index)
}

func (storage DirectTreeORAM[T, S]) Write(leaves []T, index uint64) error {
	return storage.OramServer.WritePath(leaves, index)
}

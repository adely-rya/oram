package encrypt

import (
	"fmt"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/oram/pathoram"
	"github.com/adely-rya/oram/storage"
)

type EncryptedTreeORAM[T core.Serializable, U core.Serializable, S storage.Storage[U]] struct {
	OramServer pathoram.PathORAMServer[U, S]
	Encryption Encryption[T, U]
}

func NewEncryptionTreeORAM[T core.Serializable, U core.Serializable, S storage.Storage[U]](
	store S,
	key []byte,
) (*EncryptedTreeORAM[T, U, S], error) {
	encryption, err := NewEncryption[T, U](key)
	if err != nil {
		return nil, err
	}

	return &EncryptedTreeORAM[T, U, S]{
		OramServer: *pathoram.NewPathORAMServer(store),
		Encryption: encryption,
	}, nil
}

func (tree EncryptedTreeORAM[T, U, S]) LeafCount() uint64 {
	return tree.OramServer.LeafCount()
}

func (tree EncryptedTreeORAM[T, U, S]) Read(index uint64) ([]T, error) {
	encryptedLeaves, err := tree.OramServer.ReadPath(index)
	if err != nil {
		return nil, err
	}

	leaves := make([]T, len(encryptedLeaves))
	for i, encryptedLeaf := range encryptedLeaves {
		leaf, err := tree.Encryption.Dec(encryptedLeaf)
		if err != nil {
			return nil, fmt.Errorf("encrypt: decrypt path node %d: %w", i, err)
		}

		leaves[i] = leaf
	}

	return leaves, nil
}

func (tree EncryptedTreeORAM[T, U, S]) Write(leaves []T, index uint64) error {
	encryptedLeaves := make([]U, len(leaves))
	for i, leaf := range leaves {
		encryptedLeaf, err := tree.Encryption.Enc(leaf)
		if err != nil {
			return fmt.Errorf("encrypt: encrypt path node %d: %w", i, err)
		}

		encryptedLeaves[i] = encryptedLeaf
	}

	return tree.OramServer.WritePath(encryptedLeaves, index)
}

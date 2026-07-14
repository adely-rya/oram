package merkle

import (
	"crypto/subtle"
	"errors"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/tree"
)

var ErrIntegrity = errors.New("merkle: integrity verification failed")

const (
	emptyTreeDomain = "github.com/adely-rya/oram/security/merkle:empty:v1"
	nodeDomain      = "github.com/adely-rya/oram/security/merkle:node:v1"
)

type MerkleTreeIO[T tree.Tree[MerkleNode[V]], V core.Serializable] struct {
	Tree T
	Root core.BasicData
}

func NewMerkleTreeIO[T tree.Tree[MerkleNode[V]], V core.Serializable](
	tree T,
	root core.BasicData,
) *MerkleTreeIO[T, V] {
	return &MerkleTreeIO[T, V]{
		Tree: tree,
		Root: root,
	}
}

func (m *MerkleTreeIO[T, V]) Size() uint64 {
	return m.Tree.Size()
}

func (m *MerkleTreeIO[T, V]) Init(value V) error {
	return m.rebuildFrom(func(_ uint64) (MerkleNode[V], error) {
		return MerkleNode[V]{Data: value}, nil
	})
}

func (m *MerkleTreeIO[T, V]) Rebuild() error {
	return m.rebuildFrom(m.Tree.Read)
}

func (m *MerkleTreeIO[T, V]) Read(index uint64) (V, error) {
	var zero V

	node, err := m.verifyPath(index)
	if err != nil {
		return zero, err
	}

	return node.Data, nil
}

func (m *MerkleTreeIO[T, V]) Write(value V, index uint64) error {
	rootHash, err := m.writePath(index, value)
	if err != nil {
		return err
	}

	m.Root = rootHash
	return nil
}

// VerifyRoot checks a calculated root against the trusted root without
// changing either the tree or the trusted root.
func (m *MerkleTreeIO[T, V]) VerifyRoot(root core.BasicData) error {
	if subtle.ConstantTimeCompare(root[:], m.Root[:]) == 0 {
		return integrityError("trusted root mismatch", 0)
	}
	return nil
}

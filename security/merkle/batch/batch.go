// Package batch provides Merkle tree IO for authenticating and updating a
// group of nodes together. Shared ancestors and proof nodes are read once,
// and every affected node is written once.
package batch

import (
	"sort"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/security/merkle"
	"github.com/adely-rya/oram/tree"
)

type MerkleTreeIO[
	T tree.Tree[merkle.MerkleNode[V]],
	V core.Serializable,
] struct {
	*merkle.MerkleTreeIO[T, V]
	pending map[uint64]V
}

func NewMerkleTreeIO[
	T tree.Tree[merkle.MerkleNode[V]],
	V core.Serializable,
](tree T, root core.BasicData) *MerkleTreeIO[T, V] {
	return &MerkleTreeIO[T, V]{
		MerkleTreeIO: merkle.NewMerkleTreeIO(tree, root),
		pending:      make(map[uint64]V),
	}
}

// Write buffers an update. Writing index 0 closes and commits the batch.
func (m *MerkleTreeIO[T, V]) Write(value V, index uint64) error {
	m.pending[index] = value

	if index != 0 {
		return nil
	}

	updates := m.pending
	m.pending = make(map[uint64]V)

	return m.writeBatch(updates)
}

// Abort discards buffered updates.
func (m *MerkleTreeIO[T, V]) Abort() {
	m.pending = make(map[uint64]V)
}

func (m *MerkleTreeIO[T, V]) Init(value V) error {
	m.Abort()
	return m.MerkleTreeIO.Init(value)
}

func (m *MerkleTreeIO[T, V]) Rebuild() error {
	m.Abort()
	return m.MerkleTreeIO.Rebuild()
}

// WriteBatch applies all supplied updates as one authenticated batch.
func (m *MerkleTreeIO[T, V]) WriteBatch(updates map[uint64]V) error {
	return m.writeBatch(updates)
}

func (m *MerkleTreeIO[T, V]) writeBatch(
	updates map[uint64]V,
) error {
	if len(updates) == 0 {
		return nil
	}

	size := m.Size()
	affected := affectedNodes(updates)
	order := make([]uint64, 0, len(affected))
	required := make(map[uint64]struct{}, len(affected)*2)

	for index := range affected {
		order = append(order, index)
		required[index] = struct{}{}

		for offset := uint64(1); offset <= 2; offset++ {
			child, exists := merkle.ChildIndex(index, offset, size)
			if exists {
				required[child] = struct{}{}
			}
		}
	}

	// Children have greater array indices than their parents.
	sort.Slice(order, func(i, j int) bool {
		return order[i] > order[j]
	})

	oldNodes := make(
		map[uint64]merkle.MerkleNode[V],
		len(required),
	)
	newNodes := make(
		map[uint64]merkle.MerkleNode[V],
		len(required),
	)
	oldHashes := make(
		map[uint64]core.BasicData,
		len(required),
	)
	newHashes := make(
		map[uint64]core.BasicData,
		len(required),
	)

	for index := range required {
		node, err := m.Tree.Read(index)
		if err != nil {
			return err
		}

		oldNodes[index] = node
		newNodes[index] = node
		oldHashes[index] = node.MerkleHash
		newHashes[index] = node.MerkleHash
	}

	for index, value := range updates {
		node := newNodes[index]
		node.Data = value
		newNodes[index] = node
	}

	children := func(
		index uint64,
		hashes map[uint64]core.BasicData,
	) [2]*core.BasicData {
		var result [2]*core.BasicData

		for offset := uint64(1); offset <= 2; offset++ {
			child, exists := merkle.ChildIndex(index, offset, size)
			if !exists {
				break
			}

			hash := hashes[child]
			result[offset-1] = &hash
		}

		return result
	}

	for _, index := range order {
		oldNode := oldNodes[index]
		newNode := newNodes[index]

		oldChildren := children(index, oldHashes)
		oldHash, err := oldNode.CalcMerkleHash(
			index,
			oldChildren[0],
			oldChildren[1],
		)
		if err != nil {
			return err
		}

		newChildren := children(index, newHashes)
		newHash, err := newNode.CalcMerkleHash(
			index,
			newChildren[0],
			newChildren[1],
		)
		if err != nil {
			return err
		}

		oldHashes[index] = oldHash
		newHashes[index] = newHash

		newNode.MerkleHash = newHash
		newNodes[index] = newNode
	}

	if err := m.VerifyRoot(oldHashes[0]); err != nil {
		return err
	}

	for _, index := range order {
		if err := m.Tree.Write(newNodes[index], index); err != nil {
			return err
		}
	}

	m.Root = newHashes[0]

	return nil
}

func affectedNodes[V core.Serializable](
	updates map[uint64]V,
) map[uint64]struct{} {
	affected := make(map[uint64]struct{}, len(updates))

	for index := range updates {
		for {
			affected[index] = struct{}{}

			if index == 0 {
				break
			}

			index = (index - 1) / 2
		}
	}

	return affected
}

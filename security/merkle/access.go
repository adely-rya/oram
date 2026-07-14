package merkle

import (
	"crypto/sha256"

	"github.com/adely-rya/oram/core"
)

func (m *MerkleTreeIO[T, V]) rebuildFrom(
	load func(uint64) (MerkleNode[V], error),
) error {
	rootHash := sha256.Sum256([]byte(emptyTreeDomain))

	for index := m.Size(); index > 0; index-- {
		nodeIndex := index - 1

		node, err := load(nodeIndex)
		if err != nil {
			return err
		}

		children, err := m.readChildHashes(nodeIndex)
		if err != nil {
			return err
		}

		rootHash, err = node.CalcMerkleHash(
			nodeIndex,
			children[0],
			children[1],
		)
		if err != nil {
			return err
		}

		node.MerkleHash = rootHash
		if err := m.Tree.Write(node, nodeIndex); err != nil {
			return err
		}
	}

	m.Root = rootHash
	return nil
}

func (m *MerkleTreeIO[T, V]) verifyPath(
	index uint64,
) (MerkleNode[V], error) {
	var zero MerkleNode[V]

	node, err := m.Tree.Read(index)
	if err != nil {
		return zero, err
	}

	children, err := m.readChildHashes(index)
	if err != nil {
		return zero, err
	}

	hash, err := node.CalcMerkleHash(index, children[0], children[1])
	if err != nil {
		return zero, err
	}

	if _, err := m.authenticateAncestors(index, hash, nil); err != nil {
		return zero, err
	}

	return node, nil
}

func (m *MerkleTreeIO[T, V]) writePath(
	index uint64,
	value V,
) (core.BasicData, error) {
	node, err := m.Tree.Read(index)
	if err != nil {
		return core.BasicData{}, err
	}

	children, err := m.readChildHashes(index)
	if err != nil {
		return core.BasicData{}, err
	}

	oldHash, err := node.CalcMerkleHash(index, children[0], children[1])
	if err != nil {
		return core.BasicData{}, err
	}

	node.Data = value
	newHash, err := node.CalcMerkleHash(index, children[0], children[1])
	if err != nil {
		return core.BasicData{}, err
	}

	rootHash, err := m.authenticateAncestors(index, oldHash, &newHash)
	if err != nil {
		return core.BasicData{}, err
	}

	node.MerkleHash = newHash
	if err := m.Tree.Write(node, index); err != nil {
		return core.BasicData{}, err
	}

	return rootHash, nil
}

// authenticateAncestors verifies oldHash against the trusted root. If newHash
// is present, it also propagates and stores the updated hashes while unwinding.
func (m *MerkleTreeIO[T, V]) authenticateAncestors(
	index uint64,
	oldHash core.BasicData,
	newHash *core.BasicData,
) (core.BasicData, error) {
	if index == 0 {
		if err := m.VerifyRoot(oldHash); err != nil {
			return core.BasicData{}, err
		}
		if newHash != nil {
			return *newHash, nil
		}
		return oldHash, nil
	}

	parentIndex, parent, siblingHash, err := m.readParent(index)
	if err != nil {
		return core.BasicData{}, err
	}

	oldParentHash, err := calcParentHash(
		parentIndex,
		parent,
		index,
		oldHash,
		siblingHash,
	)
	if err != nil {
		return core.BasicData{}, err
	}

	var newParentHash *core.BasicData
	if newHash != nil {
		hash, err := calcParentHash(
			parentIndex,
			parent,
			index,
			*newHash,
			siblingHash,
		)
		if err != nil {
			return core.BasicData{}, err
		}
		newParentHash = &hash
	}

	rootHash, err := m.authenticateAncestors(
		parentIndex,
		oldParentHash,
		newParentHash,
	)
	if err != nil {
		return core.BasicData{}, err
	}

	if newParentHash != nil {
		parent.MerkleHash = *newParentHash
		if err := m.Tree.Write(parent, parentIndex); err != nil {
			return core.BasicData{}, err
		}
	}

	return rootHash, nil
}

func (m *MerkleTreeIO[T, V]) readParent(
	index uint64,
) (uint64, MerkleNode[V], *core.BasicData, error) {
	var zero MerkleNode[V]

	parentIndex := (index - 1) / 2
	siblingOffset := uint64(1)
	if index%2 == 1 {
		siblingOffset = 2
	}

	siblingHash, err := m.readChildHash(parentIndex, siblingOffset)
	if err != nil {
		return 0, zero, nil, err
	}

	parent, err := m.Tree.Read(parentIndex)
	if err != nil {
		return 0, zero, nil, err
	}

	return parentIndex, parent, siblingHash, nil
}

func calcParentHash[V core.Serializable](
	parentIndex uint64,
	parent MerkleNode[V],
	childIndex uint64,
	childHash core.BasicData,
	siblingHash *core.BasicData,
) (core.BasicData, error) {
	if childIndex%2 == 1 {
		return parent.CalcMerkleHash(
			parentIndex,
			&childHash,
			siblingHash,
		)
	}

	return parent.CalcMerkleHash(
		parentIndex,
		siblingHash,
		&childHash,
	)
}

func (m *MerkleTreeIO[T, V]) readChildHashes(
	parentIndex uint64,
) ([2]*core.BasicData, error) {
	var children [2]*core.BasicData

	for offset := uint64(1); offset <= 2; offset++ {
		hash, err := m.readChildHash(parentIndex, offset)
		if err != nil {
			return children, err
		}
		children[offset-1] = hash
	}

	return children, nil
}

func (m *MerkleTreeIO[T, V]) readChildHash(
	parentIndex uint64,
	offset uint64,
) (*core.BasicData, error) {
	index, exists := ChildIndex(parentIndex, offset, m.Size())
	if !exists {
		return nil, nil
	}

	child, err := m.Tree.Read(index)
	if err != nil {
		return nil, err
	}

	hash := child.MerkleHash
	return &hash, nil
}

package merkle

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"github.com/adely-rya/oram/core"
)

// ChildIndex returns the array index for the requested child of parent.
// offset must be 1 for the left child or 2 for the right child.
func ChildIndex(parent, offset, size uint64) (uint64, bool) {
	if offset < 1 || offset > 2 {
		return 0, false
	}

	// Besides checking whether the child is in range, this expression avoids
	// overflowing 2*parent+offset.
	if size < offset || parent > (size-offset)/2 {
		return 0, false
	}

	index := 2*parent + offset
	return index, index < size
}

func hashNode(
	index uint64,
	data []byte,
	left *core.BasicData,
	right *core.BasicData,
) core.BasicData {
	h := sha256.New()

	h.Write([]byte(nodeDomain))

	var number [8]byte

	binary.LittleEndian.PutUint64(number[:], index)
	h.Write(number[:])

	binary.LittleEndian.PutUint64(number[:], uint64(len(data)))
	h.Write(number[:])

	h.Write(data)

	var children byte

	if left != nil {
		children |= 1
	}

	if right != nil {
		children |= 2
	}

	h.Write([]byte{children})

	if left != nil {
		h.Write(left[:])
	}

	if right != nil {
		h.Write(right[:])
	}

	var hash core.BasicData
	copy(hash[:], h.Sum(nil))

	return hash
}

func integrityError(reason string, index uint64) error {
	return fmt.Errorf(
		"%w: %s at index %d",
		ErrIntegrity,
		reason,
		index,
	)
}

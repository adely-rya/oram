// Package tree is the index arithmetic of the complete binary tree that
// tree-based ORAMs store their buckets in. It holds no data: it only says
// which bucket is where, so that every ORAM computes paths the same way.
//
// Nodes are numbered breadth-first from 0 (heap order):
//
//	depth 0:              0
//	depth 1:        1           2
//	depth 2:     3     4     5     6
//	depth 3:    7 8   9 10 11 12 13 14     <- leaves 0..7
//
// Written in binary, node+1 is a 1 followed by the branches taken from the
// root (0 = left, 1 = right). The leaf with index l is node 2^height+l-1,
// and its ancestor at depth d is obtained by shifting off the last
// height-d branches. That is why every path computation here is a shift,
// and why a node number can be used directly as a record index in a store.
//
// Leaves and depths passed to these functions are assumed to be in range;
// checking them is the caller's job, since ORAMs call these in their
// innermost loops.
package tree

import (
	"fmt"
	"math/bits"
)

// MaxHeight is the largest supported height: the node count 2^(h+1)-1 must
// fit in a uint64 with room to spare.
const MaxHeight = 62

// Tree is a complete binary tree whose leaves are at depth Height.
type Tree struct {
	height int
}

// New returns the tree with leaves at depth height (2^height leaves).
func New(height int) (Tree, error) {
	if height < 0 || height > MaxHeight {
		return Tree{}, fmt.Errorf("tree: height %d outside [0, %d]", height, MaxHeight)
	}
	return Tree{height: height}, nil
}

// Height returns the depth of the leaves. The tree has Height+1 levels.
func (t Tree) Height() int { return t.height }

// LeafCount returns 2^Height.
func (t Tree) LeafCount() uint64 { return 1 << shift(t.height) }

// NodeCount returns 2^(Height+1) - 1.
func (t Tree) NodeCount() uint64 { return 2<<t.height - 1 }

// Node returns the node at depth on the path from the root to leaf.
//
// It is constant-time in leaf (the shift amount depends only on the public
// depth), so it may be applied to a secret leaf. Using the result as a
// memory address, however, reveals it.
func (t Tree) Node(depth int, leaf uint64) uint64 {
	return (t.LeafCount()+leaf)>>shift(t.height-depth) - 1
}

// LeafNode returns the node of leaf.
func (t Tree) LeafNode(leaf uint64) uint64 { return t.LeafCount() + leaf - 1 }

// Path writes the nodes on the path to leaf into dst, root first: dst[d]
// is the node at depth d. dst must have Height+1 elements.
func (t Tree) Path(leaf uint64, dst []uint64) {
	if len(dst) != t.height+1 {
		panic(fmt.Sprintf("tree: Path needs %d elements, got %d", t.height+1, len(dst)))
	}
	for d := range dst {
		dst[d] = t.Node(d, leaf)
	}
}

// shift converts a shift count, always in [0, MaxHeight+1] here, to a uint
// masked below 64. Go defines shifts by negative counts (panic) and by
// counts >= 64 (result 0); with a plain int count the compiler guards
// against both, and on arm64 the guards are branches. They would depend
// only on public depths, but they would also hide any real
// secret-dependent branch from tools/ctcheck.sh. The mask tells the
// compiler neither case can happen, so the shift is a single instruction.
func shift(n int) uint { return uint(n) & 63 }

// Depth returns the depth of node: the position of the leading 1 of node+1.
func Depth(node uint64) int { return bits.Len64(node+1) - 1 }

// Parent returns the parent of node, which must not be the root.
func Parent(node uint64) uint64 { return (node - 1) / 2 }

// Children returns the two children of node.
func Children(node uint64) (left, right uint64) { return 2*node + 1, 2*node + 2 }

// Leaves returns the leaves under node: first, first+1, ..., first+count-1.
// They are the leaves whose path passes through node.
func (t Tree) Leaves(node uint64) (first, count uint64) {
	d := Depth(node)
	below := t.height - d
	branches := node + 1 - 1<<d // node+1 without its leading 1
	return branches << below, 1 << below
}

// Subtree returns which of the 2^depth subtrees rooted at depth contains
// leaf, numbered left to right. A forest layout that cuts off the top
// levels assigns blocks to subtrees with this.
//
// It is constant-time in leaf.
func (t Tree) Subtree(leaf uint64, depth int) uint64 {
	return leaf >> shift(t.height-depth)
}

// CommonDepth returns the depth of the deepest node shared by the paths to
// leaves a and b, i.e. the length of their common branch prefix. A block
// mapped to leaf a can be evicted along the path to leaf b down to this
// depth and no further.
//
// It is constant-time in a and b (math/bits.Len64 compiles to a
// count-leading-zeros instruction, checked by tools/ctcheck.sh), so it
// may be applied to secret leaves.
func (t Tree) CommonDepth(a, b uint64) int {
	return t.height - bits.Len64(a^b)
}

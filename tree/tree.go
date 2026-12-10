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
const MaxHeight Depth = 62

// Leaf is the index of a leaf, 0 .. 2^Height-1 from left to right. Its bits,
// from the top, are the branches from the root (0 = left, 1 = right). A
// position map stores leaves; paths and eviction schedules are computed on
// them.
type Leaf uint64

// Node is the number of a bucket in breadth-first order (root 0). It says
// where a bucket is stored; a leaf's bucket is LeafNode(leaf).
type Node uint64

// Depth is the depth of a node, the root being at depth 0. The height of a
// tree is the depth of its leaves.
type Depth int

// Tree is a complete binary tree whose leaves are at depth Height.
type Tree struct {
	height Depth
}

// New returns the tree with leaves at depth height (2^height leaves).
func New(height Depth) (Tree, error) {
	if height < 0 || height > MaxHeight {
		return Tree{}, fmt.Errorf("tree: height %d outside [0, %d]", height, MaxHeight)
	}
	return Tree{height: height}, nil
}

// Height returns the depth of the leaves. The tree has Height+1 levels.
func (t Tree) Height() Depth { return t.height }

// LeafCount returns 2^Height.
func (t Tree) LeafCount() uint64 { return 1 << shift(t.height) }

// NodeCount returns 2^(Height+1) - 1.
func (t Tree) NodeCount() uint64 { return 2<<shift(t.height) - 1 }

// Node returns the node at depth on the path from the root to leaf.
//
// It is constant-time in leaf (the shift amount depends only on the public
// depth), so it may be applied to a secret leaf. Using the result as a
// memory address, however, reveals it.
func (t Tree) Node(depth Depth, leaf Leaf) Node {
	return Node((t.LeafCount()+uint64(leaf))>>shift(t.height-depth) - 1)
}

// LeafNode returns the node of leaf.
func (t Tree) LeafNode(leaf Leaf) Node { return Node(t.LeafCount() + uint64(leaf) - 1) }

// Path writes the nodes on the path to leaf into dst, root first: dst[d]
// is the node at depth d. dst must have Height+1 elements.
func (t Tree) Path(leaf Leaf, dst []Node) {
	if len(dst) != int(t.height)+1 {
		panic(fmt.Sprintf("tree: Path needs %d elements, got %d", t.height+1, len(dst)))
	}
	for d := range dst {
		dst[d] = t.Node(Depth(d), leaf)
	}
}

// shift converts a shift count, always in [0, MaxHeight+1] here, to a uint
// masked below 64. Go defines shifts by negative counts (panic) and by
// counts >= 64 (result 0); with a plain int count the compiler guards
// against both, and on arm64 the guards are branches. They would depend
// only on public depths, but they would also hide any real
// secret-dependent branch from tools/ctcheck.sh. The mask tells the
// compiler neither case can happen, so the shift is a single instruction.
func shift(n Depth) uint { return uint(n) & 63 }

// Depth returns the depth of n: the position of the leading 1 of n+1.
func (n Node) Depth() Depth { return Depth(bits.Len64(uint64(n)+1) - 1) }

// Parent returns the parent of n, which must not be the root.
func (n Node) Parent() Node { return (n - 1) / 2 }

// Children returns the two children of n.
func (n Node) Children() (left, right Node) { return 2*n + 1, 2*n + 2 }

// Leaves returns the leaves under node: first, first+1, ..., first+count-1.
// They are the leaves whose path passes through node.
func (t Tree) Leaves(node Node) (first Leaf, count uint64) {
	d := node.Depth()
	below := shift(t.height - d)
	branches := uint64(node) + 1 - 1<<shift(d) // node+1 without its leading 1
	return Leaf(branches << below), 1 << below
}

// Subtree returns which of the 2^depth subtrees rooted at depth contains
// leaf, numbered left to right. A forest layout that cuts off the top
// levels assigns blocks to subtrees with this.
//
// It is constant-time in leaf.
func (t Tree) Subtree(leaf Leaf, depth Depth) uint64 {
	return uint64(leaf) >> shift(t.height-depth)
}

// CommonDepth returns the depth of the deepest node shared by the paths to
// leaves a and b, i.e. the length of their common branch prefix. A block
// mapped to leaf a can be evicted along the path to leaf b down to this
// depth and no further.
//
// It is constant-time in a and b (math/bits.Len64 compiles to a
// count-leading-zeros instruction, checked by tools/ctcheck.sh), so it
// may be applied to secret leaves.
func (t Tree) CommonDepth(a, b Leaf) Depth {
	return t.height - Depth(bits.Len64(uint64(a^b)))
}

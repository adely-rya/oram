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
//
// tree パッケージは、木構造の ORAM がバケットを格納する完全二分木の、番号の
// 計算を扱う。データは持たず、どのバケットがどこにあるかを示すだけなので、
// すべての ORAM が同じ方法でパスを計算できる。
//
// ノードには幅優先で 0 から番号を振る(ヒープ順、上の図)。
//
// node+1 を2進数で書くと、先頭の 1 の後ろに、根から辿った分岐(0 = 左、
// 1 = 右)が並ぶ。番号 l の葉はノード 2^height+l-1 で、その深さ d の祖先は、
// 末尾の height-d 個の分岐をシフトで落とせば得られる。そのためここのパスの
// 計算はすべてシフトで済み、ノード番号はそのまま Store のレコード番号として
// 使える。
//
// これらの関数に渡す葉と深さは範囲内であると仮定する。ORAM は最も内側の
// ループでこれらを呼ぶので、範囲の検査は呼び出し側の責任とする。
package tree

import (
	"fmt"
	"math/bits"
)

// MaxHeight is the largest supported height: the node count 2^(h+1)-1 must
// fit in a uint64 with room to spare.
//
// MaxHeight は扱える最大の高さ。ノード数 2^(h+1)-1 が余裕をもって uint64 に
// 収まる必要がある。
const MaxHeight Depth = 62

// Leaf is the index of a leaf, 0 .. 2^Height-1 from left to right. Its bits,
// from the top, are the branches from the root (0 = left, 1 = right). A
// position map stores leaves; paths and eviction schedules are computed on
// them.
//
// Leaf は葉の番号で、左から 0 .. 2^Height-1。上位ビットから順に、根からの分岐
// (0 = 左、1 = 右)を表す。位置マップが保持するのは葉で、パスや退避の順番は
// 葉の上で計算する。
type Leaf uint64

// Node is the number of a bucket in breadth-first order (root 0). It says
// where a bucket is stored; a leaf's bucket is LeafNode(leaf).
//
// Node はバケットの幅優先の番号(根が 0)。バケットをどこに保存するかを表す。
// 葉のバケットは LeafNode(leaf)。
type Node uint64

// Depth is the depth of a node, the root being at depth 0. The height of a
// tree is the depth of its leaves.
//
// Depth はノードの深さで、根が深さ 0。木の高さは葉の深さである。
type Depth int

// Tree is a complete binary tree whose leaves are at depth Height.
//
// Tree は、葉が深さ Height にある完全二分木。
type Tree struct {
	height Depth
}

// New returns the tree with leaves at depth height (2^height leaves).
//
// New は、葉が深さ height にある木(葉は 2^height 枚)を返す。
func New(height Depth) (Tree, error) {
	if height < 0 || height > MaxHeight {
		return Tree{}, fmt.Errorf("tree: height %d outside [0, %d]", height, MaxHeight)
	}
	return Tree{height: height}, nil
}

// Height returns the depth of the leaves. The tree has Height+1 levels.
//
// Height は葉の深さを返す。木は Height+1 段からなる。
func (t Tree) Height() Depth { return t.height }

// LeafCount returns 2^Height.
//
// LeafCount は 2^Height を返す。
func (t Tree) LeafCount() uint64 { return 1 << shift(t.height) }

// NodeCount returns 2^(Height+1) - 1.
//
// NodeCount は 2^(Height+1) - 1 を返す。
func (t Tree) NodeCount() uint64 { return 2<<shift(t.height) - 1 }

// Node returns the node at depth on the path from the root to leaf.
//
// It is constant-time in leaf (the shift amount depends only on the public
// depth), so it may be applied to a secret leaf. Using the result as a
// memory address, however, reveals it.
//
// Node は、根から leaf へのパス上の、深さ depth のノードを返す。
//
// leaf について定数時間(シフト量は公開値の深さだけで決まる)なので、秘密の葉に
// 使ってよい。ただし、結果をメモリのアドレスとして使えば、それは明らかになる。
func (t Tree) Node(depth Depth, leaf Leaf) Node {
	return Node((t.LeafCount()+uint64(leaf))>>shift(t.height-depth) - 1)
}

// LeafNode returns the node of leaf.
//
// LeafNode は葉 leaf のノードを返す。
func (t Tree) LeafNode(leaf Leaf) Node { return Node(t.LeafCount() + uint64(leaf) - 1) }

// Path writes the nodes on the path to leaf into dst, root first: dst[d]
// is the node at depth d. dst must have Height+1 elements.
//
// Path は leaf へのパス上のノードを、根から順に dst に書く。dst[d] は深さ d の
// ノード。dst の要素数は Height+1 でなければならない。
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
//
// shift は、ここでは常に [0, MaxHeight+1] にあるシフト量を、64 未満にマスクした
// uint に変換する。Go では、負のシフト量は panic、64 以上は結果 0 と定められて
// いるので、int のままだとコンパイラは両方を検査するコードを出し、arm64 では
// それが分岐になる。分岐の条件は公開値の深さだけだが、tools/ctcheck.sh から
// 本当に秘密に依存した分岐を見えにくくしてしまう。マスクすればどちらも
// 起こり得ないことがコンパイラに分かり、シフトは1命令になる。
func shift(n Depth) uint { return uint(n) & 63 }

// Depth returns the depth of n: the position of the leading 1 of n+1.
//
// Depth は n の深さを返す。n+1 の先頭の 1 の位置である。
func (n Node) Depth() Depth { return Depth(bits.Len64(uint64(n)+1) - 1) }

// Parent returns the parent of n, which must not be the root.
//
// Parent は n の親を返す。n は根であってはならない。
func (n Node) Parent() Node { return (n - 1) / 2 }

// Children returns the two children of n.
//
// Children は n の2つの子を返す。
func (n Node) Children() (left, right Node) { return 2*n + 1, 2*n + 2 }

// Leaves returns the leaves under node: first, first+1, ..., first+count-1.
// They are the leaves whose path passes through node.
//
// Leaves は node の下にある葉 first, first+1, ..., first+count-1 を返す。
// これらは、パスが node を通る葉である。
func (t Tree) Leaves(node Node) (first Leaf, count uint64) {
	d := node.Depth()
	below := shift(t.height - d)
	branches := uint64(node) + 1 - 1<<shift(d) // node+1 without its leading 1 / 先頭の 1 を除いた node+1
	return Leaf(branches << below), 1 << below
}

// Subtree returns which of the 2^depth subtrees rooted at depth contains
// leaf, numbered left to right. A forest layout that cuts off the top
// levels assigns blocks to subtrees with this.
//
// It is constant-time in leaf.
//
// Subtree は、深さ depth を根とする 2^depth 本の部分木のうち、leaf を含むものの
// 番号(左から順)を返す。上の段を切り落とす forest 配置は、これでブロックを
// 部分木に割り当てる。
//
// leaf について定数時間である。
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
//
// CommonDepth は、葉 a と b へのパスが共有する最も深いノードの深さ、つまり
// 2つの分岐の列の共通の先頭部分の長さを返す。葉 a に対応付けられたブロックは、
// 葉 b へのパスに沿って、この深さまでは退避でき、それより深くは置けない。
//
// a と b について定数時間なので(math/bits.Len64 は先頭のゼロを数える命令に
// なる。tools/ctcheck.sh で検査済み)、秘密の葉に使ってよい。
func (t Tree) CommonDepth(a, b Leaf) Depth {
	return t.height - Depth(bits.Len64(uint64(a^b)))
}

package tree

import (
	"slices"
	"testing"
)

// walkPath finds the path to leaf the slow way: start at the root and
// follow Children, taking the branch given by each bit of leaf from the
// top. The bit arithmetic in tree.go is checked against this.
func walkPath(height int, leaf uint64) []uint64 {
	path := []uint64{0}
	node := uint64(0)
	for d := height - 1; d >= 0; d-- {
		left, right := Children(node)
		if leaf>>d&1 == 0 {
			node = left
		} else {
			node = right
		}
		path = append(path, node)
	}
	return path
}

func mustNew(t *testing.T, h int) Tree {
	t.Helper()
	tr, err := New(h)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestSizes(t *testing.T) {
	for h := 0; h <= MaxHeight; h++ {
		tr := mustNew(t, h)
		if tr.Height() != h || tr.LeafCount() != 1<<h || tr.NodeCount() != 1<<(h+1)-1 {
			t.Fatalf("height %d: Height=%d LeafCount=%d NodeCount=%d", h, tr.Height(), tr.LeafCount(), tr.NodeCount())
		}
	}
	for _, h := range []int{-1, MaxHeight + 1} {
		if _, err := New(h); err == nil {
			t.Errorf("New(%d) succeeded", h)
		}
	}
}

func TestPathMatchesWalk(t *testing.T) {
	for h := 0; h <= 10; h++ {
		tr := mustNew(t, h)
		got := make([]uint64, h+1)
		for leaf := uint64(0); leaf < tr.LeafCount(); leaf++ {
			want := walkPath(h, leaf)
			tr.Path(leaf, got)
			if !slices.Equal(got, want) {
				t.Fatalf("height %d leaf %d: Path = %v, walking gives %v", h, leaf, got, want)
			}
			if tr.LeafNode(leaf) != want[h] {
				t.Fatalf("height %d leaf %d: LeafNode = %d, want %d", h, leaf, tr.LeafNode(leaf), want[h])
			}
		}
	}
}

// Every node, visited by walking, has the depth and parent the arithmetic
// gives, and the leaves below it are exactly the leaves whose path passes
// through it.
func TestNodeRelations(t *testing.T) {
	for h := 0; h <= 10; h++ {
		tr := mustNew(t, h)
		through := map[uint64][]uint64{} // node -> leaves whose path contains it
		for leaf := uint64(0); leaf < tr.LeafCount(); leaf++ {
			for d, node := range walkPath(h, leaf) {
				through[node] = append(through[node], leaf)
				if Depth(node) != d {
					t.Fatalf("height %d: Depth(%d) = %d, want %d", h, node, Depth(node), d)
				}
				if d > 0 && Parent(node) != walkPath(h, leaf)[d-1] {
					t.Fatalf("height %d: Parent(%d) = %d", h, node, Parent(node))
				}
			}
		}
		if uint64(len(through)) != tr.NodeCount() {
			t.Fatalf("height %d: walking reached %d nodes, NodeCount = %d", h, len(through), tr.NodeCount())
		}
		for node, leaves := range through {
			first, count := tr.Leaves(node)
			if count != uint64(len(leaves)) || first != leaves[0] || leaves[len(leaves)-1] != first+count-1 {
				t.Fatalf("height %d: Leaves(%d) = (%d, %d), want leaves %d..%d",
					h, node, first, count, leaves[0], leaves[len(leaves)-1])
			}
		}
	}
}

func TestSubtree(t *testing.T) {
	for h := 0; h <= 10; h++ {
		tr := mustNew(t, h)
		for depth := 0; depth <= h; depth++ {
			firstAtDepth := uint64(1)<<depth - 1
			for leaf := uint64(0); leaf < tr.LeafCount(); leaf++ {
				want := walkPath(h, leaf)[depth] - firstAtDepth
				if got := tr.Subtree(leaf, depth); got != want {
					t.Fatalf("height %d: Subtree(%d, %d) = %d, want %d", h, leaf, depth, got, want)
				}
			}
		}
	}
}

func TestCommonDepth(t *testing.T) {
	for h := 0; h <= 8; h++ {
		tr := mustNew(t, h)
		for a := uint64(0); a < tr.LeafCount(); a++ {
			pa := walkPath(h, a)
			for b := uint64(0); b < tr.LeafCount(); b++ {
				pb := walkPath(h, b)
				want := 0
				for d := 0; d <= h && pa[d] == pb[d]; d++ {
					want = d
				}
				if got := tr.CommonDepth(a, b); got != want {
					t.Fatalf("height %d: CommonDepth(%d, %d) = %d, want %d", h, a, b, got, want)
				}
			}
		}
	}
}

// The extremes of the largest tree, where an off-by-one would overflow.
func TestMaxHeightEdges(t *testing.T) {
	tr := mustNew(t, MaxHeight)
	last := tr.LeafCount() - 1
	if tr.LeafNode(last) != tr.NodeCount()-1 || tr.LeafNode(0) != tr.LeafCount()-1 {
		t.Fatalf("leaf nodes %d and %d, want %d and %d", tr.LeafNode(0), tr.LeafNode(last), tr.LeafCount()-1, tr.NodeCount()-1)
	}
	if tr.Node(0, last) != 0 || Depth(tr.NodeCount()-1) != MaxHeight {
		t.Fatal("root or depth wrong at the maximum height")
	}
	if tr.CommonDepth(0, last) != 0 || tr.CommonDepth(last, last) != MaxHeight {
		t.Fatal("CommonDepth wrong at the maximum height")
	}
}

func TestPathRejectsWrongLength(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Path accepted a destination of the wrong length")
		}
	}()
	mustNew(t, 3).Path(0, make([]uint64, 3))
}

func TestPathDoesNotAllocate(t *testing.T) {
	tr := mustNew(t, 20)
	dst := make([]uint64, 21)
	if allocs := testing.AllocsPerRun(100, func() { tr.Path(12345, dst) }); allocs != 0 {
		t.Fatalf("Path allocated %v times", allocs)
	}
}

// branchFree lists the functions documented as constant-time in their
// leaf arguments; tools/ctcheck.sh disassembles them. Referencing them as
// values keeps standalone symbols in the test binary.
var branchFree = []any{Tree.Node, Tree.Subtree, Tree.CommonDepth, Depth}

func TestBranchFreeListIsReferenced(t *testing.T) {
	if len(branchFree) == 0 {
		t.Fatal("empty")
	}
}

package batch_test

import (
	"testing"

	"github.com/adely-rya/oram"
	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/security/merkle"
	"github.com/adely-rya/oram/security/merkle/batch"
)

func TestBufferedWrite(t *testing.T) {
	store, err := oram.DefaultMemoryIO[merkle.MerkleNode[core.BasicData]](3)
	if err != nil {
		t.Fatalf("new default memory IO failed: %v", err)
	}
	tree := batch.NewMerkleTreeIO(store, core.BasicData{})
	initial := basicData(0x10)
	root := basicData(0x20)
	leaf := basicData(0x30)

	if err := tree.Init(initial); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	if err := tree.Write(leaf, 2); err != nil {
		t.Fatalf("buffer leaf failed: %v", err)
	}
	if err := tree.Write(root, 0); err != nil {
		t.Fatalf("commit batch failed: %v", err)
	}

	assertRead(t, tree, 0, root)
	assertRead(t, tree, 2, leaf)
}

func assertRead(
	t *testing.T,
	tree interface {
		Read(uint64) (core.BasicData, error)
	},
	index uint64,
	want core.BasicData,
) {
	t.Helper()

	got, err := tree.Read(index)
	if err != nil {
		t.Fatalf("read index=%d failed: %v", index, err)
	}
	if got != want {
		t.Fatalf("read index=%d: got=%v want=%v", index, got, want)
	}
}

func basicData(seed byte) core.BasicData {
	var data core.BasicData
	for i := range data {
		data[i] = seed + byte(i)
	}
	return data
}

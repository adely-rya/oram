package merkle_test

import (
	"errors"
	"testing"

	"github.com/adely-rya/oram"
	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/security/merkle"
)

func TestReadWrite(t *testing.T) {
	tree, _ := newMerkleTree(t, basicData(0x10))
	want := basicData(0x20)

	if err := tree.Write(want, 2); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	got, err := tree.Read(2)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if got != want {
		t.Fatalf("read: got=%v want=%v", got, want)
	}
}

func TestReadDetectsTampering(t *testing.T) {
	tree, store := newMerkleTree(t, basicData(0x10))

	node, err := store.Read(2)
	if err != nil {
		t.Fatalf("read stored node failed: %v", err)
	}
	node.Data[0] ^= 0xff
	if err := store.Write(node, 2); err != nil {
		t.Fatalf("tamper with stored node failed: %v", err)
	}

	if _, err := tree.Read(2); !errors.Is(err, merkle.ErrIntegrity) {
		t.Fatalf("read error: got=%v want=%v", err, merkle.ErrIntegrity)
	}
}

func newMerkleTree(
	t *testing.T,
	initial core.BasicData,
) (
	*merkle.MerkleTreeIO[
		core.IO[merkle.MerkleNode[core.BasicData]],
		core.BasicData,
	],
	core.IO[merkle.MerkleNode[core.BasicData]],
) {
	t.Helper()

	store, err := oram.DefaultMemoryIO[merkle.MerkleNode[core.BasicData]](3)
	if err != nil {
		t.Fatalf("new default memory IO failed: %v", err)
	}
	tree := merkle.NewMerkleTreeIO(store, core.BasicData{})
	if err := tree.Init(initial); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	return tree, store
}

func basicData(seed byte) core.BasicData {
	var data core.BasicData
	for i := range data {
		data[i] = seed + byte(i)
	}
	return data
}

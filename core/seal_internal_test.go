package core

import (
	"bytes"
	"errors"
	"testing"
)

// The Nonce96 budget is counted per key, across every store sealed under
// it, and a refused write leaves the record as it was. The counter is set
// near the limit directly; 2^32 real writes would take hours.
func TestNonce96BudgetIsPerKey(t *testing.T) {
	key, err := NewSealer(Key{1}, Nonce96)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Seal(NewMemory(1, key.SealedRecordSize(8)), key, 1)
	if err != nil {
		t.Fatal(err)
	}
	meta, err := Seal(NewMemory(1, key.SealedRecordSize(8)), key, 2)
	if err != nil {
		t.Fatal(err)
	}
	old := []byte("old.....")
	if err := meta.WriteAt(0, old); err != nil {
		t.Fatal(err)
	}

	key.used.Store(nonce96Budget - 1)
	if err := data.WriteAt(0, make([]byte, 8)); err != nil {
		t.Fatalf("the last write within the budget failed: %v", err)
	}
	if err := meta.WriteAt(0, []byte("new.....")); !errors.Is(err, ErrNonceBudget) {
		t.Fatalf("a write past the budget through another store of the same key returned %v, want ErrNonceBudget", err)
	}
	got := make([]byte, 8)
	if err := meta.ReadAt(0, got); err != nil || !bytes.Equal(got, old) {
		t.Fatalf("after the refused write the record reads %q, %v; want the old value", got, err)
	}
}

// Nonce192 has no budget: the counter is not consulted.
func TestNonce192HasNoBudget(t *testing.T) {
	key, err := NewSealer(Key{1}, Nonce192)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Seal(NewMemory(1, key.SealedRecordSize(8)), key, 0)
	if err != nil {
		t.Fatal(err)
	}
	key.used.Store(^uint64(0) - 1)
	if err := s.WriteAt(0, make([]byte, 8)); err != nil {
		t.Fatalf("a Nonce192 write failed: %v", err)
	}
}

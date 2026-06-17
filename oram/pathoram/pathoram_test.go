package pathoram_test

import (
	"strings"
	"testing"

	"github.com/adely-rya/oram/io/direct"
	"github.com/adely-rya/oram/oram/pathoram"
	"github.com/adely-rya/oram/storage"
)

func TestReadMissing(t *testing.T) {
	client := newClient[int](t)

	_, err := client.Read(42)
	if err == nil {
		t.Fatal("expected error")
	}

	if !strings.Contains(err.Error(), "block not found: index=42") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWriteRead(t *testing.T) {
	client := newClient[string](t)

	mustWrite(t, client, "first value", 10)
	assertRead(t, client, 10, "first value")
}

func TestOverwrite(t *testing.T) {
	client := newClient[string](t)

	writes := []struct {
		index uint64
		value string
	}{
		{1, "alpha"},
		{2, "bravo"},
		{3, "charlie"},
		{1, "alpha updated"},
		{2, "bravo updated"},
	}

	want := make(map[uint64]string)

	for _, w := range writes {
		mustWrite(t, client, w.value, w.index)
		assertRead(t, client, w.index, w.value)

		want[w.index] = w.value
	}

	for index, value := range want {
		assertRead(t, client, index, value)
	}
}

func TestZeroValue(t *testing.T) {
	client := newClient[int](t)

	mustWrite(t, client, 0, 7)
	assertRead(t, client, 7, 0)
}

func newClient[T any](t *testing.T) *pathoram.ORAMClient[T] {
	t.Helper()

	store := storage.NewMemoryTreeStorage[pathoram.Bucket[T]](8)
	treeIO := direct.NewDirectTreeORAM(store)

	return pathoram.NewORAMClient(treeIO, pathoram.DefaultBucketSize)
}

func mustWrite[T any](t *testing.T, client *pathoram.ORAMClient[T], value T, index uint64) {
	t.Helper()

	if err := client.Write(value, index); err != nil {
		t.Fatalf("write index=%d failed: %v", index, err)
	}
}

func mustRead[T any](t *testing.T, client *pathoram.ORAMClient[T], index uint64) T {
	t.Helper()

	got, err := client.Read(index)
	if err != nil {
		t.Fatalf("read index=%d failed: %v", index, err)
	}

	return got
}

func assertRead[T comparable](t *testing.T, client *pathoram.ORAMClient[T], index uint64, want T) {
	t.Helper()

	got := mustRead(t, client, index)
	if got != want {
		t.Fatalf("read index=%d: got=%v want=%v", index, got, want)
	}
}

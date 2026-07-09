package pathoram_test

import (
	"strings"
	"testing"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/io/direct"
	"github.com/adely-rya/oram/oram/pathoram"
	positionmap "github.com/adely-rya/oram/oram/pathoram/positionmap"

	// nda_positonmap "github.com/adely-rya/oram/oram/pathoram/positionmap/no-depend-access"
	ct_positonmap "github.com/adely-rya/oram/oram/pathoram/positionmap/constant-time"
	"github.com/adely-rya/oram/storage"
)

var DefaultPositonMapOption = pathoram.OptionCTPositionMap

type DefaultPositonMap = *ct_positonmap.PositionMap

// var DefaultPositonMapOption = pathoram.OptionNDAPositionMap
// type DefaultPositonMap = *nda_positonmap.PositionMap

func TestReadMissing(t *testing.T) {
	client := newClient[core.BasicData](t)

	_, err := client.Read(42)
	if err == nil {
		t.Fatal("expected error")
	}

	if !strings.Contains(err.Error(), "block not found: index=42") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWriteRead(t *testing.T) {
	client := newClient[core.BasicData](t)

	value := basicData(0x10)
	mustWrite(t, client, value, 10)
	assertRead(t, client, 10, value)
}

func TestOverwrite(t *testing.T) {
	client := newClient[core.BasicData](t)

	writes := []struct {
		index uint64
		value core.BasicData
	}{
		{1, basicData(0x10)},
		{2, basicData(0x20)},
		{3, basicData(0x30)},
		{1, basicData(0x40)},
		{2, basicData(0x50)},
	}

	want := make(map[uint64]core.BasicData)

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
	client := newClient[core.BasicData](t)

	var zero core.BasicData
	mustWrite(t, client, zero, 7)
	assertRead(t, client, 7, zero)
}

func newClient[T core.Selectable](t *testing.T) *pathoram.ORAMClient[T, DefaultPositonMap] {
	t.Helper()

	store := storage.NewTree(
		8,
		storage.NewMemoryStorage[storage.Node[pathoram.Bucket[T], uint8]],
	)
	treeIO := direct.NewDirectTreeORAM(store)

	return pathoram.NewORAMClient(treeIO, pathoram.BUCKET_SIZE, DefaultPositonMapOption)
}

func mustWrite[T core.Selectable, P positionmap.PositionMap](t *testing.T, client *pathoram.ORAMClient[T, P], value T, index uint64) {
	t.Helper()

	if err := client.Write(value, index); err != nil {
		t.Fatalf("write index=%d failed: %v", index, err)
	}
}

func mustRead[T core.Selectable, P positionmap.PositionMap](t *testing.T, client *pathoram.ORAMClient[T, P], index uint64) T {
	t.Helper()

	got, err := client.Read(index)
	if err != nil {
		t.Fatalf("read index=%d failed: %v", index, err)
	}

	return got
}

func assertRead[T interface {
	core.Selectable
	comparable
}, P positionmap.PositionMap](t *testing.T, client *pathoram.ORAMClient[T, P], index uint64, want T) {
	t.Helper()

	got := mustRead(t, client, index)
	if got != want {
		t.Fatalf("read index=%d: got=%v want=%v", index, got, want)
	}
}

func basicData(seed byte) core.BasicData {
	var value core.BasicData
	for i := range value {
		value[i] = seed + byte(i)
	}

	return value
}

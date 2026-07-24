package recursive

import (
	"testing"

	"github.com/adely-rya/oram/core"
)

func TestDefaultPositionMapCount(t *testing.T) {
	tests := []struct {
		max  uint64
		want int
	}{
		{max: 1, want: 0},
		{max: 64, want: 0},
		{max: 65, want: 1},
		{max: 128, want: 1},
		{max: 129, want: 2},
		{max: 1024, want: 4},
		{max: 32768, want: 9},
		{max: 1048576, want: 14},
	}

	for _, test := range tests {
		got := DefaultPositionMapCount(test.max)
		if got != test.want {
			t.Errorf(
				"DefaultPositionMapCount(%d)=%d, want=%d",
				test.max,
				got,
				test.want,
			)
		}
	}
}

func TestDefaultInMemoryShrinksBottomPositionMap(t *testing.T) {
	const max uint64 = 1024

	client, err := DefaultInMemory[core.BasicData](max)
	if err != nil {
		t.Fatalf("DefaultInMemory() error = %v", err)
	}

	wantSizes := []uint64{512, 256, 128, 64}
	if len(client.PositionClients) != len(wantSizes) {
		t.Fatalf(
			"position levels=%d, want=%d",
			len(client.PositionClients),
			len(wantSizes),
		)
	}
	for i, want := range wantSizes {
		if got := client.PositionClients[i].Size(); got != want {
			t.Errorf("position level %d size=%d, want=%d", i, got, want)
		}
	}
	if got := client.BottomPositionMap.Size(); got != DefaultMaxClientPositionEntries {
		t.Errorf(
			"bottom position map size=%d, want=%d",
			got,
			DefaultMaxClientPositionEntries,
		)
	}
}

package pathoram

import (
	"testing"

	"github.com/adely-rya/oram/core"
)

func TestPositionBlockSwap(t *testing.T) {
	block := PositionBlock{
		{Leaf: 3, Valid: 1},
		{Leaf: 7, Valid: 1},
	}
	replacement := PositionEntry{Leaf: 5, Valid: 1}

	for offset := uint64(0); offset < PositionEntriesPerBlock; offset++ {
		previous, updated := block.Swap(offset, replacement)

		if previous != block[offset] {
			t.Fatalf(
				"Swap(%d) previous=%v, want=%v",
				offset,
				previous,
				block[offset],
			)
		}
		for i := 0; i < PositionEntriesPerBlock; i++ {
			want := block[i]
			if uint64(i) == offset {
				want = replacement
			}
			if updated[i] != want {
				t.Fatalf(
					"Swap(%d) entry %d=%v, want=%v",
					offset,
					i,
					updated[i],
					want,
				)
			}
		}
	}
}

func TestBucketSerializationPreservesLeaf(t *testing.T) {
	bucket := make(Bucket[core.BasicData], BUCKET_SIZE)
	bucket[0] = Block[core.BasicData]{
		ID:    11,
		Leaf:  6,
		Data:  core.BasicData{0: 0xaa},
		Valid: 1,
	}

	serialized, err := bucket.Serialize()
	if err != nil {
		t.Fatalf("Serialize() error = %v", err)
	}
	decoded, err := bucket.Deserialize(serialized)
	if err != nil {
		t.Fatalf("Deserialize() error = %v", err)
	}
	got := decoded.(Bucket[core.BasicData])

	if got[0] != bucket[0] {
		t.Fatalf("round trip block=%v, want=%v", got[0], bucket[0])
	}
}

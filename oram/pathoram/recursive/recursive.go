package recursive

import (
	"fmt"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/oram/pathoram"
)

type ORAMClient[T core.Selectable[T]] struct {
	Client            *pathoram.ORAMClient[T]
	PositionClients   []*pathoram.ORAMClient[pathoram.PositionBlock]
	BottomPositionMap *pathoram.PositionMap
}

func (oram *ORAMClient[T]) Read(index uint64) (T, error) {
	value, ok, err := oram.Client.Access(index, nil)
	if err != nil {
		var zero T
		return zero, err
	}
	if ok == 0 {
		var zero T
		return zero, fmt.Errorf(
			"%w: index=%d",
			pathoram.ErrBlockNotFound,
			index,
		)
	}

	return value, nil
}

func (oram *ORAMClient[T]) Write(value T, index uint64) error {
	_, _, err := oram.Client.Access(index, &value)
	return err
}

func (oram *ORAMClient[T]) Size() uint64 {
	return oram.Client.Size()
}

func (oram *ORAMClient[T]) Access(index uint64, writeValue *T) (T, int, error) {
	return oram.Client.Access(index, writeValue)
}



func initBuckets[T core.Selectable[T]](
	store core.IO[pathoram.Bucket[T]],
) error {
	empty := make(pathoram.Bucket[T], pathoram.BUCKET_SIZE)
	for i := uint64(0); i < store.Size(); i++ {
		if err := store.Write(empty, i); err != nil {
			return err
		}
	}
	return nil
}

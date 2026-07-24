package linearscan

import (
	"crypto/subtle"

	"github.com/adely-rya/oram/core"
)

type LinearScanIO[E core.Selectable[E], I core.IO[E]] struct {
	IO I
}

func constantTimeEqualUint64(a, b uint64) int {
	low := subtle.ConstantTimeEq(int32(a), int32(b))
	high := subtle.ConstantTimeEq(int32(a>>32), int32(b>>32))
	return low & high
}

func New[E core.Selectable[E], I core.IO[E]](IO I) *LinearScanIO[E, I] {
	return &LinearScanIO[E, I]{
		IO: IO,
	}
}

func (io *LinearScanIO[E, I]) Read(id uint64) (E, error) {
	result, err := io.IO.Read(0)
	if err != nil {
		return result, err
	}

	size := io.IO.Size()

	for index := uint64(1); index < size; index++ {
		entry, err := io.IO.Read(index)
		if err != nil {
			return result, err
		}

		isTarget := constantTimeEqualUint64(id, index)
		result = core.Select(result, entry, isTarget)
	}

	return result, nil
}

func (io *LinearScanIO[E, I]) Write(target E, id uint64) error {
	size := io.IO.Size()

	for index := uint64(0); index < size; index++ {
		current, err := io.IO.Read(index)
		if err != nil {
			return err
		}

		isTarget := constantTimeEqualUint64(id, index)
		current = core.Select(current, target, isTarget)

		if err := io.IO.Write(current, index); err != nil {
			return err
		}
	}

	return nil
}

// Swap returns the selected value and replaces it in one fixed linear scan.
func (io *LinearScanIO[E, I]) Swap(target E, id uint64) (E, error) {
	var result E
	size := io.IO.Size()

	for index := uint64(0); index < size; index++ {
		current, err := io.IO.Read(index)
		if err != nil {
			return result, err
		}

		isTarget := constantTimeEqualUint64(id, index)
		result = core.Select(result, current, isTarget)
		current = core.Select(current, target, isTarget)

		if err := io.IO.Write(current, index); err != nil {
			return result, err
		}
	}

	return result, nil
}

func (io *LinearScanIO[E, I]) Size() uint64 {
	return io.IO.Size()
}

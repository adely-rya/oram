package pathoram

import (
	"encoding/binary"
	"fmt"

	"github.com/adely-rya/oram/core"
)

const (
	serializedBlockHeaderSize = 24
	serializedBlockDataSize   = core.BasicDataSize

	serializedBucketBlockCount = BUCKET_SIZE
)

const (
	serializedBlockSize  = serializedBlockHeaderSize + serializedBlockDataSize
	serializedBucketSize = serializedBucketBlockCount * serializedBlockSize
)

func (block Block[T]) Serialize() ([]byte, error) {
	buf := make([]byte, serializedBlockSize)
	if err := writeBlock(buf, block); err != nil {
		return nil, err
	}
	return buf, nil
}

func (block Block[T]) Deserialize(buf []byte) (core.Serializable, error) {
	return readBlock[T](buf)
}

func (block Block[T]) ContentSize() uint64 {
	return serializedBlockSize
}

func (bucket Bucket[T]) Serialize() ([]byte, error) {
	if len(bucket) != serializedBucketBlockCount {
		return nil, fmt.Errorf(
			"pathoram: bucket must have fixed block count: got=%d, want=%d",
			len(bucket),
			serializedBucketBlockCount,
		)
	}

	buf := make([]byte, serializedBucketSize)

	for i, block := range bucket {
		start := i * serializedBlockSize
		end := start + serializedBlockSize

		if err := writeBlock(buf[start:end], block); err != nil {
			return nil, fmt.Errorf("pathoram: serialize bucket block %d: %w", i, err)
		}
	}

	return buf, nil
}

func (bucket Bucket[T]) Deserialize(buf []byte) (core.Serializable, error) {
	if len(buf) != serializedBucketSize {
		return nil, fmt.Errorf(
			"pathoram: serialized bucket size mismatch: got=%d, want=%d",
			len(buf),
			serializedBucketSize,
		)
	}

	out := make(Bucket[T], serializedBucketBlockCount)

	for i := range out {
		start := i * serializedBlockSize
		end := start + serializedBlockSize

		block, err := readBlock[T](buf[start:end])
		if err != nil {
			return nil, fmt.Errorf("pathoram: deserialize bucket block %d: %w", i, err)
		}

		out[i] = block
	}

	return out, nil
}

func (bucket Bucket[T]) ContentSize() uint64 {
	return serializedBucketSize
}

func writeBlock[T core.Selectable[T]](buf []byte, block Block[T]) error {
	if len(buf) != serializedBlockSize {
		return fmt.Errorf(
			"pathoram: serialized block buffer size mismatch: got=%d, want=%d",
			len(buf),
			serializedBlockSize,
		)
	}

	data, ok := any(block.Data).(core.Serializable)
	if !ok {
		return fmt.Errorf("pathoram: block data is not serializable")
	}

	serializedData, err := data.Serialize()
	if err != nil {
		return fmt.Errorf("pathoram: serialize block data: %w", err)
	}

	if len(serializedData) != serializedBlockDataSize {
		return fmt.Errorf(
			"pathoram: serialized block data must be fixed size: got=%d, want=%d",
			len(serializedData),
			serializedBlockDataSize,
		)
	}

	binary.LittleEndian.PutUint64(buf[:8], block.ID)
	binary.LittleEndian.PutUint64(buf[8:16], block.Leaf)
	binary.LittleEndian.PutUint64(buf[16:24], uint64(int64(block.Valid)))
	copy(buf[serializedBlockHeaderSize:], serializedData)

	return nil
}

func readBlock[T core.Selectable[T]](buf []byte) (Block[T], error) {
	if len(buf) != serializedBlockSize {
		return Block[T]{}, fmt.Errorf(
			"pathoram: serialized block size mismatch: got=%d, want=%d",
			len(buf),
			serializedBlockSize,
		)
	}

	var zero T

	data, ok := any(zero).(core.Serializable)
	if !ok {
		return Block[T]{}, fmt.Errorf("pathoram: block data is not serializable")
	}

	deserializedData, err := data.Deserialize(buf[serializedBlockHeaderSize:])
	if err != nil {
		return Block[T]{}, fmt.Errorf("pathoram: deserialize block data: %w", err)
	}

	typedData, ok := deserializedData.(T)
	if !ok {
		return Block[T]{}, fmt.Errorf(
			"pathoram: deserialized block data has type %T, want %T",
			deserializedData,
			zero,
		)
	}

	return Block[T]{
		ID:    binary.LittleEndian.Uint64(buf[:8]),
		Leaf:  binary.LittleEndian.Uint64(buf[8:16]),
		Valid: int(int64(binary.LittleEndian.Uint64(buf[16:24]))),
		Data:  typedData,
	}, nil
}

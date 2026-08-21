package storage

import (
	"fmt"
	"io"
	"os"

	"github.com/adely-rya/oram/core"
)

type FileValue interface {
	Size() uint64
	core.Serializable
}

type FileStorage[T FileValue] struct {
	file      *os.File
	size      uint64
	valueSize uint64
}

func NewFileStorage[T FileValue](path string, size uint64) (*FileStorage[T], error) {
	var zero T

	valueSize := zero.Size()
	if valueSize == 0 {
		return nil, fmt.Errorf("file value size must be positive")
	}

	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}

	if err := file.Truncate(int64(size * valueSize)); err != nil {
		_ = file.Close()
		return nil, err
	}

	return &FileStorage[T]{
		file:      file,
		size:      size,
		valueSize: valueSize,
	}, nil
}

func (s *FileStorage[T]) Size() uint64 {
	return s.size
}

func (s *FileStorage[T]) Resize(size uint64) error {
	if err := s.file.Truncate(int64(size * s.valueSize)); err != nil {
		return err
	}
	s.size = size
	return nil
}

func (s *FileStorage[T]) Init(value T) error {
	buf, err := value.Serialize()
	if err != nil {
		return err
	}

	if uint64(len(buf)) != s.valueSize {
		return fmt.Errorf("encoded value size mismatch: got=%d, want=%d", len(buf), s.valueSize)
	}

	for i := uint64(0); i < s.size; i++ {
		n, err := s.file.WriteAt(buf, s.offset(i))
		if err != nil {
			return err
		}
		if uint64(n) != s.valueSize {
			return io.ErrShortWrite
		}
	}

	return nil
}

func (s *FileStorage[T]) Read(index uint64) (T, error) {
	var zero T

	if err := s.validateIndex(index); err != nil {
		return zero, err
	}

	buf := make([]byte, int(s.valueSize))
	n, err := s.file.ReadAt(buf, s.offset(index))
	if err != nil {
		return zero, err
	}
	if uint64(n) != s.valueSize {
		return zero, io.ErrUnexpectedEOF
	}

	value, err := zero.Deserialize(buf)
	if err != nil {
		return zero, err
	}

	return value.(T), nil
}

func (s *FileStorage[T]) Write(value T, index uint64) error {
	if err := s.validateIndex(index); err != nil {
		return err
	}

	buf, err := value.Serialize()
	if err != nil {
		return err
	}

	if uint64(len(buf)) != s.valueSize {
		return fmt.Errorf("encoded value size mismatch: got=%d, want=%d", len(buf), s.valueSize)
	}

	n, err := s.file.WriteAt(buf, s.offset(index))
	if err != nil {
		return err
	}
	if uint64(n) != s.valueSize {
		return io.ErrShortWrite
	}

	return nil
}

func (s *FileStorage[T]) Sync() error {
	return s.file.Sync()
}

func (s *FileStorage[T]) Close() error {
	return s.file.Close()
}

func (s *FileStorage[T]) validateIndex(index uint64) error {
	if index >= s.size {
		return fmt.Errorf("storage index out of range: index=%d, size=%d", index, s.size)
	}
	return nil
}

func (s *FileStorage[T]) offset(index uint64) int64 {
	return int64(index * s.valueSize)
}

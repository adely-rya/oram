package storage

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/adely-rya/oram/core"
)

type resizeFileValue uint64

func (resizeFileValue) Size() uint64 {
	return 8
}

func (value resizeFileValue) Serialize() ([]byte, error) {
	buf := make([]byte, 8)
	binary.LittleEndian.PutUint64(buf, uint64(value))
	return buf, nil
}

func (resizeFileValue) Deserialize(buf []byte) (core.Serializable, error) {
	return resizeFileValue(binary.LittleEndian.Uint64(buf)), nil
}

func TestMemoryStorageResize(t *testing.T) {
	storage := NewMemoryStorage[uint64](2)
	if err := storage.Write(10, 0); err != nil {
		t.Fatal(err)
	}
	if err := storage.Write(20, 1); err != nil {
		t.Fatal(err)
	}

	if err := storage.Resize(4); err != nil {
		t.Fatal(err)
	}
	if storage.Size() != 4 {
		t.Fatalf("grown size = %d, want 4", storage.Size())
	}
	assertMemoryValue(t, storage, 0, 10)
	assertMemoryValue(t, storage, 1, 20)
	assertMemoryValue(t, storage, 2, 0)
	if err := storage.Write(40, 3); err != nil {
		t.Fatal(err)
	}

	if err := storage.Resize(1); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.Read(1); err == nil {
		t.Fatal("read truncated index succeeded")
	}
	if err := storage.Resize(4); err != nil {
		t.Fatal(err)
	}
	assertMemoryValue(t, storage, 1, 0)
	assertMemoryValue(t, storage, 3, 0)
}

func TestMemoryStorageResizeAtBlockBoundary(t *testing.T) {
	storage := NewMemoryStorage[uint64](memoryBlockSize + 1)
	if err := storage.Write(7, memoryBlockSize-1); err != nil {
		t.Fatal(err)
	}
	if err := storage.Write(8, memoryBlockSize); err != nil {
		t.Fatal(err)
	}

	if err := storage.Resize(memoryBlockSize); err != nil {
		t.Fatal(err)
	}
	assertMemoryValue(t, storage, memoryBlockSize-1, 7)

	if err := storage.Resize(memoryBlockSize + 1); err != nil {
		t.Fatal(err)
	}
	assertMemoryValue(t, storage, memoryBlockSize, 0)
}

func assertMemoryValue(t *testing.T, storage *MemoryStorage[uint64], index, want uint64) {
	t.Helper()
	got, err := storage.Read(index)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("value at %d = %d, want %d", index, got, want)
	}
}

func TestFileStorageResize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "storage.bin")
	storage, err := NewFileStorage[resizeFileValue](path, 2)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = storage.Close() })

	if err := storage.Write(10, 0); err != nil {
		t.Fatal(err)
	}
	if err := storage.Write(20, 1); err != nil {
		t.Fatal(err)
	}

	if err := storage.Resize(4); err != nil {
		t.Fatal(err)
	}
	if storage.Size() != 4 {
		t.Fatalf("grown size = %d, want 4", storage.Size())
	}
	assertFileValue(t, storage, 0, 10)
	assertFileValue(t, storage, 1, 20)
	assertFileValue(t, storage, 2, 0)
	if err := storage.Write(40, 3); err != nil {
		t.Fatal(err)
	}

	if err := storage.Resize(1); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.Read(1); err == nil {
		t.Fatal("read truncated index succeeded")
	}
	if err := storage.Resize(4); err != nil {
		t.Fatal(err)
	}
	assertFileValue(t, storage, 1, 0)
	assertFileValue(t, storage, 3, 0)

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 32 {
		t.Fatalf("file size = %d, want 32", info.Size())
	}
}

func assertFileValue(
	t *testing.T,
	storage *FileStorage[resizeFileValue],
	index uint64,
	want resizeFileValue,
) {
	t.Helper()
	got, err := storage.Read(index)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("value at %d = %d, want %d", index, got, want)
	}
}

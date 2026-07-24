package oram_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/adely-rya/oram"
	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/oram/pathoram/recursive"
)

var _ core.NewIO[core.BasicData] = oram.DefaultMemoryIO[core.BasicData]

func TestDefaultMemoryIO(t *testing.T) {
	store, err := oram.DefaultMemoryIO[core.BasicData](2)
	if err != nil {
		t.Fatalf("DefaultMemoryIO() error = %v", err)
	}

	want := defaultIOData(0x10)
	if err := store.Write(want, 1); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	got, err := store.Read(1)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if got != want {
		t.Fatalf("Read() = %v, want %v", got, want)
	}
}

func TestDefaultFileIO(t *testing.T) {
	const size uint64 = 2

	path := filepath.Join(t.TempDir(), "oram.db")
	store, err := oram.DefaultFileIO[core.BasicData](path, size)
	if err != nil {
		t.Fatalf("DefaultFileIO() error = %v", err)
	}
	t.Cleanup(func() {
		if err := store.Storage.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})

	initial := defaultIOData(0x10)
	if err := store.Init(initial); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	want := defaultIOData(0x20)
	if err := store.Write(want, 1); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	got, err := store.Read(1)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if got != want {
		t.Fatalf("Read() = %v, want %v", got, want)
	}

	if err := store.Storage.Sync(); err != nil {
		t.Fatalf("Sync() error = %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	plain, err := want.Serialize()
	if err != nil {
		t.Fatalf("Serialize() error = %v", err)
	}
	if bytes.Contains(raw, plain) {
		t.Fatal("encrypted file contains plaintext value")
	}
}

func TestDefaultInMemoryWithRecursiveORAM(t *testing.T) {
	const leafCount uint64 = 8
	const positionMapCount = 1

	client, err := recursive.DefaultInMemory[core.BasicData](
		leafCount,
		positionMapCount,
	)
	if err != nil {
		t.Fatalf("DefaultInMemory() error = %v", err)
	}

	testDefaultRecursiveORAM(t, client)
}

func TestDefaultOnFileWithRecursiveORAM(t *testing.T) {
	const leafCount uint64 = 8

	directory := t.TempDir()
	client, err := recursive.DefaultOnFile[core.BasicData](
		leafCount,
		filepath.Join(directory, "recursive-oram.db"),
		[]string{
			filepath.Join(directory, "position-level-0.db"),
		},
		filepath.Join(directory, "positions.db"),
	)
	if err != nil {
		t.Fatalf("DefaultOnFile() error = %v", err)
	}

	testDefaultRecursiveORAM(t, client)
}

func testDefaultRecursiveORAM(
	t *testing.T,
	client interface {
		Read(uint64) (core.BasicData, error)
		Write(core.BasicData, uint64) error
	},
) {
	t.Helper()

	want := defaultIOData(0x30)
	if err := client.Write(want, 3); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	got, err := client.Read(3)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if got != want {
		t.Fatalf("Read() = %v, want %v", got, want)
	}
}

func defaultIOData(seed byte) core.BasicData {
	var data core.BasicData
	for i := range data {
		data[i] = seed + byte(i)
	}
	return data
}
